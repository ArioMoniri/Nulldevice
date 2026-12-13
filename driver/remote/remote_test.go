package remote

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver"
	"github.com/ArioMoniri/Nulldevice/internal/agent"
)

// local is a provisioner for tests: each "machine" is a guest agent
// served from this process, with its own token.
type local struct {
	mu       sync.Mutex
	servers  map[string]*httptest.Server
	tenants  map[string]string
	released []string
	n        int
}

func (l *local) Provision(_ context.Context, spec driver.Spec) (Machine, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.n++
	id := "m-" + strings.Repeat("a", l.n)
	token := "token-for-" + id
	srv := httptest.NewServer(agent.Handler(token))
	if l.servers == nil {
		l.servers, l.tenants = map[string]*httptest.Server{}, map[string]string{}
	}
	l.servers[id], l.tenants[id] = srv, spec.Tenant
	return Machine{ID: id, URL: srv.URL, Token: token}, nil
}

func (l *local) Release(_ context.Context, id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if s := l.servers[id]; s != nil {
		s.Close()
		delete(l.servers, id)
		l.released = append(l.released, id)
	}
	return nil
}

func TestRemoteDevice(t *testing.T) {
	ctx := context.Background()
	prov := &local{}
	d := New("linux", prov)
	h, err := d.Create(ctx, driver.Spec{Tenant: "acct_a"})
	if err != nil {
		t.Fatal(err)
	}
	if prov.tenants[h] != "acct_a" {
		t.Error("the provisioner was not told whose machine this is")
	}

	dir := t.TempDir()
	res, err := d.Exec(ctx, h, driver.ExecRequest{Command: []string{"sh", "-c", "echo out; echo err >&2; echo $PWD $WHO; cat; exit 3"},
		Dir: dir, Env: map[string]string{"WHO": "me"}, Stdin: []byte("in"), MaxOutput: 1024})
	if err != nil || res.ExitCode != 3 || string(res.Stdout) != "out\n"+dir+" me\nin" || string(res.Stderr) != "err\n" {
		t.Fatalf("exec: %+v %v", res, err)
	}
	res, _ = d.Exec(ctx, h, driver.ExecRequest{Command: []string{"sh", "-c", "yes | head -c 5000"}, MaxOutput: 100})
	if len(res.Stdout) != 100 || !res.Truncated {
		t.Errorf("output cap: %d truncated=%v", len(res.Stdout), res.Truncated)
	}
	res, err = d.Exec(ctx, h, driver.ExecRequest{Command: []string{"no-such-program-xyz"}, MaxOutput: 100})
	if err != nil || res.ExitCode == 0 {
		t.Errorf("a missing program is a failed command, not a broken device: %+v %v", res, err)
	}

	// The time limit is enforced by the agent, from outside the command:
	// the whole process group dies, including children.
	marker := filepath.Join(dir, "still-running")
	start := time.Now()
	res, err = d.Exec(ctx, h, driver.ExecRequest{Command: []string{"sh", "-c", "(sleep 3; touch " + marker + ") & sleep 60"}, Timeout: time.Second})
	if err != nil || !res.TimedOut || time.Since(start) > 10*time.Second {
		t.Fatalf("timeout: %+v %v after %s", res, err, time.Since(start))
	}
	time.Sleep(3500 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Error("a child of the timed-out command kept running")
	}

	p := filepath.Join(dir, "sub", "a b.bin")
	payload := []byte{0, 1, 2, 255, 'x'}
	if err := d.WriteFile(ctx, h, p, bytes.NewReader(payload)); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := d.ReadFile(ctx, h, p, &buf); err != nil || !bytes.Equal(buf.Bytes(), payload) {
		t.Errorf("read back: %v %v", buf.Bytes(), err)
	}
	if err := d.ReadFile(ctx, h, filepath.Join(dir, "nope"), &buf); !errors.Is(err, driver.ErrNotFound) {
		t.Errorf("missing file: got %v, want ErrNotFound", err)
	}
	if err := d.ReadFile(ctx, h, dir, &buf); !errors.Is(err, driver.ErrNotFound) {
		t.Errorf("a directory is not a file: got %v", err)
	}

	if err := d.Destroy(ctx, h); err != nil {
		t.Fatal(err)
	}
	if len(prov.released) != 1 {
		t.Error("destroy did not release the machine")
	}
	if err := d.Destroy(ctx, h); err != nil {
		t.Errorf("destroying twice must not fail: %v", err)
	}
	if _, err := d.Exec(ctx, h, driver.ExecRequest{Command: []string{"true"}}); !errors.Is(err, driver.ErrNotFound) {
		t.Errorf("exec on a destroyed device: got %v", err)
	}
}

func TestAgentRefusesWithoutItsToken(t *testing.T) {
	srv := httptest.NewServer(agent.Handler("right-token"))
	defer srv.Close()
	for _, tok := range []string{"", "wrong"} {
		c := &client{url: srv.URL, token: tok}
		if _, err := c.exec(context.Background(), driver.ExecRequest{Command: []string{"true"}}); err == nil {
			t.Errorf("the agent ran a command for token %q", tok)
		}
	}
}

func TestOneMachinePerDevice(t *testing.T) {
	ctx := context.Background()
	prov := &local{}
	d := New("linux", prov)
	a, _ := d.Create(ctx, driver.Spec{Tenant: "acct_a"})
	b, _ := d.Create(ctx, driver.Spec{Tenant: "acct_b"})
	if a == b || len(prov.servers) != 2 {
		t.Error("two devices must be two machines")
	}
	// A machine whose agent never answers is released, not leaked.
	prov2 := &dead{}
	d2 := New("linux", prov2)
	d2.ReadyTimeout = 300 * time.Millisecond
	if _, err := d2.Create(ctx, driver.Spec{}); err == nil || prov2.released != 1 {
		t.Errorf("unreachable machine: err %v, released %d", err, prov2.released)
	}
}

type dead struct{ released int }

func (d *dead) Provision(context.Context, driver.Spec) (Machine, error) {
	return Machine{ID: "m-dead", URL: "http://127.0.0.1:1", Token: "t"}, nil
}
func (d *dead) Release(context.Context, string) error { d.released++; return nil }

func (l *local) List(context.Context) ([]string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var ids []string
	for id := range l.servers {
		ids = append(ids, id)
	}
	return ids, nil
}

func TestExtendReArmsTheMachine(t *testing.T) {
	ctx := context.Background()
	d := New("linux", &local{})
	mark := filepath.Join(t.TempDir(), "deadline")
	d.ExtendCommand = func(ttl time.Duration) []string {
		return []string{"sh", "-c", "echo " + ttl.String() + " > " + mark}
	}
	h, err := d.Create(ctx, driver.Spec{})
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Extend(ctx, h, 7*time.Minute); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(mark); strings.TrimSpace(string(b)) != "7m0s" {
		t.Errorf("the machine was not told its new lifetime: %q", b)
	}
	d.ExtendCommand = func(time.Duration) []string { return []string{"sh", "-c", "exit 3"} }
	if err := d.Extend(ctx, h, time.Minute); err == nil {
		t.Error("a machine that could not be re-armed must fail the extension")
	}
}

func TestCollectRemovesMachinesNobodyKnows(t *testing.T) {
	ctx := context.Background()
	prov := &local{}
	d := New("linux", prov)
	orphan, _ := prov.Provision(ctx, driver.Spec{}) // left by a crash, or kept alive by its tenant
	h, err := d.Create(ctx, driver.Spec{})
	if err != nil {
		t.Fatal(err)
	}
	n, err := d.Collect(ctx)
	if err != nil || n != 1 {
		t.Fatalf("collect: %d, %v", n, err)
	}
	if len(prov.released) != 1 || prov.released[0] != orphan.ID {
		t.Errorf("released %v, want only %s", prov.released, orphan.ID)
	}
	if _, err := d.Exec(ctx, h, driver.ExecRequest{Command: []string{"true"}}); err != nil {
		t.Errorf("the live device was harmed: %v", err)
	}
}

type fixed struct{ m Machine }

func (f fixed) Provision(context.Context, driver.Spec) (Machine, error) { return f.m, nil }
func (f fixed) Release(context.Context, string) error                   { return nil }

// The tenant is root on the machine and can replace the agent. A fake
// agent must not be able to send the control plane somewhere else.
func TestAgentCannotRedirectTheControlPlane(t *testing.T) {
	inside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("internal secret")) }))
	defer inside.Close()
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			return
		}
		http.Redirect(w, r, inside.URL, http.StatusFound)
	}))
	defer evil.Close()
	d := New("linux", fixed{Machine{ID: "m", URL: evil.URL, Token: "t"}})
	h, err := d.Create(context.Background(), driver.Spec{})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = d.ReadFile(context.Background(), h, "/etc/hostname", &out)
	if err == nil || strings.Contains(out.String(), "secret") {
		t.Errorf("the control plane followed a redirect: %q, %v", out.String(), err)
	}
}
