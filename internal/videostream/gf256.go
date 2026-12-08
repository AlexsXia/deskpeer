package videostream

import "encoding/binary"

const gf256Poly = 0x11d

var (
	expTable [512]byte
	logTable [256]byte
	mulTable [256][256]byte
)

func init() {
	x := 1
	for i := 0; i < 255; i++ {
		expTable[i] = byte(x)
		expTable[i+255] = byte(x)
		logTable[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= gf256Poly
		}
	}
	expTable[510] = expTable[0]
	expTable[511] = expTable[1]
	logTable[0] = 0

	for a := 1; a < 256; a++ {
		la := int(logTable[a])
		for b := 1; b < 256; b++ {
			mulTable[a][b] = expTable[la+int(logTable[b])]
		}
	}
}

func gfMul(a, b byte) byte {
	return mulTable[a][b]
}

func gfInv(a byte) byte {
	if a == 0 {
		return 0
	}
	return expTable[255-int(logTable[a])]
}

func gfDiv(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return mulTable[a][gfInv(b)]
}

func xorBytes(dst, src []byte) {
	n := len(dst)
	if len(src) < n {
		n = len(src)
	}
	if n == 0 {
		return
	}
	_ = dst[n-1]
	_ = src[n-1]
	i := 0
	for ; i+32 <= n; i += 32 {
		binary.LittleEndian.PutUint64(dst[i:i+8], binary.LittleEndian.Uint64(dst[i:i+8])^binary.LittleEndian.Uint64(src[i:i+8]))
		binary.LittleEndian.PutUint64(dst[i+8:i+16], binary.LittleEndian.Uint64(dst[i+8:i+16])^binary.LittleEndian.Uint64(src[i+8:i+16]))
		binary.LittleEndian.PutUint64(dst[i+16:i+24], binary.LittleEndian.Uint64(dst[i+16:i+24])^binary.LittleEndian.Uint64(src[i+16:i+24]))
		binary.LittleEndian.PutUint64(dst[i+24:i+32], binary.LittleEndian.Uint64(dst[i+24:i+32])^binary.LittleEndian.Uint64(src[i+24:i+32]))
	}
	for ; i+8 <= n; i += 8 {
		binary.LittleEndian.PutUint64(dst[i:i+8], binary.LittleEndian.Uint64(dst[i:i+8])^binary.LittleEndian.Uint64(src[i:i+8]))
	}
	for ; i < n; i++ {
		dst[i] ^= src[i]
	}
}

func gfMulSliceAdd(dst, src []byte, coeff byte) {
	if coeff == 0 {
		return
	}
	if coeff == 1 {
		xorBytes(dst, src)
		return
	}
	n := len(dst)
	if len(src) < n {
		n = len(src)
	}
	if n == 0 {
		return
	}
	table := &mulTable[coeff]
	_ = dst[n-1]
	_ = src[n-1]
	i := 0
	for ; i+8 <= n; i += 8 {
		dst[i] ^= table[src[i]]
		dst[i+1] ^= table[src[i+1]]
		dst[i+2] ^= table[src[i+2]]
		dst[i+3] ^= table[src[i+3]]
		dst[i+4] ^= table[src[i+4]]
		dst[i+5] ^= table[src[i+5]]
		dst[i+6] ^= table[src[i+6]]
		dst[i+7] ^= table[src[i+7]]
	}
	for ; i < n; i++ {
		dst[i] ^= table[src[i]]
	}
}
