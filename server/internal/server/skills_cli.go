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
	"unicode"

	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

const skillsUsage = "usage: hivestash skills approve <name> | hivestash skills withdraw <name>"

// SkillsCommand is the owner's command, set up as serve is. Run it where serve runs.
func SkillsCommand(args []string) error {
	return ManageSkills(env("HIVESTASH_DB", "/data"), filepath.Join(env("HIVESTASH_STATE", "/state"), approvedSkills),
		args, os.Stdin, os.Stdout)
}

// ManageSkills approves or withdraws a skill of the hivestash-db in db, in the list at approvals.
// Approving shows every committed file and asks for the name. What is approved is the version
// that was shown.
func ManageSkills(db, approvals string, args []string, in io.Reader, out io.Writer) error {
	if len(args) != 2 {
		return errors.New(skillsUsage)
	}
	verb, name := args[0], args[1]
	skills := usecase.NewSkillApprovalUsecase(repository.NewHivestashDBReader(db), repository.NewSkillApprovalRepository(approvals))
	switch verb {
	case "withdraw":
		if err := skills.Withdraw(name); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Not approved:", visible(name))
		return err
	case "approve":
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
		fmt.Fprintf(out, "file: %s\n| %s\n\n", visible(f.Path), strings.ReplaceAll(visible(f.Text), "\n", "\n| "))
	}
	sensitive := "no"
	if s.Sensitive {
		sensitive = "yes"
	}
	fmt.Fprintf(out, "skill: %s\nfiles: %d, all shown above as committed\nsensitive: %s\nversion: %s\nType the skill's name to approve it: ",
		s.Name, len(s.Files), sensitive, s.Version)
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if strings.TrimSpace(answer) != s.Name {
		return errors.New("not approved")
	}
	if err := skills.Approve(ctx, s.Name, s.Version); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Approved.")
	return err
}

// visible writes out characters that a terminal would obey or not show, such as escape codes,
// carriage returns and text direction marks.
func visible(text string) string {
	var out strings.Builder
	for _, r := range strings.ReplaceAll(text, "\r\n", "\n") {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) ||
			unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)) {
			fmt.Fprintf(&out, "<%U>", r)
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}
