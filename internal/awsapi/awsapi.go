// Package awsapi is the little of AWS that Nulldevice needs, written
// against the standard library: request signing (Signature Version 4) and
// the EC2 Query API. It exists so the binary keeps no third-party
// dependencies.
package awsapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type Credentials struct {
	AccessKeyID, SecretAccessKey, SessionToken string
}

// FromEnv reads credentials from the usual environment variables.
func FromEnv() (Credentials, error) {
	c := Credentials{os.Getenv("AWS_ACCESS_KEY_ID"), os.Getenv("AWS_SECRET_ACCESS_KEY"), os.Getenv("AWS_SESSION_TOKEN")}
	if c.AccessKeyID == "" || c.SecretAccessKey == "" {
		return c, errors.New("AWS credentials are not set")
	}
	return c, nil
}

func hmacSHA(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

func hashHex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Sign adds Signature Version 4 headers to req. body is the exact request
// body (nil for none).
func Sign(req *http.Request, body []byte, c Credentials, region, service string, now time.Time) {
	now = now.UTC()
	amzDate, day := now.Format("20060102T150405Z"), now.Format("20060102")
	req.Header.Set("X-Amz-Date", amzDate)
	if c.SessionToken != "" {
		req.Header.Set("X-Amz-Security-Token", c.SessionToken)
	}
	host := req.Host
	if host == "" {
		host = req.URL.Host
	}
	// Every header present is signed, plus host.
	names := []string{"host"}
	vals := map[string]string{"host": host}
	for k, v := range req.Header {
		lk := strings.ToLower(k)
		if lk == "authorization" {
			continue
		}
		names = append(names, lk)
		vals[lk] = strings.Join(strings.Fields(strings.Join(v, ",")), " ")
	}
	sort.Strings(names)
	var canonHeaders strings.Builder
	for _, n := range names {
		canonHeaders.WriteString(n + ":" + vals[n] + "\n")
	}
	signed := strings.Join(names, ";")
	path := req.URL.EscapedPath()
	if path == "" {
		path = "/"
	}
	// Query keys sorted, values encoded the AWS way.
	q := req.URL.Query()
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vs := q[k]
		sort.Strings(vs)
		for _, v := range vs {
			parts = append(parts, awsEscape(k)+"="+awsEscape(v))
		}
	}
	canonical := strings.Join([]string{req.Method, path, strings.Join(parts, "&"), canonHeaders.String(), signed, hashHex(body)}, "\n")
	scope := day + "/" + region + "/" + service + "/aws4_request"
	toSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hashHex([]byte(canonical))
	key := hmacSHA(hmacSHA(hmacSHA(hmacSHA([]byte("AWS4"+c.SecretAccessKey), day), region), service), "aws4_request")
	sig := hex.EncodeToString(hmacSHA(key, toSign))
	req.Header.Set("Authorization", fmt.Sprintf("AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s", c.AccessKeyID, scope, signed, sig))
}

// awsEscape percent-encodes everything except unreserved characters.
func awsEscape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// EC2 calls the EC2 Query API in one region.
type EC2 struct {
	Region string
	Creds  func() (Credentials, error)
	HTTP   *http.Client
	// Endpoint overrides the service URL (tests).
	Endpoint string
}

// APIError is an error answer from AWS. Code is what callers test for.
type APIError struct {
	Code, Message string
	Status        int
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

// Call performs one action and decodes the XML answer into out (which may
// be nil).
func (e *EC2) Call(ctx context.Context, action string, params url.Values, out any) error {
	if params == nil {
		params = url.Values{}
	}
	params.Set("Action", action)
	params.Set("Version", "2016-11-15")
	body := []byte(params.Encode())
	endpoint := e.Endpoint
	if endpoint == "" {
		endpoint = "https://ec2." + e.Region + ".amazonaws.com/"
	}
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	creds, err := e.Creds()
	if err != nil {
		return err
	}
	Sign(req, body, creds, e.Region, "ec2", time.Now())
	hc := e.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		var er struct {
			Errors []struct {
				Code    string `xml:"Code"`
				Message string `xml:"Message"`
			} `xml:"Errors>Error"`
		}
		ae := &APIError{Code: "HTTP" + fmt.Sprint(resp.StatusCode), Status: resp.StatusCode}
		if xml.Unmarshal(raw, &er) == nil && len(er.Errors) > 0 {
			ae.Code, ae.Message = er.Errors[0].Code, er.Errors[0].Message
		}
		return ae
	}
	if out == nil {
		return nil
	}
	return xml.Unmarshal(raw, out)
}

// PresignS3 returns a URL that lets its holder perform one S3 request
// (GET to download, PUT to upload) on one object for a limited time,
// without credentials of their own. host is the S3 endpoint host, for
// example "s3.us-east-2.amazonaws.com".
func PresignS3(method, bucket, key string, c Credentials, region string, expires time.Duration, now time.Time, host string) string {
	now = now.UTC()
	amzDate, day := now.Format("20060102T150405Z"), now.Format("20060102")
	scope := day + "/" + region + "/s3/aws4_request"
	fullHost := bucket + "." + host
	q := url.Values{}
	q.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	q.Set("X-Amz-Credential", c.AccessKeyID+"/"+scope)
	q.Set("X-Amz-Date", amzDate)
	q.Set("X-Amz-Expires", fmt.Sprint(int(expires.Seconds())))
	q.Set("X-Amz-SignedHeaders", "host")
	if c.SessionToken != "" {
		q.Set("X-Amz-Security-Token", c.SessionToken)
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, awsEscape(k)+"="+awsEscape(q.Get(k)))
	}
	query := strings.Join(parts, "&")
	segs := strings.Split(key, "/")
	for i, s := range segs {
		segs[i] = awsEscape(s)
	}
	path := "/" + strings.Join(segs, "/")
	canonical := strings.Join([]string{method, path, query, "host:" + fullHost + "\n", "host", "UNSIGNED-PAYLOAD"}, "\n")
	toSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hashHex([]byte(canonical))
	signKey := hmacSHA(hmacSHA(hmacSHA(hmacSHA([]byte("AWS4"+c.SecretAccessKey), day), region), "s3"), "aws4_request")
	return "https://" + fullHost + path + "?" + query + "&X-Amz-Signature=" + hex.EncodeToString(hmacSHA(signKey, toSign))
}

// InstanceRole reads the credentials of the role attached to the EC2
// instance this process runs on, from the instance metadata service
// (version 2), and renews them before they expire.
type InstanceRole struct {
	Endpoint string // default http://169.254.169.254
	HTTP     *http.Client

	mu      sync.Mutex
	cached  Credentials
	expires time.Time
}

func (p *InstanceRole) Credentials() (Credentials, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if time.Until(p.expires) > 5*time.Minute {
		return p.cached, nil
	}
	base := p.Endpoint
	if base == "" {
		base = "http://169.254.169.254"
	}
	hc := p.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 5 * time.Second}
	}
	get := func(method, path string, hdr map[string]string) ([]byte, error) {
		req, _ := http.NewRequest(method, base+path, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := hc.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("metadata service answered %d for %s", resp.StatusCode, path)
		}
		return io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	}
	tok, err := get("PUT", "/latest/api/token", map[string]string{"X-aws-ec2-metadata-token-ttl-seconds": "300"})
	if err != nil {
		return Credentials{}, err
	}
	h := map[string]string{"X-aws-ec2-metadata-token": string(tok)}
	role, err := get("GET", "/latest/meta-data/iam/security-credentials/", h)
	if err != nil {
		return Credentials{}, err
	}
	name := strings.TrimSpace(strings.SplitN(string(role), "\n", 2)[0])
	raw, err := get("GET", "/latest/meta-data/iam/security-credentials/"+name, h)
	if err != nil {
		return Credentials{}, err
	}
	var out struct {
		AccessKeyId, SecretAccessKey, Token string
		Expiration                          time.Time
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.AccessKeyId == "" {
		return Credentials{}, errors.New("metadata service sent unreadable credentials")
	}
	p.cached = Credentials{out.AccessKeyId, out.SecretAccessKey, out.Token}
	p.expires = out.Expiration
	return p.cached, nil
}
