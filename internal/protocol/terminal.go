package protocol

import (
	"encoding/base64"
	"errors"
	"fmt"
)

const (
	TerminalMsgOpen   = "open"
	TerminalMsgReady  = "ready"
	TerminalMsgInput  = "input"
	TerminalMsgOutput = "output"
	TerminalMsgResize = "resize"
	TerminalMsgClose  = "close"
	TerminalMsgExit   = "exit"
	TerminalMsgError  = "error"

	TerminalDefaultCols = 100
	TerminalDefaultRows = 30
	TerminalMinCols     = 20
	TerminalMaxCols     = 300
	TerminalMinRows     = 5
	TerminalMaxRows     = 120
	TerminalMaxChunk    = 64 * 1024
)

// TerminalMessage is exchanged over the reliable "terminal" WebRTC DataChannel
// when controlling a headless CLI target. Binary PTY stdin/stdout bytes are
// base64-encoded in Data so arbitrary ANSI escapes and partial UTF-8 chunks
// travel intact across Go, Android, and iOS clients.
type TerminalMessage struct {
	Type  string `json:"type"`
	Data  string `json:"data,omitempty"`
	Cols  int    `json:"cols,omitempty"`
	Rows  int    `json:"rows,omitempty"`
	Code  int    `json:"code,omitempty"`
	Shell string `json:"shell,omitempty"`
	Error string `json:"error,omitempty"`
}

func ClampTerminalSize(cols, rows int) (int, int) {
	if cols <= 0 {
		cols = TerminalDefaultCols
	} else if cols < TerminalMinCols {
		cols = TerminalMinCols
	} else if cols > TerminalMaxCols {
		cols = TerminalMaxCols
	}
	if rows <= 0 {
		rows = TerminalDefaultRows
	} else if rows < TerminalMinRows {
		rows = TerminalMinRows
	} else if rows > TerminalMaxRows {
		rows = TerminalMaxRows
	}
	return cols, rows
}

func EncodeTerminalData(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func DecodeTerminalData(encoded string) ([]byte, error) {
	if encoded == "" {
		return nil, nil
	}
	if base64.StdEncoding.DecodedLen(len(encoded)) > TerminalMaxChunk+4 {
		return nil, fmt.Errorf("terminal payload exceeds %d bytes", TerminalMaxChunk)
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	if len(raw) > TerminalMaxChunk {
		return nil, errors.New("terminal payload exceeds maximum chunk size")
	}
	return raw, nil
}
