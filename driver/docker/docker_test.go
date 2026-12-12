package docker

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver"
)

func TestImageAllowList(t *testing.T) {
	d := New(Config{DefaultImage: "debian:stable-slim", AllowedImages: []string{"alpine:3"}})
	if _, err := d.resolveImage("evil/image"); err == nil {
		t.Error("an image outside the allow list was accepted")
	}
	if img, err := d.resolveImage(""); err != nil || img != "debian:stable-slim" {
		t.Errorf("default image: %q %v", img, err)
	}
	if _, err := d.resolveImage("alpine:3"); err != nil {
		t.Errorf("allowed image rejected: %v", err)
	}
	if _, err := d.resolveImage("--privileged"); err == nil {
		t.Error("an option was accepted as an image")
	}
}

func TestBadHandleNeverReachesDocker(t *testing.T) {
	d := New(Config{})
	for _, h := range []string{"", "--help", "abc; rm -rf /", "../x"} {
		if _, err := d.Exec(context.Background(), h, driver.ExecRequest{Command: []string{"true"}}); !errors.Is(err, driver.ErrNotFound) {
			t.Errorf("handle %q: got %v, want ErrNotFound", h, err)
		}
	}
}

// The rest needs a Docker daemon and is skipped without one.
func TestRealContainer(t *testing.T) {
	if exec.Command("docker", "version").Run() != nil {
		t.Skip("no Docker daemon")
	}
	ctx := context.Background()
	d := New(Config{DefaultImage: "debian:stable-slim"})
	h, err := d.Create(ctx, driver.Spec{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Destroy(ctx, h) })

	res, err := d.Exec(ctx, h, driver.ExecRequest{Command: []string{"sh", "-c", "echo out; echo err >&2; exit 3"}, MaxOutput: 1024})
	if err != nil || res.ExitCode != 3 || string(res.Stdout) != "out\n" || string(res.Stderr) != "err\n" {
		t.Fatalf("exec: %+v %v", res, err)
	}
	res, _ = d.Exec(ctx, h, driver.ExecRequest{Command: []string{"cat"}, Stdin: []byte("from stdin"), MaxOutput: 1024})
	if string(res.Stdout) != "from stdin" {
		t.Errorf("stdin: %q", res.Stdout)
	}
	res, _ = d.Exec(ctx, h, driver.ExecRequest{Command: []string{"sh", "-c", "yes | head -c 5000"}, MaxOutput: 100})
	if len(res.Stdout) != 100 || !res.Truncated {
		t.Errorf("output cap: %d bytes, truncated=%v", len(res.Stdout), res.Truncated)
	}

	start := time.Now()
	res, err = d.Exec(ctx, h, driver.ExecRequest{Command: []string{"sleep", "61"}, Timeout: 2 * time.Second})
	if err != nil || !res.TimedOut || time.Since(start) > 15*time.Second {
		t.Errorf("timeout: %+v %v after %s", res, err, time.Since(start))
	}
	res, _ = d.Exec(ctx, h, driver.ExecRequest{Command: []string{"sh", "-c", `for f in /proc/[0-9]*/cmdline; do tr '\0' ' ' < "$f" 2>/dev/null | grep -q '^sleep 61' && echo found; done; echo checked`}, MaxOutput: 1024})
	if strings.TrimSpace(string(res.Stdout)) != "checked" {
		t.Errorf("the timed-out command is still running inside the device: %q", res.Stdout)
	}

	if err := d.WriteFile(ctx, h, "/work/dir/a b.txt", strings.NewReader("hello")); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := d.ReadFile(ctx, h, "/work/dir/a b.txt", &buf); err != nil || buf.String() != "hello" {
		t.Errorf("read back: %q %v", buf.String(), err)
	}
	if err := d.ReadFile(ctx, h, "/nope", &buf); !errors.Is(err, driver.ErrNotFound) {
		t.Errorf("missing file: got %v, want ErrNotFound", err)
	}

	if err := d.Destroy(ctx, h); err != nil {
		t.Fatal(err)
	}
	if err := d.Destroy(ctx, h); err != nil {
		t.Errorf("destroying twice must not fail: %v", err)
	}
	if _, err := d.Exec(ctx, h, driver.ExecRequest{Command: []string{"true"}}); !errors.Is(err, driver.ErrNotFound) {
		t.Errorf("exec on a destroyed device: got %v, want ErrNotFound", err)
	}
}
