package main

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"syngnat.top/deskpeer/internal/capture"
	"syngnat.top/deskpeer/internal/protocol"
)

func TestSharpVideoShaderCompilesAndPolicyCoversAllScalingCases(t *testing.T) {
	prog, u, err := getSharpVideoShader()
	if err != nil || prog == nil {
		t.Fatalf("getSharpVideoShader failed: prog=%v err=%v", prog, err)
	}
	_ = u

	nativePanel := capture.DisplayPanelInfo{LogicalW: 2560, LogicalH: 1440, BackingW: 2560, BackingH: 1440, NativeW: 2560, NativeH: 1440}
	scaledHiDPI := capture.DisplayPanelInfo{LogicalW: 2048, LogicalH: 1152, BackingW: 4096, BackingH: 2304, NativeW: 2560, NativeH: 1440}

	// Native 1:1 on a native panel bypasses the shader (bit-exact fast path).
	if shouldUseSharpVideoShader(2560, 1440, 2560, 1440, nativePanel) {
		t.Fatal("expected native 1:1 presentation on native panel to bypass sharp video shader")
	}
	if got := videoShaderSharpenStrength(2560, 1440, 2560, 1440, nativePanel); got != 0 {
		t.Fatalf("native 1:1 sharpen = %v, want 0", got)
	}

	// 720p / 1080p / 2K upscaling and 4K downscaling all engage the sharp shader.
	for _, tc := range []struct {
		name               string
		srcW, srcH         int
		drawW, drawH       float64
		panel              capture.DisplayPanelInfo
		wantMinSharpen     float32
	}{
		{"720p upscaled to 2K", 1280, 720, 2560, 1440, nativePanel, 0.25},
		{"1080p upscaled to 2K", 1920, 1080, 2560, 1440, nativePanel, 0.25},
		{"2K upscaled 131% on macOS scaled HiDPI", 2560, 1440, 3360, 1890, scaledHiDPI, 0.35},
		{"2K 1:1 virtual backing on macOS scaled HiDPI", 2560, 1440, 2560, 1440, scaledHiDPI, 0.35},
		{"4K downscaled to 2K", 3840, 2160, 2560, 1440, nativePanel, 0.10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !shouldUseSharpVideoShader(tc.srcW, tc.srcH, tc.drawW, tc.drawH, tc.panel) {
				t.Fatalf("expected sharp video shader for %s", tc.name)
			}
			if s := videoShaderSharpenStrength(tc.srcW, tc.srcH, tc.drawW, tc.drawH, tc.panel); s < tc.wantMinSharpen {
				t.Fatalf("sharpen = %.2f, want >= %.2f", s, tc.wantMinSharpen)
			}
		})
	}
}

func TestSharpVideoShaderRendersCrispRGBAAndPreservesNV12Chroma(t *testing.T) {
	// 1) RGBA 4:4:4 crisp 1px alternating stripe pattern upscaled 1.6x (50x28 -> 80x45).
	rgba := image.NewRGBA(image.Rect(0, 0, 50, 28))
	for y := 0; y < 28; y++ {
		for x := 0; x < 50; x++ {
			if x < 16 {
				// Flat blue patch on left to verify zero color distortion.
				rgba.SetRGBA(x, y, color.RGBA{R: 32, G: 110, B: 230, A: 255})
			} else if x%2 == 0 {
				rgba.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				rgba.SetRGBA(x, y, color.RGBA{R: 16, G: 16, B: 16, A: 255})
			}
		}
	}

	renderStage := func(useSharp bool) *image.RGBA {
		cs := &controllerSession{
			bitmap:           ui.NewBitmap(rgba),
			forceSharpShader: useSharp,
			displayScaleFn: func() float64 {
				return 1.0
			},
			displayPanelFn: func() capture.DisplayPanelInfo {
				return capture.DisplayPanelInfo{LogicalW: 2048, LogicalH: 1152, BackingW: 4096, BackingH: 2304, NativeW: 2560, NativeH: 1440}
			},
		}
		cs.remoteVideoWidth.Store(50)
		cs.remoteVideoHeight.Store(28)
		tt := ui.NewTester(func(c *ui.Context) {
			if useSharp {
				cs.renderVideoStageImage(c, false)
			} else {
				ui.Box(c).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
					p.Image(cs.bitmap, r, ui.Contain)
				})
			}
		}, 80, 45)
		return tt.Image()
	}

	sharpSnap := renderStage(true)
	bilinearSnap := renderStage(false)

	// Flat blue patch must stay exact color (no ringing on flat regions).
	gotBlue := sharpSnap.RGBAAt(8, 22)
	if math.Abs(float64(gotBlue.R)-32) > 3 || math.Abs(float64(gotBlue.G)-110) > 3 || math.Abs(float64(gotBlue.B)-230) > 3 {
		t.Fatalf("flat blue pixel distorted by sharp shader: got %+v, want ~(32,110,230)", gotBlue)
	}

	// Measure horizontal edge gradient energy on the high-frequency stripe zone.
	gradEnergy := func(img *image.RGBA) float64 {
		sum := 0.0
		for y := 8; y < 36; y++ {
			for x := 30; x < 74; x++ {
				a := float64(img.RGBAAt(x, y).R)
				b := float64(img.RGBAAt(x+1, y).R)
				sum += math.Abs(a - b)
			}
		}
		return sum
	}
	sharpGrad := gradEnergy(sharpSnap)
	bilGrad := gradEnergy(bilinearSnap)
	if sharpGrad <= bilGrad {
		t.Fatalf("expected sharp Catmull-Rom + CAS shader edge contrast > bilinear: sharp=%.1f, bilinear=%.1f", sharpGrad, bilGrad)
	}

	// 2) NV12 (UpdateYUV) path must preserve full RGB chroma via the 1:1 GPU
	// canvas blit (MyGo v0.10 Kage shaders do not bind NV12 chroma slot 10).
	const nw, nh = 32, 18
	yPlane := make([]byte, nw*nh)
	uvPlane := make([]byte, nw*(nh/2))
	for i := range yPlane {
		yPlane[i] = 150 // mid-bright green luma (BT.709)
	}
	for i := 0; i < len(uvPlane); i += 2 {
		uvPlane[i] = 60   // low Cb -> green/yellow
		uvPlane[i+1] = 40 // low Cr -> green
	}
	yuvBM := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, nw, nh)))
	yuvBM.UpdateYUV(&ui.YUVImage{
		Format:  ui.NV12,
		Width:   nw,
		Height:  nh,
		Planes:  [3][]byte{yPlane, uvPlane, nil},
		Strides: [3]int{nw, nw, 0},
	})
	csYUV := &controllerSession{
		bitmap:           yuvBM,
		forceSharpShader: true,
		displayScaleFn: func() float64 {
			return 1.0
		},
	}
	csYUV.bitmapIsYUV.Store(true)
	csYUV.bitmapFrameGen.Store(1)
	csYUV.remoteVideoWidth.Store(nw)
	csYUV.remoteVideoHeight.Store(nh)

	ttYUV := ui.NewTester(func(c *ui.Context) {
		csYUV.renderVideoStageImage(c, false)
	}, 64, 36)
	yuvSnap := ttYUV.Image()
	center := yuvSnap.RGBAAt(32, 18)
	// If chroma were dropped (luma-only R8Unorm), G would be ~0 or equal to R/B.
	// With proper NV12->BGRA canvas blit, green channel must strongly dominate R and B.
	if int(center.G) <= int(center.R)+40 || int(center.G) <= int(center.B)+40 {
		t.Fatalf("NV12 sharp shader lost chroma (expected green-dominant pixel, got %+v)", center)
	}
	if csYUV.shaderYUVCanvas == nil {
		t.Fatal("expected shaderYUVCanvas to be allocated for NV12 sharp video rendering")
	}
}

func TestDiagnosticsReportIncludesStreamResolutionFitModeAndHiDPIPanel(t *testing.T) {
	stubTestLocale(t, "en")

	scaledHiDPI := capture.DisplayPanelInfo{
		LogicalW: 2048, LogicalH: 1152,
		BackingW: 4096, BackingH: 2304,
		NativeW: 2560, NativeH: 1440,
	}
	cs := &controllerSession{
		id:               "sess-2k",
		targetID:         "win-host",
		targetName:       "DESKTOP-TEST",
		targetPlatform:   "windows",
		activeVideoCodec: protocol.VideoCodecVP9,
		fitMode:          sessionFitContain,
		displayPanelFn:   func() capture.DisplayPanelInfo { return scaledHiDPI },
	}
	cs.videoChroma444Active.Store(true)
	cs.remoteVideoWidth.Store(2560)
	cs.remoteVideoHeight.Store(1440)
	cs.targetVideoFPSAtomic.Store(60)
	cs.lastRenderScalePct.Store(131)

	md := cs.diagnosticsMarkdownReport()
	for _, want := range []string{
		"- **Stream Resolution**: `2560x1440 @ 60 fps`",
		"- **Fit Mode**: `Fit`",
		"backing 4096x2304 -> native panel 2560x1440, net 82%",
		"- **Clarity Hint**:",
		"GPU sharp scaling active",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("diagnostics markdown missing %q:\n%s", want, md)
		}
	}

	// Native panel with upscaling > 105% must also emit a clarity hint.
	upHint := clarityDiagnosticHintForPanel(false, 0, 160, capture.DisplayPanelInfo{
		LogicalW: 2560, LogicalH: 1440, BackingW: 2560, BackingH: 1440, NativeW: 2560, NativeH: 1440,
	})
	if !strings.Contains(upHint, "160%") || !strings.Contains(upHint, "GPU sharp scaling active") {
		t.Fatalf("upscale clarity hint unexpected: %q", upHint)
	}
}
