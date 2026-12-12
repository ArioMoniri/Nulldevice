// Package remote drives devices that are whole machines of their own:
// virtual machines or physical hosts running the guest agent. One device
// is one machine, and one machine serves one customer until it is
// released, which is the rule for the hosted service on every platform.
//
// The package knows nothing about where machines come from. A Provisioner
// supplies them: EC2 instances, Mac hosts, a local virtual machine.
package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver"
	"github.com/ArioMoniri/Nulldevice/internal/agent"
)

// Machine is one provisioned machine and how to reach its agent.
type Machine struct {
	ID    string // the provisioner's name for it; becomes the device handle
	URL   string // base URL of the guest agent
	Token string // the agent accepts only this token
}

// Provisioner supplies and takes back machines. Release must be safe to
// call for a machine that is already gone.
type Provisioner interface {
	Provision(ctx context.Context, spec driver.Spec) (Machine, error)
	Release(ctx context.Context, id string) error
}

type Driver struct {
	platform string
	prov     Provisioner
	// ReadyTimeout is how long a new machine may take before its agent
	// answers. Machines that do not make it are released.
	ReadyTimeout time.Duration

	// ExtendCommand, if set, is the command run on a machine to move its
	// own switch-off timer when the device's lifetime grows.
	ExtendCommand func(ttlFromNow time.Duration) []string

	mu       sync.Mutex
	machines map[string]*client
	starting atomic.Int32
}

func New(platform string, p Provisioner) *Driver {
	return &Driver{platform: platform, prov: p, ReadyTimeout: 5 * time.Minute, machines: map[string]*client{}}
}

func (d *Driver) Platform() string { return d.platform }

func (d *Driver) Create(ctx context.Context, spec driver.Spec) (string, error) {
	// Like the container driver, the start runs on its own clock, so a
	// caller that goes away cannot leave a machine nobody knows about.
	startCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), d.ReadyTimeout+time.Minute)
	defer cancel()
	d.starting.Add(1)
	defer d.starting.Add(-1)
	m, err := d.prov.Provision(startCtx, spec)
	if err != nil {
		return "", err
	}
	c := &client{url: m.URL, token: m.Token}
	if err := c.waitReady(startCtx, d.ReadyTimeout); err != nil || ctx.Err() != nil {
		rctx, rcancel := context.WithTimeout(context.Background(), time.Minute)
		defer rcancel()
		d.prov.Release(rctx, m.ID)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("the machine did not become ready: %w", err)
	}
	d.mu.Lock()
	d.machines[m.ID] = c
	d.mu.Unlock()
	return m.ID, nil
}

func (d *Driver) get(h string) (*client, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	c, ok := d.machines[h]
	if !ok {
		return nil, driver.ErrNotFound
	}
	return c, nil
}

func (d *Driver) Exec(ctx context.Context, h string, req driver.ExecRequest) (driver.ExecResult, error) {
	c, err := d.get(h)
	if err != nil {
		return driver.ExecResult{}, err
	}
	return c.exec(ctx, req)
}

func (d *Driver) WriteFile(ctx context.Context, h, path string, r io.Reader) error {
	c, err := d.get(h)
	if err != nil {
		return err
	}
	return c.writeFile(ctx, path, r)
}

func (d *Driver) ReadFile(ctx context.Context, h, path string, w io.Writer) error {
	c, err := d.get(h)
	if err != nil {
		return err
	}
	return c.readFile(ctx, path, w)
}

func (d *Driver) Destroy(ctx context.Context, h string) error {
	d.mu.Lock()
	_, ok := d.machines[h]
	d.mu.Unlock()
	if !ok {
		return nil
	}
	if err := d.prov.Release(ctx, h); err != nil {
		return err // still listed, so the control plane retries
	}
	d.mu.Lock()
	delete(d.machines, h)
	d.mu.Unlock()
	return nil
}

// Extend tells the machine its new lifetime, so that its own switch-off
// timer does not end it while the customer is still paying.
func (d *Driver) Extend(ctx context.Context, h string, ttl time.Duration) error {
	if d.ExtendCommand == nil {
		return nil
	}
	c, err := d.get(h)
	if err != nil {
		return err
	}
	res, err := c.exec(ctx, driver.ExecRequest{Command: d.ExtendCommand(ttl), Timeout: 30 * time.Second, MaxOutput: 4096})
	if err != nil {
		return err
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("the machine did not accept its new lifetime (exit %d)", res.ExitCode)
	}
	return nil
}

// Collect releases every machine the provisioner has that this driver does
// not know: left by a crash, or kept alive by a tenant who cancelled its
// switch-off. It is safe to call while devices are in use.
func (d *Driver) Collect(ctx context.Context) (int, error) {
	l, ok := d.prov.(interface {
		List(context.Context) ([]string, error)
	})
	if !ok {
		return 0, nil
	}
	// A machine being started is not in the list of known ones yet;
	// leave everything alone until no start is in flight.
	if d.starting.Load() > 0 {
		return 0, nil
	}
	ids, err := l.List(ctx)
	if err != nil {
		return 0, err
	}
	if d.starting.Load() > 0 {
		return 0, nil
	}
	n := 0
	var failed error
	for _, id := range ids {
		d.mu.Lock()
		_, known := d.machines[id]
		d.mu.Unlock()
		if known {
			continue
		}
		if err := d.prov.Release(ctx, id); err != nil {
			failed = err
			continue
		}
		n++
	}
	return n, failed
}

// Sweep removes what a previous run left behind.
func (d *Driver) Sweep(ctx context.Context) (int, error) { return d.Collect(ctx) }

// client speaks to one guest agent.
type client struct {
	url, token string
}

// The agent runs on a machine its tenant controls. Never follow a redirect
// from it: that would let a tenant point the control plane at addresses
// only the control plane can reach.
var httpClient = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c *client) do(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	return httpClient.Do(req)
}

func (c *client) waitReady(ctx context.Context, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for {
		rctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		resp, err := c.do(rctx, "GET", "/healthz", nil)
		cancel()
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return errors.New("its agent never answered")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

func (c *client) exec(ctx context.Context, req driver.ExecRequest) (driver.ExecResult, error) {
	body, _ := json.Marshal(agent.ExecRequest{
		Command: req.Command, Dir: req.Dir, Env: req.Env, Stdin: req.Stdin,
		TimeoutSeconds: req.Timeout.Seconds(), MaxOutput: req.MaxOutput,
	})
	resp, err := c.do(ctx, "POST", "/exec", bytes.NewReader(body))
	if err != nil {
		return driver.ExecResult{}, errors.New("the device's agent could not be reached")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return driver.ExecResult{}, fmt.Errorf("the device's agent refused the command (%d)", resp.StatusCode)
	}
	var out agent.ExecResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&out); err != nil {
		return driver.ExecResult{}, errors.New("the device's agent sent an unreadable answer")
	}
	return driver.ExecResult{ExitCode: out.ExitCode, Stdout: out.Stdout, Stderr: out.Stderr, Truncated: out.Truncated, TimedOut: out.TimedOut}, nil
}

func (c *client) writeFile(ctx context.Context, path string, r io.Reader) error {
	src := &errReader{r: r}
	resp, err := c.do(ctx, "PUT", "/files?path="+url.QueryEscape(path), src)
	if src.err != nil {
		return src.err // for example an upload over the size limit
	}
	if err != nil {
		return errors.New("the device's agent could not be reached")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		return errors.New("the file could not be written at that path")
	}
	return nil
}

func (c *client) readFile(ctx context.Context, path string, w io.Writer) error {
	resp, err := c.do(ctx, "GET", "/files?path="+url.QueryEscape(path), nil)
	if err != nil {
		return errors.New("the device's agent could not be reached")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		_, err := io.Copy(w, resp.Body)
		return err
	case http.StatusNotFound:
		return driver.ErrNotFound
	default:
		return errors.New("the file could not be read")
	}
}

type errReader struct {
	r   io.Reader
	err error
}

func (e *errReader) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	if err != nil && err != io.EOF && e.err == nil {
		e.err = err
	}
	return n, err
}
