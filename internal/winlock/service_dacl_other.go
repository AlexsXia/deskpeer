//go:build !windows

package winlock

import "log/slog"

func ActiveConsoleUserSIDString() string { return "" }

func HealSharedServiceDataDir(*slog.Logger, ...string) {}

func HealSharedServiceDataDirForCurrentService(*slog.Logger) {}
