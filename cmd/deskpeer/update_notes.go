package main

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"syngnat.top/deskpeer/cmd/deskpeer/uibridge"
)

var (
	releaseNoteLinkRe    = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	releaseNoteHeadingRe = regexp.MustCompile(`^#{1,6}\s+`)
	releaseNoteBulletRe  = regexp.MustCompile(`^[-*]\s+`)
	releaseNoteCodeTokRe = regexp.MustCompile(`\b(?:[A-Z]{2,}_[A-Z0-9_]{2,}|[a-z]+_[a-z]+_[a-z]+|[a-zA-Z0-9_-]+\.(?:go|kt|swift|sh|yml|json|exe|dll|inf|cat)|(?:internal|cmd|android|ios|deploy)/[a-zA-Z0-9_./-]+)\b`)
)

type parsedReleaseNotes struct {
	PlainText      string
	Items          []uibridge.ReleaseNoteItem
	TechnicalNotes string
}

func selectLocalizedReleaseNotes(notes, locale string) string {
	trimmed := strings.TrimSpace(notes)
	if trimmed == "" {
		return ""
	}
	normalized := strings.ReplaceAll(strings.ReplaceAll(notes, "\r\n", "\n"), "\r", "\n")
	var zhLines, enLines []string
	hasZh := false
	hasEn := false
	section := ""
	for _, raw := range strings.Split(normalized, "\n") {
		lineTrimmed := strings.TrimSpace(raw)
		if levelTitle, isHeading := parseMarkdownHeading(lineTrimmed); isHeading {
			switch classifyReleaseNotesHeading(levelTitle) {
			case "zh":
				section = "zh"
				hasZh = true
			case "en":
				section = "en"
				hasEn = true
			default:
				section = ""
			}
			continue
		}
		switch section {
		case "zh":
			zhLines = append(zhLines, raw)
		case "en":
			enLines = append(enLines, raw)
		}
	}
	if !hasZh && !hasEn {
		return stripNonUserReleaseSections(normalized)
	}
	zhBody := strings.TrimSpace(strings.Join(zhLines, "\n"))
	enBody := strings.TrimSpace(strings.Join(enLines, "\n"))
	preferZh := strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "zh")
	if preferZh {
		if zhBody != "" {
			return zhBody
		}
		if enBody != "" {
			return enBody
		}
		return ""
	}
	if enBody != "" {
		return enBody
	}
	if zhBody != "" {
		return zhBody
	}
	return ""
}

func parseMarkdownHeading(trimmedLine string) (string, bool) {
	if !strings.HasPrefix(trimmedLine, "##") {
		return "", false
	}
	rest := strings.TrimLeft(trimmedLine, "#")
	if rest == trimmedLine || len(rest) == 0 || (rest[0] != ' ' && rest[0] != '\t') {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

func classifyReleaseNotesHeading(title string) string {
	switch strings.ToLower(strings.TrimSpace(title)) {
	case "中文", "简体中文", "中文说明", "更新说明", "zh", "zh-cn", "zh-hans":
		return "zh"
	case "english", "en", "en-us":
		return "en"
	default:
		return ""
	}
}

func isExcludedReleaseHeading(title string) bool {
	switch strings.ToLower(strings.TrimSpace(title)) {
	case "downloads", "download", "下载", "安装包下载":
		return true
	default:
		return isTechnicalReleaseHeading(title)
	}
}

func isTechnicalReleaseHeading(title string) bool {
	switch strings.ToLower(strings.TrimSpace(title)) {
	case "技术细节", "开发者说明", "内部改动", "完整提交记录",
		"technical details", "developer notes", "engineering details",
		"internal changes", "full changelog":
		return true
	default:
		return false
	}
}

func stripNonUserReleaseSections(normalized string) string {
	var kept []string
	skipping := false
	for _, raw := range strings.Split(normalized, "\n") {
		if title, isHeading := parseMarkdownHeading(strings.TrimSpace(raw)); isHeading {
			if isExcludedReleaseHeading(title) {
				skipping = true
				continue
			}
			skipping = false
		}
		if !skipping {
			kept = append(kept, raw)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

func extractTechnicalReleaseSection(notes, locale string) string {
	normalized := strings.ReplaceAll(strings.ReplaceAll(notes, "\r\n", "\n"), "\r", "\n")
	preferZh := strings.HasPrefix(strings.ToLower(strings.TrimSpace(locale)), "zh")
	var zhTech, enTech, genericTech []string
	owner := ""
	inTech := false
	for _, raw := range strings.Split(normalized, "\n") {
		if title, isHeading := parseMarkdownHeading(strings.TrimSpace(raw)); isHeading {
			switch classifyReleaseNotesHeading(title) {
			case "zh":
				owner = "zh"
				inTech = false
			case "en":
				owner = "en"
				inTech = false
			default:
				if isTechnicalReleaseHeading(title) {
					inTech = true
				} else {
					inTech = false
				}
			}
			continue
		}
		if !inTech {
			continue
		}
		switch owner {
		case "zh":
			zhTech = append(zhTech, raw)
		case "en":
			enTech = append(enTech, raw)
		default:
			genericTech = append(genericTech, raw)
		}
	}
	var chosen []string
	if preferZh {
		if len(zhTech) > 0 {
			chosen = zhTech
		} else if len(genericTech) > 0 {
			chosen = genericTech
		} else {
			chosen = enTech
		}
	} else {
		if len(enTech) > 0 {
			chosen = enTech
		} else if len(genericTech) > 0 {
			chosen = genericTech
		} else {
			chosen = zhTech
		}
	}
	return cleanPlainLines(chosen)
}

func parseReleaseNotes(notes, locale string) parsedReleaseNotes {
	localized := selectLocalizedReleaseNotes(notes, locale)
	techSection := extractTechnicalReleaseSection(notes, locale)
	if strings.TrimSpace(localized) == "" {
		return parsedReleaseNotes{TechnicalNotes: techSection}
	}

	rawLines := strings.Split(localized, "\n")
	var items []uibridge.ReleaseNoteItem
	var plainLines []string
	var foldedTech []string

	for idx, raw := range rawLines {
		trimmedRight := strings.TrimRight(raw, " \t\r")
		trimmedStart := strings.TrimLeft(trimmedRight, " \t")
		if trimmedStart == "" {
			continue
		}
		indent := len(trimmedRight) - len(trimmedStart)
		isBullet := strings.HasPrefix(trimmedStart, "- ") || strings.HasPrefix(trimmedStart, "* ")
		if indent > 0 && isBullet {
			if isTechnicalSubBullet(trimmedStart) {
				foldedTech = append(foldedTech, cleanReleaseNoteLine(trimmedStart, true))
				continue
			}
			// Keep short, readable non-technical sub-bullets as indented lines on the preceding item.
			cleanSub := cleanReleaseNoteLine(trimmedStart, false)
			if cleanSub != "" {
				plainLines = append(plainLines, "  • "+cleanSub)
				if len(items) > 0 {
					last := &items[len(items)-1]
					subSpans := parseInlineMarkdownSpans(strings.TrimSpace(releaseNoteBulletRe.ReplaceAllString(trimmedStart, "")))
					if last.Body != "" {
						last.Body += "\n· " + cleanSub
						last.BodySpans = append(last.BodySpans, uibridge.ReleaseNoteSpan{Text: "\n· "})
						last.BodySpans = append(last.BodySpans, subSpans...)
					} else {
						last.Body = cleanSub
						last.BodySpans = subSpans
					}
				}
			}
			continue
		}

		if isBullet {
			bulletRaw := strings.TrimSpace(trimmedStart[2:])
			if nextLineIsIndentedBullet(rawLines, idx+1) {
				bulletRaw = trimTrailingColon(bulletRaw)
			}
			item := parseReleaseNoteBullet(bulletRaw)
			if item.Title == "" && item.Body == "" {
				continue
			}
			items = append(items, item)
			if item.Title != "" && item.Body != "" {
				plainLines = append(plainLines, "• "+item.Title+"："+item.Body)
			} else if item.Title != "" {
				plainLines = append(plainLines, "• "+item.Title)
			} else {
				plainLines = append(plainLines, "• "+item.Body)
			}
			continue
		}

		// Plain paragraph or sub-heading line.
		cleaned := cleanReleaseNoteLine(trimmedStart, false)
		if cleaned == "" {
			continue
		}
		plainLines = append(plainLines, cleaned)
		items = append(items, uibridge.ReleaseNoteItem{
			Category:  inferReleaseNoteCategory(cleaned),
			Body:      cleaned,
			BodySpans: parseInlineMarkdownSpans(releaseNoteHeadingRe.ReplaceAllString(trimmedStart, "")),
		})
	}

	var techParts []string
	if techSection != "" {
		techParts = append(techParts, techSection)
	}
	if len(foldedTech) > 0 {
		techParts = append(techParts, strings.Join(foldedTech, "\n"))
	}

	return parsedReleaseNotes{
		PlainText:      strings.TrimSpace(strings.Join(plainLines, "\n")),
		Items:          items,
		TechnicalNotes: strings.TrimSpace(strings.Join(techParts, "\n\n")),
	}
}

func formatReleaseNotes(notes, locale string) string {
	return parseReleaseNotes(notes, locale).PlainText
}

func nextLineIsIndentedBullet(lines []string, start int) bool {
	for i := start; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" {
			continue
		}
		trimmedStart := strings.TrimLeft(lines[i], " \t")
		indent := len(lines[i]) - len(trimmedStart)
		return indent > 0 && (strings.HasPrefix(trimmedStart, "- ") || strings.HasPrefix(trimmedStart, "* "))
	}
	return false
}

func isTechnicalSubBullet(rawBullet string) bool {
	if strings.Contains(rawBullet, "`") {
		return true
	}
	if releaseNoteCodeTokRe.MatchString(rawBullet) {
		return true
	}
	cleaned := cleanReleaseNoteLine(rawBullet, false)
	return utf8.RuneCountInString(cleaned) > 90
}

func parseReleaseNoteBullet(raw string) uibridge.ReleaseNoteItem {
	// Detect explicit category tag prefix before cleaning markdown.
	text := strings.TrimSpace(raw)
	cat, stripped := stripExplicitCategoryPrefix(text)
	if cat != "" {
		text = stripped
	}

	rawTitle, rawBody := splitBoldLeadIn(text)
	title := cleanMarkdownInline(rawTitle)
	body := cleanMarkdownInline(rawBody)
	bodySpans := parseInlineMarkdownSpans(rawBody)
	if title != "" {
		if pureCat := matchStandaloneCategoryWord(title); pureCat != "" {
			cat = pureCat
			title = ""
		} else if explicitCat, strippedTitle := stripExplicitCategoryPrefix(title); explicitCat != "" {
			cat = explicitCat
			title = strippedTitle
		}
	}
	if cat == "" {
		probe := title
		if probe == "" {
			probe = body
		}
		cat = inferReleaseNoteCategory(probe)
	}
	return uibridge.ReleaseNoteItem{
		Category:  cat,
		Title:     title,
		Body:      body,
		BodySpans: bodySpans,
	}
}

// parseInlineMarkdownSpans converts inline Markdown links, **bold**, __bold__,
// and `code` into styled rich-text spans without leaving raw Markdown markers.
func parseInlineMarkdownSpans(raw string) []uibridge.ReleaseNoteSpan {
	s := strings.TrimSpace(releaseNoteLinkRe.ReplaceAllString(raw, "$1"))
	if s == "" {
		return nil
	}
	var out []uibridge.ReleaseNoteSpan
	appendSpan := func(text string, bold, code bool) {
		if text == "" {
			return
		}
		if n := len(out); n > 0 && out[n-1].Bold == bold && out[n-1].Code == code {
			out[n-1].Text += text
			return
		}
		out = append(out, uibridge.ReleaseNoteSpan{Text: text, Bold: bold, Code: code})
	}
	var buf strings.Builder
	flushBuf := func() {
		if buf.Len() > 0 {
			appendSpan(buf.String(), false, false)
			buf.Reset()
		}
	}
	for i := 0; i < len(s); {
		if s[i] == '`' {
			if end := strings.IndexByte(s[i+1:], '`'); end >= 0 {
				flushBuf()
				appendSpan(s[i+1:i+1+end], false, true)
				i += end + 2
				continue
			}
			i++
			continue
		}
		if strings.HasPrefix(s[i:], "**") || strings.HasPrefix(s[i:], "__") {
			delim := s[i : i+2]
			if end := strings.Index(s[i+2:], delim); end >= 0 {
				flushBuf()
				inner := strings.ReplaceAll(s[i+2:i+2+end], "`", "")
				appendSpan(inner, true, false)
				i += end + 4
				continue
			}
			i += 2
			continue
		}
		buf.WriteByte(s[i])
		i++
	}
	flushBuf()
	return out
}

func matchStandaloneCategoryWord(s string) uibridge.ReleaseNoteCategory {
	switch strings.ToLower(strings.TrimSpace(strings.Trim(s, "：:[]"))) {
	case "新增", "新功能", "new", "added", "feature":
		return uibridge.ReleaseNoteFeature
	case "优化", "改进", "体验优化", "improved", "improvement", "optimized":
		return uibridge.ReleaseNoteImprove
	case "修复", "fix", "fixed":
		return uibridge.ReleaseNoteFix
	case "安全", "security":
		return uibridge.ReleaseNoteSecurity
	default:
		return ""
	}
}

func stripExplicitCategoryPrefix(s string) (uibridge.ReleaseNoteCategory, string) {
	trimmed := strings.TrimSpace(s)
	// Support optional bold/bracket wrappers like "**新增**：..." or "[新增] ..." or "New: ...".
	hadBoldPrefix := strings.HasPrefix(trimmed, "**")
	unwrapped := trimmed
	if hadBoldPrefix {
		unwrapped = strings.TrimPrefix(trimmed, "**")
	}
	prefixes := []struct {
		prefix string
		cat    uibridge.ReleaseNoteCategory
	}{
		{"新增：", uibridge.ReleaseNoteFeature},
		{"新增:", uibridge.ReleaseNoteFeature},
		{"[新增]", uibridge.ReleaseNoteFeature},
		{"新功能：", uibridge.ReleaseNoteFeature},
		{"新功能:", uibridge.ReleaseNoteFeature},
		{"优化：", uibridge.ReleaseNoteImprove},
		{"优化:", uibridge.ReleaseNoteImprove},
		{"[优化]", uibridge.ReleaseNoteImprove},
		{"改进：", uibridge.ReleaseNoteImprove},
		{"改进:", uibridge.ReleaseNoteImprove},
		{"体验优化：", uibridge.ReleaseNoteImprove},
		{"体验优化:", uibridge.ReleaseNoteImprove},
		{"修复：", uibridge.ReleaseNoteFix},
		{"修复:", uibridge.ReleaseNoteFix},
		{"[修复]", uibridge.ReleaseNoteFix},
		{"安全：", uibridge.ReleaseNoteSecurity},
		{"安全:", uibridge.ReleaseNoteSecurity},
		{"[安全]", uibridge.ReleaseNoteSecurity},
		{"new:", uibridge.ReleaseNoteFeature},
		{"added:", uibridge.ReleaseNoteFeature},
		{"feature:", uibridge.ReleaseNoteFeature},
		{"[new]", uibridge.ReleaseNoteFeature},
		{"improved:", uibridge.ReleaseNoteImprove},
		{"improvement:", uibridge.ReleaseNoteImprove},
		{"optimized:", uibridge.ReleaseNoteImprove},
		{"[improved]", uibridge.ReleaseNoteImprove},
		{"fixed:", uibridge.ReleaseNoteFix},
		{"fix:", uibridge.ReleaseNoteFix},
		{"[fixed]", uibridge.ReleaseNoteFix},
		{"security:", uibridge.ReleaseNoteSecurity},
		{"[security]", uibridge.ReleaseNoteSecurity},
	}
	lower := strings.ToLower(unwrapped)
	for _, p := range prefixes {
		if strings.HasPrefix(lower, p.prefix) {
			rest := strings.TrimSpace(unwrapped[len(p.prefix):])
			if hadBoldPrefix {
				rest = strings.TrimPrefix(rest, "**")
			}
			rest = strings.TrimLeft(rest, "：: ")
			return p.cat, strings.TrimSpace(rest)
		}
	}
	return "", trimmed
}

func splitBoldLeadIn(raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "**") {
		return "", trimmed
	}
	rest := trimmed[2:]
	end := strings.Index(rest, "**")
	if end <= 0 {
		return "", trimmed
	}
	lead := strings.TrimSpace(rest[:end])
	after := strings.TrimSpace(rest[end+2:])
	for _, sep := range []string{"：", ":"} {
		if strings.HasPrefix(after, sep) {
			body := strings.TrimSpace(strings.TrimPrefix(after, sep))
			if body != "" {
				return lead, body
			}
		}
		if strings.HasSuffix(lead, sep) && after != "" {
			return strings.TrimSpace(strings.TrimSuffix(lead, sep)), after
		}
	}
	return "", trimmed
}

func inferReleaseNoteCategory(text string) uibridge.ReleaseNoteCategory {
	lower := strings.ToLower(strings.TrimSpace(text))
	switch {
	case strings.HasPrefix(lower, "修复"), strings.HasPrefix(lower, "彻底修复"),
		strings.HasPrefix(lower, "解决"), strings.HasPrefix(lower, "根治"),
		strings.HasPrefix(lower, "端到端根治"),
		strings.HasPrefix(lower, "fix"), strings.HasPrefix(lower, "resolve"),
		strings.HasPrefix(lower, "eliminate"):
		return uibridge.ReleaseNoteFix
	case strings.HasPrefix(lower, "安全"), strings.HasPrefix(lower, "加固"),
		strings.HasPrefix(lower, "security"), strings.HasPrefix(lower, "harden"):
		return uibridge.ReleaseNoteSecurity
	case strings.HasPrefix(lower, "新增"), strings.HasPrefix(lower, "支持"),
		strings.HasPrefix(lower, "上线"), strings.HasPrefix(lower, "add"),
		strings.HasPrefix(lower, "new "), strings.HasPrefix(lower, "introduce"),
		strings.HasPrefix(lower, "support "):
		return uibridge.ReleaseNoteFeature
	case strings.HasPrefix(lower, "优化"), strings.HasPrefix(lower, "改进"),
		strings.HasPrefix(lower, "提升"), strings.HasPrefix(lower, "升级"),
		strings.HasPrefix(lower, "全面升级"), strings.HasPrefix(lower, "improv"),
		strings.HasPrefix(lower, "optimiz"), strings.HasPrefix(lower, "upgrad"),
		strings.HasPrefix(lower, "refin"):
		return uibridge.ReleaseNoteImprove
	default:
		return uibridge.ReleaseNoteGeneral
	}
}

func cleanReleaseNoteLine(raw string, keepBullet bool) string {
	text := strings.TrimSpace(raw)
	text = releaseNoteHeadingRe.ReplaceAllString(text, "")
	hasBullet := releaseNoteBulletRe.MatchString(text)
	if hasBullet {
		text = releaseNoteBulletRe.ReplaceAllString(text, "")
	}
	text = cleanMarkdownInline(text)
	if text == "" {
		return ""
	}
	if keepBullet && hasBullet {
		return "• " + text
	}
	return text
}

func cleanMarkdownInline(text string) string {
	out := releaseNoteLinkRe.ReplaceAllString(text, "$1")
	out = strings.ReplaceAll(out, "**", "")
	out = strings.ReplaceAll(out, "__", "")
	out = strings.ReplaceAll(out, "`", "")
	return strings.TrimSpace(out)
}

func cleanPlainLines(lines []string) string {
	var out []string
	blankRun := 0
	for _, raw := range lines {
		trimmed := strings.TrimSpace(strings.TrimRight(raw, "\r"))
		if trimmed == "" {
			blankRun++
			if blankRun <= 1 && len(out) > 0 {
				out = append(out, "")
			}
			continue
		}
		blankRun = 0
		out = append(out, cleanReleaseNoteLine(trimmed, true))
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func trimTrailingColon(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "：")
	s = strings.TrimSuffix(s, ":")
	return strings.TrimSpace(s)
}
