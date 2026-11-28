package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"syngnat.top/deskpeer/internal/unattended"
)

func runUnattendedCommand(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: deskpeer-agent unattended set|disable|status [--config <path>]")
	}
	switch args[0] {
	case "set":
		reader := bufio.NewReader(os.Stdin)
		password, err := reader.ReadString('\n')
		if err != nil && len(password) == 0 {
			return err
		}
		if err := unattended.SetPassword(unattendedPath(), strings.TrimSpace(password)); err != nil {
			return err
		}
		fmt.Println("unattended access enabled")
	case "disable":
		if err := unattended.Disable(unattendedPath()); err != nil {
			return err
		}
		fmt.Println("unattended access disabled")
	case "status":
		state, err := unattended.Load(unattendedPath())
		if err != nil {
			return err
		}
		fmt.Printf("enabled=%t updated_at=%s\n", state.Enabled, state.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"))
	default:
		return fmt.Errorf("unknown unattended command %q", args[0])
	}
	return nil
}
