package main

import (
	"errors"
	"strings"
	"testing"

	"syngnat.top/deskpeer/internal/permission"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestClassifyVideoFailure(t *testing.T) {
	cases := []struct {
		name     string
		goos     string
		status   permission.Status
		err      error
		wantCode protocol.ErrorCode
		wantSub  string
	}{
		{
			name:     "darwin_denied_generic_eof_maps_to_screen_permission",
			goos:     "darwin",
			status:   permission.StatusDenied,
			err:      errors.New("vp8 encoder stopped: read IVF header: EOF"),
			wantCode: protocol.ErrorCodeScreenPermission,
			wantSub:  "Screen Recording access",
		},
		{
			name:     "darwin_denied_ffmpeg_option_error_preserves_video_error",
			goos:     "darwin",
			status:   permission.StatusDenied,
			err:      errors.New("vp8 encoder stopped: read IVF header: EOF; Option thread_queue_size cannot be applied to input url Capture screen 0:none\nError parsing options for input file"),
			wantCode: protocol.ErrorCodeVideo,
			wantSub:  "Option thread_queue_size",
		},
		{
			name:     "darwin_granted_stays_video_error",
			goos:     "darwin",
			status:   permission.StatusGranted,
			err:      errors.New("vp9 encoder exited without an error"),
			wantCode: protocol.ErrorCodeVideo,
			wantSub:  "RTP screen video failed:",
		},
		{
			name:     "windows_never_maps_to_mac_screen_permission",
			goos:     "windows",
			status:   permission.StatusDenied,
			err:      errors.New("gdigrab failed"),
			wantCode: protocol.ErrorCodeVideo,
			wantSub:  "gdigrab failed",
		},
		{
			name:     "linux_never_maps_to_mac_screen_permission",
			goos:     "linux",
			status:   permission.StatusUnknown,
			err:      errors.New("no monitor is available"),
			wantCode: protocol.ErrorCodeVideo,
			wantSub:  "no monitor is available",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, msg := classifyVideoFailure(tc.goos, tc.status, tc.err)
			if code != tc.wantCode {
				t.Fatalf("code = %q, want %q (msg=%q)", code, tc.wantCode, msg)
			}
			if !strings.Contains(msg, tc.wantSub) {
				t.Fatalf("message %q missing %q", msg, tc.wantSub)
			}
		})
	}
}
