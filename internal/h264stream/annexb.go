package h264stream

import (
	"bufio"
	"bytes"
	"errors"
	"io"
)

const maxNALUSize = 16 << 20

type AccessUnitReader struct {
	scanner *bufio.Scanner
	pending []byte
}

func NewAccessUnitReader(r io.Reader) *AccessUnitReader {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64<<10), maxNALUSize)
	scanner.Split(splitAnnexB)
	return &AccessUnitReader{scanner: scanner}
}

// ReadAccessUnit returns one encoded picture as Annex-B NAL units.
func (r *AccessUnitReader) ReadAccessUnit() ([]byte, error) {
	var au []byte
	hasSlice := false
	for {
		nal, err := r.nextNAL()
		if err != nil {
			if len(au) > 0 {
				return au, nil
			}
			return nil, err
		}
		if len(nal) == 0 {
			continue
		}
		nalType := nal[0] & 0x1f
		startsPicture := false
		switch nalType {
		case 1, 5:
			first, parseErr := firstMBInSlice(nal)
			startsPicture = parseErr != nil || first == 0
		case 6, 7, 8, 9:
			startsPicture = hasSlice
		}
		if startsPicture && hasSlice {
			r.pending = append([]byte(nil), nal...)
			return au, nil
		}
		au = appendAnnexBNAL(au, nal)
		if nalType == 1 || nalType == 5 {
			hasSlice = true
		}
	}
}

func (r *AccessUnitReader) nextNAL() ([]byte, error) {
	if len(r.pending) > 0 {
		nal := r.pending
		r.pending = nil
		return nal, nil
	}
	if !r.scanner.Scan() {
		if err := r.scanner.Err(); err != nil {
			return nil, err
		}
		return nil, io.EOF
	}
	return append([]byte(nil), r.scanner.Bytes()...), nil
}

func splitAnnexB(data []byte, atEOF bool) (int, []byte, error) {
	start := bytes.Index(data, []byte{0, 0, 1})
	if start < 0 {
		if atEOF {
			return len(data), nil, nil
		}
		return 0, nil, nil
	}
	payloadStart := start + 3
	if next := bytes.Index(data[payloadStart:], []byte{0, 0, 1}); next >= 0 {
		end := payloadStart + next
		token := trimTrailingZeros(data[payloadStart:end])
		return end, token, nil
	}
	if atEOF {
		token := trimTrailingZeros(data[payloadStart:])
		return len(data), token, nil
	}
	return 0, nil, nil
}

func trimTrailingZeros(data []byte) []byte {
	for len(data) > 0 && data[len(data)-1] == 0 {
		data = data[:len(data)-1]
	}
	return data
}

func appendAnnexBNAL(dst, nal []byte) []byte {
	dst = append(dst, 0, 0, 0, 1)
	return append(dst, nal...)
}

func firstMBInSlice(nal []byte) (uint32, error) {
	if len(nal) < 2 {
		return 0, errors.New("slice NAL is too short")
	}
	rbsp := unescapeRBSP(nal[1:], 16)
	if len(rbsp) == 0 {
		return 0, errors.New("empty slice RBSP")
	}
	bit := 0
	zeros := 0
	for {
		if bit >= len(rbsp)*8 {
			return 0, errors.New("truncated exp-golomb value")
		}
		v := (rbsp[bit/8] >> (7 - uint(bit%8))) & 1
		bit++
		if v == 1 {
			break
		}
		zeros++
		if zeros > 31 {
			return 0, errors.New("exp-golomb value is too large")
		}
	}
	var suffix uint32
	for range zeros {
		if bit >= len(rbsp)*8 {
			return 0, errors.New("truncated exp-golomb suffix")
		}
		suffix = suffix<<1 | uint32((rbsp[bit/8]>>(7-uint(bit%8)))&1)
		bit++
	}
	if zeros == 0 {
		return 0, nil
	}
	return (uint32(1) << uint(zeros)) - 1 + suffix, nil
}

func unescapeRBSP(data []byte, limit int) []byte {
	if limit > 0 && len(data) > limit {
		data = data[:limit]
	}
	out := make([]byte, 0, len(data))
	for i := 0; i < len(data); i++ {
		if i >= 2 && data[i] == 3 && data[i-1] == 0 && data[i-2] == 0 {
			continue
		}
		out = append(out, data[i])
	}
	return out
}
