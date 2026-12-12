package mcp

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver/fake"
	"github.com/ArioMoniri/Nulldevice/internal/server"
)

// Any agent harness that speaks MCP over HTTP can connect with a URL and a
// token: no binary to install.
func TestMCPOverHTTP(t *testing.T) {
	s, err := server.New(server.Config{Store: store(t), MaxDevices: 2, DefaultTTL: time.Minute, MaxTTL: time.Hour, MaxOutput: 1 << 16, MaxFile: 1 << 16}, fake.New())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	ts := httptest.NewServer(mux)
	defer ts.Close()
	mux.Handle("/", s.Handler())
	mux.Handle("/mcp", HTTPHandler(ts.URL))
	post := func(tok, body string) (*http.Response, map[string]any) {
		req, _ := http.NewRequest("POST", ts.URL+"/mcp", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		var m map[string]any
		json.Unmarshal(b, &m)
		return resp, m
	}
	if resp, _ := post("", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("WWW-Authenticate") == "" {
		t.Errorf("no token: got %d", resp.StatusCode)
	}
	resp, m := post("tok", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`)
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") || m["result"] == nil {
		t.Fatalf("initialize: %d %v", resp.StatusCode, m)
	}
	if resp, _ := post("tok", `{"jsonrpc":"2.0","method":"notifications/initialized"}`); resp.StatusCode != http.StatusAccepted {
		t.Errorf("a notification is accepted with no body: got %d", resp.StatusCode)
	}
	_, m = post("tok", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"device_create","arguments":{"platform":"fake"}}}`)
	res, _ := m["result"].(map[string]any)
	sc, _ := res["structuredContent"].(map[string]any)
	id, _ := sc["id"].(string)
	if !strings.HasPrefix(id, "dev_") {
		t.Fatalf("create over HTTP: %v", m)
	}
	// The token decides whose devices are seen: a wrong one sees nothing.
	_, m = post("not-the-token-at-all-xxxxxxxx", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"device_list","arguments":{}}}`)
	if res, _ := m["result"].(map[string]any); res != nil && res["isError"] != true {
		t.Errorf("a wrong token got an answer: %v", m)
	}
	req, _ := http.NewRequest("GET", ts.URL+"/mcp", nil)
	req.Header.Set("Authorization", "Bearer tok")
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET: %v %v", resp, err)
	}
}
