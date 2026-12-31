package vault

import (
	"strings"
	"testing"
)

func TestSetVerification(t *testing.T) {
	page := "---\nid: x\ntitle: T\nverification_status: unverified\nsensitivity: normal\n---\nverified_by: not a field\n"
	got, err := SetVerification(page, true, "2030-01-02")
	want := strings.Replace(page, "verification_status: unverified\n", "verification_status: verified\nverified_at: 2030-01-02\nverified_by: me\n", 1)
	if err != nil || got != want {
		t.Fatalf("%v\n%s", err, got)
	}
	if back, err := SetVerification(got, false, ""); err != nil || back != page {
		t.Fatalf("%v\n%s", err, back)
	}
	if _, err := SetVerification("no frontmatter", true, "2030-01-02"); err == nil {
		t.Error("changed a page that cannot be read")
	}
}
