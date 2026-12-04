package winlock

import (
	"path"
	"strings"
)

// ServiceBinaryConfig captures the parsed command line and target paths
// registered for DeskPeerService in the Windows Service Control Manager.
type ServiceBinaryConfig struct {
	BinaryPathName string
	ServiceExe     string
	AgentPath      string
	ConfigPath     string
}

func splitWindowsServiceArgs(commandLine string) []string {
	var args []string
	var cur strings.Builder
	inToken := false
	inQuote := false

	flush := func() {
		if inToken {
			args = append(args, cur.String())
			cur.Reset()
			inToken = false
		}
	}

	for i := 0; i < len(commandLine); i++ {
		ch := commandLine[i]
		switch ch {
		case '"':
			if i > 0 && commandLine[i-1] == '\\' && inQuote {
				// Replace trailing backslash used to escape quote.
				s := cur.String()
				cur.Reset()
				cur.WriteString(s[:len(s)-1])
				cur.WriteByte('"')
				continue
			}
			inQuote = !inQuote
			inToken = true
		case ' ', '\t', '\r', '\n':
			if inQuote {
				cur.WriteByte(ch)
			} else {
				flush()
			}
		default:
			cur.WriteByte(ch)
			inToken = true
		}
	}
	flush()
	return args
}

// ParseServiceBinaryPath parses a Windows SCM BinaryPathName into the
// service executable and its configured --agent / --config paths.
func ParseServiceBinaryPath(commandLine string) ServiceBinaryConfig {
	cfg := ServiceBinaryConfig{
		BinaryPathName: commandLine,
	}
	tokens := splitWindowsServiceArgs(commandLine)
	if len(tokens) == 0 {
		return cfg
	}
	cfg.ServiceExe = tokens[0]
	for i := 1; i < len(tokens); i++ {
		arg := tokens[i]
		switch {
		case arg == "--agent" || arg == "-agent":
			if i+1 < len(tokens) {
				cfg.AgentPath = tokens[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--agent="):
			cfg.AgentPath = strings.TrimPrefix(arg, "--agent=")
		case strings.HasPrefix(arg, "-agent="):
			cfg.AgentPath = strings.TrimPrefix(arg, "-agent=")
		case arg == "--config" || arg == "-config":
			if i+1 < len(tokens) {
				cfg.ConfigPath = tokens[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--config="):
			cfg.ConfigPath = strings.TrimPrefix(arg, "--config=")
		case strings.HasPrefix(arg, "-config="):
			cfg.ConfigPath = strings.TrimPrefix(arg, "-config=")
		}
	}
	return cfg
}

func normalizeComparableWindowsPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.Trim(trimmed, `"`)
	if trimmed == "" {
		return ""
	}
	slashed := strings.ReplaceAll(trimmed, `\`, "/")
	cleaned := path.Clean(slashed)
	cleaned = strings.TrimRight(cleaned, "/")
	return strings.ToLower(cleaned)
}

// ServiceConfigMatches reports whether a registered DeskPeerService points
// to the expected agent binary and configuration file.
func ServiceConfigMatches(cfg ServiceBinaryConfig, wantAgentPath, wantConfigPath string) bool {
	wantAgent := normalizeComparableWindowsPath(wantAgentPath)
	wantConfig := normalizeComparableWindowsPath(wantConfigPath)
	if wantAgent == "" && wantConfig == "" {
		return false
	}
	if wantConfig != "" {
		gotConfig := normalizeComparableWindowsPath(cfg.ConfigPath)
		if gotConfig == "" || gotConfig != wantConfig {
			return false
		}
	}
	if wantAgent != "" {
		gotAgent := normalizeComparableWindowsPath(cfg.AgentPath)
		if gotAgent == "" || gotAgent != wantAgent {
			return false
		}
	}
	return true
}
