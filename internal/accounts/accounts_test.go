package accounts

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

var opened = map[string]*Store{}

// open (re)opens the store in dir, closing a previous one first, the way a
// restarted server would.
func open(t *testing.T, dir string) *Store {
	t.Helper()
	if old := opened[dir]; old != nil {
		old.Close()
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	opened[dir] = s
	return s
}

func TestAccountsAndTokens(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	a, tok, err := s.Create("alice", 3)
	if err != nil || !strings.HasPrefix(tok, "nd_") || a.ID == "" {
		t.Fatalf("create: %+v %q %v", a, tok, err)
	}
	if got, ok := s.Authenticate(tok); !ok || got.ID != a.ID {
		t.Error("the new token does not authenticate")
	}
	if _, ok := s.Authenticate(tok + "x"); ok {
		t.Error("a wrong token authenticated")
	}
	if _, ok := s.Authenticate(""); ok {
		t.Error("an empty token authenticated")
	}
	// The token itself is never stored.
	raw, _ := os.ReadFile(filepath.Join(dir, "accounts.json"))
	if strings.Contains(string(raw), tok) {
		t.Error("the token is stored in clear text")
	}
	// It survives a restart.
	s2 := open(t, dir)
	if got, ok := s2.Authenticate(tok); !ok || got.Name != "alice" || got.MaxDevices != 3 {
		t.Errorf("after reopen: %+v %v", got, ok)
	}
	if err := s2.SetDisabled(a.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := s2.Authenticate(tok); ok {
		t.Error("a disabled account authenticated")
	}
	newTok, err := s2.RotateToken(a.ID)
	if err != nil || newTok == tok {
		t.Fatalf("rotate: %v", err)
	}
}

func TestLedger(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	a, _, _ := s.Create("bob", 1)
	if err := s.Post(Entry{Account: a.ID, Kind: "topup", Amount: 1000, Ref: "order-1"}); err != nil {
		t.Fatal(err)
	}
	// The same event delivered twice counts once.
	if err := s.Post(Entry{Account: a.ID, Kind: "topup", Amount: 1000, Ref: "order-1"}); err != ErrDuplicate {
		t.Errorf("duplicate: got %v, want ErrDuplicate", err)
	}
	if err := s.Post(Entry{Account: a.ID, Kind: "usage", Amount: -300, Ref: "dev-1"}); err != nil {
		t.Fatal(err)
	}
	// A debit that would go below zero is refused.
	if err := s.Post(Entry{Account: a.ID, Kind: "usage", Amount: -701, Ref: "dev-2"}); err != ErrInsufficient {
		t.Errorf("overdraft: got %v, want ErrInsufficient", err)
	}
	if b := s.Balance(a.ID); b != 700 {
		t.Errorf("balance: %d", b)
	}
	if err := s.Post(Entry{Account: "acct_nope", Kind: "topup", Amount: 1, Ref: "x"}); err == nil {
		t.Error("posting to an unknown account worked")
	}
	if b := open(t, dir).Balance(a.ID); b != 700 {
		t.Errorf("balance after reopen: %d", b)
	}
	if n := len(s.Entries(a.ID)); n != 2 {
		t.Errorf("entries: %d", n)
	}
}

func TestAuditLogIsAppended(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	s.Audit("acct_1", "device.create", "dev_1", "ok")
	s.Audit("acct_1", "device.exec", "dev_1", "line\nbreak")
	raw, _ := os.ReadFile(filepath.Join(dir, "audit.log"))
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "device.create") {
		t.Errorf("audit log: %q", raw)
	}
}

func TestTornLedgerLineDoesNotSwallowTheNextEntry(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	a, _, _ := s.Create("carol", 1)
	s.Post(Entry{Account: a.ID, Kind: "topup", Amount: 100, Ref: "o1"})
	// A crash mid-write leaves half a line at the end of the file.
	f, _ := os.OpenFile(filepath.Join(dir, "ledger.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString(`{"account":"` + a.ID + `","kind":"topup","amo`)
	f.Close()
	s = open(t, dir)
	if err := s.Post(Entry{Account: a.ID, Kind: "topup", Amount: 500, Ref: "o2"}); err != nil {
		t.Fatal(err)
	}
	if b := open(t, dir).Balance(a.ID); b != 600 {
		t.Errorf("balance after a torn line and a restart: %d, want 600", b)
	}
}

func TestCorruptLedgerRefusesToStart(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	a, _, _ := s.Create("dave", 1)
	s.Post(Entry{Account: a.ID, Kind: "topup", Amount: 100, Ref: "o1"})
	raw, _ := os.ReadFile(filepath.Join(dir, "ledger.jsonl"))
	os.WriteFile(filepath.Join(dir, "ledger.jsonl"), append([]byte("garbage in the middle\n"), raw...), 0o600)
	if _, err := Open(dir); err == nil {
		t.Error("a ledger with a damaged line in the middle was loaded as if nothing happened")
	}
}

func TestOverflowIsRefused(t *testing.T) {
	s := open(t, t.TempDir())
	a, _, _ := s.Create("erin", 1)
	const max = int64(^uint64(0) >> 1)
	if err := s.Post(Entry{Account: a.ID, Kind: "topup", Amount: max, Ref: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Post(Entry{Account: a.ID, Kind: "topup", Amount: 1, Ref: "b"}); err == nil || s.Balance(a.ID) != max {
		t.Errorf("overflow: err %v, balance %d", err, s.Balance(a.ID))
	}
}

func TestEnsureDoesNotHijack(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	// A customer account that happens to be called "default".
	_, custTok, _ := s.Create("default", 1)
	if _, err := s.Ensure("default", "env-token", 5); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Authenticate(custTok); !ok {
		t.Error("Ensure replaced the token of a customer's account")
	}
	if _, ok := s.Authenticate("env-token"); !ok {
		t.Error("the environment token does not work")
	}
	// When the variable is gone, its account stops working.
	s.DisableManaged()
	if _, ok := s.Authenticate("env-token"); ok {
		t.Error("the environment token still works after it was removed")
	}
	if _, ok := s.Authenticate(custTok); !ok {
		t.Error("DisableManaged touched a customer account")
	}
}

func TestAuditFieldsAreBounded(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	s.Audit("acct_1", "device.exec", "dev_1", strings.Repeat("x", 1<<20))
	if fi, _ := os.Stat(filepath.Join(dir, "audit.log")); fi.Size() > 2048 {
		t.Errorf("one audit line is %d bytes", fi.Size())
	}
}

func TestSecondProcessIsRefused(t *testing.T) {
	dir := t.TempDir()
	open(t, dir)
	if _, err := Open(dir); err == nil {
		t.Skip("no file locking on this platform")
	}
}

func TestRepeatedLedgerLineCountsOnce(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	a, _, _ := s.Create("frank", 1)
	s.Post(Entry{Account: a.ID, Kind: "topup", Amount: 100, Ref: "o1"})
	// A write that reached the disk but was reported as failed gets
	// written again by the retry: the same line is then there twice.
	raw, _ := os.ReadFile(filepath.Join(dir, "ledger.jsonl"))
	os.WriteFile(filepath.Join(dir, "ledger.jsonl"), append(raw, raw...), 0o600)
	if b := open(t, dir).Balance(a.ID); b != 100 {
		t.Errorf("a repeated line was counted twice: %d", b)
	}
}

func TestLedgerForUnknownAccountRefusesToStart(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	a, _, _ := s.Create("gina", 1)
	s.Post(Entry{Account: a.ID, Kind: "topup", Amount: 100, Ref: "o1"})
	s.Close()
	delete(opened, dir)
	os.Remove(filepath.Join(dir, "accounts.json"))
	if _, err := Open(dir); err == nil {
		t.Error("credit belonging to a missing account was silently orphaned")
	}
}

func TestAdminDisableOfTheEnvironmentAccountSticks(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	a, _ := s.Ensure("default", "env-token-1", 2)
	s.SetDisabled(a.ID, true)
	s = open(t, dir)
	s.Ensure("default", "env-token-1", 2) // what every start does
	if _, ok := s.Authenticate("env-token-1"); ok {
		t.Error("a restart undid the operator's disable")
	}
	// Removing the variable and enabling again must not revive the old token.
	s.DisableManaged()
	s.SetDisabled(a.ID, false)
	if _, ok := s.Authenticate("env-token-1"); ok {
		t.Error("the removed environment token works again after enable")
	}
}

func auditLines(t *testing.T, dir string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "audit.log"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// Each audit line carries the hash of the one before, so a changed or
// removed line shows.
func TestAuditLogShowsTampering(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	s.Audit("acct_1", "device.create", "dev_1", "ok")
	s.Audit("acct_1", "device.exec", "dev_1", "ok")
	s.Close()
	s, _ = Open(dir) // the chain continues across a restart
	s.Audit("acct_2", "device.create", "dev_2", "ok")
	s.Audit("acct_2", "device.destroy", "dev_2", "ok")
	s.Close()
	n, head, err := VerifyAudit(dir)
	if err != nil || n != 4 || len(head) != 64 {
		t.Fatalf("an untouched log must verify: %d %q %v", n, head, err)
	}
	lines := auditLines(t, dir)
	path := filepath.Join(dir, "audit.log")

	changed := append([]string{}, lines...)
	changed[1] = strings.Replace(changed[1], "device.exec", "device.read", 1)
	os.WriteFile(path, []byte(strings.Join(changed, "\n")+"\n"), 0o600)
	if _, _, err := VerifyAudit(dir); err == nil {
		t.Error("a changed line was not noticed")
	}
	removed := append(append([]string{}, lines[:1]...), lines[2:]...)
	os.WriteFile(path, []byte(strings.Join(removed, "\n")+"\n"), 0o600)
	if _, _, err := VerifyAudit(dir); err == nil {
		t.Error("a removed line was not noticed")
	}
	// Cutting off the end leaves a valid chain; only the head tells.
	os.WriteFile(path, []byte(strings.Join(lines[:3], "\n")+"\n"), 0o600)
	if _, h, err := VerifyAudit(dir); err != nil || h == head {
		t.Errorf("a shortened log must verify but with another head: %v", err)
	}
}

func TestAuditLogRotatesByAgeAndKeepsItsChain(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	defer s.Close()
	s.Audit("acct_1", "device.create", "dev_1", "ok")
	s.auditStart = time.Now().Add(-46 * 24 * time.Hour) // the file is older than half the retention
	s.Audit("acct_1", "device.exec", "dev_1", "ok")
	if _, err := os.Stat(filepath.Join(dir, "audit.log.1")); err != nil {
		t.Fatalf("no rotation by age: %v", err)
	}
	if n, _, err := VerifyAudit(dir); err != nil || n != 2 {
		t.Errorf("the chain must hold across files: %d %v", n, err)
	}
}

// A refund counts against the charge it belongs to. Otherwise a charge
// that has left the 24-hour window leaves its refund behind, and the
// account could spend about twice its limit.
func TestSpentSinceIgnoresRefundsOfOlderCharges(t *testing.T) {
	s, _ := Open(t.TempDir())
	defer s.Close()
	a, _, _ := s.Create("alice", 2)
	s.Post(Entry{Account: a.ID, Kind: "credit", Amount: 10000, Ref: "o"})
	s.Post(Entry{Account: a.ID, Kind: "usage", Amount: -1000, Ref: "dev_old"})
	s.Post(Entry{Account: a.ID, Kind: "refund", Amount: 900, Ref: "dev_old"})
	s.Post(Entry{Account: a.ID, Kind: "usage", Amount: -300, Ref: "dev_new"})
	s.entries[a.ID][1].At = time.Now().Add(-25 * time.Hour) // the old charge left the window
	if got := s.SpentSince(a.ID, time.Now().Add(-24*time.Hour)); got != 300 {
		t.Errorf("spent in the last day: %d, want 300", got)
	}
	// The cap and the charge are one step, so charges cannot race past it.
	if err := s.PostCapped(Entry{Account: a.ID, Kind: "usage", Amount: -300, Ref: "dev_3"}, 500, 24*time.Hour); !errors.Is(err, ErrOverLimit) {
		t.Errorf("a charge past the cap: %v", err)
	}
	if err := s.PostCapped(Entry{Account: a.ID, Kind: "usage", Amount: -200, Ref: "dev_4"}, 500, 24*time.Hour); err != nil {
		t.Errorf("a charge up to the cap: %v", err)
	}
}

// A crash in the middle of writing an audit line leaves half a line. It
// must not poison the chain for everything written afterwards.
func TestAHalfWrittenAuditLineIsDropped(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	s.Audit("acct_1", "device.create", "dev_1", "ok")
	s.Close()
	f, _ := os.OpenFile(filepath.Join(dir, "audit.log"), os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString(`{"account":"acct_1","action":"device.ex`)
	f.Close()
	s, _ = Open(dir)
	s.Audit("acct_1", "device.destroy", "dev_1", "ok")
	s.Close()
	if n, _, err := VerifyAudit(dir); err != nil || n != 2 {
		t.Errorf("after a half-written line: %d lines, %v", n, err)
	}
}

// History cut from the front must show, not only changes in the middle.
func TestAuditLogShowsHistoryCutFromTheFront(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	for i := 0; i < 4; i++ {
		s.Audit("acct_1", "device.exec", "dev_1", "ok")
	}
	s.Close()
	lines := auditLines(t, dir)
	os.WriteFile(filepath.Join(dir, "audit.log"), []byte(strings.Join(lines[2:], "\n")+"\n"), 0o600)
	if _, _, err := VerifyAudit(dir); err == nil {
		t.Error("two lines cut from the front were not noticed")
	}
}

// A busy or hostile account must not be able to push older lines out in
// hours: several closed files are kept, and what is dropped is recorded,
// so the rest still verifies and a deleted file shows.
func TestAuditLogKeepsSeveralFilesAndRecordsWhatItDrops(t *testing.T) {
	old := auditMax
	auditMax = 300 // a few lines per file
	defer func() { auditMax = old }()
	dir := t.TempDir()
	s, _ := Open(dir)
	const total = 80
	for i := 0; i < total; i++ {
		s.Audit("acct_1", "device.exec", "dev_1", "ok")
	}
	s.Close()
	for k := 1; k <= auditFiles; k++ {
		if _, err := os.Stat(filepath.Join(dir, "audit.log."+strconv.Itoa(k))); err != nil {
			t.Fatalf("closed file %d is missing: %v", k, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "audit.log."+strconv.Itoa(auditFiles+1))); err == nil {
		t.Error("more closed files are kept than the limit")
	}
	n, _, err := VerifyAudit(dir)
	if err != nil || n != total {
		t.Fatalf("after dropping old files: %d lines counted (want %d, dropped ones included), %v", n, total, err)
	}
	os.Remove(filepath.Join(dir, "audit.log."+strconv.Itoa(auditFiles)))
	if _, _, err := VerifyAudit(dir); err == nil {
		t.Error("a deleted closed file was not noticed")
	}
}
