package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ArioMoniri/Nulldevice/driver/fake"
	"github.com/ArioMoniri/Nulldevice/internal/accounts"
)

const token = "test-token"
const admin = "admin-token"

func newTest(t *testing.T, mut func(*Config)) (*httptest.Server, *fake.Driver, *Server) {
	t.Helper()
	d := fake.New()
	store, err := accounts.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{Store: store, AdminToken: admin, MaxDevices: 3, DefaultTTL: time.Minute, MaxTTL: time.Hour, MaxOutput: 1 << 20, MaxFile: 1 << 20}
	if mut != nil {
		mut(&cfg)
	}
	if _, err := store.Ensure("default", token, cfg.MaxDevices); err != nil {
		t.Fatal(err)
	}
	s, err := New(cfg, d)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, d, s
}

func do(t *testing.T, ts *httptest.Server, method, path, tok string, body []byte) (*http.Response, []byte) {
	t.Helper()
	req, _ := http.NewRequest(method, ts.URL+path, bytes.NewReader(body))
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, b
}

func create(t *testing.T, ts *httptest.Server, body string) Device {
	t.Helper()
	resp, b := do(t, ts, "POST", "/v1/devices", token, []byte(body))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %d %s", resp.StatusCode, b)
	}
	var dev Device
	if err := json.Unmarshal(b, &dev); err != nil {
		t.Fatal(err)
	}
	return dev
}

func TestNewRefusesNoAccountStore(t *testing.T) {
	if _, err := New(Config{}, fake.New()); err == nil {
		t.Fatal("server started with no way to authenticate")
	}
}

func TestAuthRequired(t *testing.T) {
	ts, _, _ := newTest(t, nil)
	for _, tok := range []string{"", "wrong"} {
		if resp, _ := do(t, ts, "GET", "/v1/devices", tok, nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("token %q: got %d, want 401", tok, resp.StatusCode)
		}
	}
	if resp, _ := do(t, ts, "GET", "/healthz", "", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("healthz needs no token, got %d", resp.StatusCode)
	}
}

func TestLifecycle(t *testing.T) {
	ts, d, _ := newTest(t, nil)
	dev := create(t, ts, `{"platform":"fake"}`)
	if dev.ID == "" || dev.Platform != "fake" || !dev.ExpiresAt.After(dev.CreatedAt) {
		t.Fatalf("bad device: %+v", dev)
	}
	if strings.Contains(dev.ID, "fake-") {
		t.Error("the driver handle leaked into the public ID")
	}

	resp, b := do(t, ts, "POST", "/v1/devices/"+dev.ID+"/exec", token, []byte(`{"command":["echo","hi","there"]}`))
	var ex ExecResponse
	json.Unmarshal(b, &ex)
	if resp.StatusCode != 200 || ex.Stdout != "hi there\n" || ex.ExitCode != 0 {
		t.Fatalf("exec: %d %s", resp.StatusCode, b)
	}
	_, b = do(t, ts, "POST", "/v1/devices/"+dev.ID+"/exec", token, []byte(`{"command":["false"]}`))
	json.Unmarshal(b, &ex)
	if ex.ExitCode != 1 {
		t.Errorf("non-zero exit must be reported, got %s", b)
	}

	if resp, _ := do(t, ts, "PUT", "/v1/devices/"+dev.ID+"/files?path=/tmp/a.txt", token, []byte("payload")); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("put file: %d", resp.StatusCode)
	}
	if resp, b := do(t, ts, "GET", "/v1/devices/"+dev.ID+"/files?path=/tmp/a.txt", token, nil); resp.StatusCode != 200 || string(b) != "payload" {
		t.Fatalf("get file: %d %q", resp.StatusCode, b)
	}
	if resp, _ := do(t, ts, "GET", "/v1/devices/"+dev.ID+"/files?path=/nope", token, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing file: got %d, want 404", resp.StatusCode)
	}

	_, b = do(t, ts, "GET", "/v1/devices", token, nil)
	var list struct{ Devices []Device }
	json.Unmarshal(b, &list)
	if len(list.Devices) != 1 {
		t.Fatalf("list: %s", b)
	}

	if resp, _ := do(t, ts, "DELETE", "/v1/devices/"+dev.ID, token, nil); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d", resp.StatusCode)
	}
	if d.Alive() != 0 {
		t.Error("the driver still holds the device after delete")
	}
	if resp, _ := do(t, ts, "GET", "/v1/devices/"+dev.ID, token, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("deleted device: got %d, want 404", resp.StatusCode)
	}
}

func TestBadRequests(t *testing.T) {
	ts, _, _ := newTest(t, nil)
	dev := create(t, ts, `{"platform":"fake"}`)
	cases := []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/v1/devices", `{"platform":"windows"}`, 400}, // no such driver
		{"POST", "/v1/devices", `not json`, 400},
		{"POST", "/v1/devices", `{"platform":"fake","ttl_seconds":999999}`, 400}, // above the maximum
		{"POST", "/v1/devices/" + dev.ID + "/exec", `{"command":[]}`, 400},
		{"PUT", "/v1/devices/" + dev.ID + "/files?path=relative.txt", `x`, 400},
		{"PUT", "/v1/devices/" + dev.ID + "/files?path=/a/../b", `x`, 400},
		{"GET", "/v1/devices/unknown", ``, 404},
	}
	for _, c := range cases {
		if resp, b := do(t, ts, c.method, c.path, token, []byte(c.body)); resp.StatusCode != c.want {
			t.Errorf("%s %s %s: got %d (%s), want %d", c.method, c.path, c.body, resp.StatusCode, b, c.want)
		}
	}
}

func TestLimits(t *testing.T) {
	ts, _, _ := newTest(t, func(c *Config) { c.MaxDevices = 1; c.MaxFile = 4; c.MaxOutput = 3 })
	dev := create(t, ts, `{"platform":"fake"}`)
	if resp, _ := do(t, ts, "POST", "/v1/devices", token, []byte(`{"platform":"fake"}`)); resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("second device: got %d, want 429", resp.StatusCode)
	}
	if resp, _ := do(t, ts, "PUT", "/v1/devices/"+dev.ID+"/files?path=/big", token, []byte("12345")); resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized file: got %d, want 413", resp.StatusCode)
	}
	_, b := do(t, ts, "POST", "/v1/devices/"+dev.ID+"/exec", token, []byte(`{"command":["echo","abcdefgh"]}`))
	var ex ExecResponse
	json.Unmarshal(b, &ex)
	if ex.Stdout != "abc" || !ex.Truncated {
		t.Errorf("output cap: %s", b)
	}
}

func TestExpiredDevicesAreDestroyed(t *testing.T) {
	ts, d, s := newTest(t, nil)
	dev := create(t, ts, `{"platform":"fake","ttl_seconds":1}`)
	s.Reap(time.Now().Add(2 * time.Second))
	if d.Alive() != 0 {
		t.Error("expired device was not destroyed")
	}
	if resp, _ := do(t, ts, "GET", "/v1/devices/"+dev.ID, token, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("expired device: got %d, want 404", resp.StatusCode)
	}
}

func TestShutdownDestroysEverything(t *testing.T) {
	ts, d, s := newTest(t, nil)
	create(t, ts, `{"platform":"fake"}`)
	create(t, ts, `{"platform":"fake"}`)
	s.DestroyAll()
	if d.Alive() != 0 {
		t.Error("devices survived shutdown")
	}
}

func TestDownloadIsCapped(t *testing.T) {
	ts, _, _ := newTest(t, func(c *Config) { c.MaxFile = 4 })
	dev := create(t, ts, `{"platform":"fake"}`)
	// The fake driver stores what it is given; plant a large file directly.
	do(t, ts, "PUT", "/v1/devices/"+dev.ID+"/files?path=/ok", token, []byte("1234"))
	if resp, b := do(t, ts, "GET", "/v1/devices/"+dev.ID+"/files?path=/ok", token, nil); resp.StatusCode != 200 || string(b) != "1234" {
		t.Fatalf("file at the limit: %d %q", resp.StatusCode, b)
	}
}

func TestFailedDestroyIsRetried(t *testing.T) {
	ts, d, s := newTest(t, nil)
	dev := create(t, ts, `{"platform":"fake"}`)
	d.FailDestroy = 1
	do(t, ts, "DELETE", "/v1/devices/"+dev.ID, token, nil)
	if d.Alive() != 1 {
		t.Fatal("test setup: the first destroy should have failed")
	}
	s.Reap(time.Now())
	if d.Alive() != 0 {
		t.Error("a device whose destroy failed was never retried")
	}
}

func TestCreateErrorHidesDriverDetail(t *testing.T) {
	ts, d, _ := newTest(t, nil)
	d.FailCreate = "secret host detail /var/lib/docker"
	resp, b := do(t, ts, "POST", "/v1/devices", token, []byte(`{"platform":"fake"}`))
	if resp.StatusCode != http.StatusBadGateway || strings.Contains(string(b), "secret host detail") {
		t.Errorf("create error: %d %s", resp.StatusCode, b)
	}
}

// adminDo calls an admin route and decodes the JSON answer.
func adminDo(t *testing.T, ts *httptest.Server, method, path, body string, out any) int {
	t.Helper()
	resp, b := do(t, ts, method, path, admin, []byte(body))
	if out != nil {
		json.Unmarshal(b, out)
	}
	return resp.StatusCode
}

func newAccount(t *testing.T, ts *httptest.Server, name string) (id, tok string) {
	t.Helper()
	var out struct {
		Account struct{ ID string }
		Token   string
	}
	if code := adminDo(t, ts, "POST", "/v1/admin/accounts", `{"name":"`+name+`","max_devices":2}`, &out); code != 201 || out.Token == "" {
		t.Fatalf("create account: %d", code)
	}
	return out.Account.ID, out.Token
}

func TestAdminRoutesNeedTheAdminToken(t *testing.T) {
	ts, _, _ := newTest(t, nil)
	for _, tok := range []string{"", token, "wrong"} {
		if resp, _ := do(t, ts, "GET", "/v1/admin/accounts", tok, nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("admin route with token %q: got %d, want 401", tok, resp.StatusCode)
		}
	}
	if resp, _ := do(t, ts, "GET", "/v1/devices", admin, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Error("the admin token must not work as a customer token")
	}
}

func TestCustomersCannotSeeOrTouchEachOther(t *testing.T) {
	ts, _, _ := newTest(t, func(c *Config) { c.MaxDevices = 10 })
	_, alice := newAccount(t, ts, "alice")
	_, bob := newAccount(t, ts, "bob")
	_, b := do(t, ts, "POST", "/v1/devices", alice, []byte(`{"platform":"fake"}`))
	var dev Device
	json.Unmarshal(b, &dev)
	do(t, ts, "PUT", "/v1/devices/"+dev.ID+"/files?path=/secret", alice, []byte("alice only"))

	_, b = do(t, ts, "GET", "/v1/devices", bob, nil)
	if strings.Contains(string(b), dev.ID) {
		t.Error("bob can see alice's device in his list")
	}
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/v1/devices/" + dev.ID, ""},
		{"POST", "/v1/devices/" + dev.ID + "/exec", `{"command":["echo","x"]}`},
		{"GET", "/v1/devices/" + dev.ID + "/files?path=/secret", ""},
		{"PUT", "/v1/devices/" + dev.ID + "/files?path=/x", "x"},
		{"DELETE", "/v1/devices/" + dev.ID, ""},
	} {
		if resp, body := do(t, ts, c.method, c.path, bob, []byte(c.body)); resp.StatusCode != http.StatusNotFound {
			t.Errorf("bob %s %s: got %d (%s), want 404", c.method, c.path, resp.StatusCode, body)
		}
	}
	if resp, body := do(t, ts, "GET", "/v1/devices/"+dev.ID+"/files?path=/secret", alice, nil); resp.StatusCode != 200 || string(body) != "alice only" {
		t.Errorf("alice lost access to her own device: %d", resp.StatusCode)
	}
}

func TestPerAccountDeviceLimit(t *testing.T) {
	ts, _, _ := newTest(t, func(c *Config) { c.MaxDevices = 10 })
	_, alice := newAccount(t, ts, "alice") // limit 2
	_, bob := newAccount(t, ts, "bob")
	for i := 0; i < 2; i++ {
		if resp, _ := do(t, ts, "POST", "/v1/devices", alice, []byte(`{"platform":"fake"}`)); resp.StatusCode != 201 {
			t.Fatalf("alice device %d: %d", i, resp.StatusCode)
		}
	}
	if resp, _ := do(t, ts, "POST", "/v1/devices", alice, []byte(`{"platform":"fake"}`)); resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("alice third device: got %d, want 429", resp.StatusCode)
	}
	if resp, _ := do(t, ts, "POST", "/v1/devices", bob, []byte(`{"platform":"fake"}`)); resp.StatusCode != 201 {
		t.Errorf("alice's limit must not block bob: %d", resp.StatusCode)
	}
}

func TestBilling(t *testing.T) {
	ts, d, s := newTest(t, func(c *Config) { c.MaxDevices = 10; c.Prices = map[string]int64{"fake": 100} }) // 100 units a minute
	id, alice := newAccount(t, ts, "alice")
	balance := func() int64 {
		var out struct{ Balance int64 }
		_, b := do(t, ts, "GET", "/v1/account", alice, nil)
		json.Unmarshal(b, &out)
		return out.Balance
	}
	if resp, _ := do(t, ts, "POST", "/v1/devices", alice, []byte(`{"platform":"fake","ttl_seconds":120}`)); resp.StatusCode != http.StatusPaymentRequired {
		t.Fatalf("create with no credit: got %d, want 402", resp.StatusCode)
	}
	if d.Alive() != 0 {
		t.Fatal("a device was started for an account with no credit")
	}
	credit := `{"amount":1000,"ref":"order-1"}`
	if code := adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/credit", credit, nil); code != 200 {
		t.Fatalf("credit: %d", code)
	}
	if code := adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/credit", credit, nil); code != 200 || balance() != 1000 {
		t.Fatalf("the same top-up delivered twice must count once: code %d balance %d", code, balance())
	}
	// Ten minutes are paid up front...
	_, b := do(t, ts, "POST", "/v1/devices", alice, []byte(`{"platform":"fake","ttl_seconds":600}`))
	var dev Device
	json.Unmarshal(b, &dev)
	if balance() != 0 {
		t.Fatalf("after reserving 10 minutes: %d", balance())
	}
	// ...and the unused nine come back when the device is destroyed early.
	do(t, ts, "DELETE", "/v1/devices/"+dev.ID, alice, nil)
	if balance() != 900 {
		t.Errorf("after an early destroy: %d, want 900 (one started minute is charged)", balance())
	}
	// A device that could not start costs nothing.
	d.FailCreate = "boom"
	do(t, ts, "POST", "/v1/devices", alice, []byte(`{"platform":"fake","ttl_seconds":60}`))
	d.FailCreate = ""
	if balance() != 900 {
		t.Errorf("a failed start was charged: %d", balance())
	}
	// A device that runs out its time gets no refund.
	do(t, ts, "POST", "/v1/devices", alice, []byte(`{"platform":"fake","ttl_seconds":60}`))
	s.Reap(time.Now().Add(2 * time.Minute))
	if balance() != 800 {
		t.Errorf("after a full minute: %d, want 800", balance())
	}
}

func TestDisablingAnAccountStopsItsDevices(t *testing.T) {
	ts, d, _ := newTest(t, func(c *Config) { c.MaxDevices = 10 })
	id, alice := newAccount(t, ts, "alice")
	do(t, ts, "POST", "/v1/devices", alice, []byte(`{"platform":"fake"}`))
	if code := adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/disable", ``, nil); code != 200 {
		t.Fatalf("disable: %d", code)
	}
	if d.Alive() != 0 {
		t.Error("a disabled account still has a running device")
	}
	if resp, _ := do(t, ts, "GET", "/v1/devices", alice, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("a disabled account can still call the API: %d", resp.StatusCode)
	}
}

func TestHugeTTLIsRefused(t *testing.T) {
	ts, d, _ := newTest(t, nil)
	if resp, _ := do(t, ts, "POST", "/v1/devices", token, []byte(`{"platform":"fake","ttl_seconds":18446744074}`)); resp.StatusCode != 400 || d.Alive() != 0 {
		t.Errorf("a ttl that overflows: got %d, devices %d", resp.StatusCode, d.Alive())
	}
}

func TestTokenNeedsTheBearerPrefix(t *testing.T) {
	ts, _, _ := newTest(t, nil)
	req, _ := http.NewRequest("GET", ts.URL+"/v1/devices", nil)
	req.Header.Set("Authorization", token)
	resp, _ := http.DefaultClient.Do(req)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("a bare token was accepted: %d", resp.StatusCode)
	}
}

func TestBadImageIsTheCallersMistakeAndCostsNothing(t *testing.T) {
	ts, _, s := newTest(t, func(c *Config) { c.Prices = map[string]int64{"fake": 100} })
	id, alice := newAccount(t, ts, "alice")
	adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/credit", `{"amount":1000,"ref":"o"}`, nil)
	if resp, _ := do(t, ts, "POST", "/v1/devices", alice, []byte(`{"platform":"fake","image":"forbidden"}`)); resp.StatusCode != 400 {
		t.Errorf("forbidden image: got %d, want 400", resp.StatusCode)
	}
	if n := len(s.cfg.Store.Entries(id)); n != 1 {
		t.Errorf("a refused request wrote to the ledger: %d entries", n)
	}
}

func TestOversizedDownloadIsRefused(t *testing.T) {
	ts, d, _ := newTest(t, func(c *Config) { c.MaxFile = 4 })
	dev := create(t, ts, `{"platform":"fake"}`)
	d.Plant("/endless", []byte("12345"))
	if resp, _ := do(t, ts, "GET", "/v1/devices/"+dev.ID+"/files?path=/endless", token, nil); resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized download: got %d, want 413", resp.StatusCode)
	}
}

func TestNothingStartsDuringShutdown(t *testing.T) {
	ts, d, s := newTest(t, nil)
	s.DestroyAll()
	if resp, _ := do(t, ts, "POST", "/v1/devices", token, []byte(`{"platform":"fake"}`)); resp.StatusCode != http.StatusServiceUnavailable || d.Alive() != 0 {
		t.Errorf("create during shutdown: got %d, devices %d", resp.StatusCode, d.Alive())
	}
}

func TestRestartRefundsDevicesThatDiedWithTheServer(t *testing.T) {
	ts, _, s := newTest(t, func(c *Config) { c.Prices = map[string]int64{"fake": 100} })
	id, _ := newAccount(t, ts, "alice")
	adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/credit", `{"amount":2000,"ref":"o"}`, nil)
	st := s.cfg.Store
	// What a crashed server leaves behind: charges with no device.
	st.Post(accounts.Entry{Account: id, Kind: "usage", Amount: -1000, Ref: "dev_crashed", Minutes: 10, Price: 100})
	st.Post(accounts.Entry{Account: id, Kind: "usage", Amount: -500, Ref: "dev_ran_out", Minutes: 5, Price: 100})
	s.Reconcile(time.Now().Add(3*time.Minute - time.Second)) // restart just under three minutes later
	if b := st.Balance(id); b != 500+700+200 {
		t.Errorf("balance after reconcile: %d, want 1400 (7 and 2 unused minutes back)", b)
	}
	s.Reconcile(time.Now().Add(30 * time.Minute)) // a second restart changes nothing
	if b := st.Balance(id); b != 1400 {
		t.Errorf("reconcile is not repeat-safe: %d", b)
	}
}

func TestExecPassesDirectoryAndEnvironment(t *testing.T) {
	ts, d, _ := newTest(t, nil)
	dev := create(t, ts, `{"platform":"fake"}`)
	resp, _ := do(t, ts, "POST", "/v1/devices/"+dev.ID+"/exec", token, []byte(`{"command":["echo"],"cwd":"/work","env":{"A":"1"}}`))
	if resp.StatusCode != 200 || d.LastExec.Dir != "/work" || d.LastExec.Env["A"] != "1" {
		t.Errorf("cwd and env did not reach the driver: %d %+v", resp.StatusCode, d.LastExec)
	}
	for _, body := range []string{`{"command":["echo"],"cwd":"relative"}`, `{"command":["echo"],"env":{"BAD NAME":"1"}}`, `{"command":["echo"],"env":{"A=B":"1"}}`} {
		if resp, _ := do(t, ts, "POST", "/v1/devices/"+dev.ID+"/exec", token, []byte(body)); resp.StatusCode != 400 {
			t.Errorf("%s: got %d, want 400", body, resp.StatusCode)
		}
	}
}

func TestExtend(t *testing.T) {
	ts, _, s := newTest(t, func(c *Config) {
		c.MaxDevices = 10
		c.Prices = map[string]int64{"fake": 100}
		c.MaxTTL = 10 * time.Minute
	})
	id, alice := newAccount(t, ts, "alice")
	adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/credit", `{"amount":500,"ref":"o"}`, nil)
	_, b := do(t, ts, "POST", "/v1/devices", alice, []byte(`{"platform":"fake","ttl_seconds":120}`))
	var dev Device
	json.Unmarshal(b, &dev)
	resp, b := do(t, ts, "POST", "/v1/devices/"+dev.ID+"/extend", alice, []byte(`{"seconds":120}`))
	var ext Device
	json.Unmarshal(b, &ext)
	if resp.StatusCode != 200 || ext.ExpiresAt.Sub(dev.ExpiresAt) != 2*time.Minute {
		t.Fatalf("extend: %d %s", resp.StatusCode, b)
	}
	if bal := s.cfg.Store.Balance(id); bal != 100 {
		t.Errorf("balance after 2+2 minutes at 100: %d, want 100", bal)
	}
	if resp, _ := do(t, ts, "POST", "/v1/devices/"+dev.ID+"/extend", alice, []byte(`{"seconds":120}`)); resp.StatusCode != http.StatusPaymentRequired {
		t.Errorf("extend without credit: got %d, want 402", resp.StatusCode)
	}
	adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/credit", `{"amount":5000,"ref":"o2"}`, nil)
	if resp, _ := do(t, ts, "POST", "/v1/devices/"+dev.ID+"/extend", alice, []byte(`{"seconds":3600}`)); resp.StatusCode != 400 {
		t.Errorf("extend past the maximum remaining time: got %d, want 400", resp.StatusCode)
	}
	// Destroying early gives back everything unused, extension included.
	do(t, ts, "DELETE", "/v1/devices/"+dev.ID, alice, nil)
	if bal := s.cfg.Store.Balance(id); bal != 5100+300 {
		t.Errorf("balance after early destroy: %d, want 5400 (3 of 4 minutes back)", bal)
	}
}

func TestExpiredDeviceSaysSo(t *testing.T) {
	ts, _, _ := newTest(t, nil)
	dev := create(t, ts, `{"platform":"fake","ttl_seconds":1}`)
	time.Sleep(1100 * time.Millisecond)
	resp, b := do(t, ts, "GET", "/v1/devices/"+dev.ID, token, nil)
	if resp.StatusCode != http.StatusGone || !strings.Contains(string(b), "expired") {
		t.Errorf("an expired device: got %d %s, want 410 and the word expired", resp.StatusCode, b)
	}
}

func TestRetriedCreateDoesNotStartOrChargeTwice(t *testing.T) {
	ts, d, s := newTest(t, func(c *Config) { c.MaxDevices = 10; c.Prices = map[string]int64{"fake": 100} })
	id, alice := newAccount(t, ts, "alice")
	adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/credit", `{"amount":1000,"ref":"o"}`, nil)
	post := func() (int, Device) {
		req, _ := http.NewRequest("POST", ts.URL+"/v1/devices", strings.NewReader(`{"platform":"fake","ttl_seconds":60}`))
		req.Header.Set("Authorization", "Bearer "+alice)
		req.Header.Set("Idempotency-Key", "attempt-1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var dev Device
		json.NewDecoder(resp.Body).Decode(&dev)
		return resp.StatusCode, dev
	}
	c1, d1 := post()
	c2, d2 := post()
	if c1 != 201 || c2 != 200 || d1.ID != d2.ID || d.Alive() != 1 {
		t.Errorf("retry: codes %d %d, ids %s %s, devices %d", c1, c2, d1.ID, d2.ID, d.Alive())
	}
	if bal := s.cfg.Store.Balance(id); bal != 900 {
		t.Errorf("charged twice: balance %d, want 900", bal)
	}
}

func TestDriverPanicDoesNotLeakCapacity(t *testing.T) {
	ts, d, _ := newTest(t, func(c *Config) { c.MaxDevices = 2 })
	d.PanicCreate = true
	for i := 0; i < 3; i++ {
		req, _ := http.NewRequest("POST", ts.URL+"/v1/devices", strings.NewReader(`{"platform":"fake"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		if resp, err := http.DefaultClient.Do(req); err == nil {
			resp.Body.Close()
		}
	}
	d.PanicCreate = false
	if resp, b := do(t, ts, "POST", "/v1/devices", token, []byte(`{"platform":"fake"}`)); resp.StatusCode != 201 {
		t.Errorf("after driver panics the service is stuck full: %d %s", resp.StatusCode, b)
	}
}

func TestOwnLimitIsReportedBeforeGlobalCapacity(t *testing.T) {
	ts, _, _ := newTest(t, func(c *Config) { c.MaxDevices = 2 })
	_, alice := newAccount(t, ts, "alice") // limit 2
	do(t, ts, "POST", "/v1/devices", alice, []byte(`{"platform":"fake"}`))
	do(t, ts, "POST", "/v1/devices", alice, []byte(`{"platform":"fake"}`))
	_, b := do(t, ts, "POST", "/v1/devices", alice, []byte(`{"platform":"fake"}`))
	if !strings.Contains(string(b), "your device limit") {
		t.Errorf("at both limits the caller should hear about their own: %s", b)
	}
}

func TestReadyAndMetrics(t *testing.T) {
	ts, _, _ := newTest(t, nil)
	if resp, _ := do(t, ts, "GET", "/readyz", "", nil); resp.StatusCode != 200 {
		t.Errorf("readyz: %d", resp.StatusCode)
	}
	create(t, ts, `{"platform":"fake"}`)
	if resp, _ := do(t, ts, "GET", "/v1/admin/metrics", token, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("metrics must need the admin token: %d", resp.StatusCode)
	}
	_, b := do(t, ts, "GET", "/v1/admin/metrics", admin, nil)
	if !strings.Contains(string(b), "nulldevice_devices_alive 1") || !strings.Contains(string(b), "nulldevice_creates_total 1") {
		t.Errorf("metrics: %s", b)
	}
}

// Owner decision 2026-12-12: customers are not charged for time the
// service itself was down.
func TestAnOutageIsNotCharged(t *testing.T) {
	ts, _, s := newTest(t, func(c *Config) { c.Prices = map[string]int64{"fake": 100} })
	id, _ := newAccount(t, ts, "alice")
	adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/credit", `{"amount":2000,"ref":"o"}`, nil)
	st := s.cfg.Store
	st.Post(accounts.Entry{Account: id, Kind: "usage", Amount: -1000, Ref: "dev_crashed", Minutes: 10, Price: 100})
	// The server was last seen alive two minutes in, then was down for an hour.
	if err := st.Beat(time.Now().Add(2*time.Minute - time.Second)); err != nil {
		t.Fatal(err)
	}
	s.Reconcile(time.Now().Add(time.Hour))
	if b := st.Balance(id); b != 1000+800 {
		t.Errorf("balance after an outage: %d, want 1800 (charged 2 minutes, not 10)", b)
	}
}

// A record of being alive that is older than the charge (the clock was
// set back, or the crash came before the first record) proves nothing
// about how long the device ran, so it must not turn into a refund.
func TestAnOldAliveRecordDoesNotRefund(t *testing.T) {
	ts, _, s := newTest(t, func(c *Config) { c.Prices = map[string]int64{"fake": 100} })
	id, _ := newAccount(t, ts, "alice")
	adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/credit", `{"amount":2000,"ref":"o"}`, nil)
	st := s.cfg.Store
	st.Beat(time.Now().Add(-time.Hour))
	st.Post(accounts.Entry{Account: id, Kind: "usage", Amount: -1000, Ref: "dev_used_up", Minutes: 10, Price: 100})
	s.Reconcile(time.Now().Add(30 * time.Minute))
	if b := st.Balance(id); b != 1000 {
		t.Errorf("balance: %d, want 1000 (the device used all ten minutes)", b)
	}
}

func TestLeftoverMachinesAreCollected(t *testing.T) {
	_, d, s := newTest(t, nil)
	s.Collect(context.Background())
	if d.Collected != 1 {
		t.Errorf("the driver was asked to collect %d times, want 1", d.Collected)
	}
}

func TestRequestRateIsLimitedPerAccount(t *testing.T) {
	ts, _, _ := newTest(t, func(c *Config) { c.RatePerMinute = 5 })
	other, otherTok := newAccount(t, ts, "bob")
	_ = other
	var last *http.Response
	for i := 0; i < 6; i++ {
		last, _ = do(t, ts, "GET", "/v1/devices", token, nil)
	}
	if last.StatusCode != http.StatusTooManyRequests || last.Header.Get("Retry-After") == "" {
		t.Errorf("sixth request in a burst: got %d, Retry-After %q", last.StatusCode, last.Header.Get("Retry-After"))
	}
	if resp, _ := do(t, ts, "GET", "/v1/devices", otherTok, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("another account was slowed down too: %d", resp.StatusCode)
	}
}

func TestRequestsInFlightAreLimitedPerAccount(t *testing.T) {
	ts, _, _ := newTest(t, func(c *Config) { c.MaxInFlight = 2 })
	_, body := do(t, ts, "POST", "/v1/devices", token, []byte(`{"platform":"fake"}`))
	var dev Device
	json.Unmarshal(body, &dev)
	// Two uploads that never finish hold two requests open.
	var writers []*io.PipeWriter
	for i := 0; i < 2; i++ {
		pr, pw := io.Pipe()
		writers = append(writers, pw)
		req, _ := http.NewRequest("PUT", ts.URL+"/v1/devices/"+dev.ID+"/files?path=/x", pr)
		req.Header.Set("Authorization", "Bearer "+token)
		go func() {
			if resp, err := http.DefaultClient.Do(req); err == nil {
				resp.Body.Close()
			}
		}()
		pw.Write([]byte("start"))
	}
	time.Sleep(100 * time.Millisecond)
	resp, _ := do(t, ts, "GET", "/v1/devices", token, nil)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("third request while two are open: got %d, want 429", resp.StatusCode)
	}
	for _, w := range writers {
		w.Close()
	}
	time.Sleep(100 * time.Millisecond)
	if resp, _ := do(t, ts, "GET", "/v1/devices", token, nil); resp.StatusCode != http.StatusOK {
		t.Errorf("after the uploads ended: got %d", resp.StatusCode)
	}
}

// A refund that could not be written before a crash is paid exactly after
// the restart, not estimated from the restart time.
func TestOwedRefundsSurviveARestart(t *testing.T) {
	ts, _, s := newTest(t, func(c *Config) { c.Prices = map[string]int64{"fake": 100} })
	id, _ := newAccount(t, ts, "alice")
	adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/credit", `{"amount":2000,"ref":"o"}`, nil)
	st := s.cfg.Store
	st.Post(accounts.Entry{Account: id, Kind: "usage", Amount: -1000, Ref: "dev_x", Minutes: 10, Price: 100})
	if err := st.SaveOwed([]accounts.Entry{{Account: id, Ref: "dev_x", Amount: 800, Note: "unused minutes"}}); err != nil {
		t.Fatal(err)
	}
	s.Reconcile(time.Now().Add(9 * time.Minute)) // by the clock only one minute would come back
	if b := st.Balance(id); b != 1800 {
		t.Errorf("balance: %d, want 1800 (the 800 that was owed)", b)
	}
	if left := st.LoadOwed(); len(left) != 0 {
		t.Errorf("paid refunds are still recorded as owed: %v", left)
	}
}

// A stolen token or a runaway agent cannot spend without limit: each
// account has a cap on what it may spend in 24 hours.
func TestDailySpendIsCappedPerAccount(t *testing.T) {
	ts, _, _ := newTest(t, func(c *Config) {
		c.Prices = map[string]int64{"fake": 100}
		c.MaxSpendPerDay = 250
	})
	id, tok := newAccount(t, ts, "alice")
	adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/credit", `{"amount":100000,"ref":"o"}`, nil)
	resp, body := do(t, ts, "POST", "/v1/devices", tok, []byte(`{"platform":"fake","ttl_seconds":120}`))
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("first device: %d %s", resp.StatusCode, body)
	}
	var dev Device
	json.Unmarshal(body, &dev)
	resp, body = do(t, ts, "POST", "/v1/devices", tok, []byte(`{"platform":"fake","ttl_seconds":60}`))
	if resp.StatusCode != http.StatusTooManyRequests || !strings.Contains(string(body), "daily") {
		t.Errorf("second device (200 + 100 > 250): got %d %s", resp.StatusCode, body)
	}
	resp, _ = do(t, ts, "POST", "/v1/devices/"+dev.ID+"/extend", tok, []byte(`{"seconds":600}`))
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("extending past the cap: got %d", resp.StatusCode)
	}
	// What comes back as a refund does not count as spent.
	do(t, ts, "DELETE", "/v1/devices/"+dev.ID, tok, nil)
	if resp, body := do(t, ts, "POST", "/v1/devices", tok, []byte(`{"platform":"fake","ttl_seconds":60}`)); resp.StatusCode != http.StatusCreated {
		t.Errorf("after the refund there is room again: got %d %s", resp.StatusCode, body)
	}
}

// A caller that gives up while the device is starting must not be left
// paying for a device it never heard of.
func TestACancelledCreateIsNotBilled(t *testing.T) {
	ts, d, s := newTest(t, func(c *Config) { c.Prices = map[string]int64{"fake": 100} })
	id, tok := newAccount(t, ts, "alice")
	adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/credit", `{"amount":1000,"ref":"o"}`, nil)
	d.CreateDelay = 300 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "POST", ts.URL+"/v1/devices", strings.NewReader(`{"platform":"fake","ttl_seconds":120}`))
	req.Header.Set("Authorization", "Bearer "+tok)
	if _, err := http.DefaultClient.Do(req); err == nil {
		t.Fatal("the request should have timed out")
	}
	time.Sleep(600 * time.Millisecond)
	if d.Alive() != 0 || s.cfg.Store.Balance(id) != 1000 {
		t.Errorf("after a cancelled create: %d device(s) alive, balance %d (want 0 and 1000)", d.Alive(), s.cfg.Store.Balance(id))
	}
}

func TestAccountUsage(t *testing.T) {
	ts, _, _ := newTest(t, func(c *Config) {
		c.Prices = map[string]int64{"fake": 100}
		c.MaxSpendPerDay = 5000
	})
	id, tok := newAccount(t, ts, "alice")
	adminDo(t, ts, "POST", "/v1/admin/accounts/"+id+"/credit", `{"amount":1000,"ref":"o"}`, nil)
	_, body := do(t, ts, "POST", "/v1/devices", tok, []byte(`{"platform":"fake","ttl_seconds":180}`))
	var dev Device
	json.Unmarshal(body, &dev)
	do(t, ts, "DELETE", "/v1/devices/"+dev.ID, tok, nil)
	resp, body := do(t, ts, "GET", "/v1/account/usage?limit=2", tok, nil)
	var u struct {
		Balance      int64 `json:"balance"`
		SpentLastDay int64 `json:"spent_last_24h"`
		DailyLimit   int64 `json:"daily_limit"`
		Entries      []struct {
			Kind    string `json:"kind"`
			Amount  int64  `json:"amount"`
			Ref     string `json:"ref"`
			Account string `json:"account"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(body, &u); err != nil || resp.StatusCode != 200 {
		t.Fatalf("usage: %d %s", resp.StatusCode, body)
	}
	// 3 minutes paid, 2 unused minutes back.
	if u.Balance != 900 || u.SpentLastDay != 100 || u.DailyLimit != 5000 {
		t.Errorf("totals: %+v", u)
	}
	if len(u.Entries) != 2 || u.Entries[0].Kind != "refund" || u.Entries[1].Kind != "usage" || u.Entries[0].Account != "" {
		t.Errorf("entries (newest first, limited to 2, no account id): %+v", u.Entries)
	}
	if resp, _ := do(t, ts, "GET", "/v1/account/usage", token, nil); resp.StatusCode != 200 {
		t.Errorf("another account's usage call: %d", resp.StatusCode)
	}
}

// The written description of the API must name every route the server
// has, so it cannot fall behind unnoticed.
func TestOpenAPINamesEveryRoute(t *testing.T) {
	spec, err := os.ReadFile("../../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	src, _ := os.ReadFile("server.go")
	for _, m := range regexp.MustCompile(`mux\.HandleFunc\("([A-Z]+) ([^"]+)"`).FindAllStringSubmatch(string(src), -1) {
		method, path := strings.ToLower(m[1]), m[2]
		at := strings.Index(string(spec), "\n  "+path+":\n")
		if at < 0 {
			t.Errorf("openapi.yaml lacks the path %s", path)
			continue
		}
		rest := string(spec)[at+1:]
		if next := regexp.MustCompile(`\n  /`).FindStringIndex(rest[1:]); next != nil {
			rest = rest[:next[0]+1]
		}
		if !strings.Contains(rest, "\n    "+method+":") {
			t.Errorf("openapi.yaml lacks %s %s", m[1], path)
		}
	}
}

// Every error carries a short code that does not change when the wording
// does, so an agent can decide what to do without reading prose.
func TestErrorsCarryStableCodes(t *testing.T) {
	ts, _, _ := newTest(t, func(c *Config) {
		c.Prices = map[string]int64{"fake": 100}
		c.RatePerMinute = 1000
	})
	_, poor := newAccount(t, ts, "poor")
	code := func(resp *http.Response, body []byte) string {
		var e struct {
			Error, Code string
		}
		json.Unmarshal(body, &e)
		if e.Error == "" {
			t.Errorf("status %d has no error text: %s", resp.StatusCode, body)
		}
		return e.Code
	}
	cases := []struct {
		method, path, tok, body, want string
	}{
		{"GET", "/v1/devices", "wrong-token-wrong-token-wrong", "", "unauthorized"},
		{"GET", "/v1/devices/dev_nope", token, "", "not_found"},
		{"POST", "/v1/devices", token, `{"platform":"nope"}`, "invalid_request"},
		{"POST", "/v1/devices", poor, `{"platform":"fake"}`, "insufficient_credit"},
	}
	for _, c := range cases {
		if got := code(do(t, ts, c.method, c.path, c.tok, []byte(c.body))); got != c.want {
			t.Errorf("%s %s: code %q, want %q", c.method, c.path, got, c.want)
		}
	}
	// The account "poor" may hold two devices; the default one three.
	ts2, _, _ := newTest(t, func(c *Config) { c.MaxDevices = 1 })
	do(t, ts2, "POST", "/v1/devices", token, []byte(`{"platform":"fake"}`))
	if got := code(do(t, ts2, "POST", "/v1/devices", token, []byte(`{"platform":"fake"}`))); got != "device_limit" {
		t.Errorf("over the device limit: code %q", got)
	}
	ts3, _, _ := newTest(t, func(c *Config) { c.RatePerMinute = 1 })
	do(t, ts3, "GET", "/v1/devices", token, nil)
	if got := code(do(t, ts3, "GET", "/v1/devices", token, nil)); got != "rate_limited" {
		t.Errorf("over the request rate: code %q", got)
	}
}

func TestWindowsPathsAreAccepted(t *testing.T) {
	ts, _, _ := newTest(t, nil)
	_, body := do(t, ts, "POST", "/v1/devices", token, []byte(`{"platform":"fake"}`))
	var dev Device
	json.Unmarshal(body, &dev)
	for p, want := range map[string]int{
		`C:\Users\Administrator\out.txt`: http.StatusNoContent,
		`C:/work/out.txt`:                http.StatusNoContent,
		`C:\work\..\secret.txt`:          http.StatusBadRequest,
		`C:relative.txt`:                 http.StatusBadRequest,
		`\\server\share\x`:               http.StatusBadRequest,
	} {
		resp, _ := do(t, ts, "PUT", "/v1/devices/"+dev.ID+"/files?path="+url.QueryEscape(p), token, []byte("x"))
		if resp.StatusCode != want {
			t.Errorf("path %q: got %d, want %d", p, resp.StatusCode, want)
		}
	}
}

func TestWindowsWorkingDirectoryIsAccepted(t *testing.T) {
	ts, d, _ := newTest(t, nil)
	_, body := do(t, ts, "POST", "/v1/devices", token, []byte(`{"platform":"fake"}`))
	var dev Device
	json.Unmarshal(body, &dev)
	resp, body := do(t, ts, "POST", "/v1/devices/"+dev.ID+"/exec", token, []byte(`{"command":["cmd","/c","dir"],"cwd":"C:\\work"}`))
	if resp.StatusCode != http.StatusOK || d.LastExec.Dir != `C:\work` {
		t.Errorf("exec with a Windows cwd: %d %s (driver saw %q)", resp.StatusCode, body, d.LastExec.Dir)
	}
	if resp, _ := do(t, ts, "POST", "/v1/devices/"+dev.ID+"/exec", token, []byte(`{"command":["x"],"cwd":"relative"}`)); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("a relative cwd: got %d", resp.StatusCode)
	}
}
