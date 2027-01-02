package usecase_test

import (
	"slices"
	"testing"

	"github.com/william-dwe/hivestash/server/internal/entity"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// What every permission allows. The rows for save, capture and maintain must not change:
// keys and sign-ins made before read existed hold them.
func TestWhatEachPermissionAllows(t *testing.T) {
	for scope, want := range map[string]struct{ read, save bool }{
		"read":    {true, false},
		"save":    {false, true},
		"capture": {true, true}, "maintain": {true, true},
		"": {}, "Read": {}, "read ": {}, "write": {}, "admin": {}, "sensitive": {}, "offline_access": {},
	} {
		a := entity.Agent{Roles: entity.RolesOf([]string{scope})}
		if a.CanRead() != want.read || a.CanSave() != want.save {
			t.Errorf("%q: read %v, save %v", scope, a.CanRead(), a.CanSave())
		}
	}
}

func TestGrantRead(t *testing.T) {
	private, public := usecase.NewAccessUsecase(nil, false, nil), usecase.NewAccessUsecase(nil, true, nil)
	for _, tc := range []struct {
		access             usecase.AccessUsecase
		sensitive, offline bool
		want               []string
	}{
		{private, false, false, []string{"read"}},
		{private, true, true, []string{"read", "sensitive", "offline_access"}},
		{public, true, false, []string{"read"}},
	} {
		if got, ok := tc.access.Grant("read", tc.sensitive, tc.offline); !ok || !slices.Equal(got, tc.want) {
			t.Error(got, ok, "want", tc.want)
		}
	}
	if got := public.Effective([]string{"read", "sensitive"}); !slices.Equal(got, []string{"read"}) {
		t.Error("public:", got)
	}
	for _, choice := range []string{"", "Read", "read ", " read", "read capture", "read+sensitive", "read,capture",
		"write", "admin", "sensitive", "offline_access"} {
		if got, ok := private.Grant(choice, true, true); ok || got != nil {
			t.Errorf("granted %q: %v", choice, got)
		}
	}
}
