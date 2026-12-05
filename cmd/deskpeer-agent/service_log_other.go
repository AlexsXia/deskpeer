//go:build !windows

package main

func defaultServiceAgentLogPath() string { return "" }

func finalizeServiceAgentLogFile(_ string) {}
