package main

import (
	"bytes"
	"encoding/json"
	"log"
	"strings"
	"testing"
)

// With NULLDEVICE_LOG_FORMAT=json every log line is one JSON object, so
// a log collector can read it without guessing.
func TestJSONLogs(t *testing.T) {
	var buf bytes.Buffer
	restore := setupLogs("json", &buf)
	log.Printf("refunded %d unused minute(s) of %s", 3, "dev_x")
	restore()
	var line struct {
		Time, Level, Msg string
	}
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &line); err != nil {
		t.Fatalf("not one JSON object: %q", buf.String())
	}
	if line.Msg != "refunded 3 unused minute(s) of dev_x" || line.Time == "" || line.Level == "" {
		t.Errorf("line: %+v", line)
	}
	buf.Reset()
	restore = setupLogs("", &buf)
	log.Printf("plain")
	restore()
	if strings.TrimSpace(buf.String()) != "plain" {
		t.Errorf("plain logs changed: %q", buf.String())
	}
}
