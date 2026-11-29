package main

const (
	defaultJPEGQuality  = 55
	minJPEGQuality      = 40
	maxJPEGQuality      = 65
	screenQueueLimitP2P = uint64(512 << 10)
	screenQueueRelay    = uint64(192 << 10)
)

func effectiveScreenFPS(requested, width, height int, relay bool) int {
	if requested <= 0 {
		requested = 30
	}
	maxFPS := 60
	switch {
	case relay:
		maxFPS = 15
	case width*height > 1920*1080:
		maxFPS = 20
	case width*height > 1280*720:
		maxFPS = 30
	}
	if requested > maxFPS {
		return maxFPS
	}
	return requested
}

func effectiveH264FPS(requested, width, height int, relay bool) int {
	if requested <= 0 {
		requested = 60
	}
	maxFPS := 60
	if relay {
		maxFPS = 30
	} else if width*height > 2560*1440 {
		maxFPS = 30
	}
	if requested > maxFPS {
		return maxFPS
	}
	return requested
}

func scaledH264Bitrate(base, scale int) int {
	if scale <= 0 || scale > 100 {
		scale = 100
	}
	if scale < 40 {
		scale = 40
	}
	return base * scale / 100
}

func h264Bitrate(width, height int, relay, fileActive bool) int {
	bitrate := 0
	if relay {
		bitrate = 5_000_000
	} else {
		switch {
		case width*height > 2560*1440:
			bitrate = 36_000_000
		case width*height > 1920*1080:
			bitrate = 24_000_000
		case width*height > 1280*720:
			bitrate = 16_000_000
		default:
			bitrate = 8_000_000
		}
	}
	if fileActive {
		if relay && bitrate > 3_000_000 {
			return 3_000_000
		}
		if !relay && bitrate > 4_000_000 {
			return 4_000_000
		}
	}
	return bitrate
}

func screenQueueLimit(relay bool) uint64 {
	if relay {
		return screenQueueRelay
	}
	return screenQueueLimitP2P
}

func targetJPEGBytes(width, height int, relay bool) int {
	if width <= 0 || height <= 0 {
		return 32 << 10
	}
	target := width * height / 24
	if target < 32<<10 {
		target = 32 << 10
	}
	if target > 128<<10 {
		target = 128 << 10
	}
	if relay && target > 48<<10 {
		target = 48 << 10
	}
	return target
}

func nextJPEGQuality(current, frameBytes, targetBytes int) int {
	if current < minJPEGQuality {
		current = minJPEGQuality
	}
	if current > maxJPEGQuality {
		current = maxJPEGQuality
	}
	if targetBytes <= 0 {
		return current
	}
	switch {
	case frameBytes > targetBytes*5/4 && current > minJPEGQuality:
		current -= 3
	case frameBytes < targetBytes*3/4 && current < maxJPEGQuality:
		current++
	}
	if current < minJPEGQuality {
		return minJPEGQuality
	}
	if current > maxJPEGQuality {
		return maxJPEGQuality
	}
	return current
}
