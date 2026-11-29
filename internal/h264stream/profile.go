package h264stream

import "fmt"

// FmtpLine describes the Constrained Baseline H.264 stream produced by the
// Windows Media Foundation encoder. The level follows the negotiated frame
// size and rate so the SDP does not understate a 1080p or 4K stream.
func FmtpLine(width, height, fps int) string {
	return "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=" + profileLevelID(width, height, fps)
}

func profileLevelID(width, height, fps int) string {
	if fps <= 0 {
		fps = 60
	}
	macroblockWidth := (width + 15) / 16
	macroblockHeight := (height + 15) / 16
	if macroblockWidth <= 0 || macroblockHeight <= 0 {
		return "42e02a"
	}
	frameMacroblocks := macroblockWidth * macroblockHeight
	macroblocksPerSecond := frameMacroblocks * fps
	level := 0x34
	switch {
	case frameMacroblocks <= 8704 && macroblocksPerSecond <= 522240:
		level = 0x2a
	case frameMacroblocks <= 22080 && macroblocksPerSecond <= 589824:
		level = 0x32
	case frameMacroblocks <= 36864 && macroblocksPerSecond <= 983040:
		level = 0x33
	}
	return fmt.Sprintf("42e0%02x", level)
}
