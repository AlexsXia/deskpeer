//go:build linux

package clipboard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

type linuxBackend struct {
	wayland bool
}

func newPlatformBackend() Backend {
	return &linuxBackend{wayland: strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != ""}
}

func (b *linuxBackend) Read() (Kind, []byte, error) {
	if err := validateEnvironment(b.wayland); err != nil {
		return 0, nil, err
	}
	types, _ := b.listTypes()
	// L-053: Image formats take strict precedence over file URI lists.
	if hasImagePNG(types) {
		data, err := b.readImage()
		if err != nil || len(data) == 0 {
			if err != nil {
				return 0, nil, err
			}
			return 0, nil, errors.New("clipboard image is empty")
		}
		return KindPNG, data, nil
	}
	if mime := fileURIListMIME(types); mime != "" {
		if raw, err := b.readMIME(mime); err == nil && len(raw) > 0 {
			if files, ferr := filterClipboardPaths(parseFileURIList(raw)); ferr == nil && len(files) > 0 {
				if encoded, eerr := EncodeFiles(files); eerr == nil {
					return KindFiles, encoded, nil
				}
			}
		}
	}
	data, err := b.readText()
	if err != nil {
		return 0, nil, err
	}
	if len(data) == 0 {
		return 0, nil, errors.New("clipboard has no supported content")
	}
	if len(data) > MaxBytes {
		return 0, nil, errors.New("clipboard content exceeds 8 MiB")
	}
	return KindText, data, nil
}

func (b *linuxBackend) Write(kind Kind, data []byte) error {
	if err := Validate(kind, data); err != nil {
		return err
	}
	if err := validateEnvironment(b.wayland); err != nil {
		return err
	}
	if kind == KindFiles {
		paths, err := DecodeFiles(data)
		if err != nil {
			return err
		}
		files, err := filterClipboardPaths(paths)
		if err != nil || len(files) != len(paths) {
			return errors.New("clipboard file must be an existing regular file or directory")
		}
		payload := formatFileURIList(files)
		if b.wayland {
			return runClipboardCommand("wl-copy", []string{"--type", "text/uri-list"}, payload)
		}
		return runClipboardCommand("xclip", []string{"-selection", "clipboard", "-t", "text/uri-list", "-i"}, payload)
	}
	if b.wayland {
		args := []string{"--type", "text/plain;charset=utf-8"}
		if kind == KindPNG {
			args = []string{"--type", "image/png"}
		}
		return runClipboardCommand("wl-copy", args, data)
	}
	args := []string{"-selection", "clipboard", "-t", "UTF8_STRING", "-i"}
	if kind == KindPNG {
		args = []string{"-selection", "clipboard", "-t", "image/png", "-i"}
	}
	return runClipboardCommand("xclip", args, data)
}

func (b *linuxBackend) listTypes() (map[string]bool, error) {
	var args []string
	name := "xclip"
	if b.wayland {
		name = "wl-paste"
		args = []string{"--list-types"}
	} else {
		args = []string{"-selection", "clipboard", "-t", "TARGETS", "-o"}
	}
	out, err := runClipboardOutput(name, args)
	if err != nil {
		return nil, err
	}
	types := make(map[string]bool)
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			types[strings.ToLower(line)] = true
		}
	}
	return types, nil
}

func (b *linuxBackend) readImage() ([]byte, error) {
	if b.wayland {
		return runClipboardOutput("wl-paste", []string{"--type", "image/png", "--no-newline"})
	}
	return runClipboardOutput("xclip", []string{"-selection", "clipboard", "-t", "image/png", "-o"})
}

func (b *linuxBackend) readMIME(mime string) ([]byte, error) {
	if b.wayland {
		return runClipboardOutput("wl-paste", []string{"--type", mime, "--no-newline"})
	}
	return runClipboardOutput("xclip", []string{"-selection", "clipboard", "-t", mime, "-o"})
}

func fileURIListMIME(types map[string]bool) string {
	for _, candidate := range []string{"text/uri-list", "x-special/gnome-copied-files"} {
		if types[candidate] {
			return candidate
		}
	}
	return ""
}

func (b *linuxBackend) readText() ([]byte, error) {
	if b.wayland {
		return runClipboardOutput("wl-paste", []string{"--no-newline"})
	}
	return runClipboardOutput("xclip", []string{"-selection", "clipboard", "-o"})
}

func validateEnvironment(wayland bool) error {
	if wayland {
		if _, err := exec.LookPath("wl-paste"); err != nil {
			return errors.New("Wayland clipboard requires wl-clipboard (wl-copy/wl-paste)")
		}
		if _, err := exec.LookPath("wl-copy"); err != nil {
			return errors.New("Wayland clipboard requires wl-clipboard (wl-copy/wl-paste)")
		}
		return nil
	}
	if strings.TrimSpace(os.Getenv("DISPLAY")) == "" {
		return errors.New("clipboard requires DISPLAY or WAYLAND_DISPLAY")
	}
	if _, err := exec.LookPath("xclip"); err != nil {
		return errors.New("X11 clipboard requires xclip")
	}
	return nil
}

func hasImagePNG(types map[string]bool) bool {
	for name := range types {
		if name == "image/png" || strings.HasPrefix(name, "image/png;") {
			return true
		}
	}
	return false
}

type limitedBuffer struct {
	bytes.Buffer
	max      int
	tooLarge bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.max {
		b.tooLarge = true
		return len(p), nil
	}
	return b.Buffer.Write(p)
}

func runClipboardOutput(name string, args []string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	out := &limitedBuffer{max: MaxBytes}
	var stderr bytes.Buffer
	cmd.Stdout = out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("%s failed: %w: %s", name, err, strings.TrimSpace(stderr.String()))
	}
	if out.tooLarge {
		return nil, errors.New("clipboard content exceeds 8 MiB")
	}
	return append([]byte(nil), out.Bytes()...), nil
}

func runClipboardCommand(name string, args []string, data []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = bytes.NewReader(data)
	// Leave Stdout/Stderr nil so forked selection owners (xclip -i / wl-copy)
	// cannot keep a pipe FD open and block cmd.Wait() after the parent exits.
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s failed: %w", name, err)
	}
	return nil
}
