package oauth

import (
	"net/url"
	"testing"
)

func TestOnThisComputer(t *testing.T) {
	for raw, want := range map[string]bool{
		"http://localhost/cb": true, "http://localhost:4567/cb": true, "http://127.0.0.1/cb": true,
		"http://127.0.0.1:65535/cb?x=1": true, "http://[::1]/cb": true, "http://[::1]:4567/cb": true,
		"HTTP://localhost/cb": true, // url.Parse lowers the scheme, as browsers do

		"https://localhost/cb": false, "https://127.0.0.1/cb": false, "https://[::1]/cb": false,
		"https://agent.example/cb": false, "http://agent.example/cb": false, "http://192.168.1.2/cb": false,
		"http://localhost.example.com/cb": false, "http://127.0.0.1.example.com/cb": false,
		"http://localhost@example.com/cb": false, "http://example.com@localhost/cb": false, "http://@localhost/cb": false,
		"http://localhost./cb": false, "http://LOCALHOST/cb": false, "http://127.0.0.2/cb": false, "http://127.1/cb": false,
		"http://0.0.0.0/cb": false, "http://[::ffff:127.0.0.1]/cb": false, "http://[0:0:0:0:0:0:0:1]/cb": false,
		"http://[::1%25lo]/cb": false, "http:localhost/cb": false, "cursor://localhost/cb": false, "/cb": false,
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(raw, err)
		}
		if got := onThisComputer(u); got != want {
			t.Errorf("%s: %v, want %v", raw, got, want)
		}
	}
	if onThisComputer(nil) {
		t.Error("no address")
	}
}
