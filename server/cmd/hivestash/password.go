package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/william-dwe/hivestash/server/internal/repository"
	"github.com/william-dwe/hivestash/server/internal/usecase"
)

// hashPassword reads one line from standard input, so it stays out of the shell history.
func hashPassword() error {
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if line = strings.TrimRight(line, "\r\n"); line == "" && err != nil {
		return err
	}
	h, err := usecase.HashPassword(line)
	if err == nil {
		fmt.Println(h)
	}
	return err
}

func listAgents(db string) error {
	list, err := repository.Agents(db)
	for _, a := range list {
		fmt.Printf("%s  %q  %s  %v  assets: %v\n", a.Since.Format("2006-01-02 15:04"), a.Name, a.ClientID, a.Scopes, a.Assets)
	}
	return err
}
