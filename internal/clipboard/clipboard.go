package clipboard

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type Kind byte

const (
	KindText  Kind = 1
	KindPNG   Kind = 2
	KindFiles Kind = 3

	MaxBytes         = 8 << 20
	MaxFileListBytes = 256 << 10
	MaxFiles         = 32
	MaxPathLength    = 4096
)

var (
	ErrUnsupported = errors.New("clipboard sync is unsupported on this platform")
	// ErrBusy reports a transient OS clipboard contention or desktop-switch
	// failure; polling loops must retry the same ChangeCount on the next tick.
	ErrBusy = errors.New("clipboard is busy")
)

type Backend interface {
	Read() (Kind, []byte, error)
	Write(kind Kind, data []byte) error
}

// ChangeCounter reports a monotonic platform clipboard sequence number so
// polling loops can skip expensive reads when the clipboard has not changed.
type ChangeCounter interface {
	ChangeCount() (uint64, bool)
}

type FileList struct {
	Paths []string `json:"paths"`
}

func New() Backend {
	return newPlatformBackend()
}

// SupportsFilesForOS reports whether the given GOOS supports file clipboard
// synchronization (Windows CF_HDROP, macOS NSPasteboard file URLs, Linux text/uri-list).
func SupportsFilesForOS(goos string) bool {
	switch goos {
	case "windows", "darwin", "linux":
		return true
	default:
		return false
	}
}

// SupportsFiles reports whether the current OS supports file clipboard sync.
func SupportsFiles() bool {
	return SupportsFilesForOS(runtime.GOOS)
}

func EncodeFiles(paths []string) ([]byte, error) {
	normalized, err := normalizeFilePaths(paths)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(FileList{Paths: normalized})
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFileListBytes {
		return nil, errors.New("clipboard file list exceeds 256 KiB")
	}
	return data, nil
}

func DecodeFiles(data []byte) ([]string, error) {
	if len(data) == 0 || len(data) > MaxFileListBytes {
		return nil, errors.New("clipboard file list has invalid size")
	}
	var list FileList
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, errors.New("clipboard file list is invalid")
	}
	return normalizeFilePaths(list.Paths)
}

func FilesHash(paths []string) ([32]byte, error) {
	normalized, err := normalizeFilePaths(paths)
	if err != nil {
		return [32]byte{}, err
	}
	hash := sha256.New()
	var metadata [16]byte
	for _, path := range normalized {
		info, err := os.Stat(path)
		if err != nil {
			return [32]byte{}, errors.New("clipboard file is unavailable")
		}
		hash.Write([]byte(path))
		hash.Write([]byte{0})
		if info.IsDir() {
			hash.Write([]byte{1})
		} else {
			hash.Write([]byte{0})
		}
		binary.BigEndian.PutUint64(metadata[:8], uint64(info.Size()))
		binary.BigEndian.PutUint64(metadata[8:], uint64(info.ModTime().UnixNano()))
		hash.Write(metadata[:])
	}
	var out [32]byte
	copy(out[:], hash.Sum(nil))
	return out, nil
}

func Validate(kind Kind, data []byte) error {
	switch kind {
	case KindText, KindPNG:
		if len(data) == 0 {
			return errors.New("clipboard content is empty")
		}
		if len(data) > MaxBytes {
			return errors.New("clipboard content exceeds 8 MiB")
		}
		return nil
	case KindFiles:
		_, err := DecodeFiles(data)
		return err
	default:
		return errors.New("unknown clipboard content kind")
	}
}

// ValidateWire validates remote frames arriving over the clipboard DataChannel.
// File lists are never accepted on the clipboard channel (clipboard file batches
// must arrive over DataChannelFiles with explicit manifest validation).
func ValidateWire(kind Kind, data []byte) error {
	switch kind {
	case KindText, KindPNG:
		return Validate(kind, data)
	case KindFiles:
		return errors.New("file clipboard lists are not accepted on clipboard channel")
	default:
		return errors.New("unknown clipboard content kind")
	}
}

func normalizeFilePaths(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, errors.New("clipboard file list is empty")
	}
	if len(paths) > MaxFiles {
		return nil, errors.New("clipboard has too many files")
	}
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" || len(path) > MaxPathLength || !filepath.IsAbs(path) {
			return nil, errors.New("clipboard file path is invalid")
		}
		path = filepath.Clean(path)
		if _, exists := seen[path]; exists {
			continue
		}
		seen[path] = struct{}{}
		out = append(out, path)
	}
	if len(out) == 0 {
		return nil, errors.New("clipboard file list is empty")
	}
	return out, nil
}

var pngHeader = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// trimPNGIEND discards trailing allocator slack after the PNG IEND chunk.
func trimPNGIEND(data []byte) []byte {
	if len(data) < len(pngHeader)+12 || !bytes.Equal(data[:len(pngHeader)], pngHeader) {
		return data
	}
	pos := len(pngHeader)
	for pos+12 <= len(data) {
		chunkLen := int(binary.BigEndian.Uint32(data[pos : pos+4]))
		if chunkLen < 0 || chunkLen > len(data)-pos-12 {
			return data
		}
		end := pos + 12 + chunkLen
		if string(data[pos+4:pos+8]) == "IEND" && chunkLen == 0 {
			return data[:end]
		}
		pos = end
	}
	return data
}
