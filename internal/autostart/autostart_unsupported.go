//go:build !windows && !linux && !darwin

package autostart

func Install(string, string) error { return ErrUnsupported }

func Uninstall() error { return ErrUnsupported }

func Status() (string, error) { return "", ErrUnsupported }
