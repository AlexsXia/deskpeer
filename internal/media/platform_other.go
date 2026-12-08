//go:build !windows && !darwin && !linux

package media

func newPlatformVideoEncoder(_ EncoderConfig) (VideoEncoder, error) {
	return nil, ErrNativeUnavailable
}

func newPlatformVideoDecoder(_ DecoderConfig) (VideoDecoder, error) {
	return nil, ErrNativeUnavailable
}

func queryPlatformDisplayPixelSize(_ int) (int, int, float64, bool) {
	return 0, 0, 1.0, false
}

func isPlatformScreenLocked() bool {
	return false
}
