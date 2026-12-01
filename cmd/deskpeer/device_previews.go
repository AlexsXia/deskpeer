package main

import (
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"

	"syngnat.top/deskpeer/internal/client"
)

const (
	devicePreviewInterval  = 10 * time.Second
	devicePreviewMaxWidth  = 640
	devicePreviewMaxHeight = 400
)

type devicePreviewState struct {
	Bitmap     *ui.Bitmap
	CapturedAt time.Time
}

func (a *app) preloadDevicePreviews(email string, devices []client.Device) {
	email = strings.TrimSpace(email)
	if email == "" || len(devices) == 0 {
		return
	}
	list := append([]client.Device(nil), devices...)
	go func() {
		loaded := make(map[string]devicePreviewState)
		for _, device := range list {
			if preview, ok := loadDevicePreview(email, device.ID); ok {
				loaded[device.ID] = preview
			}
		}
		if len(loaded) == 0 {
			return
		}
		a.update(func() {
			if !strings.EqualFold(strings.TrimSpace(a.user.Email), email) {
				return
			}
			if a.devicePreviews == nil {
				a.devicePreviews = make(map[string]devicePreviewState)
			}
			for deviceID, preview := range loaded {
				current, ok := a.devicePreviews[deviceID]
				if !ok || preview.CapturedAt.After(current.CapturedAt) {
					a.devicePreviews[deviceID] = preview
				}
			}
		})
	}()
}

func (a *app) devicePreview(deviceID string) (devicePreviewState, bool) {
	if a.devicePreviews == nil {
		return devicePreviewState{}, false
	}
	preview, ok := a.devicePreviews[deviceID]
	if !ok || preview.Bitmap == nil {
		return devicePreviewState{}, false
	}
	return preview, true
}

func (a *app) storeDevicePreview(email, deviceID string, src image.Image) {
	if src == nil {
		return
	}
	thumbnail := scaleDevicePreview(src)
	bitmap := ui.NewBitmap(thumbnail)
	now := time.Now()
	email = strings.TrimSpace(email)
	if email != "" {
		if path, err := devicePreviewPath(email, deviceID); err == nil {
			_ = writeDevicePreview(path, thumbnail)
		}
	}
	a.update(func() {
		if email != "" && !strings.EqualFold(strings.TrimSpace(a.user.Email), email) {
			return
		}
		if a.devicePreviews == nil {
			a.devicePreviews = make(map[string]devicePreviewState)
		}
		a.devicePreviews[deviceID] = devicePreviewState{Bitmap: bitmap, CapturedAt: now}
	})
}

func loadDevicePreview(email, deviceID string) (devicePreviewState, bool) {
	path, err := devicePreviewPath(email, deviceID)
	if err != nil {
		return devicePreviewState{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return devicePreviewState{}, false
	}
	bitmap, err := ui.DecodeBitmapScaled(data, devicePreviewMaxWidth)
	if err != nil {
		return devicePreviewState{}, false
	}
	info, err := os.Stat(path)
	if err != nil {
		return devicePreviewState{}, false
	}
	return devicePreviewState{Bitmap: bitmap, CapturedAt: info.ModTime()}, true
}

func devicePreviewPath(email, deviceID string) (string, error) {
	root := strings.TrimSpace(os.Getenv("DESKPEER_PREVIEW_DIR"))
	if root == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		root = filepath.Join(dir, "DeskPeer", "previews")
	}
	accountHash := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	deviceHash := sha256.Sum256([]byte(strings.TrimSpace(deviceID)))
	return filepath.Join(
		root,
		hex.EncodeToString(accountHash[:8]),
		hex.EncodeToString(deviceHash[:16])+".jpg",
	), nil
}

func writeDevicePreview(path string, src image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".preview-*.jpg")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()
	if err := tmp.Chmod(0o600); err != nil {
		return err
	}
	if err := jpeg.Encode(tmp, src, &jpeg.Options{Quality: 76}); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err == nil {
		return nil
	}
	_ = os.Remove(path)
	return os.Rename(tmpPath, path)
}

func scaleDevicePreview(src image.Image) image.Image {
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return src
	}
	scale := min(
		float64(devicePreviewMaxWidth)/float64(width),
		float64(devicePreviewMaxHeight)/float64(height),
		1,
	)
	if scale >= 1 {
		return src
	}
	dstWidth := max(1, int(float64(width)*scale))
	dstHeight := max(1, int(float64(height)*scale))
	dst := image.NewRGBA(image.Rect(0, 0, dstWidth, dstHeight))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, bounds, xdraw.Over, nil)
	return dst
}

func (cs *controllerSession) reservePreviewCapture() bool {
	cs.previewMu.Lock()
	defer cs.previewMu.Unlock()
	now := time.Now()
	if !cs.lastPreviewAt.IsZero() && now.Sub(cs.lastPreviewAt) < devicePreviewInterval {
		return false
	}
	cs.lastPreviewAt = now
	return true
}

func (cs *controllerSession) captureYUVPreview(src *ui.YUVImage) {
	if src == nil || !cs.reservePreviewCapture() {
		return
	}
	img := yuvImageToImage(src)
	if img == nil {
		return
	}
	owner, deviceID := cs.previewOwner, cs.targetID
	go cs.app.storeDevicePreview(owner, deviceID, img)
}

func (cs *controllerSession) captureImagePreview(src image.Image) {
	if src == nil || !cs.reservePreviewCapture() {
		return
	}
	owner, deviceID := cs.previewOwner, cs.targetID
	go cs.app.storeDevicePreview(owner, deviceID, src)
}

func yuvImageToImage(src *ui.YUVImage) image.Image {
	if src == nil || src.Width <= 0 || src.Height <= 0 {
		return nil
	}
	width, height := src.Width, src.Height
	chromaWidth, chromaHeight := (width+1)/2, (height+1)/2
	if len(src.Planes[0]) < src.Strides[0]*(height-1)+width {
		return nil
	}
	dst := image.NewYCbCr(image.Rect(0, 0, width, height), image.YCbCrSubsampleRatio420)
	for y := 0; y < height; y++ {
		srcRow := src.Planes[0][y*src.Strides[0] : y*src.Strides[0]+width]
		copy(dst.Y[y*dst.YStride:y*dst.YStride+width], srcRow)
	}
	switch src.Format {
	case ui.I420:
		if len(src.Planes[1]) < src.Strides[1]*(chromaHeight-1)+chromaWidth ||
			len(src.Planes[2]) < src.Strides[2]*(chromaHeight-1)+chromaWidth {
			return nil
		}
		for y := 0; y < chromaHeight; y++ {
			copy(dst.Cb[y*dst.CStride:y*dst.CStride+chromaWidth], src.Planes[1][y*src.Strides[1]:y*src.Strides[1]+chromaWidth])
			copy(dst.Cr[y*dst.CStride:y*dst.CStride+chromaWidth], src.Planes[2][y*src.Strides[2]:y*src.Strides[2]+chromaWidth])
		}
	case ui.NV12:
		if len(src.Planes[1]) < src.Strides[1]*(chromaHeight-1)+2*chromaWidth {
			return nil
		}
		for y := 0; y < chromaHeight; y++ {
			row := src.Planes[1][y*src.Strides[1] : y*src.Strides[1]+2*chromaWidth]
			for x := 0; x < chromaWidth; x++ {
				dst.Cb[y*dst.CStride+x] = row[2*x]
				dst.Cr[y*dst.CStride+x] = row[2*x+1]
			}
		}
	default:
		return nil
	}
	return dst
}
