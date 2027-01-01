package usecase

import (
	"testing"
	"testing/synctest"
	"time"
)

type anyPassword struct{}

func (anyPassword) Check(string) error { return nil }

// Both ways the server makes a session store: Serve's, and the panel's own.
func TestDashboardSignInLastsTwelveHours(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		shared := NewDashboardSessions()
		panel := NewAdminPanelUsecase(AdminPanelUsecaseConfig{OwnerUsecase: anyPassword{}})
		one := shared.Start()
		two, err := panel.Login("")
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(12*time.Hour - time.Second)
		if !shared.SignedIn(one) || !panel.SignedIn(two) {
			t.Error("signed out before 12 hours")
		}
		time.Sleep(time.Second)
		if shared.SignedIn(one) || panel.SignedIn(two) {
			t.Error("still signed in after 12 hours")
		}
	})
}
