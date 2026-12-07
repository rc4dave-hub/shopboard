package store

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

// Error is a client-facing failure with an HTTP status.
type Error struct {
	Status int
	Msg    string
}

func (e *Error) Error() string { return e.Msg }

func bad(msg string) error          { return &Error{Status: 400, Msg: msg} }
func unauthorized(msg string) error { return &Error{Status: 401, Msg: msg} }
func forbidden(msg string) error    { return &Error{Status: 403, Msg: msg} }
func notFound(msg string) error     { return &Error{Status: 404, Msg: msg} }
func conflict(msg string) error     { return &Error{Status: 409, Msg: msg} }

// User is a person who can sign in.
type User struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	IsAdmin     bool   `json:"isAdmin"`
	Disabled    bool   `json:"disabled"`
	CreatedAt   string `json:"createdAt"`
}

// UserPatch is an administrator edit. Nil fields are left unchanged.
type UserPatch struct {
	DisplayName *string
	Disabled    *bool
	IsAdmin     *bool
	Password    *string
}

// Options controls how the database is opened.
type Options struct {
	BcryptCost int
	Secret     []byte
}

// Store is the SQLite persistence layer.
type Store struct {
	db      *sql.DB
	dataDir string
	secret  []byte
	cost    int
	dummy   []byte
}

// Open opens (and migrates) the database in dataDir.
func Open(dataDir string, opt Options) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(dataDir, "attachments"), 0o755); err != nil {
		return nil, err
	}
	secret := opt.Secret
	if len(secret) == 0 {
		var err error
		secret, err = loadOrCreateSecret(filepath.Join(dataDir, "secret.key"))
		if err != nil {
			return nil, err
		}
	}
	cost := opt.BcryptCost
	if cost == 0 {
		cost = bcrypt.DefaultCost
	}
	dbPath := filepath.Join(dataDir, "shopboard.db")
	dsn := "file:" + filepath.ToSlash(dbPath) + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	dummy, err := bcrypt.GenerateFromPassword([]byte("shopboard-not-a-real-password"), cost)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	s := &Store{db: db, dataDir: dataDir, secret: secret, cost: cost, dummy: dummy}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close checkpoints the WAL and closes the database.
func (s *Store) Close() error {
	_, _ = s.db.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	return s.db.Close()
}

// DataDir is the persistent data directory.
func (s *Store) DataDir() string { return s.dataDir }

func (s *Store) migrate() error {
	var v int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	if v == 1 {
		return nil
	}
	if v != 0 {
		return fmt.Errorf("unknown schema version %d", v)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, stmt := range schemaV1 {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	if _, err := tx.Exec(`PRAGMA user_version = 1`); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) withTx(fn func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func loadOrCreateSecret(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err == nil && len(bytesTrim(b)) >= 32 {
		return bytesTrim(b), nil
	}
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	encoded := []byte(hex.EncodeToString(buf))
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		return nil, err
	}
	return encoded, nil
}

func bytesTrim(b []byte) []byte {
	return []byte(strings.TrimSpace(string(b)))
}

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// ValidID reports whether id is a generated primary key.
func ValidID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, c := range id {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339) }

func (s *Store) hashToken(token string) string {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{2,31}$`)

func normalizeUsername(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !usernameRe.MatchString(s) {
		return "", bad("Username must be 3–32 characters: letters, numbers, dots, dashes, or underscores")
	}
	return s, nil
}

func requireText(s, label string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", bad(label + " is required")
	}
	if utf8.RuneCountInString(s) > max {
		return "", bad(label + " is too long")
	}
	return s, nil
}

func limitText(s, label string, max int) (string, error) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > max {
		return "", bad(label + " is too long")
	}
	return s, nil
}

func (s *Store) hashPassword(pw string) (string, error) {
	if len(pw) < 8 {
		return "", bad("Password must be at least 8 characters")
	}
	if len(pw) > 200 {
		return "", bad("Password is too long")
	}
	b, err := bcrypt.GenerateFromPassword([]byte(pw), s.cost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func isUnique(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "unique")
}

// UserCount is the number of accounts, including disabled ones.
func (s *Store) UserCount() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// RegistrationOpen reports whether new people can register themselves.
func (s *Store) RegistrationOpen() (bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'registration_open'`).Scan(&v)
	if err != nil {
		return false, err
	}
	return v == "1", nil
}

// SetRegistrationOpen is an administrator setting.
func (s *Store) SetRegistrationOpen(open bool) error {
	v := "0"
	if open {
		v = "1"
	}
	_, err := s.db.Exec(`UPDATE settings SET value = ? WHERE key = 'registration_open'`, v)
	return err
}

// Register creates an account. The first account is the administrator.
// Later calls fail when registration is closed.
func (s *Store) Register(username, displayName, password string) (User, error) {
	n, err := s.UserCount()
	if err != nil {
		return User{}, err
	}
	if n > 0 {
		open, err := s.RegistrationOpen()
		if err != nil {
			return User{}, err
		}
		if !open {
			return User{}, forbidden("Registration is closed. Ask an administrator for an account.")
		}
	}
	return s.insertUser(username, displayName, password, n == 0, false)
}

// CreateUser is how an administrator adds someone while registration is closed.
func (s *Store) CreateUser(username, displayName, password string, isAdmin bool) (User, error) {
	return s.insertUser(username, displayName, password, isAdmin, false)
}

func (s *Store) insertUser(username, displayName, password string, isAdmin, disabled bool) (User, error) {
	username, err := normalizeUsername(username)
	if err != nil {
		return User{}, err
	}
	displayName = strings.TrimSpace(displayName)
	if displayName == "" {
		displayName = username
	}
	displayName, err = requireText(displayName, "Name", 80)
	if err != nil {
		return User{}, err
	}
	hash, err := s.hashPassword(password)
	if err != nil {
		return User{}, err
	}
	u := User{
		ID:          newID(),
		Username:    username,
		DisplayName: displayName,
		IsAdmin:     isAdmin,
		Disabled:    disabled,
		CreatedAt:   nowUTC(),
	}
	_, err = s.db.Exec(`INSERT INTO users (id, username, display_name, password_hash, is_admin, disabled, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		u.ID, u.Username, u.DisplayName, hash, bint(u.IsAdmin), bint(u.Disabled), u.CreatedAt)
	if isUnique(err) {
		return User{}, conflict("That username is already in use")
	}
	if err != nil {
		return User{}, err
	}
	return u, nil
}

func bint(v bool) int {
	if v {
		return 1
	}
	return 0
}

// Authenticate checks a username and password.
func (s *Store) Authenticate(username, password string) (User, error) {
	username = strings.TrimSpace(username)
	var u User
	var hash string
	var admin, disabled int
	err := s.db.QueryRow(`SELECT id, username, display_name, password_hash, is_admin, disabled, created_at
		FROM users WHERE username = ?`, username).Scan(&u.ID, &u.Username, &u.DisplayName, &hash, &admin, &disabled, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(s.dummy, []byte(password))
		return User{}, unauthorized("Incorrect username or password")
	}
	if err != nil {
		return User{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return User{}, unauthorized("Incorrect username or password")
	}
	if disabled == 1 {
		return User{}, unauthorized("This account is disabled. Ask an administrator.")
	}
	u.IsAdmin = admin == 1
	u.Disabled = false
	return u, nil
}

// CreateSession returns a raw session token. Only its hash is stored.
func (s *Store) CreateSession(userID string) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	exp := time.Now().UTC().Add(30 * 24 * time.Hour).Format(time.RFC3339)
	_, err := s.db.Exec(`INSERT INTO sessions (token_hash, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
		s.hashToken(token), userID, exp, nowUTC())
	if err != nil {
		return "", err
	}
	return token, nil
}

// DeleteSession removes one session token.
func (s *Store) DeleteSession(token string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE token_hash = ?`, s.hashToken(token))
	return err
}

func (s *Store) deleteUserSessions(userID string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

// UserByToken loads the user for a raw session token.
func (s *Store) UserByToken(token string) (User, error) {
	if token == "" {
		return User{}, unauthorized("Sign in required")
	}
	var u User
	var admin, disabled int
	var exp string
	err := s.db.QueryRow(`SELECT u.id, u.username, u.display_name, u.is_admin, u.disabled, u.created_at, s.expires_at
		FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = ?`, s.hashToken(token)).
		Scan(&u.ID, &u.Username, &u.DisplayName, &admin, &disabled, &u.CreatedAt, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, unauthorized("Sign in required")
	}
	if err != nil {
		return User{}, err
	}
	if exp < nowUTC() {
		_ = s.DeleteSession(token)
		return User{}, unauthorized("Sign in required")
	}
	if disabled == 1 {
		return User{}, unauthorized("This account is disabled. Ask an administrator.")
	}
	u.IsAdmin = admin == 1
	return u, nil
}

// ChangePassword verifies the current password and revokes sessions.
func (s *Store) ChangePassword(userID, current, next string) error {
	var hash string
	err := s.db.QueryRow(`SELECT password_hash FROM users WHERE id = ?`, userID).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound("Account not found")
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(current)) != nil {
		return unauthorized("Current password is incorrect")
	}
	return s.setPassword(userID, next)
}

func (s *Store) setPassword(userID, next string) error {
	hash, err := s.hashPassword(next)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID); err != nil {
		return err
	}
	return s.deleteUserSessions(userID)
}

// ListUsers returns accounts ordered by name. Disabled accounts are omitted unless includeDisabled.
func (s *Store) ListUsers(includeDisabled bool) ([]User, error) {
	q := `SELECT id, username, display_name, is_admin, disabled, created_at FROM users`
	if !includeDisabled {
		q += ` WHERE disabled = 0`
	}
	q += ` ORDER BY display_name COLLATE NOCASE, username COLLATE NOCASE`
	rows, err := s.db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanUser(row scanner) (User, error) {
	var u User
	var admin, disabled int
	err := row.Scan(&u.ID, &u.Username, &u.DisplayName, &admin, &disabled, &u.CreatedAt)
	u.IsAdmin = admin == 1
	u.Disabled = disabled == 1
	return u, err
}

func (s *Store) getUser(id string) (User, error) {
	row := s.db.QueryRow(`SELECT id, username, display_name, is_admin, disabled, created_at FROM users WHERE id = ?`, id)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, notFound("Account not found")
	}
	return u, err
}

func (s *Store) countActiveAdmins() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users WHERE is_admin = 1 AND disabled = 0`).Scan(&n)
	return n, err
}

// UpdateUser applies an administrator patch.
func (s *Store) UpdateUser(actor User, targetID string, p UserPatch) (User, error) {
	if !actor.IsAdmin {
		return User{}, forbidden("Administrator only")
	}
	target, err := s.getUser(targetID)
	if err != nil {
		return User{}, err
	}
	if p.DisplayName != nil {
		name, err := requireText(*p.DisplayName, "Name", 80)
		if err != nil {
			return User{}, err
		}
		target.DisplayName = name
	}
	if p.IsAdmin != nil {
		if target.IsAdmin && !*p.IsAdmin {
			n, err := s.countActiveAdmins()
			if err != nil {
				return User{}, err
			}
			if n <= 1 && !target.Disabled {
				return User{}, bad("There has to be at least one administrator")
			}
		}
		target.IsAdmin = *p.IsAdmin
	}
	if p.Disabled != nil {
		if *p.Disabled && target.ID == actor.ID {
			return User{}, bad("You cannot disable your own account")
		}
		if *p.Disabled && target.IsAdmin && !target.Disabled {
			n, err := s.countActiveAdmins()
			if err != nil {
				return User{}, err
			}
			if n <= 1 {
				return User{}, bad("There has to be at least one administrator")
			}
		}
		target.Disabled = *p.Disabled
	}
	_, err = s.db.Exec(`UPDATE users SET display_name = ?, is_admin = ?, disabled = ? WHERE id = ?`,
		target.DisplayName, bint(target.IsAdmin), bint(target.Disabled), target.ID)
	if err != nil {
		return User{}, err
	}
	if p.Password != nil && *p.Password != "" {
		if err := s.setPassword(target.ID, *p.Password); err != nil {
			return User{}, err
		}
	} else if p.Disabled != nil && *p.Disabled {
		if err := s.deleteUserSessions(target.ID); err != nil {
			return User{}, err
		}
	}
	return target, nil
}

// DeleteUser removes an account. Boards and comments stay; the name is detached.
func (s *Store) DeleteUser(actor User, targetID string) error {
	if !actor.IsAdmin {
		return forbidden("Administrator only")
	}
	if actor.ID == targetID {
		return bad("You cannot delete your own account")
	}
	target, err := s.getUser(targetID)
	if err != nil {
		return err
	}
	if target.IsAdmin && !target.Disabled {
		n, err := s.countActiveAdmins()
		if err != nil {
			return err
		}
		if n <= 1 {
			return bad("There has to be at least one administrator")
		}
	}
	_, err = s.db.Exec(`DELETE FROM users WHERE id = ?`, targetID)
	return err
}

// HomeRevision is a counter the board list uses to notice changes.
func (s *Store) HomeRevision() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT boards_revision FROM sync_state WHERE id = 1`).Scan(&n)
	return n, err
}

func touchBoard(tx *sql.Tx, boardID string, home bool) (int, error) {
	if _, err := tx.Exec(`UPDATE boards SET revision = revision + 1, updated_at = ? WHERE id = ?`, nowUTC(), boardID); err != nil {
		return 0, err
	}
	if home {
		if _, err := tx.Exec(`UPDATE sync_state SET boards_revision = boards_revision + 1 WHERE id = 1`); err != nil {
			return 0, err
		}
	}
	var rev int
	err := tx.QueryRow(`SELECT revision FROM boards WHERE id = ?`, boardID).Scan(&rev)
	return rev, err
}

func touchHome(tx *sql.Tx) error {
	_, err := tx.Exec(`UPDATE sync_state SET boards_revision = boards_revision + 1 WHERE id = 1`)
	return err
}

func nextPos(tx *sql.Tx, query string, args ...any) (int, error) {
	var n int
	err := tx.QueryRow(query, args...).Scan(&n)
	return n, err
}

func scanIDs(rows *sql.Rows) ([]string, error) {
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]int{}
	for _, x := range a {
		m[x]++
	}
	for _, x := range b {
		m[x]--
		if m[x] < 0 {
			return false
		}
	}
	return true
}

func parseDue(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return "", bad("Due date must be YYYY-MM-DD")
	}
	return t.Format("2006-01-02"), nil
}
