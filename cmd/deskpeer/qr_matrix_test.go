package main

import (
	"bytes"
	"testing"
)

func decodeAndVerifyQR(t *testing.T, mat qrMatrix, ecCount int) string {
	t.Helper()
	size := mat.Size
	if size != 29 && size != 33 && size != 37 {
		t.Fatalf("unexpected QR matrix size %d", size)
	}
	funcMask := make([]bool, size*size)
	mark := func(r, c int) {
		if r >= 0 && c >= 0 && r < size && c < size {
			funcMask[r*size+c] = true
		}
	}
	markFinder := func(r0, c0 int) {
		for dr := -1; dr <= 7; dr++ {
			for dc := -1; dc <= 7; dc++ {
				mark(r0+dr, c0+dc)
			}
		}
	}
	markFinder(0, 0)
	markFinder(0, size-7)
	markFinder(size-7, 0)

	alignPos := 22
	if size == 33 {
		alignPos = 26
	} else if size == 37 {
		alignPos = 30
	}
	for dr := -2; dr <= 2; dr++ {
		for dc := -2; dc <= 2; dc++ {
			mark(alignPos+dr, alignPos+dc)
		}
	}
	for i := 8; i < size-8; i++ {
		mark(6, i)
		mark(i, 6)
	}
	mark(size-8, 8)
	for i := 0; i <= 8; i++ {
		mark(8, i)
		mark(i, 8)
	}
	for i := size - 8; i < size; i++ {
		mark(8, i)
		mark(i, 8)
	}

	// Verify both copies of format info match 0b111011111000100 (ECC-L, Mask 0).
	const wantFormat = 0b111011111000100
	formatCoords1 := [15][2]int{
		{8, 0}, {8, 1}, {8, 2}, {8, 3}, {8, 4}, {8, 5}, {8, 7}, {8, 8},
		{7, 8}, {5, 8}, {4, 8}, {3, 8}, {2, 8}, {1, 8}, {0, 8},
	}
	var fmt1, fmt2 int
	for i := range 15 {
		rc := formatCoords1[i]
		if mat.At(rc[0], rc[1]) {
			fmt1 |= 1 << (14 - i)
		}
		var r2, c2 int
		if i < 7 {
			r2, c2 = size-1-i, 8
		} else {
			r2, c2 = 8, size-15+i
		}
		if mat.At(r2, c2) {
			fmt2 |= 1 << (14 - i)
		}
	}
	if fmt1 != wantFormat || fmt2 != wantFormat {
		t.Fatalf("format info mismatch: fmt1=%015b fmt2=%015b want=%015b", fmt1, fmt2, wantFormat)
	}

	// Extract bits in standard zig-zag order and unmask (r+c)%2 == 0.
	var bits []byte
	up := true
	for col := size - 1; col > 0; col -= 2 {
		if col == 6 {
			col--
		}
		for step := 0; step < size; step++ {
			r := step
			if up {
				r = size - 1 - step
			}
			for dc := 0; dc < 2; dc++ {
				c := col - dc
				if funcMask[r*size+c] {
					continue
				}
				b := mat.At(r, c)
				if (r+c)%2 == 0 {
					b = !b
				}
				if b {
					bits = append(bits, 1)
				} else {
					bits = append(bits, 0)
				}
			}
		}
		up = !up
	}

	totalCodewords := len(bits) / 8
	dataCap := totalCodewords - ecCount
	codewords := make([]byte, totalCodewords)
	for i := range totalCodewords {
		var val byte
		for k := range 8 {
			val = (val << 1) | bits[i*8+k]
		}
		codewords[i] = val
	}
	wantEC := qrReedSolomon(codewords[:dataCap], ecCount)
	if !bytes.Equal(codewords[dataCap:], wantEC) {
		t.Fatalf("Reed-Solomon check failed (dataCap=%d ecLen=%d)", dataCap, ecCount)
	}

	readBits := func(off, n int) int {
		v := 0
		for i := range n {
			v = (v << 1) | int(bits[off+i])
		}
		return v
	}
	if mode := readBits(0, 4); mode != 0b0100 {
		t.Fatalf("QR mode = %04b, want 0100 (byte)", mode)
	}
	length := readBits(4, 8)
	out := make([]byte, length)
	for i := range length {
		out[i] = byte(readBits(12+i*8, 8))
	}
	return string(out)
}

func TestQRMatrixISO18004RoundTrip(t *testing.T) {
	cases := []struct {
		payload string
		size    int
		ecLen   int
	}{
		{"deskpeer://qr-approve?id=short123", 29, 15},
		{"deskpeer://qr-approve?id=0123456789abcdef0123456789abcdef", 33, 20},
		{"deskpeer://qr-approve?id=0123456789abcdef0123456789abcdef&server=https://signal.syngnat.top", 37, 26},
	}
	for _, tc := range cases {
		mat := encodeQRMatrix(tc.payload)
		if mat.Size != tc.size {
			t.Fatalf("payload len %d -> size=%d, want %d", len(tc.payload), mat.Size, tc.size)
		}
		got := decodeAndVerifyQR(t, mat, tc.ecLen)
		if got != tc.payload {
			t.Fatalf("decoded payload = %q, want %q", got, tc.payload)
		}
	}
	if overflow := encodeQRMatrix(string(bytes.Repeat([]byte("a"), 120))); overflow.Size != 0 {
		t.Fatalf("expected overflow payload to return empty matrix, got size %d", overflow.Size)
	}
}
