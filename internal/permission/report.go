package permission

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

func ReadReport(path string) (Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Report{}, err
	}
	var report Report
	if err := json.Unmarshal(data, &report); err != nil {
		return Report{}, fmt.Errorf("decode permission report: %w", err)
	}
	return report, nil
}

func WriteReport(path string, report Report) error {
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create permission report directory: %w", err)
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("encode permission report: %w", err)
	}
	data = append(data, '\n')
	temp, err := os.CreateTemp(filepath.Dir(path), ".permission-status-*")
	if err != nil {
		return fmt.Errorf("create permission report: %w", err)
	}
	name := temp.Name()
	defer os.Remove(name)
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return fmt.Errorf("secure permission report: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return fmt.Errorf("write permission report: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close permission report: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("replace permission report: %w", err)
	}
	return nil
}
