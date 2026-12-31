package secrets

import "testing"

func TestScan(t *testing.T) {
	// Built from parts so this file does not trip the scanner itself.
	key := "pass" + "word"
	for line, want := range map[string]int{
		key + ": hunter2hunter2":        1,
		key + ` = "Xk9.pQ2(zz8"`:        1,
		key + `: os.Getenv("PASSWORD")`: 0,
		"the " + key + " is stored":     0,
	} {
		if got := len(Scan([]byte(line))); got != want {
			t.Errorf("%q: %d findings, want %d", line, got, want)
		}
	}
}
