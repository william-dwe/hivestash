// Command hivestash sets up, checks and adds to a hivestash-db.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/secrets"
	"github.com/william-dwe/hivestash/server/internal/server"
	"github.com/william-dwe/hivestash/server/internal/vault"
	"github.com/william-dwe/hivestash/templates"
)

const usage = `usage:
  hivestash init <db> -domains a,b,c     set up a hivestash-db (keeps existing files)
  hivestash add <db> <inbox file> -source S -author A [-sensitivity normal] [-date YYYY-MM-DD]
  hivestash id                           new page id
  hivestash validate <db>
  hivestash index <db>                   regenerate index.md
  hivestash serve                        MCP tools and sign-in (settings from the environment)
  hivestash committer                    the only writer of a hivestash-db
  hivestash skills approve <name> -asset A
                                         read a committed skill and let agents that hold the asset load it;
                                         run where serve runs
  hivestash skills withdraw <name>       stop serving it
  hivestash hash-password                hash the owner password read from stdin
  hivestash agents <sign-in db>          list sign-ins
  hivestash revoke <sign-in db> <client> sign an agent out
  hivestash scan <file>...               look for secrets
  hivestash pre-commit [-code]           check staged changes; -code scans for secrets only`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "hivestash:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	cmd, args := args[0], args[1:]
	switch {
	case cmd == "serve" && len(args) == 0:
		return server.Serve()
	case cmd == "committer" && len(args) == 0:
		return server.Commit()
	case cmd == "skills":
		return server.SkillsCommand(args)
	case cmd == "hash-password" && len(args) == 0:
		return hashPassword()
	case cmd == "agents" && len(args) == 1:
		return listAgents(args[0])
	case cmd == "revoke" && len(args) == 2:
		return repository.Revoke(args[0], args[1])
	case cmd == "id" && len(args) == 0:
		fmt.Println(vault.NewID(time.Now()))
		return nil
	case cmd == "init" && len(args) >= 1:
		fs := flag.NewFlagSet("init", flag.ContinueOnError)
		domains := fs.String("domains", "", "comma-separated knowledge domains")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		return templates.Init(args[0], strings.FieldsFunc(*domains, func(r rune) bool { return r == ',' }))
	case cmd == "add" && len(args) >= 2:
		var c vault.Capture
		fs := flag.NewFlagSet("add", flag.ContinueOnError)
		fs.StringVar(&c.Source, "source", "", "where it came from")
		fs.StringVar(&c.Author, "author", "", "who captured it")
		fs.StringVar(&c.Sensitivity, "sensitivity", "", "normal or sensitive (default sensitive)")
		fs.StringVar(&c.Date, "date", "", "YYYY-MM-DD (default today)")
		if err := fs.Parse(args[2:]); err != nil {
			return err
		}
		id, err := vault.Add(args[0], args[1], c)
		if err == nil {
			fmt.Printf("%s\ncite as [src:%s]\n", id, id[:16])
		}
		return err
	case cmd == "validate" && len(args) == 1:
		return validate(args[0])
	case cmd == "index" && len(args) == 1:
		return vault.Index(args[0])
	case cmd == "scan" && len(args) >= 1:
		bad := false
		for _, p := range args {
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, f := range secrets.Scan(b) {
				bad = true
				fmt.Printf("%s: %s\n", p, f)
			}
		}
		if bad {
			return errors.New("possible secrets found")
		}
		return nil
	case cmd == "pre-commit":
		return preCommit(len(args) == 1 && args[0] == "-code")
	}
	return errors.New(usage)
}

func validate(dir string) error {
	r, err := vault.Validate(dir)
	if err != nil {
		return err
	}
	for _, w := range r.Warnings {
		fmt.Println("warning:", w)
	}
	for _, e := range r.Errors {
		fmt.Println("error:", e)
	}
	fmt.Printf("%d pages, %d raw items, %d errors, %d warnings\n", len(r.Pages), r.RawItems, len(r.Errors), len(r.Warnings))
	if len(r.Errors) > 0 {
		return errors.New("validation failed")
	}
	return nil
}

func git(args ...string) ([]byte, error) {
	c := exec.Command("git", args...)
	c.Stderr = os.Stderr
	return c.Output()
}

func staged(filter string) ([]string, error) {
	out, err := git("diff", "--cached", "--no-renames", "--name-only", "-z", "--diff-filter="+filter)
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 }), err
}

// preCommit runs from the repository root, as Git hooks do.
func preCommit(codeOnly bool) error {
	files, err := staged("ACMT")
	if err != nil {
		return err
	}
	bad := false
	for _, p := range files {
		b, err := git("cat-file", "blob", ":"+p)
		if err != nil {
			return err
		}
		for _, f := range secrets.Scan(b) {
			bad = true
			fmt.Printf("%s: %s\n", p, f)
		}
	}
	if bad {
		return errors.New("possible secrets staged; commit refused")
	}
	if codeOnly {
		return nil
	}
	changed, err := staged("MDT")
	if err != nil {
		return err
	}
	for _, p := range changed {
		if strings.HasPrefix(p, "raw/") && !strings.HasSuffix(p, ".meta.json") {
			return fmt.Errorf("%s: raw items are never edited or deleted", p)
		}
	}
	// ponytail: validates the working tree, not the index; stage whole changes.
	return validate(".")
}
