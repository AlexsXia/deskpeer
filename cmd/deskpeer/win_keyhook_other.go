//go:build !windows

package main

type winKeyHook struct{}

func (h *winKeyHook) resetState() {}

func (cs *controllerSession) startWinKeyHook() {}

func (cs *controllerSession) stopWinKeyHook() {}

func (a *app) syncWinKeyHookTarget() {}

func (a *app) stopAppWinKeyHook() {}
