package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pion/webrtc/v4"

	"syngnat.top/deskpeer/internal/filetransfer"
	"syngnat.top/deskpeer/internal/protocol"
	"syngnat.top/deskpeer/internal/session"
	"syngnat.top/deskpeer/internal/winlock"
)

func (s *liveSession) fsChannel() *webrtc.DataChannel {
	s.channelsMu.RLock()
	defer s.channelsMu.RUnlock()
	return s.channels.FS
}

func (s *liveSession) sendFSMessage(msg filetransfer.FSMessage) error {
	dc := s.fsChannel()
	if dc == nil {
		return errors.New("fs channel is not ready")
	}
	payload, err := filetransfer.EncodeFSMessage(msg)
	if err != nil {
		return err
	}
	s.fsSendMu.Lock()
	defer s.fsSendMu.Unlock()
	return dc.Send(payload)
}

func (s *liveSession) sendFilesMode() {
	control := s.controlChannel()
	if control == nil {
		return
	}
	enabled := true
	_ = session.SendControl(control, protocol.ControlMessage{
		Type:    protocol.ControlFilesMode,
		Enabled: &enabled,
	})
}

func (s *liveSession) attachFSChannel(dc *webrtc.DataChannel) {
	if dc == nil {
		return
	}
	if s.agentOnly || s.shellOnly {
		return
	}
	s.channelsMu.Lock()
	s.channels.FS = dc
	s.channelsMu.Unlock()
	dc.OnOpen(func() {
		go s.sendFSHello("")
	})
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		data := append([]byte(nil), msg.Data...)
		go s.handleFSMessage(data)
	})
}

func (s *liveSession) resolveAgentUserHomeDir() string {
	if winlock.IsRunningAsSystem() {
		if home, err := winlock.ActiveConsoleUserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
			return home
		}
	}
	home, _ := os.UserHomeDir()
	return home
}

func (s *liveSession) resolveAgentFSContext() (homeDir, dlDir string) {
	homeDir = s.resolveAgentUserHomeDir()
	dlDir = downloadDir()
	return homeDir, dlDir
}

func (s *liveSession) sendFSHello(requestID string) {
	if !s.currentPermissions().Files {
		_ = s.sendFSMessage(filetransfer.FSMessage{
			Type:      filetransfer.FSMsgHello,
			RequestID: requestID,
			OK:        false,
			Error:     "File transfer is disabled on the remote device.",
			ErrorCode: string(protocol.ErrorCodeFileTransfer),
		})
		return
	}
	var (
		homeDir string
		dlDir   string
		roots   []filetransfer.FSRoot
	)
	_ = winlock.WithActiveConsoleUserFS(func() error {
		homeDir, dlDir = s.resolveAgentFSContext()
		roots = filetransfer.ListRoots(homeDir, dlDir)
		return nil
	})
	name := deviceName()
	_ = s.sendFSMessage(filetransfer.FSMessage{
		Type:        filetransfer.FSMsgHello,
		RequestID:   requestID,
		OK:          true,
		Platform:    runtime.GOOS,
		DeviceName:  name,
		Separator:   string(filepath.Separator),
		HomeDir:     homeDir,
		DownloadDir: dlDir,
		Roots:       roots,
	})
}

func (s *liveSession) handleFSMessage(data []byte) {
	if s == nil || s.agentOnly || s.shellOnly {
		return
	}
	req, err := filetransfer.DecodeFSMessage(data)
	if err != nil {
		return
	}
	if !s.currentPermissions().Files {
		_ = s.sendFSMessage(filetransfer.FSMessage{
			Type:      req.Type,
			RequestID: req.RequestID,
			Path:      req.Path,
			OK:        false,
			Error:     "File transfer is disabled on the remote device.",
			ErrorCode: string(protocol.ErrorCodeFileTransfer),
		})
		return
	}

	switch req.Type {
	case filetransfer.FSMsgHello, filetransfer.FSMsgRoots:
		s.sendFSHello(req.RequestID)
	case filetransfer.FSMsgList:
		s.handleFSList(req)
	case filetransfer.FSMsgMkdir:
		s.handleFSMkdir(req)
	case filetransfer.FSMsgRename:
		s.handleFSRename(req)
	case filetransfer.FSMsgDelete:
		s.handleFSDelete(req)
	case filetransfer.FSMsgDownload:
		s.handleFSDownload(req)
	case filetransfer.FSMsgCancelTransfer:
		s.cancelFSDownload(req.TransferID)
	}
}

func (s *liveSession) handleFSList(req filetransfer.FSMessage) {
	var (
		resolved string
		parent   string
		entries  []filetransfer.FSEntry
	)
	err := winlock.WithActiveConsoleUserFS(func() error {
		homeDir, dlDir := s.resolveAgentFSContext()
		if strings.TrimSpace(req.Path) != "" && winlock.IsRunningAsSystem() {
			if rerr := winlock.RejectReparsePointPath(req.Path); rerr != nil {
				return rerr
			}
		}
		var lerr error
		resolved, parent, entries, lerr = filetransfer.ListDir(req.Path, homeDir, dlDir)
		return lerr
	})
	if err != nil {
		_ = s.sendFSMessage(filetransfer.FSMessage{
			Type:      filetransfer.FSMsgList,
			RequestID: req.RequestID,
			Path:      req.Path,
			Parent:    parent,
			OK:        false,
			Error:     err.Error(),
		})
		return
	}
	frames, err := filetransfer.EncodeFSListResponses(filetransfer.FSMessage{
		Type:      filetransfer.FSMsgList,
		RequestID: req.RequestID,
		Path:      resolved,
		Parent:    parent,
		OK:        true,
	}, entries)
	if err != nil {
		_ = s.sendFSMessage(filetransfer.FSMessage{
			Type:      filetransfer.FSMsgList,
			RequestID: req.RequestID,
			Path:      resolved,
			OK:        false,
			Error:     err.Error(),
		})
		return
	}
	dc := s.fsChannel()
	if dc == nil {
		return
	}
	s.fsSendMu.Lock()
	defer s.fsSendMu.Unlock()
	for _, frame := range frames {
		if err := dc.Send(frame); err != nil {
			return
		}
	}
}

func (s *liveSession) handleFSMkdir(req filetransfer.FSMessage) {
	var created filetransfer.FSEntry
	err := winlock.WithActiveConsoleUserFS(func() error {
		if winlock.IsRunningAsSystem() {
			if rerr := winlock.RejectReparsePointPath(req.Path); rerr != nil {
				return rerr
			}
		}
		var merr error
		created, merr = filetransfer.MakeDir(req.Path, req.Name)
		return merr
	})
	if err != nil {
		_ = s.sendFSMessage(filetransfer.FSMessage{
			Type:      filetransfer.FSMsgMkdir,
			RequestID: req.RequestID,
			Path:      req.Path,
			Name:      req.Name,
			OK:        false,
			Error:     err.Error(),
		})
		return
	}
	s.addHostAudit("file", fmt.Sprintf("新建远端目录 %s", created.Path))
	_ = s.sendFSMessage(filetransfer.FSMessage{
		Type:      filetransfer.FSMsgMkdir,
		RequestID: req.RequestID,
		Path:      req.Path,
		NewPath:   created.Path,
		Entry:     &created,
		OK:        true,
	})
}

func (s *liveSession) handleFSRename(req filetransfer.FSMessage) {
	var newPath string
	err := winlock.WithActiveConsoleUserFS(func() error {
		if winlock.IsRunningAsSystem() {
			if rerr := winlock.RejectReparsePointPath(req.Path); rerr != nil {
				return rerr
			}
		}
		var rerr error
		newPath, rerr = filetransfer.RenamePath(req.Path, req.Name)
		return rerr
	})
	if err != nil {
		_ = s.sendFSMessage(filetransfer.FSMessage{
			Type:      filetransfer.FSMsgRename,
			RequestID: req.RequestID,
			Path:      req.Path,
			Name:      req.Name,
			OK:        false,
			Error:     err.Error(),
		})
		return
	}
	s.addHostAudit("file", fmt.Sprintf("重命名 %s → %s", req.Path, newPath))
	_ = s.sendFSMessage(filetransfer.FSMessage{
		Type:      filetransfer.FSMsgRename,
		RequestID: req.RequestID,
		Path:      req.Path,
		NewPath:   newPath,
		OK:        true,
	})
}

func (s *liveSession) handleFSDelete(req filetransfer.FSMessage) {
	err := winlock.WithActiveConsoleUserFS(func() error {
		homeDir := s.resolveAgentUserHomeDir()
		if winlock.IsRunningAsSystem() {
			for _, p := range req.Paths {
				if rerr := winlock.RejectReparsePointPath(p); rerr != nil {
					return rerr
				}
			}
		}
		return filetransfer.DeletePaths(req.Paths, homeDir)
	})
	if err != nil {
		_ = s.sendFSMessage(filetransfer.FSMessage{
			Type:      filetransfer.FSMsgDelete,
			RequestID: req.RequestID,
			Paths:     req.Paths,
			OK:        false,
			Error:     err.Error(),
		})
		return
	}
	s.addHostAudit("file", fmt.Sprintf("删除 %d 个远端项目", len(req.Paths)))
	_ = s.sendFSMessage(filetransfer.FSMessage{
		Type:      filetransfer.FSMsgDelete,
		RequestID: req.RequestID,
		Paths:     req.Paths,
		OK:        true,
	})
}

func (s *liveSession) handleFSDownload(req filetransfer.FSMessage) {
	transferID := strings.TrimSpace(req.TransferID)
	if transferID == "" {
		transferID = req.RequestID
	}
	if transferID == "" {
		transferID = protocol.NewID()
	}
	if len(req.Paths) == 0 {
		_ = s.sendFSMessage(filetransfer.FSMessage{
			Type:       filetransfer.FSMsgDownloadAck,
			RequestID:  req.RequestID,
			TransferID: transferID,
			OK:         false,
			Error:      "no paths selected for download",
		})
		return
	}
	dc := s.filesChannel()
	if dc == nil || !s.filesReady.Load() {
		_ = s.sendFSMessage(filetransfer.FSMessage{
			Type:       filetransfer.FSMsgDownloadAck,
			RequestID:  req.RequestID,
			TransferID: transferID,
			OK:         false,
			Error:      "file transfer channel is not ready",
		})
		return
	}

	var (
		items      []filetransfer.TransferItem
		totalBytes int64
	)
	err := winlock.WithActiveConsoleUserFS(func() error {
		if winlock.IsRunningAsSystem() {
			for _, p := range req.Paths {
				if rerr := winlock.RejectReparsePointPath(p); rerr != nil {
					return rerr
				}
			}
		}
		var cerr error
		items, totalBytes, cerr = filetransfer.CollectTransferItems(req.Paths)
		return cerr
	})
	if err != nil {
		_ = s.sendFSMessage(filetransfer.FSMessage{
			Type:       filetransfer.FSMsgDownloadAck,
			RequestID:  req.RequestID,
			TransferID: transferID,
			OK:         false,
			Error:      err.Error(),
		})
		return
	}

	var fileItems []filetransfer.TransferItem
	var emptyDirs []string
	for _, it := range items {
		if it.IsDir {
			emptyDirs = append(emptyDirs, it.RelPath)
		} else {
			fileItems = append(fileItems, it)
		}
	}

	_ = s.sendFSMessage(filetransfer.FSMessage{
		Type:       filetransfer.FSMsgDownloadAck,
		RequestID:  req.RequestID,
		TransferID: transferID,
		OK:         true,
		FileCount:  len(fileItems),
		TotalBytes: totalBytes,
		EmptyDirs:  emptyDirs,
	})
	if len(fileItems) == 0 {
		return
	}

	dlCtx, dlCancel := context.WithCancel(context.Background())
	s.fsDownloadMu.Lock()
	if s.fsDownloadCancels == nil {
		s.fsDownloadCancels = make(map[string]context.CancelFunc)
	}
	s.fsDownloadCancels[transferID] = dlCancel
	s.fsDownloadMu.Unlock()

	go func() {
		defer func() {
			dlCancel()
			s.fsDownloadMu.Lock()
			delete(s.fsDownloadCancels, transferID)
			s.fsDownloadMu.Unlock()
		}()
		combinedDone := make(chan struct{})
		go func() {
			select {
			case <-dlCtx.Done():
			case <-s.done:
			}
			close(combinedDone)
		}()

		s.sendFilesMu.Lock()
		defer s.sendFilesMu.Unlock()
		s.setOutgoingFileActive(true)
		defer s.setOutgoingFileActive(false)

		for _, item := range fileItems {
			select {
			case <-combinedDone:
				return
			default:
			}
			if !s.currentPermissions().Files {
				s.sendControlError(protocol.ErrorCodeFileTransfer, "File transfer is disabled on the remote device.")
				return
			}
			sendErr := winlock.WithActiveConsoleUserFS(func() error {
				_, serr := filetransfer.SendFileWithOptions(
					combinedDone,
					item.LocalPath,
					dc.Send,
					dc.BufferedAmount,
					nil,
					filetransfer.SendOptions{
						RelPath:    item.RelPath,
						TransferID: transferID,
					},
				)
				return serr
			})
			if sendErr != nil {
				if dlCtx.Err() == nil && s.agent != nil && s.agent.log != nil {
					s.agent.log.Warn("remote download file failed", "path", item.LocalPath, "transfer_id", transferID, "err", sendErr)
				}
				if dlCtx.Err() == nil {
					s.sendControlError(protocol.ErrorCodeFileTransfer, fmt.Sprintf("Download %s failed: %v", item.RelPath, sendErr))
				}
				return
			}
		}
		s.addHostAudit("file", fmt.Sprintf("已向控制端发送 %d 个文件", len(fileItems)))
	}()
}

func (s *liveSession) cancelFSDownload(transferID string) {
	if s == nil {
		return
	}
	transferID = strings.TrimSpace(transferID)
	s.fsDownloadMu.Lock()
	defer s.fsDownloadMu.Unlock()
	if transferID == "" {
		for id, cancel := range s.fsDownloadCancels {
			cancel()
			delete(s.fsDownloadCancels, id)
		}
		return
	}
	if cancel, ok := s.fsDownloadCancels[transferID]; ok {
		cancel()
		delete(s.fsDownloadCancels, transferID)
	}
}

func (s *liveSession) resolveAgentUploadDestDir(manifest filetransfer.Manifest) (string, error) {
	destDir := strings.TrimSpace(manifest.DestDir)
	if destDir == "" {
		return "", nil
	}
	cleaned := filepath.Clean(destDir)
	if !filepath.IsAbs(cleaned) {
		return "", errors.New("destination directory must be absolute")
	}
	if winlock.IsRunningAsSystem() {
		if err := winlock.RejectReparsePointPath(cleaned); err != nil {
			return "", err
		}
	}
	info, err := os.Stat(cleaned)
	if err != nil || !info.IsDir() {
		return "", errors.New("destination directory is unavailable")
	}
	return cleaned, nil
}
