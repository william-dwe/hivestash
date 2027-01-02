// Package templates holds the generic files a new hivestash-db starts with.
package templates

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// Agents holds the generic rules.
//
//go:embed AGENTS.md
var Agents string

// EarlierAgents holds the SHA-256, with LF line ends, of each AGENTS.md released before this
// one. Add the old one's here whenever AGENTS.md changes.
var EarlierAgents = []string{
	"af8b0d9da4dcb71fb75699b8076170389abf0195c51800f7cc134f05aa01f14b",
	"0b33863323ba22581cc3657f4d107b9eb66dfd66e0466b63c44bab650c6c165d",
	"39cf1f0910463953bda24fb200ec0cdaccb5bfa52f1f05c3683827081f94d6d5",
	"7080524987a086b889ae44b457df20ca345f4f8da5fa009754a697c1e0b9f4ff",
}

var domainRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Init creates the hivestash-db layout in dir. It never overwrites a file.
func Init(dir string, domains []string) error {
	if len(domains) == 0 {
		return errors.New("give at least one domain with -domains")
	}
	folders := []string{"inbox", "raw", "skills", "wiki"}
	for _, d := range domains {
		if !domainRe.MatchString(d) {
			return errors.New("domains are lowercase letters, digits and hyphens")
		}
		folders = append(folders, "wiki/"+d)
	}
	config, err := json.MarshalIndent(map[string]any{
		"domains": domains, "access_mode": "private", "blocklist": []string{}, "hosts": []string{},
		"max_attachment_bytes": 5 << 20, "assets": []string{"general"},
	}, "", "  ")
	if err != nil {
		return err
	}
	files := map[string]string{
		"config":       string(config) + "\n",
		"AGENTS.md":    Agents,
		"index.md":     "# Index\n",
		"log.md":       "# Log\n",
		"conflicts.md": "# Conflicts\n\n## Open\n\n## Resolved\n\n## Dismissed\n",
		".gitignore":   ".env\n.env.*\n",
	}
	for _, f := range folders {
		if err := os.MkdirAll(filepath.Join(dir, f), 0o700); err != nil {
			return err
		}
		files[f+"/.gitkeep"] = ""
	}
	for name, content := range files {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, werr := f.WriteString(content)
		if err := errors.Join(werr, f.Close()); err != nil {
			return err
		}
	}
	return nil
}
