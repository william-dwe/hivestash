package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"time"

	"authelia.com/provider/oauth2"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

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
	return sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
}

// Agents lists the clients that hold a sign-in recorded in the database at path.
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
			found[s.Client] = entity.Agent{ClientID: s.Client, Name: names[s.Client], Since: time.Unix(at, 0), Scopes: s.Granted}
		}
	}
	list := slices.SortedFunc(maps.Values(found), func(a, b entity.Agent) int { return b.Since.Compare(a.Since) })
	return list, rows.Err()
}

// Revoke ends every sign-in the client has now.
func Revoke(path, client string) error {
	db, err := openExisting(path)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec("INSERT INTO revoked(client, at) VALUES(?, ?) ON CONFLICT(client) DO UPDATE SET at = excluded.at",
		client, time.Now().UnixNano())
	return err
}
