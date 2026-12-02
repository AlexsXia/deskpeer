//go:build windows

package main

import (
	"syngnat.top/deskpeer/internal/hostsession"
	"syngnat.top/deskpeer/internal/winlock"
)

func (s *liveSession) maybeAutoUnlockLockedScreen(policy hostsession.Policy) {
	if s == nil {
		return
	}
	s.autoUnlockOnce.Do(func() {
		select {
		case <-s.done:
			return
		default:
		}
		if !shouldAttemptAutoUnlock(policy, s.trusted, s.controllerID) {
			return
		}
		if !winlock.IsSessionLocked() {
			return
		}
		if !winlock.IsRunningAsSystem() {
			if s.agent != nil && s.agent.log != nil {
				s.agent.log.Warn("auto-unlock skipped: agent is not running as DeskPeer System Service", "session_id", s.id)
			}
			s.addHostAudit("unlock", "自动解锁已跳过：需要启用 DeskPeer 系统服务权限")
			return
		}
		secret, err := winlock.LoadCredential(winlock.CredentialPath())
		if err != nil || secret == "" {
			if s.agent != nil && s.agent.log != nil {
				s.agent.log.Warn("auto-unlock skipped: no local unlock credential", "session_id", s.id, "err", err)
			}
			s.addHostAudit("unlock", "自动解锁已跳过：未保存本地锁屏解锁凭据")
			return
		}
		if s.agent != nil && s.agent.log != nil {
			s.agent.log.Info("attempting trusted auto-unlock on Windows lock screen", "session_id", s.id, "controller_device_id", s.controllerID)
		}
		s.addHostAudit("unlock", "检测到锁屏，正在为可信设备执行自动解锁")
		if err := winlock.UnlockLockScreen(secret); err != nil {
			if s.agent != nil && s.agent.log != nil {
				s.agent.log.Warn("trusted auto-unlock failed", "session_id", s.id, "err", err)
			}
			s.addHostAudit("unlock", "自动解锁未成功，请在锁屏界面手动输入密码")
			return
		}
		if s.agent != nil && s.agent.log != nil {
			s.agent.log.Info("windows lock screen unlocked for trusted controller", "session_id", s.id, "controller_device_id", s.controllerID)
		}
		s.addHostAudit("unlock", "已为可信同账号设备自动解锁 Windows 锁屏")
		s.requestVideoReconfigure()
	})
}
