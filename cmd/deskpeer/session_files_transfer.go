package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"syngnat.top/deskpeer/internal/filetransfer"
	"syngnat.top/deskpeer/internal/protocol"
)

func (cs *controllerSession) toggleFileTransferQueue() {
	fm := cs.ensureFileManager()
	if fm == nil {
		return
	}
	fm.mu.Lock()
	fm.queueExpanded = !fm.queueExpanded
	fm.mu.Unlock()
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) clearCompletedFileTasks() {
	fm := cs.ensureFileManager()
	if fm == nil {
		return
	}
	fm.mu.Lock()
	kept := make([]*fileTransferTask, 0, len(fm.tasks))
	for _, t := range fm.tasks {
		if t.status == "active" || t.status == "queued" {
			kept = append(kept, t)
		} else {
			delete(fm.tasksByID, t.id)
			delete(fm.approvedDownloadDirs, t.id)
		}
	}
	fm.tasks = kept
	fm.mu.Unlock()
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) cancelFileTask(id string) {
	fm := cs.ensureFileManager()
	if fm == nil || id == "" {
		return
	}
	fm.mu.Lock()
	task := fm.tasksByID[id]
	if task == nil || (task.status != "active" && task.status != "queued") {
		fm.mu.Unlock()
		return
	}
	dir := task.direction
	task.status = "canceled"
	task.detail = tr("Canceled")
	task.tone = badgeNeutral
	task.cancel()
	fm.mu.Unlock()

	if dir == "download" {
		_ = cs.sendFSMessage(filetransfer.FSMessage{
			Type:       filetransfer.FSMsgCancelTransfer,
			TransferID: id,
		})
	}
	cs.updateSessionUI(func() {})
}

func (cs *controllerSession) startUploadSelectedFiles() {
	if cs == nil || !cs.filesAvailable() || !cs.permissionSnapshot().Files {
		if cs != nil {
			cs.showSessionToast(tr("File transfer is unavailable for this session"), badgeNeutral)
		}
		return
	}
	fm := cs.ensureFileManager()
	if fm == nil {
		return
	}
	fm.mu.Lock()
	selected := selectedEntriesInOrder(&fm.local)
	remoteDir := fm.remote.currentPath
	fm.mu.Unlock()

	if len(selected) == 0 {
		cs.showSessionToast(tr("Select local files or folders to upload first"), badgeAccent)
		return
	}
	if remoteDir == "" {
		fm.mu.Lock()
		remoteDir = fm.remote.downloadDir
		if remoteDir == "" {
			remoteDir = fm.remote.homeDir
		}
		fm.mu.Unlock()
		if remoteDir == "" {
			cs.showSessionToast(tr("Enter a remote folder before uploading"), badgeAccent)
			return
		}
	}

	paths := make([]string, len(selected))
	for i, e := range selected {
		paths[i] = e.Path
	}
	displayName := selected[0].Name
	if len(selected) > 1 {
		displayName = fmt.Sprintf(tr("%s and %d more"), selected[0].Name, len(selected)-1)
	}

	go func() {
		items, totalBytes, err := filetransfer.CollectTransferItems(paths)
		if err != nil {
			cs.showSessionToast(localizeFileTransferError(err), badgeDanger)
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

		taskID := protocol.NewID()
		task := &fileTransferTask{
			id:         taskID,
			direction:  "upload",
			name:       displayName,
			targetDir:  remoteDir,
			status:     "queued",
			detail:     tr("Queued for upload…"),
			totalBytes: totalBytes,
			fileCount:  len(fileItems),
			tone:       badgeAccent,
			cancelCh:   make(chan struct{}),
			items:      fileItems,
			emptyDirs:  emptyDirs,
			destDir:    remoteDir,
		}
		fm.mu.Lock()
		fm.tasks = append(fm.tasks, task)
		fm.tasksByID[taskID] = task
		fm.queueExpanded = true
		fm.local.selected = make(map[string]bool)
		fm.mu.Unlock()
		cs.updateSessionUI(func() {})

		fm.uploadWorkerOnce.Do(func() {
			go cs.runUploadWorker()
		})
		select {
		case fm.uploadQueue <- taskID:
		case <-cs.done:
		}
	}()
}

func (cs *controllerSession) runUploadWorker() {
	fm := cs.ensureFileManager()
	if fm == nil {
		return
	}
	for {
		select {
		case <-cs.done:
			return
		case taskID := <-fm.uploadQueue:
			cs.executeUploadTask(taskID)
		}
	}
}

func (cs *controllerSession) executeUploadTask(taskID string) {
	fm := cs.ensureFileManager()
	if fm == nil {
		return
	}
	fm.mu.Lock()
	task := fm.tasksByID[taskID]
	if task == nil || task.status == "canceled" {
		fm.mu.Unlock()
		return
	}
	task.status = "active"
	task.detail = tr("Preparing upload…")
	items := append([]filetransfer.TransferItem(nil), task.items...)
	emptyDirs := append([]string(nil), task.emptyDirs...)
	destDir := task.destDir
	totalBytes := task.totalBytes
	cancelCh := task.cancelCh
	fm.mu.Unlock()
	cs.updateSessionUI(func() {})

	combinedDone := make(chan struct{})
	go func() {
		select {
		case <-cs.done:
		case <-cancelCh:
		}
		close(combinedDone)
	}()

	// Create any empty folders recursively on the remote side first.
	for _, relDir := range emptyDirs {
		select {
		case <-combinedDone:
			return
		default:
		}
		parts := strings.Split(relDir, "/")
		parent := destDir
		sep := "/"
		fm.mu.Lock()
		if fm.remote.separator != "" {
			sep = fm.remote.separator
		}
		fm.mu.Unlock()
		for _, seg := range parts {
			_ = cs.sendFSMessage(filetransfer.FSMessage{
				Type:      filetransfer.FSMsgMkdir,
				RequestID: protocol.NewID(),
				Path:      parent,
				Name:      seg,
			})
			if strings.HasSuffix(parent, sep) {
				parent += seg
			} else {
				parent += sep + seg
			}
		}
	}

	cs.sendFilesMu.Lock()
	defer cs.sendFilesMu.Unlock()

	var baseSent int64
	for idx, item := range items {
		select {
		case <-combinedDone:
			return
		default:
		}
		if !cs.filesAvailable() {
			cs.failFileTask(taskID, tr("File transfer channel disconnected"))
			return
		}
		_, err := filetransfer.SendFileWithOptions(
			combinedDone,
			item.LocalPath,
			cs.channels.Files.Send,
			cs.channels.Files.BufferedAmount,
			func(ev filetransfer.Event) {
				isStart := ev.Type == "start"
				if isStart || cs.shouldEmitFileTransferProgressUI(baseSent+ev.Sent, totalBytes, false) {
					curSent := baseSent + ev.Sent
					detail := formatTransferProgress(curSent, totalBytes)
					if len(items) > 1 {
						detail = fmt.Sprintf("(%d/%d) %s", idx+1, len(items), detail)
					}
					fm.mu.Lock()
					if t := fm.tasksByID[taskID]; t != nil && t.status == "active" {
						t.sentBytes = curSent
						t.detail = detail
					}
					fm.mu.Unlock()
					if !cs.isFileManagerOpen() {
						cs.updateFileTransfer("send", ev.Manifest.ID, task.name, detail, curSent, totalBytes, true, badgeAccent, 0)
					} else {
						cs.updateSessionUI(func() {})
					}
				}
			},
			filetransfer.SendOptions{
				DestDir:    destDir,
				RelPath:    item.RelPath,
				TransferID: taskID,
			},
		)
		if err != nil {
			select {
			case <-cancelCh:
				return
			default:
			}
			log.Printf("session %s upload failed (%s): %v", cs.id, item.LocalPath, err)
			cs.failFileTask(taskID, localizeFileTransferError(err))
			return
		}
		baseSent += item.Size
		fm.mu.Lock()
		if t := fm.tasksByID[taskID]; t != nil && t.status == "active" {
			t.filesDone = idx + 1
			t.sentBytes = baseSent
		}
		fm.mu.Unlock()
	}

	fm.mu.Lock()
	refreshRemote := ""
	if t := fm.tasksByID[taskID]; t != nil && t.status == "active" {
		t.status = "done"
		t.sentBytes = t.totalBytes
		t.tone = badgeSuccess
		t.detail = fmt.Sprintf(tr("Uploaded to %s"), destDir)
	}
	if strings.EqualFold(fm.remote.currentPath, destDir) {
		refreshRemote = fm.remote.currentPath
	}
	fm.mu.Unlock()
	if refreshRemote != "" {
		cs.navigateFilePane("remote", refreshRemote)
	} else {
		cs.updateSessionUI(func() {})
	}
}

func (cs *controllerSession) startDownloadSelectedFiles() {
	if cs == nil || !cs.filesAvailable() || !cs.permissionSnapshot().Files {
		if cs != nil {
			cs.showSessionToast(tr("File transfer is unavailable for this session"), badgeNeutral)
		}
		return
	}
	fm := cs.ensureFileManager()
	if fm == nil {
		return
	}
	fm.mu.Lock()
	selected := selectedEntriesInOrder(&fm.remote)
	localDir := fm.local.currentPath
	fm.mu.Unlock()

	if len(selected) == 0 {
		cs.showSessionToast(tr("Select remote files or folders to download first"), badgeAccent)
		return
	}
	if localDir == "" {
		localDir = sessionDownloadDir()
		_ = os.MkdirAll(localDir, 0o755)
	}

	paths := make([]string, len(selected))
	for i, e := range selected {
		paths[i] = e.Path
	}
	displayName := selected[0].Name
	if len(selected) > 1 {
		displayName = fmt.Sprintf(tr("%s and %d more"), selected[0].Name, len(selected)-1)
	}

	taskID := protocol.NewID()
	task := &fileTransferTask{
		id:        taskID,
		direction: "download",
		name:      displayName,
		targetDir: localDir,
		localPath: localDir,
		status:    "active",
		detail:    tr("Requesting download from remote device…"),
		tone:      badgeAccent,
		cancelCh:  make(chan struct{}),
		destDir:   localDir,
	}

	fm.mu.Lock()
	fm.tasks = append(fm.tasks, task)
	fm.tasksByID[taskID] = task
	fm.approvedDownloadDirs[taskID] = localDir
	fm.queueExpanded = true
	fm.remote.selected = make(map[string]bool)
	fm.mu.Unlock()
	cs.updateSessionUI(func() {})

	if err := cs.sendFSMessage(filetransfer.FSMessage{
		Type:       filetransfer.FSMsgDownload,
		RequestID:  taskID,
		TransferID: taskID,
		Paths:      paths,
	}); err != nil {
		cs.failFileTask(taskID, err.Error())
	}
}

func (cs *controllerSession) handleFSDownloadAck(msg filetransfer.FSMessage) {
	fm := cs.ensureFileManager()
	if fm == nil {
		return
	}
	taskID := strings.TrimSpace(msg.TransferID)
	if taskID == "" {
		taskID = strings.TrimSpace(msg.RequestID)
	}
	if !msg.OK {
		cs.failFileTask(taskID, msg.Error)
		return
	}

	fm.mu.Lock()
	task := fm.tasksByID[taskID]
	localDir := fm.approvedDownloadDirs[taskID]
	if task == nil || task.status == "canceled" {
		fm.mu.Unlock()
		return
	}
	task.fileCount = msg.FileCount
	task.totalBytes = msg.TotalBytes
	fm.mu.Unlock()

	// Create any empty folders returned in the download plan safely inside localDir.
	if localDir != "" {
		for _, rel := range msg.EmptyDirs {
			if cleanRel, err := filetransfer.SafeRelPath(rel); err == nil {
				_ = os.MkdirAll(filepath.Join(localDir, filepath.FromSlash(cleanRel)), 0o755)
			}
		}
	}

	if msg.FileCount == 0 {
		fm.mu.Lock()
		if t := fm.tasksByID[taskID]; t != nil && t.status == "active" {
			t.status = "done"
			t.tone = badgeSuccess
			t.detail = fmt.Sprintf(tr("Saved to %s"), localDir)
		}
		refreshLocal := ""
		if strings.EqualFold(fm.local.currentPath, localDir) {
			refreshLocal = fm.local.currentPath
		}
		fm.mu.Unlock()
		if refreshLocal != "" {
			cs.navigateFilePane("local", refreshLocal)
		} else {
			cs.updateSessionUI(func() {})
		}
		return
	}
	cs.updateSessionUI(func() {})
}

// resolveControllerDownloadDir strictly resolves local save directories ONLY
// from controller-approved TransferIDs, never trusting remote Manifest.DestDir.
func (cs *controllerSession) resolveControllerDownloadDir(manifest filetransfer.Manifest) (string, error) {
	if cs == nil || strings.TrimSpace(manifest.TransferID) == "" {
		return "", nil
	}
	fm := cs.ensureFileManager()
	if fm == nil {
		return "", nil
	}
	fm.mu.Lock()
	dir := fm.approvedDownloadDirs[manifest.TransferID]
	fm.mu.Unlock()
	return dir, nil
}

func (cs *controllerSession) updateDownloadTaskFromEvent(ev filetransfer.Event) bool {
	if cs == nil || strings.TrimSpace(ev.Manifest.TransferID) == "" {
		return false
	}
	fm := cs.ensureFileManager()
	if fm == nil {
		return false
	}
	taskID := ev.Manifest.TransferID
	fm.mu.Lock()
	task := fm.tasksByID[taskID]
	if task == nil {
		fm.mu.Unlock()
		return false
	}
	var refreshLocal string
	switch ev.Type {
	case "start", "progress":
		if task.curFileID != ev.Manifest.ID {
			task.curFileID = ev.Manifest.ID
			task.curSent = 0
		}
		task.curSent = ev.Sent
		task.sentBytes = task.baseSent + task.curSent
		if task.totalBytes <= 0 {
			task.totalBytes = ev.Total
		}
		detail := formatTransferProgress(task.sentBytes, task.totalBytes)
		if task.fileCount > 1 {
			detail = fmt.Sprintf("(%d/%d) %s", min(task.filesDone+1, task.fileCount), task.fileCount, detail)
		}
		task.detail = detail
	case "complete":
		task.baseSent += ev.Total
		task.curSent = 0
		task.curFileID = ""
		task.filesDone++
		task.sentBytes = task.baseSent
		if task.fileCount <= 1 || task.filesDone >= task.fileCount {
			task.status = "done"
			task.tone = badgeSuccess
			if task.totalBytes < task.sentBytes {
				task.totalBytes = task.sentBytes
			}
			task.detail = fmt.Sprintf(tr("Saved to %s"), task.targetDir)
			if strings.EqualFold(fm.local.currentPath, task.targetDir) {
				refreshLocal = fm.local.currentPath
			}
		} else {
			task.detail = fmt.Sprintf("(%d/%d) %s", task.filesDone, task.fileCount, formatTransferProgress(task.sentBytes, task.totalBytes))
		}
	case "cancel":
		task.status = "canceled"
		task.tone = badgeNeutral
		task.detail = tr("Canceled")
	}
	fm.mu.Unlock()
	if refreshLocal != "" {
		cs.navigateFilePane("local", refreshLocal)
	} else {
		cs.updateSessionUI(func() {})
	}
	return true
}

func (cs *controllerSession) failFileTask(taskID, reason string) {
	fm := cs.ensureFileManager()
	if fm == nil || taskID == "" {
		return
	}
	fm.mu.Lock()
	if task := fm.tasksByID[taskID]; task != nil && task.status != "canceled" {
		task.status = "failed"
		task.tone = badgeDanger
		task.detail = reason
	}
	fm.mu.Unlock()
	cs.updateSessionUI(func() {})
}

func openLocalPathInOS(target string) {
	target = strings.TrimSpace(target)
	if target == "" {
		return
	}
	dir := target
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		dir = filepath.Dir(target)
	}
	go func() {
		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "darwin":
			cmd = exec.Command("open", dir)
		case "windows":
			cmd = exec.Command("explorer.exe", dir)
		default:
			cmd = exec.Command("xdg-open", dir)
		}
		_ = cmd.Start()
	}()
}
