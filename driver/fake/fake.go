// Package fake is an in-memory driver for tests and for trying the API
// without Docker.
package fake

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver"
)

type Driver struct {
	Collected int // times Collect was called
	mu        sync.Mutex
	next      int
	devices   map[string]map[string][]byte // handle -> path -> content
	Created   []driver.Spec
	// FailDestroy makes the next n Destroy calls fail; FailCreate makes
	// Create fail with that message.
	FailDestroy int
	FailCreate  string
	LastExec    driver.ExecRequest
	PanicCreate bool
	CreateDelay time.Duration // how long Create takes
}

func New() *Driver { return &Driver{devices: map[string]map[string][]byte{}} }

func (d *Driver) Platform() string { return "fake" }

func (d *Driver) Create(_ context.Context, spec driver.Spec) (string, error) {
	time.Sleep(d.CreateDelay)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.PanicCreate {
		panic("driver bug")
	}
	if d.FailCreate != "" {
		return "", fmt.Errorf("%s", d.FailCreate)
	}
	d.next++
	h := fmt.Sprintf("fake-%d", d.next)
	d.devices[h] = map[string][]byte{}
	d.Created = append(d.Created, spec)
	return h, nil
}

// Exec understands two commands: "echo ..." and "false".
func (d *Driver) Exec(_ context.Context, h string, req driver.ExecRequest) (driver.ExecResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.devices[h]; !ok {
		return driver.ExecResult{}, driver.ErrNotFound
	}
	d.LastExec = req
	if len(req.Command) > 0 && req.Command[0] == "false" {
		return driver.ExecResult{ExitCode: 1}, nil
	}
	out := []byte(strings.Join(req.Command[1:], " ") + "\n")
	res := driver.ExecResult{Stdout: out}
	if req.MaxOutput > 0 && len(out) > req.MaxOutput {
		res.Stdout, res.Truncated = out[:req.MaxOutput], true
	}
	return res, nil
}

func (d *Driver) WriteFile(_ context.Context, h, path string, r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	fs, ok := d.devices[h]
	if !ok {
		return driver.ErrNotFound
	}
	fs[path] = b
	return nil
}

func (d *Driver) ReadFile(_ context.Context, h, path string, w io.Writer) error {
	d.mu.Lock()
	fs, ok := d.devices[h]
	b, found := fs[path]
	d.mu.Unlock()
	if !ok || !found {
		return driver.ErrNotFound
	}
	_, err := io.Copy(w, bytes.NewReader(b))
	return err
}

func (d *Driver) Destroy(_ context.Context, h string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.FailDestroy > 0 {
		d.FailDestroy--
		return fmt.Errorf("destroy failed")
	}
	delete(d.devices, h)
	return nil
}

// Check refuses the image "forbidden", like a driver with an allow list.
func (d *Driver) Check(spec driver.Spec) error {
	if spec.Image == "forbidden" {
		return fmt.Errorf("image %q is not allowed", spec.Image)
	}
	return nil
}

// Plant puts a file on every device, as a program inside it could.
func (d *Driver) Plant(path string, data []byte) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, fs := range d.devices {
		fs[path] = data
	}
}

// Alive reports how many devices exist.
func (d *Driver) Alive() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.devices)
}

// Collect counts how often the server asked for leftovers to be removed.
func (d *Driver) Collect(context.Context) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Collected++
	return 0, nil
}
