package main

func acceptH264Packet(payload []byte, waitingForKeyframe *bool) bool {
	if len(payload) == 0 || waitingForKeyframe == nil {
		return false
	}
	naluType := payload[0] & 0x1f
	switch naluType {
	case 1:
		return !*waitingForKeyframe
	case 5:
		*waitingForKeyframe = false
		return true
	case 24:
		return acceptSTAPA(payload, waitingForKeyframe)
	case 28:
		if len(payload) < 2 {
			return false
		}
		fragType := payload[1] & 0x1f
		start := payload[1]&0x80 != 0
		if *waitingForKeyframe {
			if fragType != 5 || !start {
				return false
			}
			*waitingForKeyframe = false
		}
		return true
	case 6, 7, 8, 9:
		return true
	default:
		return !*waitingForKeyframe
	}
}

func acceptSTAPA(payload []byte, waitingForKeyframe *bool) bool {
	offset := 1
	hasParameterSet := false
	hasIDR := false
	hasSlice := false
	for offset+2 <= len(payload) {
		size := int(payload[offset])<<8 | int(payload[offset+1])
		offset += 2
		if size <= 0 || offset+size > len(payload) {
			return false
		}
		switch payload[offset] & 0x1f {
		case 1, 2, 3, 4:
			hasSlice = true
		case 5:
			hasSlice = true
			hasIDR = true
		case 6, 7, 8, 9:
			hasParameterSet = true
		}
		offset += size
	}
	if offset != len(payload) {
		return false
	}
	if hasIDR {
		*waitingForKeyframe = false
		return true
	}
	if *waitingForKeyframe {
		return hasParameterSet && !hasSlice
	}
	return true
}
