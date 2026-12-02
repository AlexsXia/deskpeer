//go:build windows

package sessionstore

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func tokenProtected() bool {
	return true
}

func protectToken(token []byte) ([]byte, error) {
	return protectTokenWithScope(token, strings.EqualFold(strings.TrimSpace(os.Getenv("DESKPEER_DPAPI_SCOPE")), "machine"))
}

func protectTokenWithScope(token []byte, machineScope bool) ([]byte, error) {
	if len(token) == 0 {
		return nil, errors.New("token is empty")
	}
	flags := uint32(windows.CRYPTPROTECT_UI_FORBIDDEN)
	if machineScope {
		flags |= windows.CRYPTPROTECT_LOCAL_MACHINE
	}
	in := windows.DataBlob{Size: uint32(len(token)), Data: &token[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, flags, &out); err != nil {
		return nil, fmt.Errorf("CryptProtectData: %w", err)
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data))) }()
	if out.Data == nil || out.Size == 0 {
		return nil, errors.New("CryptProtectData returned no data")
	}
	return append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...), nil
}

func unprotectToken(token []byte) ([]byte, error) {
	if len(token) == 0 {
		return nil, errors.New("token is empty")
	}
	in := windows.DataBlob{Size: uint32(len(token)), Data: &token[0]}
	var out windows.DataBlob
	if err := windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out); err != nil {
		return nil, fmt.Errorf("CryptUnprotectData: %w", err)
	}
	defer func() { _, _ = windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data))) }()
	if out.Data == nil || out.Size == 0 {
		return nil, errors.New("CryptUnprotectData returned no data")
	}
	return append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...), nil
}
