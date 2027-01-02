package server_test

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/go-retryablehttp"

	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/server"
)

const back = "https://agent.example/cb"

// panel is a server whose sign-in records a test can read and age.
type panel struct {
	t           *testing.T
	base, state string
	config      server.Config
	handler     http.Handler
}

func newPanel(t *testing.T, c server.Config) *panel {
	t.Helper()
	p := &panel{t: t, state: filepath.Join(t.TempDir(), "signin.db")}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { p.handler.ServeHTTP(w, r) }))
	p.base = "http://" + srv.Listener.Addr().String()
	c.BaseURL, c.Password, c.Database, c.Tools = p.base, password, p.state, identify
	p.config = c
	p.restart()
	srv.Start()
	t.Cleanup(srv.Close)
	return p
}

func (p *panel) restart() {
	p.t.Helper()
	h, err := server.NewRouter(p.config)
	if err != nil {
		p.t.Fatal(err)
	}
	p.handler = h
}

// approve approves client once more, as one more device would.
func (p *panel) approve(client, grant string, sensitive bool, scope string) map[string]any {
	p.t.Helper()
	form := choice(grant)
	if sensitive {
		form.Set("sensitive", "yes")
	}
	q := query(p.base, client, back)
	own := rand.Text() + rand.Text() // the same client may not use one PKCE challenge twice
	sum := sha256.Sum256([]byte(own))
	q.Set("code_challenge", base64.RawURLEncoding.EncodeToString(sum[:]))
	if scope != "" {
		q.Set("scope", scope)
	}
	res := consent(p.t, p.base+"/authorize?"+q.Encode(), password, form)
	loc, _ := url.Parse(res.Header.Get("Location"))
	status, out := token(p.t, p.base, url.Values{"grant_type": {"authorization_code"}, "client_id": {client},
		"code": {loc.Query().Get("code")}, "redirect_uri": {back}, "code_verifier": {own}})
	if status != 200 {
		p.t.Fatal(status, out)
	}
	return out
}

func (p *panel) renew(client string, tok map[string]any) (int, map[string]any) {
	p.t.Helper()
	return token(p.t, p.base, url.Values{"grant_type": {"refresh_token"}, "client_id": {client},
		"refresh_token": {tok["refresh_token"].(string)}})
}

// signOut is the client ending one of its own sign-ins.
func (p *panel) signOut(client, tok, hint string) {
	p.t.Helper()
	res, err := http.PostForm(p.base+"/revoke", url.Values{"client_id": {client}, "token": {tok}, "token_type_hint": {hint}})
	if err != nil {
		p.t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		p.t.Fatal("revoke:", res.StatusCode)
	}
}

// expire moves the end of the given tokens of the client's first sign-in into the past.
func (p *panel) expire(client string, kinds ...string) {
	p.t.Helper()
	db, err := sql.Open("sqlite", p.state)
	if err != nil {
		p.t.Fatal(err)
	}
	defer db.Close()
	for _, kind := range kinds {
		res, err := db.Exec(`UPDATE ops SET data = json_set(data, '$.Session.expires_at.' || ?1, '2020-01-01T00:00:00Z')
			WHERE json_extract(data, '$.Session.expires_at.' || ?1) IS NOT NULL AND json_extract(data, '$.ID') =
			(SELECT json_extract(data, '$.ID') FROM ops WHERE op = 'access' AND json_extract(data, '$.Client') = ?2 ORDER BY n LIMIT 1)`,
			kind, client)
		if err != nil {
			p.t.Fatal(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			p.t.Fatal("nothing to expire:", kind)
		}
	}
	p.restart()
}

// shows checks the one line the list has for client.
func (p *panel) shows(client, want string) {
	p.t.Helper()
	list, err := repository.Agents(p.state)
	if err != nil {
		p.t.Fatal(err)
	}
	var lines []string
	for _, a := range list {
		if a.ClientID == client {
			lines = append(lines, strings.Join(a.Scopes, " "))
		}
	}
	if len(lines) != 1 || lines[0] != want {
		b, _ := json.Marshal(lines)
		p.t.Errorf("the list shows %s, want %q", b, want)
	}
}

func (p *panel) works(tok map[string]any, scope string) {
	p.t.Helper()
	if got := callIdentify(p.t, p.base, tok["access_token"].(string)); !strings.Contains(got, scope) {
		p.t.Error("token has", got, "want", scope)
	}
}

// One client may be signed in several times. The list shows the widest of what is live.
func TestListShowsWidestLiveAccess(t *testing.T) {
	type in struct {
		grant     string
		sensitive bool
	}
	for _, c := range []struct {
		name   string
		older  in
		latest in
		want   string
	}{
		{"capture then read", in{"capture", false}, in{"read", false}, "capture offline_access"},
		{"read then capture", in{"read", false}, in{"capture", false}, "capture offline_access"},
		{"save then read", in{"save", false}, in{"read", false}, "capture offline_access"},
		{"read then save", in{"read", false}, in{"save", false}, "capture offline_access"},
		{"maintain then read", in{"maintain", false}, in{"read", false}, "maintain offline_access"},
		{"maintain then capture", in{"maintain", false}, in{"capture", false}, "maintain offline_access"},
		{"sensitive on the older", in{"capture", true}, in{"capture", false}, "capture sensitive offline_access"},
		{"sensitive on the older reader", in{"read", true}, in{"save", false}, "capture sensitive offline_access"},
		{"read twice", in{"read", false}, in{"read", false}, "read offline_access"},
		{"save twice", in{"save", true}, in{"save", false}, "save sensitive offline_access"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newPanel(t, server.Config{})
			client := register(t, p.base, back)
			sign := func(i in) map[string]any {
				if i.grant != "maintain" {
					return p.signInOffline(client, i.grant, i.sensitive)
				}
				// The page no longer offers it, but earlier sign-ins have it.
				tok := p.signInOffline(client, "capture", i.sensitive)
				p.sql(`UPDATE ops SET data = replace(data, '"capture"', '"maintain"')`)
				p.restart()
				return tok
			}
			older, latest := sign(c.older), sign(c.latest)
			p.shows(client, c.want)
			// Neither sign-in is ended or changed.
			p.works(older, c.older.grant)
			p.works(latest, c.latest.grant)
			p.restart()
			p.shows(client, c.want)
		})
	}
}

func TestListLeavesOutDeadSignIns(t *testing.T) {
	setup := func(t *testing.T) (p *panel, client string, older, latest map[string]any) {
		p = newPanel(t, server.Config{})
		client = register(t, p.base, back)
		older = p.signInOffline(client, "capture", true)
		latest = p.signInOffline(client, "read", false)
		return
	}
	const wide, narrow = "capture sensitive offline_access", "read offline_access"

	t.Run("older expired", func(t *testing.T) {
		p, client, older, _ := setup(t)
		p.expire(client, "access_token", "refresh_token")
		p.shows(client, narrow)
		if status, _ := p.renew(client, older); status == 200 {
			t.Error("an expired sign-in renewed")
		}
	})
	t.Run("only the older access token expired", func(t *testing.T) {
		p, client, older, _ := setup(t)
		p.expire(client, "access_token")
		p.shows(client, wide)
		if status, out := p.renew(client, older); status != 200 {
			t.Error("renewal:", status, out)
		}
	})
	t.Run("only the older refresh token expired", func(t *testing.T) {
		p, client, older, _ := setup(t)
		p.expire(client, "refresh_token")
		p.shows(client, wide)
		p.works(older, "capture")
	})
	t.Run("older signed out", func(t *testing.T) {
		p, client, older, _ := setup(t)
		p.signOut(client, older["refresh_token"].(string), "refresh_token")
		p.shows(client, narrow)
		p.restart()
		p.shows(client, narrow)
	})
	t.Run("revoked by the owner, then approved again", func(t *testing.T) {
		p, client, _, _ := setup(t)
		if err := repository.Revoke(p.state, client); err != nil {
			t.Fatal(err)
		}
		p.signInOffline(client, "read", false)
		p.shows(client, narrow)
	})
	t.Run("renewal of the older", func(t *testing.T) {
		p, client, older, _ := setup(t)
		status, renewed := p.renew(client, older)
		if status != 200 {
			t.Fatal(status, renewed)
		}
		p.shows(client, wide)
		p.restart()
		p.shows(client, wide)
		// The spent token behind a renewal does not keep a signed-out sign-in on the list.
		p.signOut(client, renewed["refresh_token"].(string), "refresh_token")
		p.shows(client, narrow)
	})
	t.Run("older stopped by reuse of a spent token", func(t *testing.T) {
		p, client, older, _ := setup(t)
		if status, out := p.renew(client, older); status != 200 {
			t.Fatal(status, out)
		}
		if status, _ := p.renew(client, older); status == 200 {
			t.Fatal("a spent token renewed")
		}
		p.shows(client, narrow)
	})
}

func TestListKeepsClientsApart(t *testing.T) {
	p := newPanel(t, server.Config{})
	one, two := register(t, p.base, back), register(t, p.base, back)
	p.signInOffline(one, "capture", true)
	p.signInOffline(two, "read", false)
	p.signInOffline(one, "read", false)
	p.shows(one, "capture sensitive offline_access")
	p.shows(two, "read offline_access")
}

// A client that never asked for renewal gets an access token only. It is live all the same.
func TestListShowsAccessOnlySignIn(t *testing.T) {
	var id string
	doc := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"client_id": id, "client_name": "doc", "redirect_uris": []string{back},
			"token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code"}})
	}))
	defer doc.Close()
	id = doc.URL + "/client.json"
	fetch := retryablehttp.NewClient()
	fetch.HTTPClient, fetch.RetryMax, fetch.Logger = doc.Client(), 0, nil
	p := newPanel(t, server.Config{MetadataClient: fetch})
	tok := p.approve(id, "capture", false, "")
	if tok["refresh_token"] != nil {
		t.Fatal("got a refresh token")
	}
	p.works(tok, "capture")
	p.shows(id, "capture")

	// The line is dated by the latest of several, every time it is read.
	time.Sleep(1100 * time.Millisecond)
	between := time.Now().Truncate(time.Second)
	p.approve(id, "read", false, "")
	for range 40 {
		list, err := repository.Agents(p.state)
		if err != nil {
			t.Fatal(err)
		}
		if len(list) != 1 || list[0].Since.Before(between) {
			t.Fatal("not dated by the latest sign-in:", list, between)
		}
	}
}

// signInOffline is signIn by a client that asks to stay signed in.
func (p *panel) signInOffline(client, grant string, sensitive bool) map[string]any {
	p.t.Helper()
	return p.approve(client, grant, sensitive, "offline_access")
}

func (p *panel) sql(query string, args ...any) {
	p.t.Helper()
	db, err := sql.Open("sqlite", p.state+"?_pragma=busy_timeout(5000)")
	if err != nil {
		p.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(query, args...); err != nil {
		p.t.Fatal(err)
	}
}

// A renewal is written in three steps: the old token is spent, then the new access token,
// then the new refresh token. Stopping a step leaves what a list in between would read.
func TestListDuringRenewal(t *testing.T) {
	const wide, narrow = "capture sensitive offline_access", "read offline_access"
	halfway := func(t *testing.T, stopAt, scope string) (p *panel, client string, older map[string]any) {
		p = newPanel(t, server.Config{})
		client = register(t, p.base, back)
		older = p.signInOffline(client, "capture", true)
		p.signInOffline(client, "read", false)
		p.sql(`CREATE TRIGGER stop BEFORE INSERT ON ops WHEN NEW.op = '` + stopAt + `' BEGIN SELECT RAISE(ABORT, 'stopped'); END`)
		form := url.Values{"grant_type": {"refresh_token"}, "client_id": {client}, "refresh_token": {older["refresh_token"].(string)}}
		if scope != "" {
			form.Set("scope", scope)
		}
		if status, _ := token(t, p.base, form); status == 200 {
			t.Fatal("the renewal was not stopped")
		}
		p.sql("DROP TRIGGER stop")
		return
	}
	for name, at := range map[string]struct{ stop, scope string }{
		"old token spent":                          {"access", ""},
		"new access token written":                 {"refresh", ""},
		"new access token asks for less than held": {"refresh", "offline_access"},
	} {
		t.Run(name, func(t *testing.T) {
			p, client, _ := halfway(t, at.stop, at.scope)
			p.shows(client, wide)
			p.restart()
			p.shows(client, wide)
		})
	}
	t.Run("then signed out", func(t *testing.T) {
		p, client, older := halfway(t, "access", "")
		p.signOut(client, older["refresh_token"].(string), "refresh_token")
		p.shows(client, narrow)
	})
	t.Run("then the spent token used again", func(t *testing.T) {
		p, client, older := halfway(t, "access", "")
		if status, _ := p.renew(client, older); status == 200 {
			t.Fatal("a spent token renewed")
		}
		p.shows(client, narrow)
	})
	t.Run("then revoked by the owner", func(t *testing.T) {
		p, client, _ := halfway(t, "access", "")
		if err := repository.Revoke(p.state, client); err != nil {
			t.Fatal(err)
		}
		p.signInOffline(client, "read", false)
		p.shows(client, narrow)
	})
	t.Run("then past its end", func(t *testing.T) {
		p, client, _ := halfway(t, "access", "")
		p.expire(client, "access_token", "refresh_token")
		p.shows(client, narrow)
	})
	// A renewal that loses the race with a sign-out still records that it spent the token.
	t.Run("spent after a sign-out", func(t *testing.T) {
		p := newPanel(t, server.Config{})
		client := register(t, p.base, back)
		older := p.signInOffline(client, "capture", true)
		p.signInOffline(client, "read", false)
		p.signOut(client, older["refresh_token"].(string), "refresh_token")
		p.sql(`INSERT INTO ops(at, op, data) SELECT unixepoch(), 'rotate', json_object('ID', json_extract(data, '$.ID'),
			'Signature', json_extract(data, '$.Signature')) FROM ops WHERE op = 'refresh' ORDER BY n LIMIT 1`)
		p.shows(client, narrow)
	})
}
