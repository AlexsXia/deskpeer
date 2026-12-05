package terminal

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestVTScreenHandlesANSIAndUTF8Chunks(t *testing.T) {
	scr := NewScreen(80, 24)
	// ANSI colored text + carriage return overwrite + backspace + split UTF-8 ("中文")
	scr.Write([]byte("\x1b]0;ops@prod\x07"))
	scr.Write([]byte("\x1b[32mhello\x1b[0m\x1b(B world\x1b)0\r\n"))
	scr.Write([]byte("loading 10%\rloading 100%\r\n"))
	scr.Write([]byte("abx\b \bc\r\n"))
	zh := []byte("中文测试")
	scr.Write(zh[:2])
	scr.Write(zh[2:])

	lines, _, _, _, _, title := scr.Snapshot()
	if title != "ops@prod" {
		t.Fatalf("title = %q, want ops@prod", title)
	}
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"hello world", "loading 100%", "abc", "中文测试"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("screen missing %q in:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "\x1b") {
		t.Fatalf("raw escape leaked into rendered screen: %q", joined)
	}

	// Clear screen via CSI 2J + H
	scr.Write([]byte("\x1b[2J\x1b[Hfresh"))
	lines, _, _, _, _, _ = scr.Snapshot()
	if len(lines) == 0 || lines[len(lines)-1] != "fresh" {
		t.Fatalf("expected cleared screen ending in 'fresh', got %v", lines)
	}
}

func TestRealPTYRoundTripAndResize(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("PTY test runs on linux and darwin")
	}
	sess, err := Start(Options{Shell: "/bin/sh", Cols: 90, Rows: 28})
	if err != nil {
		t.Fatalf("Start PTY failed: %v", err)
	}
	defer sess.Close()

	outCh := make(chan string, 32)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, rerr := sess.Read(buf)
			if n > 0 {
				outCh <- string(buf[:n])
			}
			if rerr != nil {
				close(outCh)
				return
			}
		}
	}()

	if err := sess.Resize(111, 37); err != nil {
		t.Fatalf("Resize failed: %v", err)
	}
	if _, err := sess.Write([]byte("echo DESKPEER_PTY_OK; stty size; exit 0\n")); err != nil {
		t.Fatalf("Write failed: %v", err)
	}

	var collected strings.Builder
	deadline := time.After(6 * time.Second)
loop:
	for {
		select {
		case chunk, ok := <-outCh:
			if !ok {
				break loop
			}
			collected.WriteString(chunk)
			if strings.Contains(collected.String(), "DESKPEER_PTY_OK") && strings.Contains(collected.String(), "37 111") {
				break loop
			}
		case <-deadline:
			t.Fatalf("timed out waiting for PTY output; collected:\n%s", collected.String())
		}
	}

	code, err := sess.Wait()
	if err != nil || code != 0 {
		t.Fatalf("Wait() = (%d, %v), want (0, nil)", code, err)
	}
	if !strings.Contains(collected.String(), "DESKPEER_PTY_OK") {
		t.Fatalf("missing echo token in:\n%s", collected.String())
	}
	if !strings.Contains(collected.String(), "37 111") {
		t.Fatalf("missing resized stty dimensions '37 111' in:\n%s", collected.String())
	}
}

func TestPTYCloseWhileRunningNoRace(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("PTY test runs on linux and darwin")
	}
	sess, err := Start(Options{Shell: "/bin/sh", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatalf("Start PTY failed: %v", err)
	}

	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 1024)
		for {
			if _, rerr := sess.Read(buf); rerr != nil {
				return
			}
		}
	}()

	_, _ = sess.Write([]byte("sleep 30\n"))
	time.Sleep(50 * time.Millisecond)

	waitDone := make(chan struct{})
	go func() {
		defer close(waitDone)
		_, _ = sess.Wait()
	}()

	_ = sess.Resize(100, 30)
	if err := sess.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	// Closing twice must be idempotent.
	if err := sess.Close(); err != nil {
		t.Fatalf("second Close failed: %v", err)
	}

	select {
	case <-waitDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Wait() after Close()")
	}
	select {
	case <-readDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Read() to unblock after Close()")
	}
}
