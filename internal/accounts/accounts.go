// Package accounts keeps who may use the service and what they have paid
// and spent: accounts with hashed tokens, an append-only ledger, and an
// append-only audit log. Everything lives in plain files in one directory,
// so a self-hoster needs no database.
package accounts

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

var (
	ErrDuplicate    = errors.New("this entry was already recorded")
	ErrInsufficient = errors.New("insufficient balance")
	ErrNoAccount    = errors.New("no such account")
	ErrOverLimit    = errors.New("the spending limit for this period is reached")
)

// Account is one customer. Amounts everywhere are in credit units; what a
// unit is worth is the operator's choice (the hosted service uses
// thousandths of a US cent).
type Account struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	TokenHash  string `json:"token_hash"`
	MaxDevices int    `json:"max_devices"`
	Disabled   bool   `json:"disabled,omitempty"`
	// Managed marks the one account whose token comes from the server's
	// environment. Only such an account is ever changed by Ensure.
	Managed   bool      `json:"managed,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Entry is one line of the ledger. Positive amounts add credit. Kind and
// Ref together identify an event, so recording it twice is refused.
type Entry struct {
	Account string `json:"account"`
	Kind    string `json:"kind"`
	Amount  int64  `json:"amount"`
	Ref     string `json:"ref"`
	Note    string `json:"note,omitempty"`
	// For usage entries: what was paid for, so that a restart can work
	// out what to give back for devices that died with the server.
	Minutes int64     `json:"minutes,omitempty"`
	Price   int64     `json:"price,omitempty"`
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
	// auditPrev is the hash of the last audit line; auditStart is when
	// the current audit file got its first line.
	auditPrev  string
	auditStart time.Time
	lock       *os.File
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
	// One server per data directory: two would each keep their own idea
	// of the balances.
	var err error
	if s.lock, err = os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600); err != nil {
		return nil, err
	}
	if err := lockFile(s.lock); err != nil {
		s.lock.Close()
		return nil, fmt.Errorf("the data directory %s is in use by another server: %w", dir, err)
	}
	lp := filepath.Join(dir, "ledger.jsonl")
	if raw, err := os.ReadFile(lp); err == nil {
		// A crash can leave half a line at the end. Cut it off, so the
		// next entry does not get glued to it. Damage anywhere else is
		// not something to guess about.
		if cut := bytes.LastIndexByte(raw, '\n') + 1; cut != len(raw) {
			if err := os.Truncate(lp, int64(cut)); err != nil {
				return nil, err
			}
			raw = raw[:cut]
		}
		for n, line := range bytes.Split(raw, []byte("\n")) {
			if len(line) == 0 {
				continue
			}
			var e Entry
			if err := json.Unmarshal(line, &e); err != nil {
				return nil, fmt.Errorf("ledger.jsonl line %d is damaged; refusing to start with a wrong balance", n+1)
			}
			if _, ok := s.accounts[e.Account]; !ok {
				return nil, fmt.Errorf("ledger.jsonl line %d belongs to account %s, which is not in accounts.json; restore accounts.json rather than lose that credit", n+1, e.Account)
			}
			if s.seen[e.Account+"|"+e.Kind+"|"+e.Ref] {
				continue // the same entry written twice counts once
			}
			s.apply(e)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if s.ledger, err = os.OpenFile(lp, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err != nil {
		return nil, err
	}
	if s.audit, err = os.OpenFile(filepath.Join(dir, "audit.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err != nil {
		return nil, err
	}
	// A crash can leave half a line at the end. Cut it off, as for the
	// ledger, or every later line would be glued to it.
	if b, err := os.ReadFile(filepath.Join(dir, "audit.log")); err == nil && len(b) > 0 && b[len(b)-1] != '\n' {
		if err := s.audit.Truncate(int64(bytes.LastIndexByte(b, '\n') + 1)); err != nil {
			return nil, err
		}
	}
	// Continue the chain where the last run stopped.
	for _, path := range auditPaths(dir) {
		lines := auditFile(path)
		if len(lines) == 0 {
			continue
		}
		s.auditPrev = lineHash(lines[len(lines)-1])
		if filepath.Base(path) == "audit.log" {
			var first struct {
				At time.Time `json:"at"`
			}
			json.Unmarshal(lines[0], &first)
			s.auditStart = first.At
		}
	}
	if s.auditPrev == "" {
		s.auditPrev = readAuditBase(dir).Head // everything on disk was dropped
	}
	return s, nil
}

// Close releases the files and the lock on the directory.
func (s *Store) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ledger.Close()
	s.audit.Close()
	s.lock.Close()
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
	// Write, flush to disk, then swap in: a power cut leaves either the
	// old file or the new one, never an empty one.
	tmp := filepath.Join(s.dir, "accounts.json.tmp")
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(tmp, filepath.Join(s.dir, "accounts.json")); err != nil {
		return err
	}
	if d, err := os.Open(s.dir); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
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

// Ensure makes sure the account whose token comes from the server's
// environment exists and has that token. It only ever touches an account
// it created itself; a customer's account with the same name is left
// alone.
func (s *Store) Ensure(name, token string, maxDevices int) (Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := hash(token)
	for _, a := range s.accounts {
		if a.Managed {
			// An account switched off because the variable was removed has
			// no token; setting the variable again switches it back on. A
			// disable by the operator is left alone.
			if a.TokenHash == "" {
				a.Disabled = false
			}
			a.Name, a.TokenHash, a.MaxDevices = name, h, maxDevices
			return *a, s.save()
		}
	}
	a := &Account{ID: random("acct_", 8), Name: name, TokenHash: h, MaxDevices: maxDevices, Managed: true, CreatedAt: time.Now().UTC()}
	s.accounts[a.ID] = a
	return *a, s.save()
}

// DisableManaged turns off the environment's account. The server calls it
// when the token variable is no longer set, so an old token stops working.
func (s *Store) DisableManaged() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := false
	for _, a := range s.accounts {
		if a.Managed && a.TokenHash != "" {
			a.Disabled, a.TokenHash, changed = true, "", true
		}
	}
	if !changed {
		return nil
	}
	return s.save()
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
		if a.TokenHash != "" && subtle.ConstantTimeCompare(h, []byte(a.TokenHash)) == 1 {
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
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.post(e)
}

// PostCapped records a charge only if it keeps what the account spent in
// the last window at or under limit. The check and the charge are one
// step, so charges made at the same moment cannot all slip under the cap.
func (s *Store) PostCapped(e Entry, limit int64, window time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit > 0 && e.Amount < 0 && s.spentSince(e.Account, time.Now().Add(-window))-e.Amount > limit {
		return ErrOverLimit
	}
	return s.post(e)
}

func (s *Store) post(e Entry) error {
	if e.Kind == "" || e.Ref == "" {
		return errors.New("kind and ref are required")
	}
	if _, ok := s.accounts[e.Account]; !ok {
		return ErrNoAccount
	}
	if s.seen[e.Account+"|"+e.Kind+"|"+e.Ref] {
		return ErrDuplicate
	}
	bal := s.balance[e.Account]
	if e.Amount < 0 && bal+e.Amount < 0 {
		return ErrInsufficient
	}
	if e.Amount > 0 && bal > math.MaxInt64-e.Amount {
		return errors.New("the balance would be larger than can be recorded")
	}
	e.At = time.Now().UTC()
	b, _ := json.Marshal(e)
	// If the write or the flush fails, take the line back out, so the
	// file never holds half an entry or one we then report as failed.
	before, serr := s.ledger.Seek(0, io.SeekEnd)
	_, err := s.ledger.Write(append(b, '\n'))
	if err == nil {
		err = s.ledger.Sync()
	}
	if err != nil {
		if serr == nil {
			s.ledger.Truncate(before)
		}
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
// JSON-encoded, so nothing a caller sends can forge a line. Each line
// carries the hash of the line before it, so a changed or removed line
// shows (see VerifyAudit).
func (s *Store) Audit(account, action, device, result string) {
	if len(result) > 256 { // callers pass text chosen by customers
		result = result[:256]
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	// Close the file when it is large (the log is fed by customers and
	// must not fill the disk the ledger lives on) or after half the
	// retention period.
	fi, err := s.audit.Stat()
	tooBig := err == nil && fi.Size() > auditMax
	tooOld := !s.auditStart.IsZero() && now.Sub(s.auditStart) > auditKeep/2
	if tooBig || tooOld {
		s.rotateAudit(now)
	}
	b, _ := json.Marshal(map[string]string{"at": now.Format(time.RFC3339), "account": account, "action": action, "device": device, "result": result, "prev": s.auditPrev})
	if _, err := s.audit.Write(append(b, '\n')); err == nil {
		s.auditPrev = lineHash(b)
		if s.auditStart.IsZero() {
			s.auditStart = now
		}
	}
}

var auditMax int64 = 64 << 20 // size at which the current file is closed

const (
	auditKeep  = 90 * 24 * time.Hour // how long audit lines are kept at most
	auditFiles = 8                   // closed files kept, at most
)

// auditBase records what rotation has dropped: the hash of the last
// dropped line, which the oldest kept line must point to, and how many
// lines went. Without it, lines missing from the front could not be told
// from lines dropped on purpose.
type auditBase struct {
	Head    string `json:"head"`
	Dropped int    `json:"dropped"`
}

func readAuditBase(dir string) auditBase {
	var b auditBase
	if raw, err := os.ReadFile(filepath.Join(dir, "audit.base")); err == nil {
		json.Unmarshal(raw, &b)
	}
	return b
}

// auditPaths lists the audit files that exist, oldest first.
func auditPaths(dir string) []string {
	var out []string
	for k := auditFiles + 1; k >= 1; k-- {
		p := filepath.Join(dir, "audit.log."+strconv.Itoa(k))
		if _, err := os.Stat(p); err == nil {
			out = append(out, p)
		}
	}
	return append(out, filepath.Join(dir, "audit.log"))
}

// rotateAudit closes the current audit file and starts a new one. Closed
// files move up one number. A closed file is dropped when there are too
// many or when it was closed more than half the retention period ago
// (its lines are then between half and the whole period old). Called
// with the store locked.
func (s *Store) rotateAudit(now time.Time) {
	name := func(k int) string { return filepath.Join(s.dir, "audit.log."+strconv.Itoa(k)) }
	// Find the newest closed file that must go; all older ones go too.
	drop := 0
	for k := 1; k <= auditFiles; k++ {
		fi, err := os.Stat(name(k))
		if err != nil {
			continue
		}
		if k == auditFiles || now.Sub(fi.ModTime()) > auditKeep/2 {
			drop = k
			break
		}
	}
	if drop > 0 {
		base := readAuditBase(s.dir)
		for k := auditFiles; k >= drop; k-- {
			if lines := auditFile(name(k)); len(lines) > 0 {
				base.Dropped += len(lines)
				if k == drop {
					base.Head = lineHash(lines[len(lines)-1])
				}
			}
		}
		// Record first, delete second: a crash in between leaves extra
		// lines, never a gap that looks like tampering in reverse.
		raw, _ := json.Marshal(base)
		tmp := filepath.Join(s.dir, "audit.base.tmp")
		if os.WriteFile(tmp, raw, 0o600) != nil || os.Rename(tmp, filepath.Join(s.dir, "audit.base")) != nil {
			return // cannot record the drop: do not rotate now
		}
		for k := auditFiles; k >= drop; k-- {
			os.Remove(name(k))
		}
	}
	for k := auditFiles - 1; k >= 1; k-- {
		if _, err := os.Stat(name(k)); err == nil {
			os.Rename(name(k), name(k+1))
		}
	}
	p := filepath.Join(s.dir, "audit.log")
	// Rotate only if the new file can be opened; otherwise keep writing
	// to the old one rather than losing every later line.
	if err := os.Rename(p, name(1)); err == nil {
		if f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			s.audit.Close()
			s.audit = f
			s.auditStart = time.Time{}
		} else {
			os.Rename(name(1), p)
		}
	}
}

func lineHash(line []byte) string {
	sum := sha256.Sum256(line)
	return hex.EncodeToString(sum[:])
}

// auditFile returns the lines of one audit file, or nil.
func auditFile(path string) [][]byte {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var lines [][]byte
	for _, l := range bytes.Split(b, []byte("\n")) {
		if len(l) > 0 {
			lines = append(lines, l)
		}
	}
	return lines
}

// VerifyAudit checks the audit log in dir: every line must carry the hash
// of the line before it, and the oldest line must follow the last line
// that rotation dropped (or be the very first). It returns the number of
// lines ever written, dropped ones included, and the hash of the last one
// (the head). A changed or removed line is an error, wherever it was.
// Lines cut off the end, or the whole directory replaced, cannot be seen
// from the files alone: keep the head somewhere else from time to time
// and compare. Lines written before chaining existed carry no hash and
// are passed over.
func VerifyAudit(dir string) (lines int, head string, err error) {
	base := readAuditBase(dir)
	prev, chained := base.Head, base.Head != ""
	lines = base.Dropped
	for _, path := range auditPaths(dir) {
		name := filepath.Base(path)
		for i, l := range auditFile(path) {
			var e map[string]string
			if json.Unmarshal(l, &e) != nil {
				return lines, head, fmt.Errorf("%s line %d is not a valid entry", name, i+1)
			}
			p, has := e["prev"]
			if !has && chained {
				return lines, head, fmt.Errorf("%s line %d carries no link to the line before it", name, i+1)
			}
			if has && p != prev {
				return lines, head, fmt.Errorf("%s line %d does not follow the line before it: something was changed or removed", name, i+1)
			}
			chained = chained || has
			prev = lineHash(l)
			lines++
		}
	}
	return lines, prev, nil
}

// Unsettled returns the usage entries that have no refund yet: devices
// that may have died with the server without getting their unused minutes
// back.
func (s *Store) Unsettled() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Entry
	for acct, list := range s.entries {
		for _, e := range list {
			if e.Kind == "usage" && !s.seen[acct+"|refund|"+e.Ref] {
				out = append(out, e)
			}
		}
	}
	return out
}

// Beat records that the service was alive at now. After a crash, the last
// beat tells how long devices really ran, so customers are not charged
// for the outage.
func (s *Store) Beat(now time.Time) error {
	tmp := filepath.Join(s.dir, "alive.tmp")
	if err := os.WriteFile(tmp, []byte(now.UTC().Format(time.RFC3339Nano)), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.dir, "alive"))
}

// LastBeat is the time of the last Beat, or the zero time if there is none.
func (s *Store) LastBeat() time.Time {
	b, err := os.ReadFile(filepath.Join(s.dir, "alive"))
	if err != nil {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339Nano, string(b))
	return t
}

// SaveOwed records refunds that could not be written to the ledger, so a
// restart does not lose them. An empty list removes the record.
func (s *Store) SaveOwed(owed []Entry) error {
	path := filepath.Join(s.dir, "owed.json")
	if len(owed) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(owed)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// LoadOwed returns what SaveOwed last recorded.
func (s *Store) LoadOwed() []Entry {
	b, err := os.ReadFile(filepath.Join(s.dir, "owed.json"))
	if err != nil {
		return nil
	}
	var owed []Entry
	if err := json.Unmarshal(b, &owed); err != nil {
		log.Printf("the record of owed refunds is damaged and was not read: %v", err)
	}
	return owed
}

// SpentSince is what the account spent on devices since t, net of
// refunds. Credit added by the operator does not count.
func (s *Store) SpentSince(account string, t time.Time) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.spentSince(account, t)
}

// A refund is counted with the charge it gives back (same ref), not by
// its own time: a charge that has left the period takes its refund along.
func (s *Store) spentSince(account string, t time.Time) int64 {
	var spent int64
	charged := map[string]bool{}
	for _, e := range s.entries[account] {
		if (e.Kind == "usage" || e.Kind == "extend") && !e.At.Before(t) {
			spent -= e.Amount
			charged[e.Ref] = true
		}
	}
	for _, e := range s.entries[account] {
		if e.Kind == "refund" && charged[e.Ref] {
			spent -= e.Amount
		}
	}
	return spent
}
