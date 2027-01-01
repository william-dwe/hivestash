package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

// Keys share the sign-in database. A key is found by its hash; the key itself is kept too,
// so that the owner can read it again in the panel.
const keyTable = `CREATE TABLE IF NOT EXISTS keys(id TEXT PRIMARY KEY, name TEXT, hash TEXT UNIQUE, token TEXT, scopes TEXT,
	created INTEGER, used INTEGER NOT NULL DEFAULT 0)`

// addKeyToken adds the token column to a table made by the first version, which kept only
// the hash. Keys from then keep working, but their value is unknown and stays NULL.
func addKeyToken(db *sql.DB) error {
	var found bool
	err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_table_info('keys') WHERE name = 'token')").Scan(&found)
	if err != nil || found {
		return err
	}
	_, err = db.Exec("ALTER TABLE keys ADD COLUMN token TEXT")
	return err
}

const keyColumns = "SELECT id, name, scopes, created, used FROM keys"

func readKey(row interface{ Scan(...any) error }) (entity.Agent, error) {
	a := entity.Agent{Key: true}
	var scopes string
	var created, used int64
	if err := row.Scan(&a.ClientID, &a.Name, &scopes, &created, &used); err != nil {
		return a, err
	}
	a.Since = time.Unix(created, 0)
	if used > 0 {
		at := time.Unix(used, 0)
		a.Used = &at
	}
	return a, json.Unmarshal([]byte(scopes), &a.Scopes)
}

// KeyByHash returns the key with this hash and notes, at most once a minute, that it was used.
func (j *SessionRepository) KeyByHash(hash string) (entity.Agent, error) {
	a, err := readKey(j.db.QueryRow(keyColumns+" WHERE hash = ?", hash))
	if err != nil {
		return entity.Agent{}, err
	}
	_, _ = j.db.Exec("UPDATE keys SET used = unixepoch() WHERE id = ? AND used < unixepoch() - 60", a.ClientID)
	return a, nil
}

func keys(db *sql.DB) ([]entity.Agent, error) {
	rows, err := db.Query(keyColumns + " ORDER BY created DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []entity.Agent
	for rows.Next() {
		a, err := readKey(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Only this list carries the keys themselves; signing in never reads them.
	for i, a := range list {
		if err := db.QueryRow("SELECT COALESCE(token, '') FROM keys WHERE id = ?", a.ClientID).Scan(&list[i].Token); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func (r agentRepositoryImpl) AddKey(a entity.Agent, hash string) error {
	db, err := openExisting(r.database)
	if err != nil {
		return err
	}
	defer db.Close()
	scopes, err := json.Marshal(a.Scopes)
	if err != nil {
		return err
	}
	_, err = db.Exec("INSERT INTO keys(id, name, hash, token, scopes, created) VALUES(?, ?, ?, ?, ?, ?)",
		a.ClientID, a.Name, hash, a.Token, string(scopes), a.Since.Unix())
	return err
}

func (r agentRepositoryImpl) SetKeyScopes(id string, scopes []string) error {
	db, err := openExisting(r.database)
	if err != nil {
		return err
	}
	defer db.Close()
	b, err := json.Marshal(scopes)
	if err != nil {
		return err
	}
	res, err := db.Exec("UPDATE keys SET scopes = ? WHERE id = ?", string(b), id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, sql.ErrNoRows)
	}
	return nil
}
