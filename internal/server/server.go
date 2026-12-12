// Package server is the control plane: an HTTP API that hands out
// short-lived devices to accounts, keeps each account's devices to itself,
// charges for them, and destroys them when their time is up.
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"path"
	"sort"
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
	mux.HandleFunc("GET /v1/account", s.auth(s.handleAccount))
	mux.HandleFunc("POST /v1/devices", s.auth(s.handleCreate))
	mux.HandleFunc("GET /v1/devices", s.auth(s.handleList))
	mux.HandleFunc("GET /v1/devices/{id}", s.auth(s.withDevice(s.handleGet)))
	mux.HandleFunc("DELETE /v1/devices/{id}", s.auth(s.withDevice(s.handleDelete)))
	mux.HandleFunc("POST /v1/devices/{id}/exec", s.auth(s.withDevice(s.handleExec)))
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

// auth admits a customer and puts their account on the request.
func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		acct, ok := s.cfg.Store.Authenticate(bearer(r))
		if !ok {
			fail(w, http.StatusUnauthorized, "missing or wrong bearer token")
			return
		}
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
		if !ok || d.owner != caller(r).ID || !time.Now().Before(d.ExpiresAt) {
			fail(w, http.StatusNotFound, "no such device")
			return
		}
		next(w, r, d)
	}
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
	case len(s.devices)+s.pending >= s.cfg.MaxDevices:
		s.mu.Unlock()
		fail(w, http.StatusTooManyRequests, "the service is at capacity; try again shortly")
		return
	case s.owned(acct.ID)+s.pendingBy[acct.ID] >= acct.MaxDevices:
		s.mu.Unlock()
		fail(w, http.StatusTooManyRequests, "your device limit is reached; destroy one first")
		return
	}
	s.pending++
	s.pendingBy[acct.ID]++
	s.mu.Unlock()
	release := func() {
		s.mu.Lock()
		s.pending--
		s.pendingBy[acct.ID]--
		s.mu.Unlock()
	}

	// The whole lifetime is paid up front, so a balance can never go
	// below zero; unused whole minutes come back when the device ends.
	id := newID()
	price := s.cfg.Prices[req.Platform]
	minutes := int64((ttl + time.Minute - 1) / time.Minute)
	if price > 0 {
		err := s.cfg.Store.Post(accounts.Entry{Account: acct.ID, Kind: "usage", Amount: -price * minutes, Ref: id, Note: req.Platform, Minutes: minutes, Price: price})
		if err != nil {
			release()
			if errors.Is(err, accounts.ErrInsufficient) {
				fail(w, http.StatusPaymentRequired, fmt.Sprintf("not enough credit: %d minute(s) of %s cost %d", minutes, req.Platform, price*minutes))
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
	s.pending--
	s.pendingBy[acct.ID]--
	stale := s.closed || !exists || current.Disabled
	if !stale {
		s.devices[d.ID] = d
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
	writeJSON(w, http.StatusCreated, d.Device)
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	me := caller(r).ID
	s.mu.Lock()
	out := make([]Device, 0, len(s.devices))
	for _, d := range s.devices {
		if d.owner == me {
			out = append(out, d.Device)
		}
	}
	s.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

func (s *Server) handleGet(w http.ResponseWriter, _ *http.Request, d *device) {
	writeJSON(w, http.StatusOK, d.Device)
}

func (s *Server) handleDelete(w http.ResponseWriter, _ *http.Request, d *device) {
	s.destroy(d)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleExec(w http.ResponseWriter, r *http.Request, d *device) {
	var req struct {
		Command        []string `json:"command"`
		Stdin          string   `json:"stdin"`
		TimeoutSeconds int      `json:"timeout_seconds"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		fail(w, http.StatusBadRequest, "body must be JSON")
		return
	}
	if len(req.Command) == 0 || req.Command[0] == "" {
		fail(w, http.StatusBadRequest, `command must be a non-empty list, for example ["sh","-c","uname -a"]`)
		return
	}
	select {
	case d.execs <- struct{}{}:
		defer func() { <-d.execs }()
	default:
		fail(w, http.StatusTooManyRequests, "too many commands are running on this device; wait for one to finish")
		return
	}
	// Only the program name is logged: arguments often carry secrets.
	s.cfg.Store.Audit(d.owner, "device.exec", d.ID, req.Command[0])
	timeout := time.Duration(req.TimeoutSeconds) * time.Second
	if req.TimeoutSeconds < 0 || req.TimeoutSeconds > int(s.cfg.MaxTTL.Seconds()) {
		timeout = 0
	}
	if left := time.Until(d.ExpiresAt); timeout <= 0 || timeout > left {
		timeout = left // a command never outlives its device
	}
	// The driver enforces the limit and reports it; our own deadline is a
	// little later, so it only fires if the driver hangs.
	ctx, cancel := context.WithTimeout(r.Context(), timeout+5*time.Second)
	defer cancel()
	res, err := d.drv.Exec(ctx, d.handle, driver.ExecRequest{
		Command: req.Command, Stdin: []byte(req.Stdin), Timeout: timeout, MaxOutput: s.cfg.MaxOutput,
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
	buf := &boundedBuffer{max: s.cfg.MaxFile}
	if err := d.drv.ReadFile(r.Context(), d.handle, p, buf); err != nil {
		if buf.over {
			fail(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("file is larger than %d bytes", s.cfg.MaxFile))
			return
		}
		driverFail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.WriteHeader(http.StatusOK)
	w.Write(buf.data)
}

// busy takes one of the device's slots for a file transfer, so that many
// large transfers cannot be run at once.
func (d *device) busy(w http.ResponseWriter) bool {
	select {
	case d.execs <- struct{}{}:
		return true
	default:
		fail(w, http.StatusTooManyRequests, "too many operations are running on this device; wait for one to finish")
		return false
	}
}

func (d *device) done() { <-d.execs }

type boundedBuffer struct {
	data []byte
	max  int64
	over bool
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if int64(len(b.data)+len(p)) > b.max {
		b.over = true
		return 0, errors.New("file too large")
	}
	b.data = append(b.data, p...)
	return len(p), nil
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
		if !now.Before(d.ExpiresAt) {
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
	for _, e := range owed {
		s.refund(e.Account, e.Ref, e.Amount, e.Note)
	}
}

// Reconcile gives back unused minutes of devices that died with a
// previous run of the server. Call it once at start, after Sweep, when no
// device is alive. A device is charged up to now: the server cannot know
// when it really stopped, and this errs on the side of the operator.
func (s *Server) Reconcile(now time.Time) {
	for _, e := range s.cfg.Store.Unsettled() {
		s.mu.Lock()
		_, alive := s.devices[e.Ref]
		s.mu.Unlock()
		if alive || e.Minutes == 0 {
			continue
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
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.Reap(now)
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
		if unused := d.minutes - used; unused > 0 {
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
	}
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

func (s *Server) platforms() []string {
	out := make([]string, 0, len(s.drivers))
	for p := range s.drivers {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

func cleanPath(w http.ResponseWriter, r *http.Request) (string, bool) {
	p := r.URL.Query().Get("path")
	if !strings.HasPrefix(p, "/") || path.Clean(p) != p || strings.ContainsRune(p, 0) || p == "/" {
		fail(w, http.StatusBadRequest, "path must be an absolute, normalised file path such as /tmp/out.txt")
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

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
