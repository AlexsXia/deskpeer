package repoguard

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

var (
	changelogSectionRe  = regexp.MustCompile(`^## ([0-9]+)\.([0-9]+)\.([0-9]+)\s*$`)
	changelogDevTokenRe = regexp.MustCompile(`\b(?:[A-Z]{2,}_[A-Z0-9_]{2,}|[a-zA-Z0-9_-]+\.(?:go|kt|swift|sh|yml|json|exe|dll|inf|cat)|(?:internal|cmd|android|ios|deploy)/[a-zA-Z0-9_./-]+)\b`)
)

// TestChangelogUserFacingContract enforces that every release newer than 0.0.66
// keeps its user-facing "### 中文" and "### English" sections concise and free
// of developer commit jargon (backticks, file paths, Win32/POSIX constants, or
// nested technical sub-bullets). Engineering notes belong in "#### 技术细节" /
// "#### Technical Details" or commit/PR bodies.
func TestChangelogUserFacingContract(t *testing.T) {
	content := readRepoFile(t, "CHANGELOG.md")
	sections := splitChangelogVersionSections(content)
	if len(sections) == 0 {
		t.Fatal("CHANGELOG.md has no ## X.Y.Z sections")
	}

	for _, sec := range sections {
		if compareSemverTriple(sec.major, sec.minor, sec.patch, 0, 0, 66) <= 0 {
			continue
		}
		if errs := validateUserFacingChangelogSection(sec.version, sec.body); len(errs) > 0 {
			t.Fatalf("CHANGELOG.md section ## %s violates user-facing release notes standard (see docs/code-standards.md §8):\n- %s",
				sec.version, strings.Join(errs, "\n- "))
		}
	}
}

func TestValidateUserFacingChangelogSectionUnit(t *testing.T) {
	badDeveloperDump := `
### 中文

- 优化 P2P 帧率：
  - 修改 ` + "`rawFramePacer`" + ` 与 ` + "`internal/capture/dxgi_windows.go`" + `，新增 ` + "`WS_DISABLED`" + ` 标志。

### English

- Fix ` + "`ERROR_BUSY`" + ` in ` + "`input_windows.go`" + `.
`
	if errs := validateUserFacingChangelogSection("0.0.66", badDeveloperDump); len(errs) == 0 {
		t.Fatal("expected developer-jargon changelog section to fail validation")
	}

	goodUserFacing := `
### 中文

- **新增**：支持在同窗口内使用多标签页同时远控多台电脑，切换更流畅。
- **新增**：支持在 OpenWrt / iStoreOS 软路由一键部署唤醒网关，出门也能远程唤醒家中关机电脑。
- **优化**：应用内更新日志改用清晰易懂的用户摘要，不再堆砌开发术语。

#### 技术细节
- 内部新增 ` + "`internal/wol/l2_linux.go`" + ` 与 ` + "`AF_PACKET`" + ` 二层发包路径。

### English

- **New**: Control multiple remote computers side-by-side with tabbed sessions in one window.
- **New**: One-command Wake-on-LAN gateway installer for OpenWrt / iStoreOS routers so you can wake sleeping PCs over the internet.
- **Improved**: Cleaner, plain-language in-app release notes tailored for everyday users.

#### Technical Details
- Added ` + "`internal/wol/l2_linux.go`" + ` raw ` + "`AF_PACKET`" + ` frame sender.
`
	if errs := validateUserFacingChangelogSection("0.0.66", goodUserFacing); len(errs) > 0 {
		t.Fatalf("expected clean user-facing changelog to pass, got:\n- %s", strings.Join(errs, "\n- "))
	}
}

type changelogVersionSection struct {
	version string
	major   int
	minor   int
	patch   int
	body    string
}

func splitChangelogVersionSections(content string) []changelogVersionSection {
	var sections []changelogVersionSection
	var cur *changelogVersionSection
	var lines []string
	flush := func() {
		if cur != nil {
			cur.body = strings.Join(lines, "\n")
			sections = append(sections, *cur)
		}
		cur = nil
		lines = nil
	}
	for _, line := range strings.Split(content, "\n") {
		if m := changelogSectionRe.FindStringSubmatch(line); len(m) == 4 {
			flush()
			maj, _ := strconv.Atoi(m[1])
			min, _ := strconv.Atoi(m[2])
			pat, _ := strconv.Atoi(m[3])
			cur = &changelogVersionSection{
				version: fmt.Sprintf("%d.%d.%d", maj, min, pat),
				major:   maj,
				minor:   min,
				patch:   pat,
			}
			continue
		}
		if cur != nil {
			lines = append(lines, line)
		}
	}
	flush()
	return sections
}

func compareSemverTriple(a1, a2, a3, b1, b2, b3 int) int {
	if a1 != b1 {
		if a1 < b1 {
			return -1
		}
		return 1
	}
	if a2 != b2 {
		if a2 < b2 {
			return -1
		}
		return 1
	}
	if a3 != b3 {
		if a3 < b3 {
			return -1
		}
		return 1
	}
	return 0
}

func validateUserFacingChangelogSection(version, body string) []string {
	var errs []string
	section := ""
	zhBullets := 0
	enBullets := 0

	for lineNo, raw := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "### ") || strings.HasPrefix(trimmed, "#### ") {
			title := strings.ToLower(strings.TrimSpace(strings.TrimLeft(trimmed, "#")))
			switch title {
			case "中文", "简体中文", "中文说明", "更新说明":
				section = "zh"
			case "english":
				section = "en"
			default:
				// Any other heading (e.g. "#### 技术细节" / "#### Technical Details") ends user section.
				section = ""
			}
			continue
		}
		if section == "" || trimmed == "" {
			continue
		}

		trimmedStart := strings.TrimLeft(raw, " \t")
		indent := len(raw) - len(trimmedStart)
		if indent > 0 && (strings.HasPrefix(trimmedStart, "- ") || strings.HasPrefix(trimmedStart, "* ")) {
			errs = append(errs, fmt.Sprintf("v%s (%s line %d): nested indented sub-bullet forbidden in user-facing notes (move engineering breakdown to #### 技术细节 / #### Technical Details): %q", version, section, lineNo+1, trimmed))
			continue
		}
		if strings.HasPrefix(trimmedStart, "- ") || strings.HasPrefix(trimmedStart, "* ") {
			if section == "zh" {
				zhBullets++
			} else {
				enBullets++
			}
		}
		if strings.Contains(trimmed, "`") {
			errs = append(errs, fmt.Sprintf("v%s (%s line %d): backtick code syntax forbidden in user-facing notes: %q", version, section, lineNo+1, trimmed))
		}
		if tok := changelogDevTokenRe.FindString(trimmed); tok != "" {
			errs = append(errs, fmt.Sprintf("v%s (%s line %d): developer/code identifier %q forbidden in user-facing notes", version, section, lineNo+1, tok))
		}
		maxRunes := 130
		if section == "en" {
			maxRunes = 240
		}
		if n := utf8.RuneCountInString(trimmed); n > maxRunes {
			errs = append(errs, fmt.Sprintf("v%s (%s line %d): bullet too long for end users (%d > %d chars); keep each highlight concise", version, section, lineNo+1, n, maxRunes))
		}
	}

	if zhBullets == 0 {
		errs = append(errs, fmt.Sprintf("v%s: missing user-facing bullets under ### 中文", version))
	}
	if enBullets == 0 {
		errs = append(errs, fmt.Sprintf("v%s: missing user-facing bullets under ### English", version))
	}
	return errs
}
