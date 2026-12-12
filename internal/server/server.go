// Package server is the control plane: an HTTP API that hands out
// short-lived devices and destroys them when their time is up.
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
)

// Config holds the limits of one control plane.
type Config struct {
	Token      string        // bearer token every API call must carry
	MaxDevices int           // devices alive at once
	DefaultTTL time.Duration // lifetime when the client names none
	MaxTTL     time.Duration // longest lifetime a client may ask for
	MaxOutput  int           // cap on stdout and on stderr of one command
	MaxFile    int64         // cap on one uploaded file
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
	handle string
	drv    driver.Driver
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
	cfg     Config
	drivers map[string]driver.Driver
	mu      sync.Mutex
	devices map[string]*device
	pending int       // creations in flight, counted against MaxDevices
	doomed  []*device // destroy failed; retried on every reap
}

func New(cfg Config, drivers ...driver.Driver) (*Server, error) {
	if cfg.Token == "" {
		return nil, errors.New("a token is required: the API never runs without authentication")
	}
	if len(drivers) == 0 {
		return nil, errors.New("at least one driver is required")
	}
	s := &Server{cfg: cfg, drivers: map[string]driver.Driver{}, devices: map[string]*device{}}
	for _, d := range drivers {
		s.drivers[d.Platform()] = d
	}
	return s, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok\n") })
	mux.HandleFunc("POST /v1/devices", s.auth(s.handleCreate))
	mux.HandleFunc("GET /v1/devices", s.auth(s.handleList))
	mux.HandleFunc("GET /v1/devices/{id}", s.auth(s.withDevice(s.handleGet)))
	mux.HandleFunc("DELETE /v1/devices/{id}", s.auth(s.withDevice(s.handleDelete)))
	mux.HandleFunc("POST /v1/devices/{id}/exec", s.auth(s.withDevice(s.handleExec)))
	mux.HandleFunc("PUT /v1/devices/{id}/files", s.auth(s.withDevice(s.handlePutFile)))
	mux.HandleFunc("GET /v1/devices/{id}/files", s.auth(s.withDevice(s.handleGetFile)))
	return mux
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.Token)) != 1 {
			fail(w, http.StatusUnauthorized, "missing or wrong bearer token")
			return
		}
		next(w, r)
	}
}

func (s *Server) withDevice(next func(http.ResponseWriter, *http.Request, *device)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		d, ok := s.devices[r.PathValue("id")]
		s.mu.Unlock()
		if !ok || !time.Now().Before(d.ExpiresAt) {
			fail(w, http.StatusNotFound, "no such device")
			return
		}
		next(w, r, d)
	}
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
	ttl := s.cfg.DefaultTTL
	if req.TTLSeconds != 0 {
		ttl = time.Duration(req.TTLSeconds) * time.Second
	}
	if ttl <= 0 || ttl > s.cfg.MaxTTL {
		fail(w, http.StatusBadRequest, fmt.Sprintf("ttl_seconds must be between 1 and %d", int(s.cfg.MaxTTL.Seconds())))
		return
	}

	s.mu.Lock()
	if len(s.devices)+s.pending >= s.cfg.MaxDevices {
		s.mu.Unlock()
		fail(w, http.StatusTooManyRequests, "device limit reached; destroy one first")
		return
	}
	s.pending++
	s.mu.Unlock()

	handle, err := drv.Create(r.Context(), driver.Spec{Image: req.Image, TTL: ttl})
	s.mu.Lock()
	s.pending--
	if err != nil {
		s.mu.Unlock()
		// The detail may describe the host; it goes to the log only.
		log.Printf("create %s (image %q): %v", req.Platform, req.Image, err)
		fail(w, http.StatusBadGateway, "the device could not be started")
		return
	}
	now := time.Now().UTC()
	d := &device{handle: handle, drv: drv, Device: Device{
		ID: newID(), Platform: req.Platform, Image: req.Image, CreatedAt: now, ExpiresAt: now.Add(ttl),
	}}
	s.devices[d.ID] = d
	s.mu.Unlock()
	writeJSON(w, http.StatusCreated, d.Device)
}

func (s *Server) handleList(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	out := make([]Device, 0, len(s.devices))
	for _, d := range s.devices {
		out = append(out, d.Device)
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
	timeout := time.Duration(req.TimeoutSeconds) * time.Second
	if left := time.Until(d.ExpiresAt); timeout <= 0 || timeout > left {
		timeout = left // a command never outlives its device
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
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
	// Buffer nothing: but the status line must wait for the first byte, so
	// that a missing file can still be answered with 404.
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

// Reap destroys every device whose time is up at now.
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
	s.mu.Unlock()
	for _, d := range expired {
		s.destroy(d)
	}
	for _, d := range retry {
		s.remove(d)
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

func (s *Server) destroy(d *device) {
	s.mu.Lock()
	_, present := s.devices[d.ID]
	delete(s.devices, d.ID)
	s.mu.Unlock()
	if present {
		s.remove(d)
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
	fail(w, http.StatusBadGateway, err.Error())
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
