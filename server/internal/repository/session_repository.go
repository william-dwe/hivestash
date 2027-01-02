package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/storage"
	_ "modernc.org/sqlite"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

// SessionRepository is the library's memory store with every lasting change also
// written to SQLite and replayed at start. It holds token signatures, never tokens.
// Codes live five minutes and are not kept.
type SessionRepository struct {
	*storage.MemoryStore
	db *sql.DB

	mu    sync.Mutex
	names map[string]string // registered client names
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
	return &oauth2.DefaultClient{ID: id, Public: true, RedirectURIs: redirects, Scopes: ClientScopes(),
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

// ClientScopes are what a client may ask for. "sensitive" is never advertised: only
// the owner's tick grants it.
func ClientScopes() []string {
	return []string{entity.ScopeSensitive, entity.ScopeOffline, entity.ScopeRead, entity.ScopeSave, entity.ScopeCapture, entity.ScopeMaintain}
}

// OpenSessionRepository opens the database at path; empty keeps records in memory.
func OpenSessionRepository(path string) (*SessionRepository, error) {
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
	j := &SessionRepository{MemoryStore: storage.NewMemoryStore(), db: db, names: map[string]string{}}
	// Nothing outlives the 30 day refresh lifetime except client registrations.
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS ops(n INTEGER PRIMARY KEY, at INTEGER, op TEXT, data TEXT);
		CREATE TABLE IF NOT EXISTS secret(v BLOB);
		CREATE TABLE IF NOT EXISTS revoked(client TEXT PRIMARY KEY, at INTEGER);
		DELETE FROM ops WHERE op != 'client' AND at < unixepoch() - 31*86400;
		` + keyTable)
	if err != nil {
		return nil, err
	}
	if err := addKeyLists(db); err != nil {
		return nil, err
	}
	_, err = j.replay()
	return j, err
}

// replay loads the records into the memory store. It also returns the renewals that have
// spent a refresh token but not yet recorded the next one: grant ID to spent signature.
func (j *SessionRepository) replay() (map[string]string, error) {
	records, err := j.records()
	if err != nil {
		return nil, err
	}
	renewing := map[string]string{}
	ctx := context.Background()
	for _, r := range records {
		op := r.op
		var s stored
		if err := json.Unmarshal([]byte(r.data), &s); err != nil {
			return nil, err
		}
		switch op {
		case "client":
			j.names[s.ID] = s.Name
			err = j.MemoryStore.CreateClient(ctx, publicClient(s.ID, s.Redirects))
		case "access":
			err = j.MemoryStore.CreateAccessTokenSession(ctx, s.Signature, s.requester())
		case "refresh":
			err = j.MemoryStore.CreateRefreshTokenSession(ctx, s.Signature, s.AccessSession, s.requester())
			delete(renewing, s.ID)
		case "rotate": // already-gone tokens are fine to skip
			// One that fails, as after a sign-out, began no renewal.
			if j.MemoryStore.RotateRefreshToken(ctx, s.ID, s.Signature) == nil {
				renewing[s.ID] = s.Signature
			}
		case "revoke-refresh":
			_ = j.MemoryStore.RevokeRefreshToken(ctx, s.ID)
			delete(renewing, s.ID)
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
	return renewing, nil
}

type opRecord struct{ op, data string }

// records reads the whole log and closes the query, so the database is not held while it
// is applied.
func (j *SessionRepository) records() ([]opRecord, error) {
	rows, err := j.db.Query("SELECT op, data FROM ops ORDER BY n")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []opRecord
	for rows.Next() {
		var r opRecord
		if err := rows.Scan(&r.op, &r.data); err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	return records, rows.Err()
}

func (j *SessionRepository) write(op string, s stored) error {
	data, err := json.Marshal(s)
	if err == nil {
		_, err = j.db.Exec("INSERT INTO ops(at, op, data) VALUES(unixepoch(), ?, ?)", op, string(data))
	}
	return err
}

// Secret returns the key tokens are signed with, making it once.
func (j *SessionRepository) Secret() ([]byte, error) {
	var b []byte
	err := j.db.QueryRow("SELECT v FROM secret").Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		b = make([]byte, 32)
		rand.Read(b)
		_, err = j.db.Exec("INSERT INTO secret VALUES(?)", b)
	}
	return b, err
}

// SaveClient registers a public client.
func (j *SessionRepository) SaveClient(id, name string, redirects []string) error {
	if err := j.write("client", stored{ID: id, Name: name, Redirects: redirects}); err != nil {
		return err
	}
	j.mu.Lock()
	j.names[id] = name
	j.mu.Unlock()
	return j.MemoryStore.CreateClient(context.Background(), publicClient(id, redirects))
}

// ClientName returns the name a client registered with, or "".
func (j *SessionRepository) ClientName(id string) string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.names[id]
}

// ClientCount returns how many clients are registered.
func (j *SessionRepository) ClientCount() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.names)
}

func (j *SessionRepository) CreateAccessTokenSession(ctx context.Context, sig string, req oauth2.Requester) error {
	s := record(req)
	s.Signature = sig
	if err := j.write("access", s); err != nil {
		return err
	}
	return j.MemoryStore.CreateAccessTokenSession(ctx, sig, req)
}

func (j *SessionRepository) CreateRefreshTokenSession(ctx context.Context, sig, access string, req oauth2.Requester) error {
	s := record(req)
	s.Signature, s.AccessSession = sig, access
	if err := j.write("refresh", s); err != nil {
		return err
	}
	return j.MemoryStore.CreateRefreshTokenSession(ctx, sig, access, req)
}

func (j *SessionRepository) RotateRefreshToken(ctx context.Context, requestID, sig string) error {
	if err := j.write("rotate", stored{ID: requestID, Signature: sig}); err != nil {
		return err
	}
	return j.MemoryStore.RotateRefreshToken(ctx, requestID, sig)
}

func (j *SessionRepository) RevokeRefreshToken(ctx context.Context, requestID string) error {
	if err := j.write("revoke-refresh", stored{ID: requestID}); err != nil {
		return err
	}
	return j.MemoryStore.RevokeRefreshToken(ctx, requestID)
}

func (j *SessionRepository) RevokeAccessToken(ctx context.Context, requestID string) error {
	if err := j.write("revoke-access", stored{ID: requestID}); err != nil {
		return err
	}
	return j.MemoryStore.RevokeAccessToken(ctx, requestID)
}

func (j *SessionRepository) DeleteAccessTokenSession(ctx context.Context, sig string) error {
	if err := j.write("delete-access", stored{Signature: sig}); err != nil {
		return err
	}
	return j.MemoryStore.DeleteAccessTokenSession(ctx, sig)
}

func (j *SessionRepository) DeleteRefreshTokenSession(ctx context.Context, sig string) error {
	if err := j.write("delete-refresh", stored{Signature: sig}); err != nil {
		return err
	}
	return j.MemoryStore.DeleteRefreshTokenSession(ctx, sig)
}

// Revoking writes a time. Every token made for that client up to then stops working,
// in a running server too, while the owner can still approve the client again.

func (j *SessionRepository) checkRevoked(req oauth2.Requester, err error) (oauth2.Requester, error) {
	if req == nil {
		return req, err
	}
	var at int64
	switch e := j.db.QueryRow("SELECT at FROM revoked WHERE client = ?", req.GetClient().GetID()).Scan(&at); e {
	case sql.ErrNoRows:
		return req, err
	case nil:
		if req.GetRequestedAt().UnixNano() <= at {
			return nil, oauth2.ErrNotFound
		}
		return req, err
	default: // cannot tell, so refuse
		return nil, e
	}
}

func (j *SessionRepository) GetAccessTokenSession(ctx context.Context, sig string, s oauth2.Session) (oauth2.Requester, error) {
	return j.checkRevoked(j.MemoryStore.GetAccessTokenSession(ctx, sig, s))
}

func (j *SessionRepository) GetRefreshTokenSession(ctx context.Context, sig string, s oauth2.Session) (oauth2.Requester, error) {
	return j.checkRevoked(j.MemoryStore.GetRefreshTokenSession(ctx, sig, s))
}

func openExisting(path string) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	// The commands may read the file before a server of this version has opened it.
	if err := addKeyLists(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// sessionAssets are the assets a sign-in was approved for. One from before holds none.
func sessionAssets(s oauth2.Session) []string {
	if session, ok := s.(*oauth2.DefaultSession); ok && session != nil {
		return entity.AssetsIn(session.Extra)
	}
	return nil
}

// live returns the grant behind every token that still works: the server's own lookups,
// which know what was revoked or spent, and then the token's end. A spent refresh token
// still counts while its renewal is unrecorded, so that a list read in between, or after
// one that died half-way, shows more and not less.
func (j *SessionRepository) live(renewing map[string]string) ([]oauth2.Requester, error) {
	var live []oauth2.Requester
	now := time.Now()
	add := func(kind oauth2.TokenType, req oauth2.Requester, err error) error {
		if errors.Is(err, oauth2.ErrNotFound) || errors.Is(err, oauth2.ErrInactiveToken) {
			return nil
		}
		if err != nil {
			return err
		}
		if end := req.GetSession().GetExpiresAt(kind); end.IsZero() || end.After(now) {
			live = append(live, req)
		}
		return nil
	}
	ctx := context.Background()
	for sig := range j.AccessTokens {
		req, err := j.GetAccessTokenSession(ctx, sig, nil)
		if err := add(oauth2.AccessToken, req, err); err != nil {
			return nil, err
		}
	}
	for sig := range j.RefreshTokens {
		req, err := j.GetRefreshTokenSession(ctx, sig, nil)
		if errors.Is(err, oauth2.ErrInactiveToken) && renewing[req.GetID()] == sig {
			err = nil
		}
		if err := add(oauth2.RefreshToken, req, err); err != nil {
			return nil, err
		}
	}
	return live, nil
}

// Agents lists the clients that hold a sign-in recorded in the database at path. A client
// may be signed in several times, so each line shows the widest of what is still live, all
// together. Each sign-in keeps only its own.
func Agents(path string) ([]entity.Agent, error) {
	db, err := openExisting(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT op, data, ops.at, COALESCE(r.at, 0) FROM ops
		LEFT JOIN revoked r ON r.client = json_extract(ops.data, '$.Client')
		WHERE op IN ('client', 'refresh') ORDER BY n`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, found := map[string]string{}, map[string]entity.Agent{}
	for rows.Next() {
		var op, data string
		var at, revoked int64
		var s stored
		if err := rows.Scan(&op, &data, &at, &revoked); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &s); err != nil {
			return nil, err
		}
		if op == "client" {
			names[s.ID] = s.Name
		} else if s.At.UnixNano() > revoked {
			found[s.Client] = entity.Agent{ClientID: s.Client, Name: names[s.Client], Since: time.Unix(at, 0), Scopes: s.Granted,
				Assets: sessionAssets(s.Session)}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	j := &SessionRepository{MemoryStore: storage.NewMemoryStore(), db: db, names: map[string]string{}}
	renewing, err := j.replay()
	if err != nil {
		return nil, err
	}
	live, err := j.live(renewing)
	if err != nil {
		return nil, err
	}
	held, assets := map[string][][]string{}, map[string][]string{}
	unrenewable := map[string]bool{}
	for _, req := range live {
		id := req.GetClient().GetID()
		held[id] = append(held[id], req.GetGrantedScopes())
		assets[id] = append(assets[id], sessionAssets(req.GetSession())...)
		// A client that cannot renew has an access token and no refresh record.
		// Its line is dated by the latest of those.
		if _, ok := found[id]; !ok {
			unrenewable[id] = true
		}
		if at := req.GetRequestedAt(); unrenewable[id] && at.After(found[id].Since) {
			found[id] = entity.Agent{ClientID: id, Name: names[id], Since: at}
		}
	}
	// With nothing live, the line keeps what the latest sign-in was granted.
	for id, scopes := range held {
		a := found[id]
		a.Scopes = entity.Widest(scopes...)
		slices.Sort(assets[id])
		a.Assets = slices.Compact(assets[id])
		found[id] = a
	}
	for id, a := range found {
		a.Roles = entity.RolesOf(a.Scopes)
		found[id] = a
	}
	made, err := keys(db)
	if err != nil {
		return nil, err
	}
	list := append(made, slices.Collect(maps.Values(found))...)
	slices.SortStableFunc(list, func(a, b entity.Agent) int { return b.Since.Compare(a.Since) })
	return list, nil
}

// Revoke ends every sign-in the client has now, or deletes the key with that id.
func Revoke(path, client string) error {
	db, err := openExisting(path)
	if err != nil {
		return err
	}
	defer db.Close()
	if res, err := db.Exec("DELETE FROM keys WHERE id = ?", client); err != nil {
		return err
	} else if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	_, err = db.Exec("INSERT INTO revoked(client, at) VALUES(?, ?) ON CONFLICT(client) DO UPDATE SET at = excluded.at",
		client, time.Now().UnixNano())
	return err
}

// AgentRepository lists and signs out the agents in one address's sign-in records.
type AgentRepository interface {
	Agents() ([]entity.Agent, error)
	Revoke(client string) error
	AddKey(a entity.Agent, hash string) error
	SetKeyAccess(a entity.Agent) error
}

type agentRepositoryImpl struct{ database string }

// NewAgentRepository reads the records at database.
func NewAgentRepository(database string) AgentRepository { return agentRepositoryImpl{database} }

func (r agentRepositoryImpl) Agents() ([]entity.Agent, error) { return Agents(r.database) }

func (r agentRepositoryImpl) Revoke(client string) error { return Revoke(r.database, client) }
