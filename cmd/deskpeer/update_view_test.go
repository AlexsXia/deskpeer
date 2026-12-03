package main

import "testing"

func TestUpdateProgressClamps(t *testing.T) {
	a := &app{}
	a.updates.downloaded = 5
	a.updates.total = 10
	if got := a.updateProgress(); got != 0.5 {
		t.Fatalf("updateProgress() = %v, want 0.5", got)
	}
	a.updates.downloaded = 20
	if got := a.updateProgress(); got != 1 {
		t.Fatalf("updateProgress() = %v, want 1", got)
	}
	a.updates.total = 0
	if got := a.updateProgress(); got != 0 {
		t.Fatalf("updateProgress() = %v, want 0 for unknown total", got)
	}
}

func TestUpdateSize(t *testing.T) {
	if got := updateSize(0); got != "—" {
		t.Fatalf("updateSize(0) = %q", got)
	}
	if got := updateSize(1024 * 1024); got != "1.0 MB" {
		t.Fatalf("updateSize(1MiB) = %q", got)
	}
}

func TestSelectLocalizedReleaseNotes(t *testing.T) {
	bilingual := `### 中文

- 修复隐私黑屏恢复问题
- 优化连接稳定性

### English

- Fix blackout curtain restoration
- Improve connection stability`

	if got := selectLocalizedReleaseNotes(bilingual, "zh-Hans"); got != "- 修复隐私黑屏恢复问题\n- 优化连接稳定性" {
		t.Fatalf("zh-Hans got = %q", got)
	}
	if got := selectLocalizedReleaseNotes(bilingual, "zh-CN"); got != "- 修复隐私黑屏恢复问题\n- 优化连接稳定性" {
		t.Fatalf("zh-CN got = %q", got)
	}
	if got := selectLocalizedReleaseNotes(bilingual, "en"); got != "- Fix blackout curtain restoration\n- Improve connection stability" {
		t.Fatalf("en got = %q", got)
	}
	if got := selectLocalizedReleaseNotes(bilingual, ""); got != "- Fix blackout curtain restoration\n- Improve connection stability" {
		t.Fatalf("empty locale got = %q", got)
	}

	withDownloads := "## Downloads\n\nDownload installer links\n\n" + bilingual
	if got := selectLocalizedReleaseNotes(withDownloads, "zh-Hans"); got != "- 修复隐私黑屏恢复问题\n- 优化连接稳定性" {
		t.Fatalf("withDownloads zh-Hans got = %q", got)
	}
	if got := selectLocalizedReleaseNotes(withDownloads, "en-US"); got != "- Fix blackout curtain restoration\n- Improve connection stability" {
		t.Fatalf("withDownloads en-US got = %q", got)
	}

	legacy := "- Fix crash\n- Improve speed"
	if got := selectLocalizedReleaseNotes(legacy, "zh-Hans"); got != legacy {
		t.Fatalf("legacy passthrough got = %q", got)
	}

	zhOnly := "### 中文\n\n- 仅中文说明"
	if got := selectLocalizedReleaseNotes(zhOnly, "en"); got != "- 仅中文说明" {
		t.Fatalf("zhOnly fallback got = %q", got)
	}

	enOnly := "### English\n\n- English only note"
	if got := selectLocalizedReleaseNotes(enOnly, "zh-Hans"); got != "- English only note" {
		t.Fatalf("enOnly fallback got = %q", got)
	}
}
