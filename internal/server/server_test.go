package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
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
