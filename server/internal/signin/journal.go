package signin

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/storage"
	_ "modernc.org/sqlite"
)

// HashPassword returns the form the owner password is configured and kept in.
func HashPassword(password string) (string, error) {
	if len(password) < 12 {
		return "", errors.New("the owner password needs at least 12 characters")
	}
	salt := make([]byte, 16)
	rand.Read(salt) // never fails since Go 1.24
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, 32)
	b := base64.RawStdEncoding.EncodeToString
	return "pbkdf2-sha256:" + b(salt) + ":" + b(key), err
}

// PasswordChecker returns a test for the owner password, from the password or its hash.
func PasswordChecker(password, hash string) (func(string) bool, error) {
	var err error
	if hash == "" {
		if hash, err = HashPassword(password); err != nil {
			return nil, err
		}
	}
	salt, key, err := parseHash(hash)
	if err != nil {
		return nil, err
	}
	return func(try string) bool {
		got, err := pbkdf2.Key(sha256.New, try, salt, iterations, 32)
		return err == nil && subtle.ConstantTimeCompare(got, key) == 1
	}, nil
}

func parseHash(h string) (salt, key []byte, err error) {
	parts := strings.Split(h, ":")
	if len(parts) != 3 || parts[0] != "pbkdf2-sha256" {
		return nil, nil, errors.New("bad password hash; make one with: hivestash hash-password")
	}
	if salt, err = base64.RawStdEncoding.DecodeString(parts[1]); err != nil {
		return nil, nil, err
	}
	key, err = base64.RawStdEncoding.DecodeString(parts[2])
	return salt, key, err
}

// journal is the library's memory store with every lasting change also written to
// SQLite and replayed at start. It holds token signatures, never tokens. Codes live
// five minutes and are not kept.
type journal struct {
	*storage.MemoryStore
	db *sql.DB
}

type stored struct {
	ID, Client               string
	At                       time.Time
	Scopes, Granted          []string
	Resource                 []string
	Session                  *oauth2.DefaultSession
	Name                     string
	Redirects                []string
	Signature, AccessSession string
}

func publicClient(id string, redirects []string) *oauth2.DefaultClient {
	return &oauth2.DefaultClient{ID: id, Public: true, RedirectURIs: redirects, Scopes: clientScopes,
		GrantTypes: []string{"authorization_code", "refresh_token"}, ResponseTypes: []string{"code"}}
}

func (s stored) requester() oauth2.Requester {
	r := oauth2.NewRequest()
	r.ID, r.RequestedAt, r.Client, r.Session = s.ID, s.At, publicClient(s.Client, nil), s.Session
	r.RequestedScope, r.GrantedScope, r.GrantedResource = s.Scopes, s.Granted, s.Resource
	return r
}

func record(req oauth2.Requester) stored {
	session, _ := req.GetSession().(*oauth2.DefaultSession)
	return stored{ID: req.GetID(), Client: req.GetClient().GetID(), At: req.GetRequestedAt(),
		Scopes: req.GetRequestedScopes(), Granted: req.GetGrantedScopes(), Resource: req.GetGrantedResource(), Session: session}
}

func openJournal(path string, names map[string]string) (*journal, error) {
	if path == "" {
		path = ":memory:"
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	// revoke runs as a second process
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		return nil, err
	}
	j := &journal{storage.NewMemoryStore(), db}
	// Nothing outlives the 30 day refresh lifetime except client registrations.
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS ops(n INTEGER PRIMARY KEY, at INTEGER, op TEXT, data TEXT);
		CREATE TABLE IF NOT EXISTS secret(v BLOB);
		CREATE TABLE IF NOT EXISTS revoked(client TEXT PRIMARY KEY, at INTEGER);
		DELETE FROM ops WHERE op != 'client' AND at < unixepoch() - 31*86400`)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query("SELECT op, data FROM ops ORDER BY n")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ctx := context.Background()
	for rows.Next() {
		var op, data string
		var s stored
		if err := rows.Scan(&op, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &s); err != nil {
			return nil, err
		}
		switch op {
		case "client":
			names[s.ID] = s.Name
			err = j.MemoryStore.CreateClient(ctx, publicClient(s.ID, s.Redirects))
		case "access":
			err = j.MemoryStore.CreateAccessTokenSession(ctx, s.Signature, s.requester())
		case "refresh":
			err = j.MemoryStore.CreateRefreshTokenSession(ctx, s.Signature, s.AccessSession, s.requester())
		case "rotate": // already-gone tokens are fine to skip
			_ = j.MemoryStore.RotateRefreshToken(ctx, s.ID, s.Signature)
		case "revoke-refresh":
			_ = j.MemoryStore.RevokeRefreshToken(ctx, s.ID)
		case "revoke-access":
			_ = j.MemoryStore.RevokeAccessToken(ctx, s.ID)
		case "delete-access":
			_ = j.MemoryStore.DeleteAccessTokenSession(ctx, s.Signature)
		case "delete-refresh":
			_ = j.MemoryStore.DeleteRefreshTokenSession(ctx, s.Signature)
		default:
			err = fmt.Errorf("unknown sign-in record %q", op)
		}
		if err != nil {
			return nil, err
		}
	}
	return j, rows.Err()
}

func (j *journal) write(op string, s stored) error {
	data, err := json.Marshal(s)
	if err == nil {
		_, err = j.db.Exec("INSERT INTO ops(at, op, data) VALUES(unixepoch(), ?, ?)", op, string(data))
	}
	return err
}

// secret returns the key tokens are signed with, making it once.
func (j *journal) secret() ([]byte, error) {
	var b []byte
	err := j.db.QueryRow("SELECT v FROM secret").Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		b = make([]byte, 32)
		rand.Read(b)
		_, err = j.db.Exec("INSERT INTO secret VALUES(?)", b)
	}
	return b, err
}

func (j *journal) saveClient(id, name string, redirects []string) error {
	if err := j.write("client", stored{ID: id, Name: name, Redirects: redirects}); err != nil {
		return err
	}
	return j.MemoryStore.CreateClient(context.Background(), publicClient(id, redirects))
}

func (j *journal) CreateAccessTokenSession(ctx context.Context, sig string, req oauth2.Requester) error {
	s := record(req)
	s.Signature = sig
	if err := j.write("access", s); err != nil {
		return err
	}
	return j.MemoryStore.CreateAccessTokenSession(ctx, sig, req)
}

func (j *journal) CreateRefreshTokenSession(ctx context.Context, sig, access string, req oauth2.Requester) error {
	s := record(req)
	s.Signature, s.AccessSession = sig, access
	if err := j.write("refresh", s); err != nil {
		return err
	}
	return j.MemoryStore.CreateRefreshTokenSession(ctx, sig, access, req)
}

func (j *journal) RotateRefreshToken(ctx context.Context, requestID, sig string) error {
	if err := j.write("rotate", stored{ID: requestID, Signature: sig}); err != nil {
		return err
	}
	return j.MemoryStore.RotateRefreshToken(ctx, requestID, sig)
}

func (j *journal) RevokeRefreshToken(ctx context.Context, requestID string) error {
	if err := j.write("revoke-refresh", stored{ID: requestID}); err != nil {
		return err
	}
	return j.MemoryStore.RevokeRefreshToken(ctx, requestID)
}

func (j *journal) RevokeAccessToken(ctx context.Context, requestID string) error {
	if err := j.write("revoke-access", stored{ID: requestID}); err != nil {
		return err
	}
	return j.MemoryStore.RevokeAccessToken(ctx, requestID)
}

func (j *journal) DeleteAccessTokenSession(ctx context.Context, sig string) error {
	if err := j.write("delete-access", stored{Signature: sig}); err != nil {
		return err
	}
	return j.MemoryStore.DeleteAccessTokenSession(ctx, sig)
}

func (j *journal) DeleteRefreshTokenSession(ctx context.Context, sig string) error {
	if err := j.write("delete-refresh", stored{Signature: sig}); err != nil {
		return err
	}
	return j.MemoryStore.DeleteRefreshTokenSession(ctx, sig)
}

// limited is a single token bucket for a public address: rate per second, burst at most.
func limited(next http.Handler, rate, burst float64) http.Handler {
	var mu sync.Mutex
	tokens, last := burst, time.Now()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		now := time.Now()
		tokens, last = min(burst, tokens+now.Sub(last).Seconds()*rate), now
		ok := tokens >= 1
		if ok {
			tokens--
		}
		mu.Unlock()
		if !ok {
			http.Error(w, "too many requests", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
