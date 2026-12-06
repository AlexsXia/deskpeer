//go:build !windows

package main

import "syngnat.top/deskpeer/internal/terminal"

func startLocalTerminalSession(cols, rows int) (*terminal.Session, error) {
	return terminal.Start(terminal.Options{
		Cols: cols,
		Rows: rows,
	})
}
