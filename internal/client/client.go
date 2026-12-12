// Package client talks to a Nulldevice control plane over its HTTP API.
// The CLI and the MCP server are both built on it, so they work the same
// against a self-hosted server and the hosted service.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func New(baseURL, token string) *Client {
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), Token: token, HTTP: &http.Client{}}
}

type Device struct {
	ID        string    `json:"id"`
	Platform  string    `json:"platform"`
	Image     string    `json:"image,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

type ExecResult struct {
	ExitCode  int    `json:"exit_code"`
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr"`
	Truncated bool   `json:"truncated,omitempty"`
	TimedOut  bool   `json:"timed_out,omitempty"`
}

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, out any) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		defer resp.Body.Close()
		var e struct{ Error string }
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		if json.Unmarshal(b, &e) == nil && e.Error != "" {
			return nil, errors.New(e.Error)
		}
		return nil, fmt.Errorf("server answered %s", resp.Status)
	}
	if out != nil {
		defer resp.Body.Close()
		return resp, json.NewDecoder(resp.Body).Decode(out)
	}
	return resp, nil
}

func jsonBody(v any) io.Reader { b, _ := json.Marshal(v); return bytes.NewReader(b) }

func (c *Client) Create(ctx context.Context, platform, image string, ttlSeconds int) (Device, error) {
	var d Device
	_, err := c.do(ctx, "POST", "/v1/devices", jsonBody(map[string]any{"platform": platform, "image": image, "ttl_seconds": ttlSeconds}), &d)
	return d, err
}

func (c *Client) List(ctx context.Context) ([]Device, error) {
	var out struct{ Devices []Device }
	_, err := c.do(ctx, "GET", "/v1/devices", nil, &out)
	return out.Devices, err
}

// ExecOptions are the optional parts of a command.
type ExecOptions struct {
	Cwd            string
	Env            map[string]string
	Stdin          string
	TimeoutSeconds int
}

func (c *Client) Exec(ctx context.Context, id string, command []string, o ExecOptions) (ExecResult, error) {
	var r ExecResult
	_, err := c.do(ctx, "POST", "/v1/devices/"+url.PathEscape(id)+"/exec",
		jsonBody(map[string]any{"command": command, "cwd": o.Cwd, "env": o.Env, "stdin": o.Stdin, "timeout_seconds": o.TimeoutSeconds}), &r)
	return r, err
}

// Extend adds time to a device.
func (c *Client) Extend(ctx context.Context, id string, seconds int) (Device, error) {
	var d Device
	_, err := c.do(ctx, "POST", "/v1/devices/"+url.PathEscape(id)+"/extend", jsonBody(map[string]any{"seconds": seconds}), &d)
	return d, err
}

func (c *Client) WriteFile(ctx context.Context, id, path string, r io.Reader) error {
	resp, err := c.do(ctx, "PUT", "/v1/devices/"+url.PathEscape(id)+"/files?path="+url.QueryEscape(path), r, nil)
	if err == nil {
		resp.Body.Close()
	}
	return err
}

func (c *Client) ReadFile(ctx context.Context, id, path string, w io.Writer) error {
	resp, err := c.do(ctx, "GET", "/v1/devices/"+url.PathEscape(id)+"/files?path="+url.QueryEscape(path), nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, err = io.Copy(w, resp.Body)
	return err
}

func (c *Client) Destroy(ctx context.Context, id string) error {
	resp, err := c.do(ctx, "DELETE", "/v1/devices/"+url.PathEscape(id), nil, nil)
	if err == nil {
		resp.Body.Close()
	}
	return err
}

// Raw calls any route and copies the JSON answer to w. The CLI uses it
// for account and operator commands.
func (c *Client) Raw(ctx context.Context, method, path string, body any, w io.Writer) error {
	var r io.Reader
	if body != nil {
		r = jsonBody(body)
	}
	resp, err := c.do(ctx, method, path, r, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, err = io.Copy(w, resp.Body)
	return err
}
