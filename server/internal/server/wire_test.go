package server

import "testing"

// The public handler refuses a session on its own, so only the wiring itself shows what
// Serve hands to each address.
func TestWireSharesSessionsWithThePrivateAddressOnly(t *testing.T) {
	t.Setenv("HIVESTASH_PRIVATE_URL", "https://private.example.test")
	t.Setenv("HIVESTASH_PUBLIC_URL", "https://public.example.test")
	for _, panel := range []string{"127.0.0.1:0", ""} {
		t.Setenv("HIVESTASH_PANEL_ADDR", panel)
		w := wire()
		if len(w.addresses) != 2 || w.addresses[0].config.Public || !w.addresses[1].config.Public {
			t.Fatal("addresses:", w.addresses)
		}
		private, public := w.addresses[0].config.Dashboard, w.addresses[1].config.Dashboard
		if public != nil {
			t.Error("the public address has the dashboard sessions")
		}
		if panel == "" {
			if w.panel != nil || private != nil {
				t.Error("no panel, but sessions were wired")
			}
			continue
		}
		if w.panel == nil || private == nil || private != w.panel.Sessions {
			t.Error("the panel and the private address do not share sessions")
		}
	}
}
