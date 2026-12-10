//go:build darwin

package terminal

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"syngnat.top/deskpeer/internal/protocol"
)

type UserToken uintptr

var testDarwinPumpBeforeReadHook func()

func Start(opts Options) (*Session, error) {
	target, args, dir, cols, rows, env, err := resolveExecTarget(opts)
	if err != nil {
		return nil, err
	}

	masterFD, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/ptmx: %w", err)
	}

	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(masterFD), unix.TIOCPTYGRANT, 0); errno != 0 {
		_ = unix.Close(masterFD)
		return nil, fmt.Errorf("grant pty: %w", errno)
	}
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(masterFD), unix.TIOCPTYUNLK, 0); errno != 0 {
		_ = unix.Close(masterFD)
		return nil, fmt.Errorf("unlock pty: %w", errno)
	}
	var nameBuf [128]byte
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(masterFD), unix.TIOCPTYGNAME, uintptr(unsafe.Pointer(&nameBuf[0]))); errno != 0 {
		_ = unix.Close(masterFD)
		return nil, fmt.Errorf("resolve pty name: %w", errno)
	}
	slaveName := string(bytes.TrimRight(nameBuf[:], "\x00"))
	slaveFD, err := unix.Open(slaveName, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		_ = unix.Close(masterFD)
		return nil, fmt.Errorf("open %s: %w", slaveName, err)
	}
	slave := os.NewFile(uintptr(slaveFD), slaveName)

	// Keep /dev/ptmx in blocking mode so master.Read() enters XNU ptc_read
	// directly instead of macOS kqueue EVFILT_READ (which can miss short-lived
	// child writes on macOS 15 x86_64 until ptsclose()/ttywait() times out at
	// 600ms and flushes unread output). Session.Read() reads from the pollable
	// OS pipe pr so Session.Close() still unblocks callers immediately.
	master := os.NewFile(uintptr(masterFD), "/dev/ptmx")

	ws := &unix.Winsize{Row: uint16(rows), Col: uint16(cols)}
	_ = unix.IoctlSetWinsize(masterFD, unix.TIOCSWINSZ, ws)

	pr, pw, err := os.Pipe()
	if err != nil {
		_ = slave.Close()
		_ = master.Close()
		return nil, fmt.Errorf("create pty read pipe: %w", err)
	}

	cmd := exec.Command(target, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
		Ctty:    0,
	}

	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		_ = slave.Close()
		_ = master.Close()
		return nil, fmt.Errorf("start %s: %w", target, err)
	}

	// Eagerly pump master into an OS pipe so short-lived processes never lose
	// buffered output before the caller invokes Session.Read().
	pumpDone := make(chan struct{})
	go func() {
		defer close(pumpDone)
		defer pw.Close()
		if hook := testDarwinPumpBeforeReadHook; hook != nil {
			hook()
		}
		buf := make([]byte, 4096)
		for {
			n, rerr := master.Read(buf)
			if n > 0 {
				if _, werr := pw.Write(buf[:n]); werr != nil {
					return
				}
			}
			if rerr != nil {
				return
			}
		}
	}()

	sess := &Session{
		shell:  target,
		reader: pr,
		writer: master,
		cmd:    cmd,
	}
	sess.startReaper()

	// Hold the parent's slave reference open until the child has exited AND
	// XNU's PTY output queue (tp->t_outq) has drained into the master pump.
	// Closing the last slave FD while tp->t_outq still contains unread bytes
	// enters XNU ptsclose() -> ttywait() (~600ms) -> ttyflush(FREAD|FWRITE),
	// which discards short-lived command output under heavy CI scheduler load.
	sessionClosing := make(chan struct{})
	slaveClosed := make(chan struct{})
	go func() {
		defer func() {
			_ = slave.Close()
			close(slaveClosed)
		}()
		select {
		case <-sess.waitDone:
		case <-sessionClosing:
			return
		case <-pumpDone:
			return
		}
		drainDeadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(drainDeadline) {
			select {
			case <-sessionClosing:
				return
			case <-pumpDone:
				return
			default:
			}
			outq, ioctlErr := unix.IoctlGetInt(slaveFD, unix.TIOCOUTQ)
			if ioctlErr != nil || outq <= 0 {
				return
			}
			timer := time.NewTimer(2 * time.Millisecond)
			select {
			case <-sessionClosing:
				timer.Stop()
				return
			case <-pumpDone:
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}()

	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	var closeOnce sync.Once
	sess.closeHook = func() {
		closeOnce.Do(func() {
			close(sessionClosing)
		})
		<-slaveClosed
		terminateProcessGroup(pid, sess.waitDone)
	}
	return sess, nil
}

func (s *Session) Resize(cols, rows int) error {
	if s == nil {
		return os.ErrClosed
	}
	cols, rows = protocol.ClampTerminalSize(cols, rows)
	ws := &unix.Winsize{Row: uint16(rows), Col: uint16(cols)}
	s.mu.Lock()
	if s.closed || s.writer == nil {
		s.mu.Unlock()
		return os.ErrClosed
	}
	master := s.writer
	s.mu.Unlock()

	rawConn, err := master.SyscallConn()
	if err != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed || s.writer == nil {
			return os.ErrClosed
		}
		return unix.IoctlSetWinsize(int(s.writer.Fd()), unix.TIOCSWINSZ, ws)
	}
	var ioctlErr error
	if cerr := rawConn.Control(func(fd uintptr) {
		ioctlErr = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, ws)
	}); cerr != nil {
		return cerr
	}
	return ioctlErr
}

func terminateProcessGroup(pid int, waitDone <-chan struct{}) {
	if pid <= 0 {
		return
	}
	select {
	case <-waitDone:
		return
	default:
	}
	_ = syscall.Kill(-pid, syscall.SIGHUP)
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	timer := time.NewTimer(400 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-waitDone:
		return
	case <-timer.C:
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		killWait := time.NewTimer(200 * time.Millisecond)
		defer killWait.Stop()
		select {
		case <-waitDone:
		case <-killWait.C:
		}
	}
}
