//go:build !windows

package main

import "syngnat.top/deskpeer/internal/hostsession"

func (s *liveSession) maybeAutoUnlockLockedScreen(_ hostsession.Policy, _ bool) {}
