package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver/fake"
	"github.com/ArioMoniri/Nulldevice/internal/accounts"
	"github.com/ArioMoniri/Nulldevice/internal/client"
	"github.com/ArioMoniri/Nulldevice/internal/server"
)

func store(t *testing.T) *accounts.Store {
	t.Helper()
	st, err := accounts.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Ensure("default", "tok", 2); err != nil {
		t.Fatal(err)
	}
	return st
}

// talk sends newline-delimited JSON-RPC messages and returns the replies.
func talk(t *testing.T, lines ...string) []map[string]any {
	t.Helper()
	s, err := server.New(server.Config{Store: store(t), MaxDevices: 2, DefaultTTL: time.Minute, MaxTTL: time.Hour, MaxOutput: 1 << 16, MaxFile: 1 << 16}, fake.New())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	var out bytes.Buffer
	if err := Serve(context.Background(), client.New(ts.URL, "tok"), strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	var replies []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("stdout carried a line that is not JSON: %q", l)
		}
		replies = append(replies, m)
	}
	return replies
}

func text(t *testing.T, reply map[string]any) (string, bool) {
	t.Helper()
	res, ok := reply["result"].(map[string]any)
	if !ok {
		t.Fatalf("no result in %v", reply)
	}
	isErr, _ := res["isError"].(bool)
	return res["content"].([]any)[0].(map[string]any)["text"].(string), isErr
}

func TestHandshakeAndToolList(t *testing.T) {
	r := talk(t,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"no/such"}`,
	)
	if len(r) != 3 {
		t.Fatalf("want 3 replies (a notification gets none), got %d: %v", len(r), r)
	}
	init := r[0]["result"].(map[string]any)
	if init["protocolVersion"] != "2025-11-25" || init["serverInfo"] == nil {
		t.Errorf("initialize: %v", init)
	}
	names := map[string]bool{}
	for _, tool := range r[1]["result"].(map[string]any)["tools"].([]any) {
		tl := tool.(map[string]any)
		names[tl["name"].(string)] = true
		if tl["inputSchema"] == nil || tl["description"] == "" {
			t.Errorf("tool %v lacks a schema or description", tl["name"])
		}
	}
	for _, want := range []string{"device_create", "device_exec", "device_write_file", "device_read_file", "device_list", "device_list_dir", "device_extend", "account", "device_destroy"} {
		if !names[want] {
			t.Errorf("tool %s is missing", want)
		}
	}
	if e, ok := r[2]["error"].(map[string]any); !ok || e["code"].(float64) != -32601 {
		t.Errorf("unknown method: %v", r[2])
	}
}

func TestToolsDriveADevice(t *testing.T) {
	r := talk(t, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"device_create","arguments":{"platform":"fake"}}}`)
	created, isErr := text(t, r[0])
	if isErr {
		t.Fatalf("create failed: %s", created)
	}
	var dev struct{ ID string }
	json.Unmarshal([]byte(created), &dev)
	if dev.ID == "" {
		t.Fatalf("no device id in %q", created)
	}
	// Each talk() starts a fresh server, so run the rest in one session.
	r = talk(t,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"device_exec","arguments":{"device_id":"dev_missing","command":["echo","x"]}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"nope","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"device_exec","arguments":{"command":["echo"]}}}`,
	)
	byID := map[float64]map[string]any{} // tool calls answer in any order
	for _, m := range r {
		byID[m["id"].(float64)] = m
	}
	if msg, isErr := text(t, byID[1]); !isErr || !strings.Contains(msg, "no such device") {
		t.Errorf("a failing tool must answer isError with the reason, got %q %v", msg, isErr)
	}
	if e, ok := byID[2]["error"].(map[string]any); !ok || e["code"].(float64) != -32602 {
		t.Errorf("unknown tool: %v", byID[2])
	}
	if msg, isErr := text(t, byID[3]); !isErr || !strings.Contains(msg, "device_id") {
		t.Errorf("missing argument: %q %v", msg, isErr)
	}
}

func TestFullSessionThroughTools(t *testing.T) {
	s, _ := server.New(server.Config{Store: store(t), MaxDevices: 2, DefaultTTL: time.Minute, MaxTTL: time.Hour, MaxOutput: 1 << 16, MaxFile: 1 << 16}, fake.New())
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	c := client.New(ts.URL, "tok")
	call := func(name, args string) (string, bool) {
		var out bytes.Buffer
		in := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}` + "\n"
		if err := Serve(context.Background(), c, strings.NewReader(in), &out); err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		json.Unmarshal(out.Bytes(), &m)
		return text(t, m)
	}
	created, _ := call("device_create", `{"platform":"fake","ttl_seconds":60}`)
	var dev struct{ ID string }
	json.Unmarshal([]byte(created), &dev)
	id := `"device_id":"` + dev.ID + `"`
	if out, isErr := call("device_exec", `{`+id+`,"command":["echo","hello"]}`); isErr || !strings.Contains(out, "hello") {
		t.Errorf("exec: %q", out)
	}
	if out, isErr := call("device_write_file", `{`+id+`,"path":"/tmp/x","content":"abc"}`); isErr {
		t.Errorf("write: %q", out)
	}
	if out, isErr := call("device_read_file", `{`+id+`,"path":"/tmp/x"}`); isErr || out != "abc" {
		t.Errorf("read: %q", out)
	}
	if out, _ := call("device_list", `{}`); !strings.Contains(out, dev.ID) {
		t.Errorf("list: %q", out)
	}
	if out, isErr := call("device_write_file", `{`+id+`,"path":"/tmp/b","content":"AAEC/w==","encoding":"base64"}`); isErr || !strings.Contains(out, "4 bytes") {
		t.Errorf("binary write: %q", out)
	}
	if out, isErr := call("device_read_file", `{`+id+`,"path":"/tmp/b"}`); !isErr || !strings.Contains(out, "base64") {
		t.Errorf("a binary file read as text should point to base64: %q", out)
	}
	if out, isErr := call("device_read_file", `{`+id+`,"path":"/tmp/b","encoding":"base64"}`); isErr || out != "AAEC/w==" {
		t.Errorf("binary read: %q", out)
	}
	if out, isErr := call("device_extend", `{`+id+`,"seconds":30}`); isErr || !strings.Contains(out, "expires_in_seconds") {
		t.Errorf("extend: %q", out)
	}
	if out, isErr := call("account", `{}`); isErr || !strings.Contains(out, "balance") {
		t.Errorf("account: %q", out)
	}
	if out, isErr := call("device_exec", `{`+id+`,"command":["sleep","100"],"background":true}`); isErr || !strings.Contains(out, "/tmp/nulldevice-bg-") {
		t.Errorf("background exec: %q", out)
	}
	if out, isErr := call("device_destroy", `{`+id+`}`); isErr {
		t.Errorf("destroy: %q", out)
	}
	if out, _ := call("device_list", `{}`); strings.Contains(out, dev.ID) {
		t.Errorf("device still listed after destroy: %q", out)
	}
}
