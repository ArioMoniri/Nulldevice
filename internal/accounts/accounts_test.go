package accounts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func open(t *testing.T, dir string) *Store {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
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
