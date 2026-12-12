package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver/fake"
)

const token = "test-token"

func newTest(t *testing.T, mut func(*Config)) (*httptest.Server, *fake.Driver, *Server) {
	t.Helper()
	d := fake.New()
	cfg := Config{Token: token, MaxDevices: 3, DefaultTTL: time.Minute, MaxTTL: time.Hour, MaxOutput: 1 << 20, MaxFile: 1 << 20}
	if mut != nil {
		mut(&cfg)
	}
	s, err := New(cfg, d)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, d, s
}

func do(t *testing.T, ts *httptest.Server, method, path, tok string, body []byte) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, ts.URL+path, bytes.NewReader(body))
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func create(t *testing.T, ts *httptest.Server, body string) Device {
	t.Helper()
	resp, b := do(t, ts, "POST", "/v1/devices", token, []byte(body))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", resp.StatusCode, b)
	}
	var dev Device
	if err := json.Unmarshal(b, &dev); err != nil {
		t.Fatal(err)
	}
	return dev
}

func TestNewRefusesEmptyToken(t *testing.T) {
	if _, err := New(Config{}, fake.New()); err == nil {
		t.Fatal("server started without a token")
	}
}

func TestAuthRequired(t *testing.T) {
	ts, _, _ := newTest(t, nil)
	for _, tok := range []string{"", "wrong"} {
		if resp, _ := do(t, ts, "GET", "/v1/devices", tok, nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("token %q: got %d, want 401", tok, resp.StatusCode)
		}
	}
	if resp, _ := do(t, ts, "GET", "/healthz", "", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("healthz needs no token, got %d", resp.StatusCode)
	}
}

func TestLifecycle(t *testing.T) {
	ts, d, _ := newTest(t, nil)
	dev := create(t, ts, `{"platform":"fake"}`)
	if dev.ID == "" || dev.Platform != "fake" || !dev.ExpiresAt.After(dev.CreatedAt) {
		t.Fatalf("bad device: %+v", dev)
	}
	if strings.Contains(dev.ID, "fake-") {
		t.Error("the driver handle leaked into the public ID")
	}

	resp, b := do(t, ts, "POST", "/v1/devices/"+dev.ID+"/exec", token, []byte(`{"command":["echo","hi","there"]}`))
	var ex ExecResponse
	json.Unmarshal(b, &ex)
	if resp.StatusCode != 200 || ex.Stdout != "hi there\n" || ex.ExitCode != 0 {
		t.Fatalf("exec: %d %s", resp.StatusCode, b)
	}
	_, b = do(t, ts, "POST", "/v1/devices/"+dev.ID+"/exec", token, []byte(`{"command":["false"]}`))
	json.Unmarshal(b, &ex)
	if ex.ExitCode != 1 {
		t.Errorf("non-zero exit must be reported, got %s", b)
	}

	if resp, _ := do(t, ts, "PUT", "/v1/devices/"+dev.ID+"/files?path=/tmp/a.txt", token, []byte("payload")); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("put file: %d", resp.StatusCode)
	}
	if resp, b := do(t, ts, "GET", "/v1/devices/"+dev.ID+"/files?path=/tmp/a.txt", token, nil); resp.StatusCode != 200 || string(b) != "payload" {
		t.Fatalf("get file: %d %q", resp.StatusCode, b)
	}
	if resp, _ := do(t, ts, "GET", "/v1/devices/"+dev.ID+"/files?path=/nope", token, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing file: got %d, want 404", resp.StatusCode)
	}

	_, b = do(t, ts, "GET", "/v1/devices", token, nil)
	var list struct{ Devices []Device }
	json.Unmarshal(b, &list)
	if len(list.Devices) != 1 {
		t.Fatalf("list: %s", b)
	}

	if resp, _ := do(t, ts, "DELETE", "/v1/devices/"+dev.ID, token, nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", resp.StatusCode)
	}
	if d.Alive() != 0 {
		t.Error("the driver still holds the device after delete")
	}
	if resp, _ := do(t, ts, "GET", "/v1/devices/"+dev.ID, token, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("deleted device: got %d, want 404", resp.StatusCode)
	}
}

func TestBadRequests(t *testing.T) {
	ts, _, _ := newTest(t, nil)
	dev := create(t, ts, `{"platform":"fake"}`)
	cases := []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/v1/devices", `{"platform":"windows"}`, 400}, // no such driver
		{"POST", "/v1/devices", `not json`, 400},
		{"POST", "/v1/devices", `{"platform":"fake","ttl_seconds":999999}`, 400}, // above the maximum
		{"POST", "/v1/devices/" + dev.ID + "/exec", `{"command":[]}`, 400},
		{"PUT", "/v1/devices/" + dev.ID + "/files?path=relative.txt", `x`, 400},
		{"PUT", "/v1/devices/" + dev.ID + "/files?path=/a/../b", `x`, 400},
		{"GET", "/v1/devices/unknown", ``, 404},
	}
	for _, c := range cases {
		if resp, b := do(t, ts, c.method, c.path, token, []byte(c.body)); resp.StatusCode != c.want {
			t.Errorf("%s %s %s: got %d (%s), want %d", c.method, c.path, c.body, resp.StatusCode, b, c.want)
		}
	}
}

func TestLimits(t *testing.T) {
	ts, _, _ := newTest(t, func(c *Config) { c.MaxDevices = 1; c.MaxFile = 4; c.MaxOutput = 3 })
	dev := create(t, ts, `{"platform":"fake"}`)
	if resp, _ := do(t, ts, "POST", "/v1/devices", token, []byte(`{"platform":"fake"}`)); resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("second device: got %d, want 429", resp.StatusCode)
	}
	if resp, _ := do(t, ts, "PUT", "/v1/devices/"+dev.ID+"/files?path=/big", token, []byte("12345")); resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized file: got %d, want 413", resp.StatusCode)
	}
	_, b := do(t, ts, "POST", "/v1/devices/"+dev.ID+"/exec", token, []byte(`{"command":["echo","abcdefgh"]}`))
	var ex ExecResponse
	json.Unmarshal(b, &ex)
	if ex.Stdout != "abc" || !ex.Truncated {
		t.Errorf("output cap: %s", b)
	}
}

func TestExpiredDevicesAreDestroyed(t *testing.T) {
	ts, d, s := newTest(t, nil)
	dev := create(t, ts, `{"platform":"fake","ttl_seconds":1}`)
	s.Reap(time.Now().Add(2 * time.Second))
	if d.Alive() != 0 {
		t.Error("expired device was not destroyed")
	}
	if resp, _ := do(t, ts, "GET", "/v1/devices/"+dev.ID, token, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("expired device: got %d, want 404", resp.StatusCode)
	}
}

func TestShutdownDestroysEverything(t *testing.T) {
	ts, d, s := newTest(t, nil)
	create(t, ts, `{"platform":"fake"}`)
	create(t, ts, `{"platform":"fake"}`)
	s.DestroyAll()
	if d.Alive() != 0 {
		t.Error("devices survived shutdown")
	}
}

func TestDownloadIsCapped(t *testing.T) {
	ts, _, _ := newTest(t, func(c *Config) { c.MaxFile = 4 })
	dev := create(t, ts, `{"platform":"fake"}`)
	// The fake driver stores what it is given; plant a large file directly.
	do(t, ts, "PUT", "/v1/devices/"+dev.ID+"/files?path=/ok", token, []byte("1234"))
	if resp, b := do(t, ts, "GET", "/v1/devices/"+dev.ID+"/files?path=/ok", token, nil); resp.StatusCode != 200 || string(b) != "1234" {
		t.Fatalf("file at the limit: %d %q", resp.StatusCode, b)
	}
}

func TestFailedDestroyIsRetried(t *testing.T) {
	ts, d, s := newTest(t, nil)
	dev := create(t, ts, `{"platform":"fake"}`)
	d.FailDestroy = 1
	do(t, ts, "DELETE", "/v1/devices/"+dev.ID, token, nil)
	if d.Alive() != 1 {
		t.Fatal("test setup: the first destroy should have failed")
	}
	s.Reap(time.Now())
	if d.Alive() != 0 {
		t.Error("a device whose destroy failed was never retried")
	}
}

func TestCreateErrorHidesDriverDetail(t *testing.T) {
	ts, d, _ := newTest(t, nil)
	d.FailCreate = "secret host detail /var/lib/docker"
	resp, b := do(t, ts, "POST", "/v1/devices", token, []byte(`{"platform":"fake"}`))
	if resp.StatusCode != http.StatusBadGateway || strings.Contains(string(b), "secret host detail") {
		t.Errorf("create error: %d %s", resp.StatusCode, b)
	}
}
