// Package server is the control plane: an HTTP API that hands out
// short-lived devices to accounts, keeps each account's devices to itself,
// charges for them, and destroys them when their time is up.
package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver"
	"github.com/ArioMoniri/Nulldevice/internal/accounts"
)

// Config holds the limits of one control plane.
type Config struct {
	Store      *accounts.Store  // who may call, and their balances
	AdminToken string           // bearer token for /v1/admin; empty turns those routes off
	Prices     map[string]int64 // credit units per started minute, by platform; missing or 0 is free
	MaxDevices int              // devices alive at once, all accounts together
	DefaultTTL time.Duration    // lifetime when the client names none
	MaxTTL     time.Duration    // longest lifetime a client may ask for
	MaxOutput  int              // cap on stdout and on stderr of one command
	MaxFile    int64            // cap on one uploaded or downloaded file
	// RatePerMinute is how many requests one account may make a minute
	// (default 600); MaxInFlight is how many it may have open at once
	// (default 32). Beyond either, the answer is 429.
	RatePerMinute int
	MaxInFlight   int
	// MaxSpendPerDay caps what one account may spend in any 24 hours,
	// in credit units, net of refunds. 0 means no cap.
	MaxSpendPerDay int64
}

// Device is the public view of a device.
type Device struct {
	ID        string    `json:"id"`
	Platform  string    `json:"platform"`
	Image     string    `json:"image,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

type device struct {
	Device
	handle  string
	drv     driver.Driver
	owner   string
	price   int64         // per minute, fixed when the device was created
	minutes int64         // minutes paid up front
	started time.Time     // keeps the monotonic clock, unlike CreatedAt
	execs   chan struct{} // limits commands running at once on this device
	mu      sync.Mutex    // guards ExpiresAt and minutes, which extend changes
}

// ExecResponse is the result of one command.
type ExecResponse struct {
	ExitCode  int    `json:"exit_code"`
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr"`
	Truncated bool   `json:"truncated,omitempty"`
	TimedOut  bool   `json:"timed_out,omitempty"`
}

type Server struct {
	cfg       Config
	drivers   map[string]driver.Driver
	mu        sync.Mutex
	devices   map[string]*device
	pending   int              // creations in flight, counted against MaxDevices
	pendingBy map[string]int   // the same, per account
	doomed    []*device        // destroy failed; retried on every reap
	owed      []accounts.Entry // refunds that could not be written; retried on every reap
	closed    bool             // shutting down: nothing new starts
	owedMu    sync.Mutex       // serialises writing the owed refunds to disk
	limMu     sync.Mutex
	limits    map[string]*usage // per account
	// counters, guarded by mu
	creates, createFailures, destroyFailures int64
}

func New(cfg Config, drivers ...driver.Driver) (*Server, error) {
	if cfg.Store == nil {
		return nil, errors.New("an account store is required: the API never runs without authentication")
	}
	if len(drivers) == 0 {
		return nil, errors.New("at least one driver is required")
	}
	for p, price := range cfg.Prices {
		if price < 0 || price > 1e12 {
			return nil, fmt.Errorf("price for %s must be between 0 and 1e12", p)
		}
	}
	s := &Server{cfg: cfg, drivers: map[string]driver.Driver{}, devices: map[string]*device{}, pendingBy: map[string]int{}}
	for _, d := range drivers {
		s.drivers[d.Platform()] = d
	}
	return s, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok\n") })
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("GET /v1/admin/metrics", s.admin(s.handleMetrics))
	mux.HandleFunc("GET /v1/account", s.auth(s.handleAccount))
	mux.HandleFunc("GET /v1/account/usage", s.auth(s.handleUsage))
	mux.HandleFunc("POST /v1/devices", s.auth(s.handleCreate))
	mux.HandleFunc("GET /v1/devices", s.auth(s.handleList))
	mux.HandleFunc("GET /v1/devices/{id}", s.auth(s.withDevice(s.handleGet)))
	mux.HandleFunc("DELETE /v1/devices/{id}", s.auth(s.withDevice(s.handleDelete)))
	mux.HandleFunc("POST /v1/devices/{id}/exec", s.auth(s.withDevice(s.handleExec)))
	mux.HandleFunc("POST /v1/devices/{id}/extend", s.auth(s.withDevice(s.handleExtend)))
	mux.HandleFunc("PUT /v1/devices/{id}/files", s.auth(s.withDevice(s.handlePutFile)))
	mux.HandleFunc("GET /v1/devices/{id}/files", s.auth(s.withDevice(s.handleGetFile)))
	mux.HandleFunc("POST /v1/admin/accounts", s.admin(s.handleAdminCreate))
	mux.HandleFunc("GET /v1/admin/accounts", s.admin(s.handleAdminList))
	mux.HandleFunc("POST /v1/admin/accounts/{id}/credit", s.admin(s.handleAdminCredit))
	mux.HandleFunc("POST /v1/admin/accounts/{id}/disable", s.admin(s.handleAdminDisable))
	mux.HandleFunc("POST /v1/admin/accounts/{id}/enable", s.admin(s.handleAdminEnable))
	mux.HandleFunc("POST /v1/admin/accounts/{id}/rotate-token", s.admin(s.handleAdminRotate))
	return mux
}

type ctxKey struct{}

func caller(r *http.Request) accounts.Account {
	a, _ := r.Context().Value(ctxKey{}).(accounts.Account)
	return a
}

func bearer(r *http.Request) string {
	t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return t
}

// Guard puts another handler behind the same door as the API: a valid
// account token and the account's request limits, checked before any of
// the request is read.
func (s *Server) Guard(h http.Handler) http.Handler { return s.auth(h.ServeHTTP) }

// usage is one account's recent request rate and open requests.
type usage struct {
	tokens   float64 // requests it may still make right now
	last     time.Time
	inFlight int
}

// admit counts a request against its account's limits. It returns how
// long to wait if the account is over one of them.
func (s *Server) admit(account string, now time.Time) (ok bool, wait time.Duration) {
	rate, open := float64(s.cfg.RatePerMinute), s.cfg.MaxInFlight
	if rate <= 0 {
		rate = 600
	}
	if open <= 0 {
		open = 32
	}
	s.limMu.Lock()
	defer s.limMu.Unlock()
	if s.limits == nil {
		s.limits = map[string]*usage{}
	}
	u := s.limits[account]
	if u == nil {
		u = &usage{tokens: rate, last: now}
		s.limits[account] = u
	}
	u.tokens = min(rate, u.tokens+now.Sub(u.last).Seconds()*rate/60)
	u.last = now
	if u.inFlight >= open {
		return false, time.Second
	}
	if u.tokens < 1 {
		return false, time.Duration((1-u.tokens)*60/rate*float64(time.Second)) + time.Second
	}
	u.tokens--
	u.inFlight++
	return true, 0
}

func (s *Server) done(account string) {
	s.limMu.Lock()
	defer s.limMu.Unlock()
	if u := s.limits[account]; u != nil {
		u.inFlight--
	}
}

// auth admits a customer and puts their account on the request.
func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		acct, ok := s.cfg.Store.Authenticate(bearer(r))
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="nulldevice"`)
			fail(w, http.StatusUnauthorized, "missing or wrong bearer token")
			return
		}
		ok, wait := s.admit(acct.ID, time.Now())
		if !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(wait/time.Second)))
			failCode(w, http.StatusTooManyRequests, "rate_limited", "too many requests from this account; slow down and try again")
			return
		}
		defer s.done(acct.ID)
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, acct)))
	}
}

// admin admits the operator. The admin token is not a customer token and
// customer tokens are not admin tokens.
func (s *Server) admin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.AdminToken == "" || subtle.ConstantTimeCompare([]byte(bearer(r)), []byte(s.cfg.AdminToken)) != 1 {
			fail(w, http.StatusUnauthorized, "missing or wrong admin token")
			return
		}
		next(w, r)
	}
}

// withDevice finds the device and checks it belongs to the caller. Someone
// else's device answers exactly like one that does not exist.
func (s *Server) withDevice(next func(http.ResponseWriter, *http.Request, *device)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		d, ok := s.devices[r.PathValue("id")]
		s.mu.Unlock()
		if !ok || d.owner != caller(r).ID {
			fail(w, http.StatusNotFound, "no such device")
			return
		}
		// The owner is told plainly, so an agent creates a new device
		// instead of retrying a dead one.
		if !time.Now().Before(d.expires()) {
			fail(w, http.StatusGone, "this device has expired; create a new one")
			return
		}
		next(w, r, d)
	}
}

// expires reads the expiry, which extend can move.
func (d *device) expires() time.Time {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ExpiresAt
}

// view is a copy of the public fields that is safe to hand out.
func (d *device) view() Device {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.Device
}

// owned counts an account's devices. The caller holds s.mu.
func (s *Server) owned(account string) int {
	n := 0
	for _, d := range s.devices {
		if d.owner == account {
			n++
		}
	}
	return n
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Platform   string `json:"platform"`
		Image      string `json:"image"`
		TTLSeconds int    `json:"ttl_seconds"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "body must be JSON")
		return
	}
	drv, ok := s.drivers[req.Platform]
	if !ok {
		fail(w, http.StatusBadRequest, fmt.Sprintf("unknown platform %q; available: %s", req.Platform, strings.Join(s.platforms(), ", ")))
		return
	}
	// Checked as a plain number first: multiplying a huge value would wrap.
	if req.TTLSeconds < 0 || req.TTLSeconds > int(s.cfg.MaxTTL.Seconds()) {
		fail(w, http.StatusBadRequest, fmt.Sprintf("ttl_seconds must be between 1 and %d", int(s.cfg.MaxTTL.Seconds())))
		return
	}
	ttl := s.cfg.DefaultTTL
	if req.TTLSeconds != 0 {
		ttl = time.Duration(req.TTLSeconds) * time.Second
	}
	// A request the driver would refuse is the caller's mistake: say so
	// before anything is charged.
	if c, ok := drv.(driver.SpecChecker); ok {
		if err := c.Check(driver.Spec{Image: req.Image}); err != nil {
			fail(w, http.StatusBadRequest, "that image is not allowed on this server")
			return
		}
	}

	acct := caller(r)
	s.mu.Lock()
	switch {
	case s.closed:
		s.mu.Unlock()
		fail(w, http.StatusServiceUnavailable, "the service is shutting down")
		return
	case s.owned(acct.ID)+s.pendingBy[acct.ID] >= acct.MaxDevices:
		s.mu.Unlock()
		failCode(w, http.StatusTooManyRequests, "device_limit", "your device limit is reached; destroy one first")
		return
	case len(s.devices)+s.pending >= s.cfg.MaxDevices:
		s.mu.Unlock()
		failCode(w, http.StatusTooManyRequests, "at_capacity", "the service is at capacity; try again shortly")
		return
	}
	s.pending++
	s.pendingBy[acct.ID]++
	s.mu.Unlock()
	reserved := true
	release := func() {
		if !reserved {
			return
		}
		reserved = false
		s.mu.Lock()
		s.pending--
		s.pendingBy[acct.ID]--
		s.mu.Unlock()
	}
	// Whatever happens below, even a panic in a driver, the reserved
	// slot is given back.
	defer release()

	// A caller that repeats a create it is unsure about sends the same
	// Idempotency-Key: the device then gets the same ID, so the retry
	// finds the first device instead of starting and paying for a second.
	id := newID()
	if key := r.Header.Get("Idempotency-Key"); key != "" {
		if len(key) > 200 {
			release()
			fail(w, http.StatusBadRequest, "Idempotency-Key is too long")
			return
		}
		sum := sha256.Sum256([]byte(acct.ID + "\x00" + key))
		id = "dev_" + hex.EncodeToString(sum[:12])
		s.mu.Lock()
		existing, found := s.devices[id]
		s.mu.Unlock()
		if found {
			release()
			writeJSON(w, http.StatusOK, existing.view())
			return
		}
	}
	// The whole lifetime is paid up front, so a balance can never go
	// below zero; unused whole minutes come back when the device ends.
	price := s.cfg.Prices[req.Platform]
	minutes := int64((ttl + time.Minute - 1) / time.Minute)
	if price > 0 {
		err := s.cfg.Store.PostCapped(accounts.Entry{Account: acct.ID, Kind: "usage", Amount: -price * minutes, Ref: id, Note: req.Platform, Minutes: minutes, Price: price}, s.cfg.MaxSpendPerDay, 24*time.Hour)
		if err != nil {
			release()
			if errors.Is(err, accounts.ErrOverLimit) {
				failCode(w, http.StatusTooManyRequests, "spend_limit", "this account's daily spending limit is reached; try again later or ask for a higher limit")
				return
			}
			if errors.Is(err, accounts.ErrInsufficient) {
				fail(w, http.StatusPaymentRequired, fmt.Sprintf("not enough credit: %d minute(s) of %s cost %d", minutes, req.Platform, price*minutes))
				return
			}
			if errors.Is(err, accounts.ErrDuplicate) {
				fail(w, http.StatusConflict, "a device was already created with this Idempotency-Key and has ended; use a new key")
				return
			}
			log.Printf("ledger: %v", err)
			fail(w, http.StatusInternalServerError, "the charge could not be recorded")
			return
		}
	}

	handle, err := drv.Create(r.Context(), driver.Spec{Image: req.Image, TTL: ttl, Tenant: acct.ID})
	if err != nil {
		release()
		if price > 0 {
			s.refund(acct.ID, id, price*minutes, "device did not start")
		}
		// The detail may describe the host; it goes to the log only.
		log.Printf("create %s (image %q): %v", req.Platform, req.Image, err)
		s.cfg.Store.Audit(acct.ID, "device.create", id, "failed")
		s.mu.Lock()
		s.createFailures++
		s.mu.Unlock()
		fail(w, http.StatusBadGateway, "the device could not be started")
		return
	}
	now := time.Now().UTC()
	d := &device{handle: handle, drv: drv, owner: acct.ID, price: price, minutes: minutes, started: time.Now(), execs: make(chan struct{}, 4), Device: Device{
		ID: id, Platform: req.Platform, Image: req.Image, CreatedAt: now, ExpiresAt: now.Add(ttl),
	}}
	// While the device was starting, the server may have begun to shut
	// down or the account may have been disabled. Then it must not live.
	current, exists := s.cfg.Store.Get(acct.ID)
	s.mu.Lock()
	reserved = false
	s.pending--
	s.pendingBy[acct.ID]--
	// A caller that has gone away never learns the device's id, so it
	// must not be left paying for it.
	stale := s.closed || !exists || current.Disabled || r.Context().Err() != nil
	if !stale {
		s.devices[d.ID] = d
		s.creates++
	}
	s.mu.Unlock()
	if stale {
		if price > 0 {
			s.refund(acct.ID, id, price*minutes, "device not handed over")
		}
		s.remove(d)
		fail(w, http.StatusServiceUnavailable, "the device could not be handed over")
		return
	}
	s.cfg.Store.Audit(acct.ID, "device.create", id, req.Platform)
	// A disable that landed in the instant between the check and the
	// insert would have missed this device; look once more.
	if now, ok := s.cfg.Store.Get(acct.ID); !ok || now.Disabled {
		s.destroy(d)
		fail(w, http.StatusServiceUnavailable, "the device could not be handed over")
		return
	}
	writeJSON(w, http.StatusCreated, d.view())
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	me := caller(r).ID
	s.mu.Lock()
	out := make([]Device, 0, len(s.devices))
	for _, d := range s.devices {
		if d.owner == me {
			out = append(out, d.view())
		}
	}
	s.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

func (s *Server) handleGet(w http.ResponseWriter, _ *http.Request, d *device) {
	writeJSON(w, http.StatusOK, d.view())
}

// handleExtend adds time to a device and charges the extra minutes.
func (s *Server) handleExtend(w http.ResponseWriter, r *http.Request, d *device) {
	var req struct {
		Seconds int `json:"seconds"`
	}
	max := int(s.cfg.MaxTTL.Seconds())
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil || req.Seconds <= 0 || req.Seconds > max {
		fail(w, http.StatusBadRequest, fmt.Sprintf("seconds must be between 1 and %d", max))
		return
	}
	// A refund takes the server's lock, and elsewhere that lock is taken
	// before a device's; so the refund waits until this device is let go.
	var afterUnlock func()
	d.mu.Lock()
	defer func() {
		d.mu.Unlock()
		if afterUnlock != nil {
			afterUnlock()
		}
	}()
	newExpiry := d.ExpiresAt.Add(time.Duration(req.Seconds) * time.Second)
	if time.Until(newExpiry) > s.cfg.MaxTTL {
		fail(w, http.StatusBadRequest, fmt.Sprintf("a device may have at most %d seconds left", max))
		return
	}
	total := int64((newExpiry.Sub(d.CreatedAt) + time.Minute - 1) / time.Minute)
	extra := total - d.minutes
	if d.price > 0 && extra > 0 {
		ref := fmt.Sprintf("%s+%d", d.ID, total)
		err := s.cfg.Store.PostCapped(accounts.Entry{Account: d.owner, Kind: "extend", Amount: -d.price * extra, Ref: ref, Note: d.Platform}, s.cfg.MaxSpendPerDay, 24*time.Hour)
		if errors.Is(err, accounts.ErrOverLimit) {
			failCode(w, http.StatusTooManyRequests, "spend_limit", "this account's daily spending limit is reached; try again later or ask for a higher limit")
			return
		}
		if errors.Is(err, accounts.ErrInsufficient) {
			fail(w, http.StatusPaymentRequired, fmt.Sprintf("not enough credit: %d more minute(s) cost %d", extra, d.price*extra))
			return
		}
		if err != nil {
			log.Printf("ledger: %v", err)
			fail(w, http.StatusInternalServerError, "the charge could not be recorded")
			return
		}
	}
	if ext, ok := d.drv.(driver.Extender); ok {
		if err := ext.Extend(r.Context(), d.handle, time.Until(newExpiry)); err != nil {
			if d.price > 0 && extra > 0 {
				owner, ref, amount := d.owner, fmt.Sprintf("%s+%d", d.ID, total), d.price*extra
				afterUnlock = func() { s.refund(owner, ref, amount, "extension failed") }
			}
			log.Printf("extend %s: %v", d.ID, err)
			fail(w, http.StatusBadGateway, "the device could not be extended")
			return
		}
	}
	if extra > 0 {
		d.minutes = total
	}
	d.ExpiresAt = newExpiry
	s.cfg.Store.Audit(d.owner, "device.extend", d.ID, fmt.Sprint(req.Seconds))
	writeJSON(w, http.StatusOK, d.Device)
}

func (s *Server) handleDelete(w http.ResponseWriter, _ *http.Request, d *device) {
	s.destroy(d)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleExec(w http.ResponseWriter, r *http.Request, d *device) {
	var req struct {
		Command        []string          `json:"command"`
		Cwd            string            `json:"cwd"`
		Env            map[string]string `json:"env"`
		Stdin          string            `json:"stdin"`
		TimeoutSeconds int               `json:"timeout_seconds"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "body must be JSON")
		return
	}
	if len(req.Command) == 0 || req.Command[0] == "" {
		fail(w, http.StatusBadRequest, `command must be a non-empty list, for example ["sh","-c","uname -a"]`)
		return
	}
	if req.Cwd != "" && (strings.ContainsRune(req.Cwd, 0) || !(strings.HasPrefix(req.Cwd, "/") || windowsPath.MatchString(req.Cwd))) {
		fail(w, http.StatusBadRequest, "cwd must be an absolute path")
		return
	}
	if len(req.Env) > 64 {
		fail(w, http.StatusBadRequest, "at most 64 environment variables")
		return
	}
	for k, v := range req.Env {
		if !envName.MatchString(k) || strings.ContainsRune(v, 0) {
			fail(w, http.StatusBadRequest, "environment variable names must be letters, digits and underscores")
			return
		}
	}
	select {
	case d.execs <- struct{}{}:
		defer func() { <-d.execs }()
	default:
		failCode(w, http.StatusTooManyRequests, "device_busy", "too many commands are running on this device; wait for one to finish")
		return
	}
	// Only the program name is logged: arguments often carry secrets.
	s.cfg.Store.Audit(d.owner, "device.exec", d.ID, req.Command[0])
	timeout := time.Duration(req.TimeoutSeconds) * time.Second
	if req.TimeoutSeconds < 0 || req.TimeoutSeconds > int(s.cfg.MaxTTL.Seconds()) {
		timeout = 0
	}
	if left := time.Until(d.expires()); timeout <= 0 || timeout > left {
		timeout = left // a command never outlives its device
	}
	// The driver enforces the limit and reports it; our own deadline is a
	// little later, so it only fires if the driver hangs.
	ctx, cancel := context.WithTimeout(r.Context(), timeout+5*time.Second)
	defer cancel()
	res, err := d.drv.Exec(ctx, d.handle, driver.ExecRequest{
		Command: req.Command, Dir: req.Cwd, Env: req.Env, Stdin: []byte(req.Stdin), Timeout: timeout, MaxOutput: s.cfg.MaxOutput,
	})
	if err != nil {
		driverFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ExecResponse{
		ExitCode: res.ExitCode, Stdout: string(res.Stdout), Stderr: string(res.Stderr),
		Truncated: res.Truncated, TimedOut: res.TimedOut,
	})
}

func (s *Server) handlePutFile(w http.ResponseWriter, r *http.Request, d *device) {
	p, ok := cleanPath(w, r)
	if !ok {
		return
	}
	if r.ContentLength > s.cfg.MaxFile {
		fail(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("file is larger than %d bytes", s.cfg.MaxFile))
		return
	}
	if !d.busy(w) {
		return
	}
	defer d.done()
	s.cfg.Store.Audit(d.owner, "device.write_file", d.ID, p)
	body := http.MaxBytesReader(w, r.Body, s.cfg.MaxFile)
	if err := d.drv.WriteFile(r.Context(), d.handle, p, body); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("file is larger than %d bytes", s.cfg.MaxFile))
			return
		}
		driverFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleGetFile(w http.ResponseWriter, r *http.Request, d *device) {
	p, ok := cleanPath(w, r)
	if !ok {
		return
	}
	if !d.busy(w) {
		return
	}
	defer d.done()
	s.cfg.Store.Audit(d.owner, "device.read_file", d.ID, p)
	// Read into a bounded buffer first: a device can make any path an
	// endless file, and the caller must not be handed one.
	// It is spooled to a temporary file, not held in memory, so many
	// downloads at once cannot exhaust the server.
	tmp, err := os.CreateTemp("", "nulldevice-download-*")
	if err != nil {
		fail(w, http.StatusInternalServerError, "the download could not be prepared")
		return
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	buf := &boundedWriter{w: tmp, max: s.cfg.MaxFile}
	if err := d.drv.ReadFile(r.Context(), d.handle, p, buf); err != nil {
		if buf.over {
			fail(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("file is larger than %d bytes", s.cfg.MaxFile))
			return
		}
		driverFail(w, err)
		return
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		fail(w, http.StatusInternalServerError, "the download could not be prepared")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", fmt.Sprint(buf.n))
	w.WriteHeader(http.StatusOK)
	io.Copy(w, tmp)
}

// busy takes one of the device's slots for a file transfer, so that many
// large transfers cannot be run at once.
func (d *device) busy(w http.ResponseWriter) bool {
	select {
	case d.execs <- struct{}{}:
		return true
	default:
		failCode(w, http.StatusTooManyRequests, "device_busy", "too many operations are running on this device; wait for one to finish")
		return false
	}
}

func (d *device) done() { <-d.execs }

type boundedWriter struct {
	w    io.Writer
	n    int64
	max  int64
	over bool
}

func (b *boundedWriter) Write(p []byte) (int, error) {
	if b.n+int64(len(p)) > b.max {
		b.over = true
		return 0, errors.New("file too large")
	}
	n, err := b.w.Write(p)
	b.n += int64(n)
	return n, err
}

// handleReady says whether devices can be started right now. It names no
// details: those go to the log.
func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	for name, drv := range s.drivers {
		if c, ok := drv.(driver.Checker); ok {
			if err := c.Ready(ctx); err != nil {
				log.Printf("not ready: %s: %v", name, err)
				http.Error(w, "not ready\n", http.StatusServiceUnavailable)
				return
			}
		}
	}
	io.WriteString(w, "ready\n")
}

// handleMetrics gives the operator a few numbers in the Prometheus text
// format.
func (s *Server) handleMetrics(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "nulldevice_devices_alive %d\n", len(s.devices))
	fmt.Fprintf(w, "nulldevice_creates_total %d\n", s.creates)
	fmt.Fprintf(w, "nulldevice_create_failures_total %d\n", s.createFailures)
	fmt.Fprintf(w, "nulldevice_destroy_failures_total %d\n", s.destroyFailures)
	fmt.Fprintf(w, "nulldevice_destroys_pending %d\n", len(s.doomed))
	fmt.Fprintf(w, "nulldevice_refunds_owed %d\n", len(s.owed))
}

func (s *Server) handleAccount(w http.ResponseWriter, r *http.Request) {
	a := caller(r)
	prices := s.cfg.Prices
	if prices == nil {
		prices = map[string]int64{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": a.ID, "name": a.Name, "max_devices": a.MaxDevices,
		"balance": s.cfg.Store.Balance(a.ID), "prices_per_minute": prices,
	})
}

// handleUsage shows the caller what it was charged and given back, newest
// first, so an agent or its owner can check a bill without asking us.
func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	a := caller(r)
	limit := 100
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1000 {
			fail(w, http.StatusBadRequest, "limit must be between 1 and 1000")
			return
		}
		limit = n
	}
	all := s.cfg.Store.Entries(a.ID)
	out := make([]map[string]any, 0, limit)
	for i := len(all) - 1; i >= 0 && len(out) < limit; i-- {
		e := all[i]
		row := map[string]any{"at": e.At, "kind": e.Kind, "amount": e.Amount, "ref": e.Ref}
		// Notes on credit are the operator's own; the customer sees the rest.
		if e.Note != "" && e.Kind != "credit" {
			row["note"] = e.Note
		}
		if e.Minutes > 0 {
			row["minutes"], row["price_per_minute"] = e.Minutes, e.Price
		}
		out = append(out, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"balance":        s.cfg.Store.Balance(a.ID),
		"spent_last_24h": s.cfg.Store.SpentSince(a.ID, time.Now().Add(-24*time.Hour)),
		"daily_limit":    s.cfg.MaxSpendPerDay,
		"entries":        out,
	})
}

func publicAccount(a accounts.Account, balance int64) map[string]any {
	return map[string]any{"id": a.ID, "name": a.Name, "max_devices": a.MaxDevices, "disabled": a.Disabled, "created_at": a.CreatedAt, "balance": balance}
}

func (s *Server) handleAdminCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       string `json:"name"`
		MaxDevices int    `json:"max_devices"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "body must be JSON")
		return
	}
	if req.MaxDevices == 0 {
		req.MaxDevices = 2
	}
	a, token, err := s.cfg.Store.Create(req.Name, req.MaxDevices)
	if err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	s.cfg.Store.Audit(a.ID, "account.create", "", a.Name)
	// The token is shown this once and cannot be read back.
	writeJSON(w, http.StatusCreated, map[string]any{"account": publicAccount(a, 0), "token": token})
}

func (s *Server) handleAdminList(w http.ResponseWriter, _ *http.Request) {
	out := []map[string]any{}
	for _, a := range s.cfg.Store.List() {
		out = append(out, publicAccount(a, s.cfg.Store.Balance(a.ID)))
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": out})
}

// handleAdminCredit adds (or, with a negative amount, takes back) credit.
// The ref makes it safe to repeat: the same ref is recorded once.
func (s *Server) handleAdminCredit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Amount int64  `json:"amount"`
		Ref    string `json:"ref"`
		Note   string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil || req.Amount == 0 || req.Ref == "" {
		fail(w, http.StatusBadRequest, "amount (non-zero) and ref are required")
		return
	}
	id := r.PathValue("id")
	kind := "topup"
	if req.Amount < 0 {
		kind = "reversal"
	}
	err := s.cfg.Store.Post(accounts.Entry{Account: id, Kind: kind, Amount: req.Amount, Ref: req.Ref, Note: req.Note})
	switch {
	case errors.Is(err, accounts.ErrNoAccount):
		fail(w, http.StatusNotFound, "no such account")
		return
	case errors.Is(err, accounts.ErrInsufficient):
		fail(w, http.StatusConflict, "the balance is lower than the amount to take back")
		return
	case err != nil && !errors.Is(err, accounts.ErrDuplicate):
		fail(w, http.StatusInternalServerError, "the entry could not be recorded")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"balance": s.cfg.Store.Balance(id), "already_recorded": errors.Is(err, accounts.ErrDuplicate)})
}

// handleAdminDisable is the switch that stops everything of one customer.
func (s *Server) handleAdminDisable(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.cfg.Store.SetDisabled(id, true); err != nil {
		fail(w, http.StatusNotFound, "no such account")
		return
	}
	s.cfg.Store.Audit(id, "account.disable", "", "")
	s.mu.Lock()
	var theirs []*device
	for _, d := range s.devices {
		if d.owner == id {
			theirs = append(theirs, d)
		}
	}
	s.mu.Unlock()
	for _, d := range theirs {
		s.destroy(d)
	}
	writeJSON(w, http.StatusOK, map[string]any{"disabled": true, "devices_destroyed": len(theirs)})
}

func (s *Server) handleAdminEnable(w http.ResponseWriter, r *http.Request) {
	if err := s.cfg.Store.SetDisabled(r.PathValue("id"), false); err != nil {
		fail(w, http.StatusNotFound, "no such account")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"disabled": false})
}

func (s *Server) handleAdminRotate(w http.ResponseWriter, r *http.Request) {
	token, err := s.cfg.Store.RotateToken(r.PathValue("id"))
	if err != nil {
		fail(w, http.StatusNotFound, "no such account")
		return
	}
	s.cfg.Store.Audit(r.PathValue("id"), "account.rotate_token", "", "")
	writeJSON(w, http.StatusOK, map[string]any{"token": token})
}

// Reap destroys every device whose time is up at now, and retries
// destroys that failed earlier.
func (s *Server) Reap(now time.Time) {
	s.mu.Lock()
	var expired []*device
	for _, d := range s.devices {
		if !now.Before(d.expires()) {
			expired = append(expired, d)
		}
	}
	retry := s.doomed
	s.doomed = nil
	owed := s.owed
	s.owed = nil
	s.mu.Unlock()
	for _, d := range expired {
		s.destroy(d)
	}
	for _, d := range retry {
		s.remove(d)
	}
	s.retryOwed(owed)
}

// Reconcile gives back unused minutes of devices that died with a
// previous run of the server. Call it once at start, after Sweep, when no
// device is alive. A device is charged up to the moment the service was
// last known to be alive, not up to now: customers do not pay for our
// outage. Without such a record it is charged up to now.
func (s *Server) Reconcile(now time.Time) {
	// First what a previous run knew it owed: those amounts are exact.
	s.retryOwed(s.cfg.Store.LoadOwed())
	s.mu.Lock()
	stillOwed := map[string]bool{}
	for _, e := range s.owed {
		stillOwed[e.Account+"|"+e.Ref] = true
	}
	s.mu.Unlock()
	restart, beat := now, s.cfg.Store.LastBeat()
	for _, e := range s.cfg.Store.Unsettled() {
		s.mu.Lock()
		_, alive := s.devices[e.Ref]
		s.mu.Unlock()
		if alive || e.Minutes == 0 || stillOwed[e.Account+"|"+e.Ref] {
			continue // an exact amount is waiting to be written: no estimate
		}
		// The alive record counts only if it was written after this
		// charge; an older one says nothing about how long the device ran.
		now := restart
		if beat.After(e.At) && beat.Before(restart) {
			now = beat
		}
		used := int64((now.Sub(e.At) + time.Minute - 1) / time.Minute)
		if used < 1 {
			used = 1
		}
		if unused := e.Minutes - used; unused > 0 {
			s.refund(e.Account, e.Ref, unused*e.Price, "server restarted")
			log.Printf("refunded %d unused minute(s) of %s after a restart", unused, e.Ref)
		}
	}
}

// Run reaps expired devices until ctx ends.
func (s *Server) Run(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	var collected time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.Reap(now)
			if err := s.cfg.Store.Beat(now); err != nil {
				log.Printf("could not record that the service is alive: %v", err)
			}
			if now.Sub(collected) >= time.Minute {
				collected = now
				s.Collect(ctx)
			}
		}
	}
}

// DestroyAll removes every device; called on shutdown so nothing is left
// running (and billing) after the control plane stops.
func (s *Server) DestroyAll() {
	s.mu.Lock()
	s.closed = true
	all := make([]*device, 0, len(s.devices))
	for _, d := range s.devices {
		all = append(all, d)
	}
	s.mu.Unlock()
	var wg sync.WaitGroup
	for _, d := range all {
		wg.Add(1)
		go func() { defer wg.Done(); s.destroy(d) }()
	}
	wg.Wait()
}

// destroy ends a device: it leaves the list, unused minutes are refunded,
// and the driver is asked to remove it.
func (s *Server) destroy(d *device) {
	s.mu.Lock()
	_, present := s.devices[d.ID]
	delete(s.devices, d.ID)
	s.mu.Unlock()
	if !present {
		return
	}
	if d.price > 0 {
		used := int64((time.Since(d.started) + time.Minute - 1) / time.Minute)
		if used < 1 {
			used = 1 // a started minute is charged
		}
		d.mu.Lock()
		paid := d.minutes
		d.mu.Unlock()
		if unused := paid - used; unused > 0 {
			s.refund(d.owner, d.ID, unused*d.price, "unused minutes")
		}
	}
	s.cfg.Store.Audit(d.owner, "device.destroyed", d.ID, "")
	s.remove(d)
}

func (s *Server) refund(account, deviceID string, amount int64, note string) {
	err := s.cfg.Store.Post(accounts.Entry{Account: account, Kind: "refund", Amount: amount, Ref: deviceID, Note: note})
	if err != nil && !errors.Is(err, accounts.ErrDuplicate) && !errors.Is(err, accounts.ErrNoAccount) {
		// For example a full disk. The money is owed; keep trying.
		log.Printf("refund for %s could not be recorded, will retry: %v", deviceID, err)
		s.mu.Lock()
		s.owed = append(s.owed, accounts.Entry{Account: account, Ref: deviceID, Amount: amount, Note: note})
		s.mu.Unlock()
		s.saveOwed()
	}
}

// saveOwed writes the refunds still owed next to the ledger, so that a
// restart pays them exactly. Best effort: the disk may be the problem.
func (s *Server) saveOwed() {
	s.owedMu.Lock() // one writer at a time, so an older list cannot win
	defer s.owedMu.Unlock()
	s.mu.Lock()
	owed := append([]accounts.Entry(nil), s.owed...)
	s.mu.Unlock()
	if err := s.cfg.Store.SaveOwed(owed); err != nil {
		log.Printf("could not record %d owed refund(s): %v", len(owed), err)
	}
}

// retryOwed tries again to write each owed refund.
func (s *Server) retryOwed(owed []accounts.Entry) {
	if len(owed) == 0 {
		return
	}
	for _, e := range owed {
		s.refund(e.Account, e.Ref, e.Amount, e.Note)
	}
	s.saveOwed()
}

// remove asks the driver to destroy the device and, if that fails, keeps
// it on a list that every reap retries, so a device is never forgotten
// while it may still be running.
func (s *Server) remove(d *device) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := d.drv.Destroy(ctx, d.handle); err != nil {
		log.Printf("destroy %s failed, will retry: %v", d.ID, err)
		s.mu.Lock()
		s.destroyFailures++
		s.doomed = append(s.doomed, d)
		s.mu.Unlock()
	}
}

// Sweep removes devices left behind by a previous run. Call it once at
// start, before serving.
func (s *Server) Sweep(ctx context.Context) {
	for name, drv := range s.drivers {
		if sw, ok := drv.(driver.Sweeper); ok {
			if n, err := sw.Sweep(ctx); err != nil {
				log.Printf("sweep %s: %v", name, err)
			} else if n > 0 {
				log.Printf("sweep %s: removed %d device(s) left by a previous run", name, n)
			}
		}
	}
}

// Collect asks every driver that can to remove machines it does not know:
// leftovers of a crash that the sweep at start could not remove, or a
// machine whose tenant stopped it from switching itself off.
func (s *Server) Collect(ctx context.Context) {
	for name, drv := range s.drivers {
		if c, ok := drv.(driver.Collector); ok {
			cctx, cancel := context.WithTimeout(ctx, time.Minute)
			n, err := c.Collect(cctx)
			cancel()
			if err != nil {
				log.Printf("collect %s: %v", name, err)
			}
			if n > 0 {
				log.Printf("collect %s: removed %d machine(s) nobody was using", name, n)
			}
		}
	}
}

func (s *Server) platforms() []string {
	out := make([]string, 0, len(s.drivers))
	for p := range s.drivers {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// A Windows path: a drive letter, then a normalised path with either kind
// of slash. Network paths and drive-relative paths are refused.
var windowsPath = regexp.MustCompile(`^[A-Za-z]:[\\/][^<>:"|?*\x00-\x1f]+$`)

func cleanPath(w http.ResponseWriter, r *http.Request) (string, bool) {
	p := r.URL.Query().Get("path")
	ok := strings.HasPrefix(p, "/") && path.Clean(p) == p && !strings.ContainsRune(p, 0) && p != "/"
	if !ok && windowsPath.MatchString(p) {
		rest := strings.ReplaceAll(p[2:], `\`, "/")
		ok = path.Clean(rest) == rest && rest != "/"
	}
	if !ok {
		fail(w, http.StatusBadRequest, `path must be an absolute, normalised file path such as /tmp/out.txt or C:\work\out.txt`)
		return "", false
	}
	return p, true
}

func newID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return "dev_" + hex.EncodeToString(b)
}

func driverFail(w http.ResponseWriter, err error) {
	if errors.Is(err, driver.ErrNotFound) {
		fail(w, http.StatusNotFound, "not found on the device")
		return
	}
	// Driver errors can describe the host; they go to the log only.
	log.Printf("driver: %v", err)
	fail(w, http.StatusBadGateway, "the device could not carry out the request")
}

// Every error has a short code that stays the same when the wording
// changes, so a program can tell the cases apart. Most follow from the
// status; a 429 says which limit was reached.
var defaultCodes = map[int]string{
	http.StatusBadRequest:            "invalid_request",
	http.StatusUnauthorized:          "unauthorized",
	http.StatusPaymentRequired:       "insufficient_credit",
	http.StatusNotFound:              "not_found",
	http.StatusConflict:              "conflict",
	http.StatusGone:                  "device_expired",
	http.StatusRequestEntityTooLarge: "too_large",
	http.StatusTooManyRequests:       "limit_reached",
	http.StatusInternalServerError:   "internal",
	http.StatusBadGateway:            "device_unavailable",
	http.StatusServiceUnavailable:    "unavailable",
}

func fail(w http.ResponseWriter, status int, msg string) {
	code := defaultCodes[status]
	if code == "" {
		code = "error"
	}
	failCode(w, status, code, msg)
}

func failCode(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": msg, "code": code})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
