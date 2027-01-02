package server

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/usecase"
	"github.com/william-dwe/hivestash/server/internal/vault"
)

const skillsUsage = "usage: hivestash skills approve <name> -asset <asset> | hivestash skills withdraw <name>"

// SkillsCommand is the owner's command, set up as serve is. Run it where serve runs.
func SkillsCommand(args []string) error {
	return ManageSkills(env("HIVESTASH_DB", "/data"), filepath.Join(env("HIVESTASH_STATE", "/state"), approvedSkills),
		args, os.Stdin, os.Stdout)
}

// ManageSkills approves or withdraws a skill of the hivestash-db in db, in the list at approvals.
// Approving shows every committed file and asks for the name. What is approved is the version
// that was shown, for the agents that hold the asset.
func ManageSkills(db, approvals string, args []string, in io.Reader, out io.Writer) error {
	if len(args) < 2 {
		return errors.New(skillsUsage)
	}
	verb, name, asset := args[0], args[1], ""
	if verb == "approve" && len(args) == 4 && args[2] == "-asset" {
		asset = args[3]
	} else if len(args) != 2 {
		return errors.New(skillsUsage)
	}
	skills := usecase.NewSkillApprovalUsecase(repository.NewHivestashDBReader(db), repository.NewSkillApprovalRepository(approvals))
	switch verb {
	case "withdraw":
		if err := skills.Withdraw(name); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Not approved:", shown(name))
		return err
	case "approve":
		if asset == "" {
			return errors.New("say which asset the skill belongs to\n" + skillsUsage)
		}
	default:
		return errors.New(skillsUsage)
	}
	ctx := context.Background()
	s, err := skills.Review(ctx, name)
	if err != nil {
		return err
	}
	// Every line of a file starts with "| ", so that none can pass for a line of this command.
	for _, f := range s.Files {
		fmt.Fprintf(out, "file: %s\n| %s\n\n", shown(f.Path), strings.ReplaceAll(shown(f.Text), "\n", "\n| "))
	}
	sensitive := "no"
	if s.Sensitive {
		sensitive = "yes"
	}
	fmt.Fprintf(out, "skill: %s\nfiles: %d, all shown above as committed\nsensitive: %s\nasset: %s\nversion: %s\nType the skill's name to approve it: ",
		s.Name, len(s.Files), sensitive, shown(asset), s.Version)
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if strings.TrimSpace(answer) != s.Name {
		return errors.New("not approved")
	}
	if err := skills.Approve(ctx, s.Name, s.Version, asset, nil); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Approved.")
	return err
}

// shown is vault.Visible for a terminal, which takes CR LF for an ordinary line end.
func shown(text string) string { return vault.Visible(strings.ReplaceAll(text, "\r\n", "\n")) }
