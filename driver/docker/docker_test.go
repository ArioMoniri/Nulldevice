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

func count(t *testing.T) int {
	t.Helper()
	out, _ := exec.Command("docker", "ps", "-aq", "--filter", "label=nulldevice.instance=test-leaks").Output()
	return len(strings.Fields(string(out)))
}

func TestHardeningAndLeaks(t *testing.T) {
	if exec.Command("docker", "version").Run() != nil {
		t.Skip("no Docker daemon")
	}
	ctx := context.Background()
	// Its own instance name: sweeping must never touch anyone else's
	// devices, including a self-hoster's real ones on this machine.
	d := New(Config{DefaultImage: "debian:stable-slim", Instance: "test-leaks"})
	t.Cleanup(func() { exec.Command("docker", "network", "rm", "nulldevice-test-leaks").Run() })
	other := New(Config{DefaultImage: "debian:stable-slim", Instance: "test-other"})
	t.Cleanup(func() { exec.Command("docker", "network", "rm", "nulldevice-test-other").Run() })
	keep, err := other.Create(ctx, driver.Spec{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { other.Destroy(ctx, keep) })
	d.Sweep(ctx)

	// A create whose caller has gone away must not leave a container.
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if h, err := d.Create(gone, driver.Spec{}); err == nil {
		d.Destroy(ctx, h)
	}
	if n := count(t); n != 0 {
		t.Fatalf("an abandoned create left %d container(s)", n)
	}

	h, err := d.Create(ctx, driver.Spec{TTL: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	res0, _ := d.Exec(ctx, h, driver.ExecRequest{Command: []string{"sh", "-c", "echo $PWD $GREETING"}, Dir: "/tmp", Env: map[string]string{"GREETING": "hello there"}, MaxOutput: 1024})
	if strings.TrimSpace(string(res0.Stdout)) != "/tmp hello there" {
		t.Errorf("working directory and environment: %q", res0.Stdout)
	}
	// Text printed by the device must not be mistaken for a Docker error.
	res, err := d.Exec(ctx, h, driver.ExecRequest{Command: []string{"sh", "-c", "echo 'No such container' >&2; exit 1"}, MaxOutput: 1024})
	if err != nil || res.ExitCode != 1 {
		t.Errorf("device output was read as a control message: %+v %v", res, err)
	}
	// Errors of file operations must not carry text chosen by the device.
	err = d.WriteFile(ctx, h, "/etc/hostname/x", strings.NewReader("x"))
	if err == nil || strings.Contains(err.Error(), "hostname") || strings.Contains(err.Error(), "Not a directory") {
		t.Errorf("file error leaks device text: %v", err)
	}
	// Capabilities are cut down: changing the clock or mounting is refused.
	res, _ = d.Exec(ctx, h, driver.ExecRequest{Command: []string{"sh", "-c", "mount -t tmpfs none /mnt 2>/dev/null && echo mounted || echo refused"}, MaxOutput: 1024})
	if strings.TrimSpace(string(res.Stdout)) != "refused" {
		t.Errorf("mount inside the device: %q", res.Stdout)
	}
	// Extending moves the device's own deadline...
	if err := d.Extend(ctx, h, 6*time.Second); err != nil {
		t.Fatal(err)
	}
	time.Sleep(4500 * time.Millisecond)
	if n := count(t); n != 1 {
		t.Fatalf("an extended device ended at its old deadline: %d", n)
	}
	// ...and it still outlives neither that nor a crashed control plane.
	ended := false
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end) && !ended; time.Sleep(300 * time.Millisecond) {
		ended = count(t) == 0
	}
	if !ended {
		t.Error("the container is still there after its lifetime")
	}

	h2, _ := d.Create(ctx, driver.Spec{})
	_ = h2
	if n, err := d.Sweep(ctx); err != nil || n != 1 || count(t) != 0 {
		t.Errorf("sweep: removed %d, err %v, left %d", n, err, count(t))
	}
	if _, err := other.Exec(ctx, keep, driver.ExecRequest{Command: []string{"true"}}); err != nil {
		t.Errorf("sweep removed a device of another control plane: %v", err)
	}
}

// Two customers' devices on one machine must not be able to talk to each
// other, with no setting needed.
func TestDevicesCannotReachEachOther(t *testing.T) {
	if exec.Command("docker", "version").Run() != nil {
		t.Skip("no Docker daemon")
	}
	ctx := context.Background()
	d := New(Config{DefaultImage: "debian:stable-slim", Instance: "test-net"})
	t.Cleanup(func() { exec.Command("docker", "network", "rm", "nulldevice-test-net").Run() })
	a, err := d.Create(ctx, driver.Spec{Tenant: "acct_a"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Destroy(ctx, a) })
	b, err := d.Create(ctx, driver.Spec{Tenant: "acct_b"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Destroy(ctx, b) })
	ip, err := d.Exec(ctx, b, driver.ExecRequest{Command: []string{"sh", "-c", "hostname -i"}})
	if err != nil || strings.TrimSpace(string(ip.Stdout)) == "" {
		t.Fatalf("no address for the second device: %v %q", err, ip.Stdout)
	}
	// "Connection refused" (exit 1) means the packet arrived; a blocked
	// path gets no answer and the 3-second limit ends it (exit 124).
	res, err := d.Exec(ctx, a, driver.ExecRequest{Command: []string{"timeout", "3", "bash", "-c", "</dev/tcp/" + strings.TrimSpace(string(ip.Stdout)) + "/9"}})
	if err != nil || res.ExitCode != 124 {
		t.Errorf("one device reached another: exit %d, %v", res.ExitCode, err)
	}
}

// The time limit normally works through a program inside the device. A
// tenant who replaces that program must still not be able to hold a
// command open past its limit.
func TestTimeLimitHoldsWhenTheDeviceCheats(t *testing.T) {
	if exec.Command("docker", "version").Run() != nil {
		t.Skip("no Docker daemon")
	}
	ctx := context.Background()
	d := New(Config{DefaultImage: "debian:stable-slim", Instance: "test-cheat"})
	t.Cleanup(func() { exec.Command("docker", "network", "rm", "nulldevice-test-cheat").Run() })
	h, err := d.Create(ctx, driver.Spec{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Destroy(ctx, h) })
	// A fake "timeout" that drops the limit and just runs the command.
	fake := `printf '#!/bin/sh\nshift 3\nexec "$@"\n' > /usr/local/bin/timeout && chmod +x /usr/local/bin/timeout`
	if res, err := d.Exec(ctx, h, driver.ExecRequest{Command: []string{"sh", "-c", fake}}); err != nil || res.ExitCode != 0 {
		t.Fatalf("could not plant the fake: %v %s", err, res.Stderr)
	}
	start := time.Now()
	// The server gives the driver five seconds past the limit, no more.
	callCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	res, err := d.Exec(callCtx, h, driver.ExecRequest{Command: []string{"sleep", "60"}, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 15*time.Second || !res.TimedOut {
		t.Errorf("the command ran %v, timed out: %v", took.Round(time.Second), res.TimedOut)
	}
}

// If someone removes the device network while no device runs, the driver
// must make it again instead of failing every start until a restart.
func TestDeviceNetworkComesBack(t *testing.T) {
	if exec.Command("docker", "version").Run() != nil {
		t.Skip("no Docker daemon")
	}
	ctx := context.Background()
	d := New(Config{DefaultImage: "debian:stable-slim", Instance: "test-netback"})
	t.Cleanup(func() { exec.Command("docker", "network", "rm", "nulldevice-test-netback").Run() })
	h, err := d.Create(ctx, driver.Spec{})
	if err != nil {
		t.Fatal(err)
	}
	d.Destroy(ctx, h)
	if out, err := exec.Command("docker", "network", "rm", "nulldevice-test-netback").CombinedOutput(); err != nil {
		t.Fatalf("could not remove the network: %s", out)
	}
	h, err = d.Create(ctx, driver.Spec{})
	if err != nil {
		t.Fatalf("no device after the network was removed: %v", err)
	}
	d.Destroy(ctx, h)
}
