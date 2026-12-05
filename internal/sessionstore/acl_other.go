//go:build !windows

package sessionstore

func preserveExistingFileDACL(_, _ string) {}
