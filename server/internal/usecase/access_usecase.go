package usecase

import (
	"errors"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/william-dwe/hivestash/server/internal/entity"
)

const maxClients = 100

// Permissions are what the owner picks from when approving an agent. "read" is read-only
// and "capture" is read and write.
func Permissions() []string {
	return []string{entity.ScopeRead, entity.ScopeSave, entity.ScopeCapture, entity.ScopeMaintain}
}

// ClientStore is the part of the sign-in records that registration needs.
type ClientStore interface {
	SaveClient(id, name string, redirects []string) error
	ClientCount() int
	KeyByHash(hash string) (entity.Agent, error)
}

// AccessUsecase decides which clients may register and what a sign-in grants.
type AccessUsecase interface {
	Register(id, name string, redirects []string) error
	// Grant returns the scopes for an approval, or false if the choice is not a permission.
	Grant(choice string, sensitive, offline bool) ([]string, bool)
	// GrantAssets returns the assets for an approval, or false if one is not in the config.
	GrantAssets(picked []string) ([]string, bool)
	// Assets are those the owner may pick from, general first.
	Assets() []string
	// Effective returns what granted scopes are worth on this address.
	Effective(granted []string) []string
	// Key returns the agent a key was made for. Keys work on the private address only.
	Key(key string) (entity.Agent, bool)
}

type accessUsecaseImpl struct {
	clients ClientStore
	public  bool
	assets  AssetList
	mu      sync.Mutex
}

// NewAccessUsecase applies the public rules if public is set. Nil assets knows none.
func NewAccessUsecase(clients ClientStore, public bool, assets AssetList) AccessUsecase {
	return &accessUsecaseImpl{clients: clients, public: public, assets: assets}
}

func (u *accessUsecaseImpl) Assets() []string {
	if u.assets == nil {
		return nil
	}
	return generalFirst(u.assets.Assets())
}

func (u *accessUsecaseImpl) GrantAssets(picked []string) ([]string, bool) {
	return pickAssets(u.Assets(), picked)
}

// IsLoopback reports whether host names this machine.
func IsLoopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// Register stores a public client. Redirects must be HTTPS, or HTTP on loopback.
func (u *accessUsecaseImpl) Register(id, name string, redirects []string) error {
	if len(redirects) == 0 || len(redirects) > 10 {
		return errors.New("give between 1 and 10 redirect URIs")
	}
	for _, r := range redirects {
		p, err := url.Parse(r)
		if err != nil || p.Fragment != "" || p.User != nil || p.Host == "" ||
			p.Scheme != "https" && !(p.Scheme == "http" && IsLoopback(p.Hostname())) {
			return errors.New("redirect URIs must be https, or http on loopback")
		}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.clients.ClientCount() >= maxClients {
		return errors.New("too many registered clients")
	}
	return u.clients.SaveClient(id, name, redirects)
}

func (u *accessUsecaseImpl) Grant(choice string, sensitive, offline bool) ([]string, bool) {
	if !slices.Contains(Permissions(), choice) {
		return nil, false
	}
	scopes := []string{choice}
	if sensitive && !u.public {
		scopes = append(scopes, entity.ScopeSensitive)
	}
	if offline {
		scopes = append(scopes, entity.ScopeOffline)
	}
	return scopes, true
}

func (u *accessUsecaseImpl) Key(key string) (entity.Agent, bool) {
	if u.public || !strings.HasPrefix(key, KeyPrefix) {
		return entity.Agent{}, false
	}
	a, err := u.clients.KeyByHash(hashKey(key))
	return a, err == nil
}

// Effective: whatever was granted, public connections get neither sensitive content
// nor maintain.
func (u *accessUsecaseImpl) Effective(granted []string) []string {
	scopes := slices.Clone(granted)
	if !u.public {
		return scopes
	}
	scopes = slices.DeleteFunc(scopes, func(s string) bool { return s == entity.ScopeSensitive })
	for i := range scopes {
		if scopes[i] == entity.ScopeMaintain {
			scopes[i] = entity.ScopeCapture
		}
	}
	return scopes
}
