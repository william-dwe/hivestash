package server

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	"authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/compose"
	"authelia.com/provider/oauth2/handler/cimd"
	"authelia.com/provider/oauth2/handler/rfc7591"

	"github.com/william-dwe/hivestash/server/internal/repository"
)

// documentScopes lets every metadata document client ask for any scope. Such documents
// rarely list scopes, and the owner picks what is actually granted.
type documentScopes struct{}

func (documentScopes) FilterClientRegistrationMetadata(_ context.Context, _ oauth2.Client, m *oauth2.ClientRegistrationMetadata) error {
	m.Scope = strings.Join(repository.ClientScopes(), " ")
	return nil
}

// localhostAsLoopback checks a metadata document with http://localhost redirects read as
// http://127.0.0.1. The library's validator refuses the name, but Claude Code's document
// lists it and the library's redirect matching already accepts it.
type localhostAsLoopback struct {
	next oauth2.ClientRegistrationValidator
}

func (v localhostAsLoopback) ValidateClientRegistrationMetadata(ctx context.Context, c oauth2.Client, m *oauth2.ClientRegistrationMetadata) error {
	checked := *m
	checked.RedirectURIs = slices.Clone(m.RedirectURIs)
	for i, raw := range checked.RedirectURIs {
		if u, err := url.Parse(raw); err == nil && u.Scheme == "http" && u.Hostname() == "localhost" {
			u.Host = strings.Replace(u.Host, "localhost", "127.0.0.1", 1)
			checked.RedirectURIs[i] = u.String()
		}
	}
	return v.next.ValidateClientRegistrationMetadata(ctx, c, &checked)
}

// newProvider sets up the OAuth library for one address.
func newProvider(c Config, sessions *repository.SessionRepository, secret []byte) (oauth2.Provider, error) {
	resource := c.BaseURL + "/mcp"
	config := &oauth2.Config{
		Issuer:                c.BaseURL,
		GlobalSecret:          secret,
		AccessTokenLifespan:   time.Hour,
		RefreshTokenLifespan:  30 * 24 * time.Hour,
		AuthorizeCodeLifespan: 5 * time.Minute,
		RefreshTokenScopes:    []string{}, // every grant gets a refresh token
		ScopeStrategy:         oauth2.ExactScopeStrategy,
		// This server has one resource, so every client may ask for it and nothing else.
		ResourceStrategy: func(_, requested []string) error {
			for _, r := range requested {
				if r != resource {
					return oauth2.ErrInvalidTarget.WithHintf("The only resource here is %s.", resource)
				}
			}
			return nil
		},
	}
	compose.ApplyOAuth21Profile(config)
	fetch := c.MetadataClient
	if fetch == nil {
		fetch = oauth2.NewSpecialUseAddressGuardedHTTPClient()
	}
	resolver, err := cimd.NewResolver(cimd.Config{
		Storage:                  sessions,
		HTTPClient:               fetch,
		ValidatorConfig:          config,
		Scopes:                   repository.ClientScopes(),
		TokenEndpointAuthMethods: []string{"none"},
		Filter:                   documentScopes{},
		Validators:               []oauth2.ClientRegistrationValidator{localhostAsLoopback{rfc7591.NewLocalMetadataDocumentValidator(config)}},
	})
	if err != nil {
		return nil, err
	}
	config.ClientIDMetadataDocumentResolver = resolver
	return compose.Compose(config, sessions, compose.NewOAuth2HMACStrategy(config),
		compose.OAuth2AuthorizeExplicitFactory,
		compose.OAuth2RefreshTokenGrantFactory,
		compose.OAuth2PKCEFactory,
		compose.OAuth2TokenIntrospectionFactory,
		compose.OAuth2TokenRevocationFactory,
	), nil
}
