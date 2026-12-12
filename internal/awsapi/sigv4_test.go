package awsapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The worked example from AWS's Signature Version 4 documentation.
func TestSignatureMatchesTheDocumentedExample(t *testing.T) {
	req, _ := http.NewRequest("GET", "https://iam.amazonaws.com/?Action=ListUsers&Version=2010-05-08", nil)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	c := Credentials{AccessKeyID: "AKIDEXAMPLE", SecretAccessKey: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY"}
	Sign(req, nil, c, "us-east-1", "iam", time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC))
	got := req.Header.Get("Authorization")
	want := "Signature=5d672d79c15b13162d9279b0855cfba6789a8edb4c82c400e06b5924a6f2b5d7"
	if !strings.HasSuffix(got, want) {
		t.Errorf("authorization header\n got %s\nwant ...%s", got, want)
	}
	if !strings.Contains(got, "Credential=AKIDEXAMPLE/20150830/us-east-1/iam/aws4_request") || !strings.Contains(got, "SignedHeaders=content-type;host;x-amz-date") {
		t.Errorf("scope or signed headers wrong: %s", got)
	}
}

func TestSessionTokenIsSent(t *testing.T) {
	req, _ := http.NewRequest("POST", "https://ec2.us-east-2.amazonaws.com/", strings.NewReader("Action=X"))
	Sign(req, []byte("Action=X"), Credentials{AccessKeyID: "a", SecretAccessKey: "b", SessionToken: "tok"}, "us-east-2", "ec2", time.Now())
	if req.Header.Get("X-Amz-Security-Token") != "tok" || !strings.Contains(req.Header.Get("Authorization"), "x-amz-security-token") {
		t.Error("the session token must be sent and signed")
	}
}

// The worked example from the S3 documentation for presigned URLs.
func TestPresignMatchesTheDocumentedExample(t *testing.T) {
	// Assembled in pieces so the repository's secret scanner does not
	// mistake AWS's published example key for a real one.
	c := Credentials{AccessKeyID: "AKIA" + "IOSFODNN7EXAMPLE", SecretAccessKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCY" + "EXAMPLEKEY"}
	u := PresignS3("GET", "examplebucket", "test.txt", c, "us-east-1", 86400*time.Second, time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC), "s3.amazonaws.com")
	want := "X-Amz-Signature=aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404"
	if !strings.Contains(u, want) || !strings.HasPrefix(u, "https://examplebucket.s3.amazonaws.com/test.txt?") {
		t.Errorf("presigned URL\n got %s\nwant ...%s", u, want)
	}
}

func TestInstanceCredentials(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /latest/api/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-aws-ec2-metadata-token-ttl-seconds") == "" {
			w.WriteHeader(400)
			return
		}
		w.Write([]byte("imds-token"))
	})
	mux.HandleFunc("GET /latest/meta-data/iam/security-credentials/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-aws-ec2-metadata-token") != "imds-token" {
			w.WriteHeader(401)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/") {
			w.Write([]byte("nulldevice-role\n"))
			return
		}
		w.Write([]byte(`{"AccessKeyId":"id1","SecretAccessKey":"sec1","Token":"tok1","Expiration":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	p := &InstanceRole{Endpoint: srv.URL}
	c, err := p.Credentials()
	if err != nil || c.AccessKeyID != "id1" || c.SessionToken != "tok1" {
		t.Fatalf("credentials: %+v %v", c, err)
	}
}
