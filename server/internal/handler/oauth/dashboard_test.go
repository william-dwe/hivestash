package oauth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"authelia.com/provider/oauth2"
)

// spyProvider stands in for the OAuth library and notes the cookie it was handed.
type spyProvider struct {
	oauth2.Provider
	calls  int
	cookie string
}

func (p *spyProvider) NewAuthorizeRequest(_ context.Context, r *http.Request) (oauth2.AuthorizeRequester, error) {
	p.calls++
	p.cookie = r.Header.Get("Cookie")
	return nil, errors.New("stop here")
}

func (p *spyProvider) WriteAuthorizeError(context.Context, http.ResponseWriter, oauth2.AuthorizeRequester, error) {
}

type spySessions struct{ asked string }

func (s *spySessions) SignedIn(session string) bool {
	s.asked = session
	return true
}

func TestSessionCookieNeverReachesTheLibrary(t *testing.T) {
	for _, public := range []bool{false, true} {
		for _, method := range []string{"GET", "POST"} {
			provider, sessions := &spyProvider{}, &spySessions{}
			h := NewConsentHandler(ConsentHandlerConfig{BaseURL: "https://kb.example.test", Public: public,
				Provider: provider, Dashboard: sessions})
			r := httptest.NewRequest(method, "/authorize", nil)
			r.AddCookie(&http.Cookie{Name: dashboardCookie, Value: "the-session"})
			h.Authorize(httptest.NewRecorder(), r)
			if provider.calls != 1 || provider.cookie != "" {
				t.Error(method, public, "the library was handed:", provider.calls, provider.cookie)
			}
			if !public && sessions.asked != "the-session" {
				t.Error(method, "the session was not read first:", sessions.asked)
			}
		}
	}
}
