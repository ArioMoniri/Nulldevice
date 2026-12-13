// Command nulldevice is the control plane, the CLI and the MCP server in
// one binary.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver"
	"github.com/ArioMoniri/Nulldevice/driver/docker"
	"github.com/ArioMoniri/Nulldevice/driver/remote"
	ec2prov "github.com/ArioMoniri/Nulldevice/driver/remote/ec2"
	"github.com/ArioMoniri/Nulldevice/internal/accounts"
	"github.com/ArioMoniri/Nulldevice/internal/agent"
	"github.com/ArioMoniri/Nulldevice/internal/awsapi"
	"github.com/ArioMoniri/Nulldevice/internal/client"
	"github.com/ArioMoniri/Nulldevice/internal/mcp"
	"github.com/ArioMoniri/Nulldevice/internal/server"
)

const usage = `nulldevice: short-lived devices for AI agents

Server:
  nulldevice serve                      run the control plane
  nulldevice agent                      run the guest agent inside a device (virtual-machine devices)

Client (needs NULLDEVICE_TOKEN; NULLDEVICE_URL defaults to http://127.0.0.1:8080):
  nulldevice create [platform] [ttl]    start a device, print its id (default: linux)
  nulldevice ls                         list devices
  nulldevice exec <id> -- <command...>  run a command, pass through its output and exit code
  nulldevice push <id> <local> <path>   copy a local file to the device
  nulldevice pull <id> <path> <local>   copy a file from the device ("-" for stdout)
  nulldevice extend <id> <seconds>      give a device more time
  nulldevice destroy <id>               destroy a device
  nulldevice balance                    show your account, balance and prices
  nulldevice mcp                        serve the Model Context Protocol on stdin/stdout

Operator (needs NULLDEVICE_URL and NULLDEVICE_ADMIN_TOKEN):
  nulldevice admin accounts                         list accounts and balances
  nulldevice admin account-create <name> [devices]  create an account, print its token once
  nulldevice admin credit <account> <amount> <ref>  add credit (negative takes it back); ref makes it repeat-safe
  nulldevice admin disable|enable <account>         stop or restore a customer (disable destroys their devices)
  nulldevice admin rotate-token <account>           replace a customer's token
  nulldevice admin audit-verify                     check the audit log in NULLDEVICE_DATA_DIR for changed or removed lines

Server settings (environment):
  NULLDEVICE_TOKEN            one-user mode: the single account's bearer token
  NULLDEVICE_ADMIN_TOKEN      multi-user mode: lets the operator create accounts and add credit
  NULLDEVICE_DATA_DIR         accounts, ledger and audit log (default ./nulldevice-data)
  NULLDEVICE_PRICE_LINUX      credit units per started minute; unset means free (no balances)
  NULLDEVICE_LISTEN           default 127.0.0.1:8080
  NULLDEVICE_LOG_FORMAT       json for one JSON object per log line; plain text otherwise
  NULLDEVICE_LINUX_DRIVER     docker (default, containers on this machine) or ec2 (one instance per device)
  NULLDEVICE_WINDOWS_DRIVER   ec2 turns on Windows devices (one Windows Server instance per device); off by default
  NULLDEVICE_PRICE_WINDOWS    credit units per started minute of a Windows device
  NULLDEVICE_LINUX_IMAGE      default debian:stable-slim
  NULLDEVICE_ALLOWED_IMAGES   comma-separated extra images clients may ask for
  NULLDEVICE_DEVICE_NETWORK   docker network for devices; "none" cuts them off (default: its own network, on which devices cannot reach each other)
  NULLDEVICE_DEVICE_DISK      disk limit per device, for example 10g (needs a quota-capable storage driver)
  NULLDEVICE_MAX_DEVICES      default 10
  NULLDEVICE_RATE_PER_MINUTE  requests one account may make a minute, default 600
  NULLDEVICE_MAX_IN_FLIGHT    requests one account may have open at once, default 32
  NULLDEVICE_MAX_SPEND_PER_DAY  most one account may spend in 24 hours, in credit units (US cents); default 10000, 0 for no limit
  NULLDEVICE_DEFAULT_TTL      seconds, default 600
  NULLDEVICE_MAX_TTL          seconds, default 3600
`

// setupLogs sends the log to w, as plain lines or, for format "json", as
// one JSON object per line. It returns a function that undoes it.
func setupLogs(format string, w io.Writer) (restore func()) {
	prevOut, prevFlags, prevDefault := log.Writer(), log.Flags(), slog.Default()
	if format == "json" {
		// Setting the default also routes the standard log package here.
		slog.SetDefault(slog.New(slog.NewJSONHandler(w, nil)))
	} else {
		log.SetFlags(0)
		log.SetOutput(w)
	}
	return func() {
		slog.SetDefault(prevDefault)
		log.SetFlags(prevFlags)
		log.SetOutput(prevOut)
	}
}

func main() {
	setupLogs(os.Getenv("NULLDEVICE_LOG_FORMAT"), os.Stderr)
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	code, err := run(ctx, os.Args[1], os.Args[2:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "nulldevice:", clean(err.Error()))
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
	u, t := env("NULLDEVICE_URL", "http://127.0.0.1:8080"), os.Getenv("NULLDEVICE_TOKEN")
	if t == "" {
		return nil, errors.New("set NULLDEVICE_TOKEN (and NULLDEVICE_URL if the server is not on http://127.0.0.1:8080)")
	}
	return client.New(u, t), nil
}

func run(ctx context.Context, cmd string, args []string) (int, error) {
	switch cmd {
	case "serve":
		return 0, serve(ctx)
	case "agent":
		return 0, runAgent(ctx)
	case "help", "-h", "--help":
		fmt.Print(usage)
		return 0, nil
	}
	if cmd == "admin" {
		return adminCmd(ctx, args)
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
			fmt.Printf("%s\t%s\texpires in %s\n", clean(d.ID), clean(d.Platform), time.Until(d.ExpiresAt).Round(time.Second))
		}
		return 0, nil
	case "exec":
		if len(args) < 3 || args[1] != "--" {
			return 2, errors.New("usage: nulldevice exec <id> -- <command...>")
		}
		r, err := c.Exec(ctx, args[0], args[2:], client.ExecOptions{})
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
		if args[2] == "-" {
			return 0, c.ReadFile(ctx, args[0], args[1], os.Stdout)
		}
		// Download next to the target and move into place, so a failed
		// download never replaces a good file with an empty one.
		f, err := os.CreateTemp(filepath.Dir(args[2]), ".nulldevice-pull-*")
		if err != nil {
			return 1, err
		}
		err = c.ReadFile(ctx, args[0], args[1], f)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(f.Name())
			return 1, err
		}
		return 0, os.Rename(f.Name(), args[2])
	case "extend":
		if err := need(2, "extend <id> <seconds>"); err != nil {
			return 2, err
		}
		secs, err := strconv.Atoi(args[1])
		if err != nil {
			return 2, errors.New("seconds must be a number")
		}
		d, err := c.Extend(ctx, args[0], secs)
		if err != nil {
			return 1, err
		}
		fmt.Printf("expires in %s\n", time.Until(d.ExpiresAt).Round(time.Second))
		return 0, nil
	case "destroy":
		if err := need(1, "destroy <id>"); err != nil {
			return 2, err
		}
		return 0, c.Destroy(ctx, args[0])
	case "balance":
		return 0, c.Raw(ctx, "GET", "/v1/account", nil, os.Stdout)
	case "mcp":
		go func() { <-ctx.Done(); os.Stdin.Close() }() // stop reading on a signal
		return 0, mcp.Serve(ctx, c, os.Stdin, os.Stdout)
	}
	return 2, fmt.Errorf("unknown command %q; try: nulldevice help", cmd)
}

func serve(ctx context.Context) error {
	rate, err := envInt("NULLDEVICE_RATE_PER_MINUTE", 600)
	if err != nil {
		return err
	}
	inFlight, err := envInt("NULLDEVICE_MAX_IN_FLIGHT", 32)
	if err != nil {
		return err
	}
	daily, err := envInt("NULLDEVICE_MAX_SPEND_PER_DAY", 10000)
	if err != nil {
		return err
	}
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
	if defTTL > maxTTL {
		return errors.New("NULLDEVICE_DEFAULT_TTL must not be larger than NULLDEVICE_MAX_TTL")
	}
	var allowed []string
	if v := os.Getenv("NULLDEVICE_ALLOWED_IMAGES"); v != "" {
		allowed = strings.Split(v, ",")
	}
	dataDir := env("NULLDEVICE_DATA_DIR", "./nulldevice-data")
	var linux driver.Driver
	if env("NULLDEVICE_LINUX_DRIVER", "docker") == "ec2" {
		d, err := ec2Linux(instanceName(dataDir))
		if err != nil {
			return err
		}
		linux = d
	} else {
		linux = dockerLinux(dataDir, allowed)
	}
	// Accounts, the ledger and the audit log live in plain files here.
	store, err := accounts.Open(dataDir)
	if err != nil {
		return err
	}
	defer store.Close()
	adminToken := os.Getenv("NULLDEVICE_ADMIN_TOKEN")
	// Generated customer tokens are long and random; tokens chosen by a
	// person must not be guessable either.
	for _, name := range []string{"NULLDEVICE_TOKEN", "NULLDEVICE_ADMIN_TOKEN"} {
		if v := os.Getenv(name); v != "" && len(v) < 24 {
			return fmt.Errorf("%s must be at least 24 characters; try: openssl rand -hex 24", name)
		}
	}
	// The simple way to run it for yourself: one token, one account.
	if t := os.Getenv("NULLDEVICE_TOKEN"); t != "" {
		if t == adminToken {
			return errors.New("NULLDEVICE_TOKEN and NULLDEVICE_ADMIN_TOKEN must be different")
		}
		if _, err := store.Ensure("default", t, maxDev); err != nil {
			return err
		}
	} else if adminToken == "" {
		return errors.New("set NULLDEVICE_TOKEN (one user) or NULLDEVICE_ADMIN_TOKEN (to create accounts)")
	} else if err := store.DisableManaged(); err != nil {
		// The variable was removed: its old token must stop working.
		return err
	}
	drivers := []driver.Driver{linux}
	if os.Getenv("NULLDEVICE_WINDOWS_DRIVER") == "ec2" {
		w, err := ec2Windows(instanceName(dataDir))
		if err != nil {
			return err
		}
		drivers = append(drivers, w)
	}
	prices := map[string]int64{}
	for platform, name := range map[string]string{"linux": "NULLDEVICE_PRICE_LINUX", "windows": "NULLDEVICE_PRICE_WINDOWS"} {
		if v := os.Getenv(name); v != "" {
			p, err := strconv.ParseInt(v, 10, 64)
			if err != nil || p < 0 {
				return errors.New(name + " must be a number of credit units per minute")
			}
			prices[platform] = p
		}
	}
	s, err := server.New(server.Config{
		Store:          store,
		AdminToken:     adminToken,
		Prices:         prices,
		MaxDevices:     maxDev,
		DefaultTTL:     time.Duration(defTTL) * time.Second,
		MaxTTL:         time.Duration(maxTTL) * time.Second,
		MaxOutput:      1 << 20,
		MaxFile:        64 << 20,
		RatePerMinute:  rate,
		MaxInFlight:    inFlight,
		MaxSpendPerDay: int64(daily),
	}, drivers...)
	if err != nil {
		return err
	}
	addr := env("NULLDEVICE_LISTEN", "127.0.0.1:8080")
	// MCP over HTTP sits next to the API; its tools call the API on the
	// loopback address with the caller's own token.
	self := addr
	if host, port, err := net.SplitHostPort(addr); err == nil && (host == "" || host == "0.0.0.0" || host == "::") {
		self = net.JoinHostPort("127.0.0.1", port)
	}
	mux := http.NewServeMux()
	mux.Handle("/", s.Handler())
	mux.Handle("/mcp", s.Guard(mcp.HTTPHandler("http://"+self)))
	hs := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 5 * time.Minute, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	s.Sweep(ctx)
	s.Reconcile(time.Now())
	if err := store.Beat(time.Now()); err != nil {
		return err
	}
	go s.Run(ctx)
	errc := make(chan error, 1)
	go func() { errc <- hs.ListenAndServe() }()
	log.Printf("nulldevice listening on %s", addr)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	// Devices first: that also ends the commands running on them, so the
	// HTTP server then has nothing left to wait for.
	log.Print("shutting down: destroying all devices")
	s.DestroyAll()
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	hs.Shutdown(sctx)
	return nil
}

func adminCmd(ctx context.Context, args []string) (int, error) {
	// Checking the audit log reads the files directly: it must work when
	// the server is down, and must not trust the server's word.
	if len(args) == 1 && args[0] == "audit-verify" {
		n, head, err := accounts.VerifyAudit(env("NULLDEVICE_DATA_DIR", "./nulldevice-data"))
		if err != nil {
			return 1, err
		}
		fmt.Printf("ok: %d line(s), head %s\n", n, head)
		return 0, nil
	}
	u, t := env("NULLDEVICE_URL", "http://127.0.0.1:8080"), os.Getenv("NULLDEVICE_ADMIN_TOKEN")
	if t == "" {
		return 2, errors.New("set NULLDEVICE_ADMIN_TOKEN")
	}
	c := client.New(u, t)
	if len(args) == 0 {
		return 2, errors.New("usage: nulldevice admin <accounts|account-create|credit|disable|enable|rotate-token> ...")
	}
	switch {
	case args[0] == "accounts":
		return 0, c.Raw(ctx, "GET", "/v1/admin/accounts", nil, os.Stdout)
	case args[0] == "account-create" && len(args) >= 2:
		n := 2
		if len(args) > 2 {
			var err error
			if n, err = strconv.Atoi(args[2]); err != nil {
				return 2, errors.New("devices must be a number")
			}
		}
		return 0, c.Raw(ctx, "POST", "/v1/admin/accounts", map[string]any{"name": args[1], "max_devices": n}, os.Stdout)
	case args[0] == "credit" && len(args) == 4:
		amount, err := strconv.ParseInt(args[2], 10, 64)
		if err != nil {
			return 2, errors.New("amount must be a whole number of credit units")
		}
		return 0, c.Raw(ctx, "POST", "/v1/admin/accounts/"+url.PathEscape(args[1])+"/credit", map[string]any{"amount": amount, "ref": args[3]}, os.Stdout)
	case (args[0] == "disable" || args[0] == "enable" || args[0] == "rotate-token") && len(args) == 2:
		return 0, c.Raw(ctx, "POST", "/v1/admin/accounts/"+url.PathEscape(args[1])+"/"+args[0], map[string]any{}, os.Stdout)
	}
	return 2, errors.New("usage: nulldevice admin <accounts|account-create|credit|disable|enable|rotate-token> ...")
}

// instanceName gives this installation a stable name, kept in the data
// directory. Devices are labelled with it, so two control planes on one
// Docker daemon never clean up each other's devices.
func instanceName(dataDir string) string {
	p := filepath.Join(dataDir, "instance")
	if b, err := os.ReadFile(p); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		return strings.TrimSpace(string(b))
	}
	name := fmt.Sprintf("nd-%d-%d", time.Now().UnixNano(), os.Getpid())
	if err := os.MkdirAll(dataDir, 0o700); err == nil {
		os.WriteFile(p, []byte(name+"\n"), 0o600)
	}
	return name
}

// clean removes control characters from text that came from a server, so
// it cannot drive the terminal. Device output printed by exec is left as
// it is: that is the program's own output.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' || r == 0x7f {
			return -1
		}
		return r
	}, s)
}

// runAgent serves the guest agent. It runs inside a device, started by the
// machine image, and takes its token from the environment or from a file
// (so the token need not sit in a process listing).
func runAgent(ctx context.Context) error {
	token := os.Getenv("NULLDEVICE_AGENT_TOKEN")
	if p := os.Getenv("NULLDEVICE_AGENT_TOKEN_FILE"); p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		token = strings.TrimSpace(string(b))
	}
	if len(token) < 24 {
		return errors.New("set NULLDEVICE_AGENT_TOKEN (or NULLDEVICE_AGENT_TOKEN_FILE) to at least 24 characters")
	}
	addr := env("NULLDEVICE_AGENT_LISTEN", "0.0.0.0:7070")
	hs := &http.Server{Addr: addr, Handler: agent.Handler(token), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- hs.ListenAndServe() }()
	log.Printf("nulldevice agent listening on %s", addr)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return hs.Shutdown(sctx)
	}
}

func dockerLinux(dataDir string, allowed []string) driver.Driver {
	return docker.New(docker.Config{
		Instance:      instanceName(dataDir),
		DefaultImage:  os.Getenv("NULLDEVICE_LINUX_IMAGE"),
		AllowedImages: allowed,
		Network:       os.Getenv("NULLDEVICE_DEVICE_NETWORK"),
		Disk:          os.Getenv("NULLDEVICE_DEVICE_DISK"),
	})
}

// ec2Linux builds the driver that gives each Linux device its own EC2
// instance. Settings come from the environment:
//
//	AWS_REGION                     where to launch
//	NULLDEVICE_EC2_SUBNETS         private subnet ids, comma-separated
//	NULLDEVICE_EC2_SECURITY_GROUP  the devices security group
//	NULLDEVICE_EC2_INSTANCE_TYPE   default t4g.small
//	NULLDEVICE_EC2_TAGS            tags for everything launched, k=v comma-separated
//	NULLDEVICE_AGENT_BUCKET/_KEY   where the guest agent binary is stored
//	NULLDEVICE_AGENT_SHA256        its checksum
//
// Credentials come from the environment if set, otherwise from the role of
// the instance the control plane runs on.
func ec2Linux(installation string) (driver.Driver, error) {
	return ec2Device("linux", installation, os.Getenv("NULLDEVICE_AGENT_KEY"), os.Getenv("NULLDEVICE_AGENT_SHA256"))
}

// ec2Windows gives each Windows device its own EC2 instance running
// Windows Server from Amazon's licence-included image. It shares the
// network settings of the Linux driver and has its own agent binary:
//
//	NULLDEVICE_WINDOWS_AGENT_KEY / _SHA256   the Windows build of the agent
//	NULLDEVICE_WINDOWS_INSTANCE_TYPE         default t3.medium
func ec2Windows(installation string) (driver.Driver, error) {
	// Its own installation name: each driver removes the machines of its
	// installation that it does not know, and must not see the other's.
	return ec2Device("windows", installation+"-windows", os.Getenv("NULLDEVICE_WINDOWS_AGENT_KEY"), os.Getenv("NULLDEVICE_WINDOWS_AGENT_SHA256"))
}

func ec2Device(platform, installation, key, sum string) (driver.Driver, error) {
	region := os.Getenv("AWS_REGION")
	bucket := os.Getenv("NULLDEVICE_AGENT_BUCKET")
	if region == "" || bucket == "" || key == "" || sum == "" {
		return nil, fmt.Errorf("the ec2 driver for %s needs AWS_REGION, NULLDEVICE_AGENT_BUCKET and the agent's key and checksum", platform)
	}
	creds := awsapi.FromEnv
	if os.Getenv("AWS_ACCESS_KEY_ID") == "" {
		creds = (&awsapi.InstanceRole{}).Credentials
	}
	tags := map[string]string{}
	for _, kv := range strings.Split(os.Getenv("NULLDEVICE_EC2_TAGS"), ",") {
		if k, v, ok := strings.Cut(kv, "="); ok {
			tags[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	// Each device gets its own short-lived download link for the agent.
	link := func() (string, error) {
		c, err := creds()
		if err != nil {
			return "", err
		}
		return awsapi.PresignS3("GET", bucket, key, c, region, 15*time.Minute, time.Now(), "s3."+region+".amazonaws.com"), nil
	}
	cfg := ec2prov.Config{
		API:             &awsapi.EC2{Region: region, Creds: creds},
		Installation:    installation,
		SubnetIDs:       strings.Split(os.Getenv("NULLDEVICE_EC2_SUBNETS"), ","),
		SecurityGroupID: os.Getenv("NULLDEVICE_EC2_SECURITY_GROUP"),
		Tags:            tags,
	}
	extend, ready := ec2prov.LinuxExtend, 5*time.Minute
	if platform == "windows" {
		cfg.ImageName = "Windows_Server-2022-English-Full-Base-*"
		cfg.Architecture = "x86_64"
		cfg.InstanceType = env("NULLDEVICE_WINDOWS_INSTANCE_TYPE", "t3.medium")
		cfg.UserData = ec2prov.WindowsUserData(link, sum)
		// Windows takes several minutes to boot and run its start-up script.
		extend, ready = ec2prov.WindowsExtend, 15*time.Minute
	} else {
		cfg.InstanceType = os.Getenv("NULLDEVICE_EC2_INSTANCE_TYPE")
		cfg.UserData = ec2prov.LinuxUserData(link, sum)
	}
	prov, err := ec2prov.New(cfg)
	if err != nil {
		return nil, err
	}
	d := remote.New(platform, prov)
	d.ExtendCommand, d.ReadyTimeout = extend, ready
	return d, nil
}
