// Command nulldevice is the control plane, the CLI and the MCP server in
// one binary.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver/docker"
	"github.com/ArioMoniri/Nulldevice/internal/client"
	"github.com/ArioMoniri/Nulldevice/internal/mcp"
	"github.com/ArioMoniri/Nulldevice/internal/server"
)

const usage = `nulldevice: short-lived devices for AI agents

Server:
  nulldevice serve                      run the control plane

Client (needs NULLDEVICE_URL and NULLDEVICE_TOKEN):
  nulldevice create [platform] [ttl]    start a device, print its id (default: linux)
  nulldevice ls                         list devices
  nulldevice exec <id> -- <command...>  run a command, pass through its output and exit code
  nulldevice push <id> <local> <path>   copy a local file to the device
  nulldevice pull <id> <path> <local>   copy a file from the device ("-" for stdout)
  nulldevice destroy <id>               destroy a device
  nulldevice mcp                        serve the Model Context Protocol on stdin/stdout

Server settings (environment):
  NULLDEVICE_TOKEN            required; clients send it as a bearer token
  NULLDEVICE_LISTEN           default 127.0.0.1:8080
  NULLDEVICE_LINUX_IMAGE      default debian:stable-slim
  NULLDEVICE_ALLOWED_IMAGES   comma-separated extra images clients may ask for
  NULLDEVICE_DEVICE_NETWORK   docker network for devices; "none" cuts them off (default bridge)
  NULLDEVICE_DEVICE_DISK      disk limit per device, for example 10g (needs a quota-capable storage driver)
  NULLDEVICE_MAX_DEVICES      default 10
  NULLDEVICE_DEFAULT_TTL      seconds, default 600
  NULLDEVICE_MAX_TTL          seconds, default 3600
`

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	code, err := run(ctx, os.Args[1], os.Args[2:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "nulldevice:", err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive number", key)
	}
	return n, nil
}

func newClient() (*client.Client, error) {
	u, t := os.Getenv("NULLDEVICE_URL"), os.Getenv("NULLDEVICE_TOKEN")
	if u == "" || t == "" {
		return nil, errors.New("set NULLDEVICE_URL and NULLDEVICE_TOKEN")
	}
	return client.New(u, t), nil
}

func run(ctx context.Context, cmd string, args []string) (int, error) {
	switch cmd {
	case "serve":
		return 0, serve(ctx)
	case "help", "-h", "--help":
		fmt.Print(usage)
		return 0, nil
	}
	c, err := newClient()
	if err != nil {
		return 2, err
	}
	need := func(n int, form string) error {
		if len(args) < n {
			return fmt.Errorf("usage: nulldevice %s", form)
		}
		return nil
	}
	switch cmd {
	case "create":
		platform, ttl := "linux", 0
		if len(args) > 0 {
			platform = args[0]
		}
		if len(args) > 1 {
			if ttl, err = strconv.Atoi(args[1]); err != nil {
				return 2, errors.New("ttl must be a number of seconds")
			}
		}
		d, err := c.Create(ctx, platform, "", ttl)
		if err != nil {
			return 1, err
		}
		fmt.Println(d.ID)
		return 0, nil
	case "ls":
		ds, err := c.List(ctx)
		if err != nil {
			return 1, err
		}
		for _, d := range ds {
			fmt.Printf("%s\t%s\texpires in %s\n", d.ID, d.Platform, time.Until(d.ExpiresAt).Round(time.Second))
		}
		return 0, nil
	case "exec":
		if len(args) < 3 || args[1] != "--" {
			return 2, errors.New("usage: nulldevice exec <id> -- <command...>")
		}
		r, err := c.Exec(ctx, args[0], args[2:], "", 0)
		if err != nil {
			return 1, err
		}
		io.WriteString(os.Stdout, r.Stdout)
		io.WriteString(os.Stderr, r.Stderr)
		if r.TimedOut {
			return 124, errors.New("the command timed out")
		}
		return r.ExitCode, nil
	case "push":
		if err := need(3, "push <id> <local> <path>"); err != nil {
			return 2, err
		}
		f, err := os.Open(args[1])
		if err != nil {
			return 1, err
		}
		defer f.Close()
		return 0, c.WriteFile(ctx, args[0], args[2], f)
	case "pull":
		if err := need(3, "pull <id> <path> <local>"); err != nil {
			return 2, err
		}
		var w io.Writer = os.Stdout
		if args[2] != "-" {
			f, err := os.Create(args[2])
			if err != nil {
				return 1, err
			}
			defer f.Close()
			w = f
		}
		return 0, c.ReadFile(ctx, args[0], args[1], w)
	case "destroy":
		if err := need(1, "destroy <id>"); err != nil {
			return 2, err
		}
		return 0, c.Destroy(ctx, args[0])
	case "mcp":
		return 0, mcp.Serve(ctx, c, os.Stdin, os.Stdout)
	}
	return 2, fmt.Errorf("unknown command %q; try: nulldevice help", cmd)
}

func serve(ctx context.Context) error {
	maxDev, err := envInt("NULLDEVICE_MAX_DEVICES", 10)
	if err != nil {
		return err
	}
	defTTL, err := envInt("NULLDEVICE_DEFAULT_TTL", 600)
	if err != nil {
		return err
	}
	maxTTL, err := envInt("NULLDEVICE_MAX_TTL", 3600)
	if err != nil {
		return err
	}
	var allowed []string
	if v := os.Getenv("NULLDEVICE_ALLOWED_IMAGES"); v != "" {
		allowed = strings.Split(v, ",")
	}
	linux := docker.New(docker.Config{
		DefaultImage:  os.Getenv("NULLDEVICE_LINUX_IMAGE"),
		AllowedImages: allowed,
		Network:       os.Getenv("NULLDEVICE_DEVICE_NETWORK"),
		Disk:          os.Getenv("NULLDEVICE_DEVICE_DISK"),
	})
	s, err := server.New(server.Config{
		Token:      os.Getenv("NULLDEVICE_TOKEN"),
		MaxDevices: maxDev,
		DefaultTTL: time.Duration(defTTL) * time.Second,
		MaxTTL:     time.Duration(maxTTL) * time.Second,
		MaxOutput:  1 << 20,
		MaxFile:    64 << 20,
	}, linux)
	if err != nil {
		return err
	}
	addr := env("NULLDEVICE_LISTEN", "127.0.0.1:8080")
	hs := &http.Server{Addr: addr, Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	s.Sweep(ctx)
	go s.Run(ctx)
	errc := make(chan error, 1)
	go func() { errc <- hs.ListenAndServe() }()
	log.Printf("nulldevice listening on %s", addr)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Print("shutting down: destroying all devices")
	sctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	hs.Shutdown(sctx)
	s.DestroyAll()
	return nil
}
