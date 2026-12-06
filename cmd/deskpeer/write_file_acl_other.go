//go:build !windows

package main

func preserveExistingServiceFileDACL(_, _ string) {}
