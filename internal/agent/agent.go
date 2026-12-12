// Package agent is the guest agent: a small HTTP server that runs inside a
// device and carries out the control plane's requests there: run a
// command, write a file, read a file. It is the same on every platform,
// which is what lets one driver serve Linux, Windows and macOS machines.
//
// Only the control plane may talk to it: every request carries the
// device's own token, and the network around the device must allow
// nothing else in.
package agent

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ExecRequest and ExecResponse are the wire form of one command.
type ExecRequest struct {
	Command        []string          `json:"command"`
	Dir            string            `json:"dir,omitempty"`
	Env            map[string]string `json:"env,omitempty"`
	Stdin          []byte            `json:"stdin,omitempty"`
	TimeoutSeconds float64           `json:"timeout_seconds,omitempty"`
	MaxOutput      int               `json:"max_output,omitempty"`
}

type ExecResponse struct {
	ExitCode  int    `json:"exit_code"`
	Stdout    []byte `json:"stdout"`
	Stderr    []byte `json:"stderr"`
	Truncated bool   `json:"truncated,omitempty"`
	TimedOut  bool   `json:"timed_out,omitempty"`
}

// Handler serves the agent API for one device.
func Handler(token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok\n") })
	auth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			next(w, r)
		}
	}
	mux.HandleFunc("POST /exec", auth(handleExec))
	mux.HandleFunc("PUT /files", auth(handlePut))
	mux.HandleFunc("GET /files", auth(handleGet))
	return mux
}

func handleExec(w http.ResponseWriter, r *http.Request) {
	var req ExecRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&req); err != nil || len(req.Command) == 0 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	json.NewEncoder(w).Encode(run(r.Context(), req))
}

// run executes one command. Anything that goes wrong with the command
// itself (it does not exist, it fails, it is killed) is a result, not an
// error: the device is fine.
func run(ctx context.Context, req ExecRequest) ExecResponse {
	limit := req.MaxOutput
	if limit <= 0 {
		limit = 1 << 20
	}
	var cancel context.CancelFunc = func() {}
	if req.TimeoutSeconds > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(req.TimeoutSeconds*float64(time.Second)))
	}
	defer cancel()

	cmd := exec.Command(req.Command[0], req.Command[1:]...)
	cmd.Dir = req.Dir
	if len(req.Env) > 0 {
		cmd.Env = os.Environ()
		for k, v := range req.Env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	cmd.Stdin = bytes.NewReader(req.Stdin)
	out, errb := &capped{max: limit}, &capped{max: limit}
	cmd.Stdout, cmd.Stderr = out, errb
	ownGroup(cmd) // so the whole family can be stopped, not just the parent
	// A grandchild that keeps the output pipes open must not hold the
	// request open after the deadline.
	cmd.WaitDelay = 2 * time.Second

	if err := cmd.Start(); err != nil {
		return ExecResponse{ExitCode: 127, Stderr: []byte(err.Error() + "\n")}
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var res ExecResponse
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		killGroup(cmd)
		err = <-done
		res.TimedOut = errors.Is(ctx.Err(), context.DeadlineExceeded)
	}
	res.Stdout, res.Stderr = out.data, errb.data
	res.Truncated = out.truncated || errb.truncated
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		res.ExitCode = ee.ExitCode()
		if res.ExitCode < 0 {
			res.ExitCode = 137 // killed by a signal
		}
	default:
		res.ExitCode = 1
	}
	if res.TimedOut && res.ExitCode == 0 {
		res.ExitCode = 124
	}
	return res
}

func filePath(w http.ResponseWriter, r *http.Request) (string, bool) {
	p := r.URL.Query().Get("path")
	if !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
		http.Error(w, "path must be absolute", http.StatusBadRequest)
		return "", false
	}
	return filepath.Clean(p), true
}

func handlePut(w http.ResponseWriter, r *http.Request) {
	p, ok := filePath(w, r)
	if !ok {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		http.Error(w, "cannot write there", http.StatusConflict)
		return
	}
	// Write beside the target and move into place, so a broken upload
	// never leaves half a file under the real name.
	tmp, err := os.CreateTemp(filepath.Dir(p), ".upload-*")
	if err != nil {
		http.Error(w, "cannot write there", http.StatusConflict)
		return
	}
	_, err = io.Copy(tmp, r.Body)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), p)
	}
	if err != nil {
		os.Remove(tmp.Name())
		http.Error(w, "cannot write there", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func handleGet(w http.ResponseWriter, r *http.Request) {
	p, ok := filePath(w, r)
	if !ok {
		return
	}
	fi, err := os.Stat(p)
	if err != nil || !fi.Mode().IsRegular() {
		http.Error(w, "no such file", http.StatusNotFound)
		return
	}
	f, err := os.Open(p)
	if err != nil {
		http.Error(w, "no such file", http.StatusNotFound)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	io.Copy(w, f)
}

// capped keeps at most max bytes and drains the rest, so a chatty
// command is never blocked.
type capped struct {
	data      []byte
	max       int
	truncated bool
}

func (c *capped) Write(p []byte) (int, error) {
	if room := c.max - len(c.data); room >= len(p) {
		c.data = append(c.data, p...)
	} else {
		c.data = append(c.data, p[:max(room, 0)]...)
		c.truncated = true
	}
	return len(p), nil
}
