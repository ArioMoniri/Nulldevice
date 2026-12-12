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
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver"
)

type Config struct {
	DefaultImage  string   // used when the client names none
	AllowedImages []string // other images clients may ask for
	Memory        string   // docker --memory, default 2g
	CPUs          string   // docker --cpus, default 2
	PidsLimit     int      // docker --pids-limit, default 512
	Network       string   // docker --network, default "bridge"; "none" cuts the device off
}

type Driver struct{ cfg Config }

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
	if cfg.Network == "" {
		cfg.Network = "bridge"
	}
	return &Driver{cfg: cfg}
}

func (d *Driver) Platform() string { return "linux" }

var (
	handleRe = regexp.MustCompile(`^[0-9a-f]{12,64}$`)
	imageRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9._/:@-]*$`)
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

func (d *Driver) Create(ctx context.Context, spec driver.Spec) (string, error) {
	img, err := d.resolveImage(spec.Image)
	if err != nil {
		return "", err
	}
	out, stderr, code, err := run(ctx, nil, 0, "run", "--detach", "--rm",
		"--label", "nulldevice=1",
		"--memory", d.cfg.Memory, "--cpus", d.cfg.CPUs,
		"--pids-limit", strconv.Itoa(d.cfg.PidsLimit),
		"--security-opt", "no-new-privileges",
		"--cap-drop", "NET_RAW",
		"--network", d.cfg.Network,
		"--init", // reaps processes that commands leave behind
		"--entrypoint", "sleep", img, "infinity")
	if err != nil || code != 0 {
		return "", fmt.Errorf("docker run: %s", firstLine(stderr, err))
	}
	h := strings.TrimSpace(string(out.data))
	if !handleRe.MatchString(h) {
		return "", fmt.Errorf("docker run returned an unexpected id")
	}
	return h, nil
}

func (d *Driver) Exec(ctx context.Context, h string, req driver.ExecRequest) (driver.ExecResult, error) {
	if !handleRe.MatchString(h) {
		return driver.ExecResult{}, driver.ErrNotFound
	}
	args := []string{"exec", "-i", h}
	secs := 0
	if req.Timeout > 0 {
		// The limit is enforced inside the device, so the command really
		// stops; cancelling the docker client alone would leave it running.
		secs = max(1, int(req.Timeout.Seconds()))
		args = append(args, "timeout", "-k", "2", strconv.Itoa(secs))
	}
	args = append(args, req.Command...)
	start := time.Now()
	out, errb, code, err := run(ctx, req.Stdin, req.MaxOutput, args...)
	if err != nil {
		if gone(errb.data) {
			return driver.ExecResult{}, driver.ErrNotFound
		}
		return driver.ExecResult{}, fmt.Errorf("docker exec: %s", firstLine(errb, err))
	}
	if code != 0 && gone(errb.data) {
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
		if gone(errb.data) {
			return driver.ErrNotFound
		}
		// A reader error (for example an upload over the size limit) is
		// the real cause; surface it rather than docker's complaint.
		if src.err != nil {
			return src.err
		}
		return fmt.Errorf("write file: %s", firstLine(errb, err))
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
		if (errors.As(err, &ee) && ee.ExitCode() == 44) || gone(errb.data) {
			return driver.ErrNotFound
		}
		return fmt.Errorf("read file: %s", firstLine(errb, err))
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
