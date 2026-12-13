// Package driver is the contract every platform implements. The control
// plane knows nothing about containers, virtual machines or Macs; it talks
// to a Driver. A self-hoster can add or drop platforms by registering
// drivers.
package driver

import (
	"context"
	"errors"
	"io"
	"time"
)

// ErrNotFound is returned when a handle or a file does not exist.
var ErrNotFound = errors.New("not found")

// Spec describes the device a client asked for.
type Spec struct {
	// Image selects a variant of the platform (for Linux, a container
	// image). Empty means the driver's default.
	Image string
	// TTL is how long the device may live. A driver should arrange for
	// the device to end by itself shortly after, so that a crashed control
	// plane cannot leave it running. Zero means no self-destruct.
	TTL time.Duration
	// Tenant names the customer the device is for. A driver that places
	// devices on shared hosts must never put two tenants on one host at
	// the same time: one host serves one customer until it has been wiped.
	Tenant string
}

// ExecRequest is one command to run on a device.
type ExecRequest struct {
	Command []string // argv; never passed through a shell by the driver
	Dir     string   // working directory; empty means the device's default
	Env     map[string]string
	Stdin   []byte        // optional
	Timeout time.Duration // 0 means the caller's context decides
	// MaxOutput caps stdout and stderr separately. Extra output is dropped
	// and Truncated is set.
	MaxOutput int
}

// ExecResult is what a command produced.
type ExecResult struct {
	ExitCode  int
	Stdout    []byte
	Stderr    []byte
	Truncated bool
	TimedOut  bool
}

// Driver starts, drives and destroys devices of one platform.
// Implementations must be safe for concurrent use.
type Driver interface {
	// Platform is the name clients use, for example "linux".
	Platform() string
	// Create starts a device and returns an opaque handle.
	Create(ctx context.Context, spec Spec) (handle string, err error)
	// Exec runs a command and waits for it. A non-zero exit code is a
	// result, not an error.
	Exec(ctx context.Context, handle string, req ExecRequest) (ExecResult, error)
	// WriteFile stores r at an absolute path on the device.
	WriteFile(ctx context.Context, handle, path string, r io.Reader) error
	// ReadFile copies the file at an absolute path to w.
	ReadFile(ctx context.Context, handle, path string, w io.Writer) error
	// Destroy removes the device and everything on it. Destroying a
	// device that is already gone is not an error.
	Destroy(ctx context.Context, handle string) error
}

// SpecChecker is implemented by drivers that can tell a bad request from
// a failure before anything is started or charged.
type SpecChecker interface {
	Check(spec Spec) error
}

// Extender is implemented by drivers whose devices end by themselves and
// therefore must be told when their lifetime grows.
type Extender interface {
	Extend(ctx context.Context, handle string, ttlFromNow time.Duration) error
}

// Checker is implemented by drivers that can say whether they are able to
// start devices right now.
type Checker interface {
	Ready(ctx context.Context) error
}

// Sweeper is implemented by drivers that can find and remove devices a
// previous control plane left behind.
type Sweeper interface {
	Sweep(ctx context.Context) (removed int, err error)
}

// Collector is implemented by drivers that can remove machines they do
// not know about while devices are in use: leftovers of a crash, or a
// machine whose tenant stopped it from switching itself off.
type Collector interface {
	Collect(ctx context.Context) (removed int, err error)
}
