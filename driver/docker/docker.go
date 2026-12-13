// Package docker runs Linux devices as containers on the local Docker
// daemon. It is the self-hosting and development driver: one machine, one
// command. It shells out to the docker CLI, so it adds no dependencies.
//
// The image must provide sh, cat, mkdir and timeout (any Debian, Ubuntu or
// Alpine image does).
package docker

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver"
)

type Config struct {
	DefaultImage  string   // used when the client names none
	AllowedImages []string // other images clients may ask for
	Memory        string   // docker --memory, default 2g
	CPUs          string   // docker --cpus, default 2
	PidsLimit     int      // docker --pids-limit, default 512
	// Network is the docker network devices join. Left empty, the driver
	// makes its own network on which devices cannot reach each other.
	// "none" cuts a device off entirely.
	Network string
	Disk    string // docker --storage-opt size=, for example 10g; needs a storage driver with quotas
	// Instance separates control planes that share one Docker daemon:
	// Sweep only removes containers carrying the same instance label.
	Instance string
}

type Driver struct {
	cfg   Config
	netMu sync.Mutex // one check or creation of the device network at a time
}

func New(cfg Config) *Driver {
	if cfg.DefaultImage == "" {
		cfg.DefaultImage = "debian:stable-slim"
	}
	if cfg.Memory == "" {
		cfg.Memory = "2g"
	}
	if cfg.CPUs == "" {
		cfg.CPUs = "2"
	}
	if cfg.PidsLimit == 0 {
		cfg.PidsLimit = 512
	}
	if !instanceRe.MatchString(cfg.Instance) {
		cfg.Instance = "default"
	}
	return &Driver{cfg: cfg}
}

func (d *Driver) Platform() string { return "linux" }

var (
	handleRe   = regexp.MustCompile(`^[0-9a-f]{12,64}$`)
	instanceRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	envKeyRe   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	imageRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9._/:@-]*$`)
)

func (d *Driver) resolveImage(img string) (string, error) {
	if img == "" {
		return d.cfg.DefaultImage, nil
	}
	if !imageRe.MatchString(img) || (img != d.cfg.DefaultImage && !slices.Contains(d.cfg.AllowedImages, img)) {
		return "", fmt.Errorf("image %q is not on this server's allow list", img)
	}
	return img, nil
}

// Ready reports whether the Docker daemon answers.
func (d *Driver) Ready(ctx context.Context) error {
	_, errb, code, err := run(ctx, nil, 0, "version", "--format", "{{.Server.Version}}")
	if err != nil || code != 0 {
		return fmt.Errorf("docker is not reachable: %s", firstLine(errb, err))
	}
	return nil
}

// Check refuses an image the server does not allow.
func (d *Driver) Check(spec driver.Spec) error {
	_, err := d.resolveImage(spec.Image)
	return err
}

func (d *Driver) Create(ctx context.Context, spec driver.Spec) (string, error) {
	img, err := d.resolveImage(spec.Image)
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	// The container gets a name chosen here, and the start runs on its own
	// clock rather than the caller's. A caller that goes away mid-start
	// therefore cannot leave a container nobody knows about: whatever
	// happens, the name is removed on failure.
	network, err := d.network(ctx)
	if err != nil {
		return "", err
	}
	nameBytes := make([]byte, 8)
	if _, err := rand.Read(nameBytes); err != nil {
		return "", err
	}
	name := "nulldevice-" + hex.EncodeToString(nameBytes)
	// The device ends by itself a little after its lifetime, so a crashed
	// control plane cannot leave it running.
	// The device's main process waits for a deadline kept in a file, so
	// the deadline can be moved when the lifetime is extended.
	deadline := "9999999999"
	if spec.TTL > 0 {
		deadline = strconv.FormatInt(time.Now().Add(spec.TTL).Unix()+2, 10)
	}
	args := []string{"run", "--detach", "--rm", "--name", name,
		"--label", "nulldevice=1", "--label", "nulldevice.instance=" + d.cfg.Instance,
		"--memory", d.cfg.Memory, "--memory-swap", d.cfg.Memory, "--cpus", d.cfg.CPUs,
		"--pids-limit", strconv.Itoa(d.cfg.PidsLimit),
		"--security-opt", "no-new-privileges",
		// Only what a package manager and ordinary root work need.
		"--cap-drop", "ALL",
		"--cap-add", "CHOWN", "--cap-add", "DAC_OVERRIDE", "--cap-add", "FOWNER",
		"--cap-add", "SETGID", "--cap-add", "SETUID", "--cap-add", "KILL",
		"--network", network,
		"--init", // reaps processes that commands leave behind
	}
	if d.cfg.Disk != "" {
		args = append(args, "--storage-opt", "size="+d.cfg.Disk)
	}
	args = append(args, "--entrypoint", "sh", img, "-c",
		`echo "$0" > `+deadlineFile+`; while [ "$(date +%s)" -lt "$(cat `+deadlineFile+`)" ]; do sleep 1; done`, deadline)

	startCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Minute)
	defer cancel()
	out, stderr, code, err := run(startCtx, nil, 0, args...)
	h := strings.TrimSpace(string(out.data))
	if err != nil || code != 0 || !handleRe.MatchString(h) || ctx.Err() != nil {
		// A fresh clock: the start may have used up its own.
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), time.Minute)
		defer cleanCancel()
		run(cleanCtx, nil, 0, "rm", "--force", "--volumes", name)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("docker run: %s", firstLine(stderr, err))
	}
	return h, nil
}

// Sweep removes every container this driver ever started on this Docker
// daemon. The control plane calls it at start, when it knows of no
// devices, so anything still labelled is left over from a previous run.
func (d *Driver) Sweep(ctx context.Context) (int, error) {
	// Make the device network now, so that the operator's firewall rules
	// (scripts/device-firewall.sh) can be put in place before any device.
	d.network(ctx)
	out, errb, code, err := run(ctx, nil, 0, "ps", "--all", "--quiet", "--no-trunc", "--filter", "label=nulldevice.instance="+d.cfg.Instance)
	if err != nil || code != 0 {
		return 0, fmt.Errorf("docker ps: %s", firstLine(errb, err))
	}
	n := 0
	for _, h := range strings.Fields(string(out.data)) {
		if handleRe.MatchString(h) && d.Destroy(ctx, h) == nil {
			n++
		}
	}
	return n, nil
}

const deadlineFile = "/tmp/.nulldevice-deadline"

// Extend moves the deadline after which the device ends by itself.
func (d *Driver) Extend(ctx context.Context, h string, ttlFromNow time.Duration) error {
	if !handleRe.MatchString(h) {
		return driver.ErrNotFound
	}
	deadline := strconv.FormatInt(time.Now().Add(ttlFromNow).Unix()+2, 10)
	_, _, code, err := run(ctx, nil, 0, "exec", h, "sh", "-c", `echo "$0" > `+deadlineFile, deadline)
	if err != nil || code != 0 {
		if !running(ctx, h) {
			return driver.ErrNotFound
		}
		return errors.New("the lifetime could not be extended on the device")
	}
	return nil
}

// running asks Docker whether the container exists and is running. It is
// used instead of reading error text, which a device could imitate.
func running(ctx context.Context, h string) bool {
	out, _, code, err := run(ctx, nil, 0, "inspect", "--format", "{{.State.Running}}", h)
	return err == nil && code == 0 && strings.TrimSpace(string(out.data)) == "true"
}

func (d *Driver) Exec(ctx context.Context, h string, req driver.ExecRequest) (driver.ExecResult, error) {
	if !handleRe.MatchString(h) {
		return driver.ExecResult{}, driver.ErrNotFound
	}
	args := []string{"exec", "-i"}
	if req.Dir != "" {
		args = append(args, "--workdir", req.Dir)
	}
	for k, v := range req.Env {
		if !envKeyRe.MatchString(k) {
			return driver.ExecResult{}, fmt.Errorf("invalid environment variable name")
		}
		args = append(args, "--env", k+"="+v)
	}
	args = append(args, h)
	secs := 0
	if req.Timeout > 0 {
		// The limit is enforced inside the device, so the command really
		// stops; cancelling the docker client alone would leave it running.
		secs = max(1, int(req.Timeout.Seconds()))
		args = append(args, "timeout", "-k", "2", strconv.Itoa(secs))
	}
	args = append(args, req.Command...)
	start := time.Now()
	// The device's own "timeout" program is the tenant's to replace, so
	// there is a second limit from outside, 3 seconds later (the
	// server waits 5, so this one fires first): the call ends
	// then whatever the device does. A process the tenant kept alive this
	// way stays inside the device's own CPU, memory and lifetime limits.
	runCtx := ctx
	if secs > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, time.Duration(secs)*time.Second+3*time.Second)
		defer cancel()
	}
	out, errb, code, err := run(runCtx, req.Stdin, req.MaxOutput, args...)
	if secs > 0 && errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil {
		return driver.ExecResult{ExitCode: 124, Stdout: out.data, Stderr: errb.data, Truncated: out.truncated || errb.truncated, TimedOut: true}, nil
	}
	if err != nil {
		return driver.ExecResult{}, fmt.Errorf("docker exec could not be run: %v", err)
	}
	if code != 0 && !running(ctx, h) {
		return driver.ExecResult{}, driver.ErrNotFound
	}
	res := driver.ExecResult{ExitCode: code, Stdout: out.data, Stderr: errb.data, Truncated: out.truncated || errb.truncated}
	if secs > 0 && (code == 124 || code == 137) && time.Since(start) >= time.Duration(secs)*time.Second {
		res.TimedOut = true
	}
	return res, nil
}

func (d *Driver) WriteFile(ctx context.Context, h, path string, r io.Reader) error {
	if !handleRe.MatchString(h) {
		return driver.ErrNotFound
	}
	cmd := exec.CommandContext(ctx, "docker", "exec", "-i", h, "sh", "-c",
		`mkdir -p -- "$(dirname -- "$1")" && cat > "$1"`, "sh", path)
	src := &errReader{r: r}
	cmd.Stdin = src
	var errb capped
	errb.max = 4096
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil || src.err != nil {
		// A reader error (for example an upload over the size limit) is
		// the real cause; surface it rather than docker's complaint.
		if src.err != nil {
			return src.err
		}
		if !running(ctx, h) {
			return driver.ErrNotFound
		}
		// The details come from programs inside the device, which may be
		// hostile, so they are not passed on.
		return errors.New("the file could not be written at that path")
	}
	return nil
}

func (d *Driver) ReadFile(ctx context.Context, h, path string, w io.Writer) error {
	if !handleRe.MatchString(h) {
		return driver.ErrNotFound
	}
	cmd := exec.CommandContext(ctx, "docker", "exec", h, "sh", "-c",
		`[ -f "$1" ] || exit 44; exec cat -- "$1"`, "sh", path)
	cmd.Stdout = w
	var errb capped
	errb.max = 4096
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if (errors.As(err, &ee) && ee.ExitCode() == 44) || !running(ctx, h) {
			return driver.ErrNotFound
		}
		return errors.New("the file could not be read")
	}
	return nil
}

func (d *Driver) Destroy(ctx context.Context, h string) error {
	if !handleRe.MatchString(h) {
		return nil
	}
	_, errb, code, err := run(ctx, nil, 0, "rm", "--force", "--volumes", h)
	if err != nil {
		return fmt.Errorf("docker rm: %s", firstLine(errb, err))
	}
	if code != 0 && !gone(errb.data) {
		return fmt.Errorf("docker rm: %s", firstLine(errb, nil))
	}
	return nil
}

// errReader remembers the first error of the reader it wraps.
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

// capped is a writer that keeps at most max bytes (0 means 1 MiB).
type capped struct {
	data      []byte
	max       int
	truncated bool
}

func (c *capped) Write(p []byte) (int, error) {
	limit := c.max
	if limit <= 0 {
		limit = 1 << 20
	}
	if room := limit - len(c.data); room >= len(p) {
		c.data = append(c.data, p...)
	} else {
		c.data = append(c.data, p[:max(room, 0)]...)
		c.truncated = true
	}
	return len(p), nil // keep draining so the command is not blocked
}

// run executes docker and returns its output and exit code. err is set
// only when docker could not be run at all.
func run(ctx context.Context, stdin []byte, maxOut int, args ...string) (out, errb capped, code int, err error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	out.max, errb.max = maxOut, maxOut
	cmd.Stdout, cmd.Stderr = &out, &errb
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	runErr := cmd.Run()
	var ee *exec.ExitError
	switch {
	case runErr == nil:
		return out, errb, 0, nil
	case errors.As(runErr, &ee) && ee.ExitCode() >= 0:
		return out, errb, ee.ExitCode(), nil
	default:
		return out, errb, -1, runErr
	}
}

func gone(stderr []byte) bool {
	s := string(stderr)
	return strings.Contains(s, "No such container") || strings.Contains(s, "is not running")
}

func firstLine(c capped, err error) string {
	if s := strings.TrimSpace(string(c.data)); s != "" {
		return strings.SplitN(s, "\n", 2)[0]
	}
	if err != nil {
		return err.Error()
	}
	return "failed"
}

// network returns the network devices join, making the driver's own if
// none was configured. On that network containers cannot talk to each
// other (Docker's "inter-container communication" is off), so two
// customers' devices on one machine are kept apart. It does not block the
// host's own private addresses or a cloud metadata address: see
// docs/security.md for the firewall rule that does.
func (d *Driver) network(ctx context.Context) (string, error) {
	if d.cfg.Network != "" {
		return d.cfg.Network, nil
	}
	name := "nulldevice-" + d.cfg.Instance
	d.netMu.Lock()
	defer d.netMu.Unlock()
	// Checked on every start (it is quick): the network may have been
	// removed behind our back while no device was running.
	out, _, code, err := run(ctx, nil, 4096, "network", "inspect", "--format", `{{index .Options "com.docker.network.bridge.enable_icc"}}`, name)
	if err == nil && code == 0 && strings.TrimSpace(string(out.data)) != "false" {
		return "", fmt.Errorf("a network named %s exists but lets containers talk to each other; remove it or set a network yourself", name)
	}
	if err != nil || code != 0 {
		_, errb, code, err := run(ctx, nil, 0, "network", "create", "--label", "nulldevice=1",
			"-o", "com.docker.network.bridge.enable_icc=false", name)
		if err != nil || code != 0 {
			return "", fmt.Errorf("the device network could not be made: %s", firstLine(errb, err))
		}
	}
	return name, nil
}
