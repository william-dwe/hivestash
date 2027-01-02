package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

// keyLists are the columns added later. Both hold JSON lists, or nothing in a row written
// before them or by an older version.
var keyLists = []string{"roles", "assets"}

// addKeyLists brings an older table up to date. Older versions ignore the new columns.
func addKeyLists(db *sql.DB) error {
	for _, column := range keyLists {
		_, err := db.Exec("ALTER TABLE keys ADD COLUMN " + column + " TEXT")
		if err != nil && !strings.Contains(err.Error(), "duplicate column name") && !strings.Contains(err.Error(), "no such table") {
			return err
		}
	}
	return nil
}

// Keys share the sign-in database. A key is found by its hash; the key itself is kept too,
// so that the owner can read it again in the panel.
const keyTable = `CREATE TABLE IF NOT EXISTS keys(id TEXT PRIMARY KEY, name TEXT, hash TEXT UNIQUE, token TEXT, scopes TEXT,
	created INTEGER, used INTEGER NOT NULL DEFAULT 0)`

const keyColumns = "SELECT id, name, scopes, COALESCE(roles, ''), COALESCE(assets, ''), created, used FROM keys"

func readKey(row interface{ Scan(...any) error }) (entity.Agent, error) {
	a := entity.Agent{Key: true}
	var scopes, roles, assets string
	var created, used int64
	if err := row.Scan(&a.ClientID, &a.Name, &scopes, &roles, &assets, &created, &used); err != nil {
		return a, err
	}
	a.Since = time.Unix(created, 0)
	if used > 0 {
		at := time.Unix(used, 0)
		a.Used = &at
	}
	if err := json.Unmarshal([]byte(scopes), &a.Scopes); err != nil {
		return a, err
	}
	// An older version changes only the scopes, so no role outlives them.
	a.Roles = entity.RolesOf(a.Scopes)
	if roles != "" {
		var listed []string
		if err := json.Unmarshal([]byte(roles), &listed); err != nil {
			return a, err
		}
		a.Roles = slices.DeleteFunc(a.Roles, func(r string) bool { return !slices.Contains(listed, r) })
	}
	if assets != "" {
		return a, json.Unmarshal([]byte(assets), &a.Assets)
	}
	return a, nil
}

// lists are the three JSON columns of a key.
func lists(a entity.Agent) (scopes, roles, assets string, err error) {
	for _, c := range []struct {
		from []string
		to   *string
	}{{a.Scopes, &scopes}, {a.Roles, &roles}, {a.Assets, &assets}} {
		b, e := json.Marshal(append([]string{}, c.from...))
		*c.to, err = string(b), errors.Join(err, e)
	}
	return scopes, roles, assets, err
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
		if err := db.QueryRow("SELECT token FROM keys WHERE id = ?", a.ClientID).Scan(&list[i].Token); err != nil {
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
	scopes, roles, assets, err := lists(a)
	if err != nil {
		return err
	}
	_, err = db.Exec("INSERT INTO keys(id, name, hash, token, scopes, roles, assets, created) VALUES(?, ?, ?, ?, ?, ?, ?, ?)",
		a.ClientID, a.Name, hash, a.Token, scopes, roles, assets, a.Since.Unix())
	return err
}

// SetKeyAccess replaces what the key with a's id holds. Nil assets leaves those as they are.
func (r agentRepositoryImpl) SetKeyAccess(a entity.Agent) error {
	db, err := openExisting(r.database)
	if err != nil {
		return err
	}
	defer db.Close()
	scopes, roles, assets, err := lists(a)
	if err != nil {
		return err
	}
	res, err := db.Exec("UPDATE keys SET scopes = ?, roles = ?, assets = CASE WHEN ? THEN ? ELSE assets END WHERE id = ?",
		scopes, roles, a.Assets != nil, assets, a.ClientID)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, sql.ErrNoRows)
	}
	return nil
}
