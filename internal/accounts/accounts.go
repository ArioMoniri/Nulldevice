// Package accounts keeps who may use the service and what they have paid
// and spent: accounts with hashed tokens, an append-only ledger, and an
// append-only audit log. Everything lives in plain files in one directory,
// so a self-hoster needs no database.
package accounts

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

var (
	ErrDuplicate    = errors.New("this entry was already recorded")
	ErrInsufficient = errors.New("insufficient balance")
	ErrNoAccount    = errors.New("no such account")
)

// Account is one customer. Amounts everywhere are in credit units; what a
// unit is worth is the operator's choice (the hosted service uses
// thousandths of a US cent).
type Account struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	TokenHash  string    `json:"token_hash"`
	MaxDevices int       `json:"max_devices"`
	Disabled   bool      `json:"disabled,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// Entry is one line of the ledger. Positive amounts add credit. Kind and
// Ref together identify an event, so recording it twice is refused.
type Entry struct {
	Account string    `json:"account"`
	Kind    string    `json:"kind"`
	Amount  int64     `json:"amount"`
	Ref     string    `json:"ref"`
	Note    string    `json:"note,omitempty"`
	At      time.Time `json:"at"`
}

type Store struct {
	dir      string
	mu       sync.Mutex
	accounts map[string]*Account
	balance  map[string]int64
	entries  map[string][]Entry
	seen     map[string]bool // account|kind|ref
	ledger   *os.File
	audit    *os.File
}

// Open loads (or starts) a store in dir.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, accounts: map[string]*Account{}, balance: map[string]int64{}, entries: map[string][]Entry{}, seen: map[string]bool{}}
	if b, err := os.ReadFile(filepath.Join(dir, "accounts.json")); err == nil {
		var list []*Account
		if err := json.Unmarshal(b, &list); err != nil {
			return nil, fmt.Errorf("accounts.json: %w", err)
		}
		for _, a := range list {
			s.accounts[a.ID] = a
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	lp := filepath.Join(dir, "ledger.jsonl")
	if f, err := os.Open(lp); err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
		for sc.Scan() {
			var e Entry
			if json.Unmarshal(sc.Bytes(), &e) != nil {
				continue // a torn last line after a crash
			}
			s.apply(e)
		}
		f.Close()
	}
	var err error
	if s.ledger, err = os.OpenFile(lp, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err != nil {
		return nil, err
	}
	if s.audit, err = os.OpenFile(filepath.Join(dir, "audit.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) apply(e Entry) {
	s.balance[e.Account] += e.Amount
	s.entries[e.Account] = append(s.entries[e.Account], e)
	s.seen[e.Account+"|"+e.Kind+"|"+e.Ref] = true
}

func hash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func random(prefix string, n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return prefix + hex.EncodeToString(b)
}

func (s *Store) save() error {
	list := make([]*Account, 0, len(s.accounts))
	for _, a := range s.accounts {
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.Before(list[j].CreatedAt) })
	b, _ := json.MarshalIndent(list, "", "  ")
	tmp := filepath.Join(s.dir, "accounts.json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "accounts.json"))
}

// Create adds an account and returns its token. The token is shown once;
// only its hash is kept.
func (s *Store) Create(name string, maxDevices int) (Account, string, error) {
	if name == "" || len(name) > 100 {
		return Account{}, "", errors.New("name must be 1 to 100 characters")
	}
	if maxDevices <= 0 {
		return Account{}, "", errors.New("max_devices must be positive")
	}
	token := random("nd_", 24)
	a := &Account{ID: random("acct_", 8), Name: name, TokenHash: hash(token), MaxDevices: maxDevices, CreatedAt: time.Now().UTC()}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts[a.ID] = a
	if err := s.save(); err != nil {
		delete(s.accounts, a.ID)
		return Account{}, "", err
	}
	return *a, token, nil
}

// Ensure makes sure an account with this fixed token exists. It is how a
// single-user installation gets its one account from an environment
// variable.
func (s *Store) Ensure(name, token string, maxDevices int) (Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := hash(token)
	for _, a := range s.accounts {
		if a.Name == name {
			a.TokenHash, a.MaxDevices, a.Disabled = h, maxDevices, false
			return *a, s.save()
		}
	}
	a := &Account{ID: random("acct_", 8), Name: name, TokenHash: h, MaxDevices: maxDevices, CreatedAt: time.Now().UTC()}
	s.accounts[a.ID] = a
	return *a, s.save()
}

// Authenticate finds the enabled account a token belongs to.
func (s *Store) Authenticate(token string) (Account, bool) {
	if token == "" {
		return Account{}, false
	}
	h := []byte(hash(token))
	s.mu.Lock()
	defer s.mu.Unlock()
	var found *Account
	for _, a := range s.accounts { // every account is compared, so timing tells nothing
		if subtle.ConstantTimeCompare(h, []byte(a.TokenHash)) == 1 {
			found = a
		}
	}
	if found == nil || found.Disabled {
		return Account{}, false
	}
	return *found, true
}

func (s *Store) Get(id string) (Account, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[id]
	if !ok {
		return Account{}, false
	}
	return *a, true
}

func (s *Store) List() []Account {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Account, 0, len(s.accounts))
	for _, a := range s.accounts {
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (s *Store) SetDisabled(id string, disabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[id]
	if !ok {
		return ErrNoAccount
	}
	a.Disabled = disabled
	return s.save()
}

// RotateToken replaces an account's token and returns the new one.
func (s *Store) RotateToken(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.accounts[id]
	if !ok {
		return "", ErrNoAccount
	}
	token := random("nd_", 24)
	a.TokenHash = hash(token)
	return token, s.save()
}

// Post records a ledger entry. It refuses a repeat of the same kind and
// ref, and a debit that would take the balance below zero. The entry is on
// disk before Post returns.
func (s *Store) Post(e Entry) error {
	if e.Kind == "" || e.Ref == "" {
		return errors.New("kind and ref are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.accounts[e.Account]; !ok {
		return ErrNoAccount
	}
	if s.seen[e.Account+"|"+e.Kind+"|"+e.Ref] {
		return ErrDuplicate
	}
	if e.Amount < 0 && s.balance[e.Account]+e.Amount < 0 {
		return ErrInsufficient
	}
	e.At = time.Now().UTC()
	b, _ := json.Marshal(e)
	if _, err := s.ledger.Write(append(b, '\n')); err != nil {
		return err
	}
	if err := s.ledger.Sync(); err != nil {
		return err
	}
	s.apply(e)
	return nil
}

func (s *Store) Balance(id string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.balance[id]
}

func (s *Store) Entries(id string) []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Entry(nil), s.entries[id]...)
}

// Audit appends one line saying who did what to which device. Values are
// JSON-encoded, so nothing a caller sends can forge a line.
func (s *Store) Audit(account, action, device, result string) {
	b, _ := json.Marshal(map[string]string{"at": time.Now().UTC().Format(time.RFC3339), "account": account, "action": action, "device": device, "result": result})
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audit.Write(append(b, '\n'))
}
