package signin

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"authelia.com/provider/oauth2"
)

// Revoking writes a time. Every token made for that client up to then stops working,
// in a running server too, while the owner can still approve the client again.

func (j *journal) checkRevoked(req oauth2.Requester, err error) (oauth2.Requester, error) {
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

func (j *journal) GetAccessTokenSession(ctx context.Context, sig string, s oauth2.Session) (oauth2.Requester, error) {
	return j.checkRevoked(j.MemoryStore.GetAccessTokenSession(ctx, sig, s))
}

func (j *journal) GetRefreshTokenSession(ctx context.Context, sig string, s oauth2.Session) (oauth2.Requester, error) {
	return j.checkRevoked(j.MemoryStore.GetRefreshTokenSession(ctx, sig, s))
}

func openExisting(path string) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	return sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
}

// ListAgents writes the clients that hold a sign-in recorded in the database.
func ListAgents(path string, w io.Writer) error {
	db, err := openExisting(path)
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := db.Query("SELECT op, data FROM ops WHERE op IN ('client', 'refresh') ORDER BY n")
	if err != nil {
		return err
	}
	defer rows.Close()
	names := map[string]string{}
	for rows.Next() {
		var op, data string
		var s stored
		if err := rows.Scan(&op, &data); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(data), &s); err != nil {
			return err
		}
		if op == "client" {
			names[s.ID] = s.Name
		} else {
			fmt.Fprintf(w, "%s  %q  %s  %v\n", s.At.Format("2006-01-02 15:04"), names[s.Client], s.Client, s.Granted)
		}
	}
	return rows.Err()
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
