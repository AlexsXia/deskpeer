package main

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"syngnat.top/deskpeer/internal/capture"
)

type captureCheckReport struct {
	OK       bool   `json:"ok"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	Displays int    `json:"displays"`
	Error    string `json:"error,omitempty"`
}

func runCaptureCheck() error {
	path := filepath.Join(os.TempDir(), "deskpeer-app-capture.png")
	reportPath := filepath.Join(os.TempDir(), "deskpeer-app-capture.json")
	report := captureCheckReport{}
	backend := capture.New()
	monitors := backend.Monitors()
	report.Displays = len(monitors)
	if len(monitors) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		frame, err := backend.Capture(ctx, monitors[0].ID)
		cancel()
		if err != nil {
			report.Error = err.Error()
		} else if frame.Image == nil {
			report.Error = "empty frame"
		} else {
			bounds := frame.Image.Bounds()
			report.Width = bounds.Dx()
			report.Height = bounds.Dy()
			if file, err := os.Create(path); err == nil {
				_ = png.Encode(file, frame.Image)
				_ = file.Close()
				report.OK = true
			} else {
				report.Error = err.Error()
			}
		}
	}
	data, _ := json.MarshalIndent(report, "", "  ")
	return os.WriteFile(reportPath, append(data, '\n'), 0o600)
}
