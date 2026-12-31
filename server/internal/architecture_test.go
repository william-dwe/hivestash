// Package internal_test keeps the layers apart: entity <- repository, client <- usecase <-
// handler <- server. See docs/architecture.md.
package internal_test

import (
	"go/build"
	"slices"
	"strings"
	"testing"
)

const module = "github.com/william-dwe/hivestash/"

func TestLayers(t *testing.T) {
	internal := module + "server/internal/"
	// What each layer may import from this module.
	allowed := map[string][]string{
		"entity":     {},
		"errorlist":  {},
		"middleware": {},
		"repository": {"entity", "errorlist", "vault"},
		"client":     {"entity", "errorlist"},
		"usecase":    {"client", "entity", "errorlist", "repository", "secrets", "vault"},
		"handler":    {"entity", "errorlist", "usecase"},
	}
	for _, dir := range []string{"mcptool", "oauth", "socket", "adminpanel"} {
		allowed["handler/"+dir] = allowed["handler"]
	}
	delete(allowed, "handler")
	for layer, may := range allowed {
		p, err := build.ImportDir(layer, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range p.Imports {
			if rest, ok := strings.CutPrefix(imp, module); ok {
				if name, ok := strings.CutPrefix(imp, internal); !ok || !slices.Contains(may, name) {
					t.Errorf("%s must not import %s", layer, rest)
				}
			}
			if (layer == "entity" || layer == "usecase") && (imp == "net/http" || imp == "database/sql" || imp == "os") {
				t.Errorf("%s must not import %s", layer, imp)
			}
		}
	}
}
