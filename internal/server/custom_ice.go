package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"syngnat.top/deskpeer/internal/auth"
	"syngnat.top/deskpeer/internal/store"
)

const (
	maxCustomSTUNURLs     = 4
	maxCustomTURNNodes    = 8
	maxCustomURLsPerNode  = 6
	maxCustomLabelRunes   = 48
	maxCustomAuthFieldLen = 256
	minCustomSecretLen    = 8
	minCustomTURNMaxKbps  = 1000
	maxCustomTURNMaxKbps  = 1000000
)

type customTURNNodeRequest struct {
	Host       string   `json:"host,omitempty"`
	Label      string   `json:"label,omitempty"`
	URLs       []string `json:"urls,omitempty"`
	MaxKbps    int      `json:"max_kbps,omitempty"`
	AuthType   string   `json:"auth_type,omitempty"`
	AuthSecret string   `json:"auth_secret,omitempty"`
	Username   string   `json:"username,omitempty"`
	Password   string   `json:"password,omitempty"`
}

type customICERequest struct {
	Mode      string                  `json:"mode"`
	STUNURLs  []string                `json:"stun_urls,omitempty"`
	TurnNodes []customTURNNodeRequest `json:"turn_nodes,omitempty"`
}

type customTURNNodeView struct {
	Host        string   `json:"host"`
	Label       string   `json:"label,omitempty"`
	URLs        []string `json:"urls"`
	MaxKbps     int      `json:"max_kbps,omitempty"`
	AuthType    string   `json:"auth_type"`
	HasSecret   bool     `json:"has_secret,omitempty"`
	Username    string   `json:"username,omitempty"`
	HasPassword bool     `json:"has_password,omitempty"`
}

type customICEResponse struct {
	Mode      string               `json:"mode"`
	STUNURLs  []string             `json:"stun_urls,omitempty"`
	TurnNodes []customTURNNodeView `json:"turn_nodes,omitempty"`
	UpdatedAt string               `json:"updated_at,omitempty"`
}

func maskCustomICEConfig(cfg store.CustomICEConfig) customICEResponse {
	mode := cfg.Mode
	if mode == "" {
		mode = store.CustomICEModeOff
	}
	resp := customICEResponse{
		Mode:     mode,
		STUNURLs: append([]string(nil), cfg.STUNURLs...),
	}
	if !cfg.UpdatedAt.IsZero() {
		resp.UpdatedAt = cfg.UpdatedAt.UTC().Format(time.RFC3339)
	}
	if len(cfg.TurnNodes) > 0 {
		resp.TurnNodes = make([]customTURNNodeView, 0, len(cfg.TurnNodes))
		for _, n := range cfg.TurnNodes {
			authType := n.AuthType
			if authType == "" {
				authType = store.CustomTURNAuthSecret
			}
			view := customTURNNodeView{
				Host:        n.Host,
				Label:       n.Label,
				URLs:        append([]string(nil), n.URLs...),
				MaxKbps:     n.MaxKbps,
				AuthType:    authType,
				HasSecret:   authType == store.CustomTURNAuthSecret && n.AuthSecret != "",
				HasPassword: authType == store.CustomTURNAuthStatic && n.Password != "",
			}
			if authType == store.CustomTURNAuthStatic {
				view.Username = n.Username
			}
			resp.TurnNodes = append(resp.TurnNodes, view)
		}
	}
	return resp
}

func (s *Server) handleGetCustomICE(w http.ResponseWriter, r *http.Request) {
	if !s.iceLimiter.Allow(s.rateLimitIP(r)) {
		writeRateLimited(w, iceAttemptWindow, "too many ICE requests; try again later")
		return
	}
	user, _ := userFromContext(r.Context())
	cfg, err := s.store.GetUserCustomICE(r.Context(), user.ID, s.cfg.EffectiveDataKey())
	if err != nil {
		if s.log != nil {
			s.log.Warn("load user custom ICE failed", "user_id", user.ID, "err", err)
		}
		cfg = store.DefaultCustomICEConfig()
	}
	writeJSON(w, http.StatusOK, maskCustomICEConfig(cfg))
}

func (s *Server) handleUpdateCustomICE(w http.ResponseWriter, r *http.Request) {
	if !s.iceLimiter.Allow(s.rateLimitIP(r)) {
		writeRateLimited(w, iceAttemptWindow, "too many ICE requests; try again later")
		return
	}
	user, _ := userFromContext(r.Context())
	var req customICERequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid custom ICE payload")
		return
	}
	existing, err := s.store.GetUserCustomICE(r.Context(), user.ID, s.cfg.EffectiveDataKey())
	if err != nil {
		// Allow recovery by re-saving if encryption key changed.
		existing = store.DefaultCustomICEConfig()
	}
	normalized, err := validateAndNormalizeCustomICE(req, existing)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_custom_ice", err.Error())
		return
	}
	saved, err := s.store.SetUserCustomICE(r.Context(), user.ID, normalized, s.cfg.EffectiveDataKey())
	if err != nil {
		s.log.Error("save user custom ICE failed", "user_id", user.ID, "err", err)
		writeError(w, http.StatusInternalServerError, "store_error", "failed to save custom ICE settings")
		return
	}
	s.audit(r, user.ID, "", "custom_ice.updated", fmt.Sprintf(`{"mode":%q,"turn_nodes":%d,"stun_urls":%d}`, saved.Mode, len(saved.TurnNodes), len(saved.STUNURLs)))
	writeJSON(w, http.StatusOK, maskCustomICEConfig(saved))
}

func (s *Server) handleDeleteCustomICE(w http.ResponseWriter, r *http.Request) {
	if !s.iceLimiter.Allow(s.rateLimitIP(r)) {
		writeRateLimited(w, iceAttemptWindow, "too many ICE requests; try again later")
		return
	}
	user, _ := userFromContext(r.Context())
	if err := s.store.DeleteUserCustomICE(r.Context(), user.ID); err != nil {
		s.log.Error("delete user custom ICE failed", "user_id", user.ID, "err", err)
		writeError(w, http.StatusInternalServerError, "store_error", "failed to reset custom ICE settings")
		return
	}
	s.audit(r, user.ID, "", "custom_ice.deleted", "{}")
	writeJSON(w, http.StatusOK, maskCustomICEConfig(store.DefaultCustomICEConfig()))
}

func validateAndNormalizeCustomICE(req customICERequest, existing store.CustomICEConfig) (store.CustomICEConfig, error) {
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = store.CustomICEModeOff
	}
	switch mode {
	case store.CustomICEModeOff, store.CustomICEModeCustomOnly, store.CustomICEModeMerge:
	default:
		return store.CustomICEConfig{}, errors.New("mode must be off, custom_only, or merge")
	}

	if len(req.STUNURLs) > maxCustomSTUNURLs {
		return store.CustomICEConfig{}, fmt.Errorf("at most %d custom STUN URLs are allowed", maxCustomSTUNURLs)
	}
	stunSeen := make(map[string]struct{}, len(req.STUNURLs))
	stunURLs := make([]string, 0, len(req.STUNURLs))
	for _, raw := range req.STUNURLs {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		norm, err := normalizeCustomSTUNURL(trimmed)
		if err != nil {
			return store.CustomICEConfig{}, err
		}
		if _, dup := stunSeen[norm]; dup {
			continue
		}
		stunSeen[norm] = struct{}{}
		stunURLs = append(stunURLs, norm)
	}

	if len(req.TurnNodes) > maxCustomTURNNodes {
		return store.CustomICEConfig{}, fmt.Errorf("at most %d custom TURN nodes are allowed", maxCustomTURNNodes)
	}
	existingByHost := make(map[string]store.CustomTURNNode, len(existing.TurnNodes))
	for _, n := range existing.TurnNodes {
		existingByHost[strings.ToLower(strings.TrimSpace(n.Host))] = n
	}

	nodeSeen := make(map[string]struct{}, len(req.TurnNodes))
	nodes := make([]store.CustomTURNNode, 0, len(req.TurnNodes))
	for _, rawNode := range req.TurnNodes {
		node, err := normalizeCustomTURNNode(rawNode, existingByHost)
		if err != nil {
			return store.CustomICEConfig{}, err
		}
		if _, dup := nodeSeen[node.Host]; dup {
			return store.CustomICEConfig{}, fmt.Errorf("duplicate TURN node host %q", node.Host)
		}
		nodeSeen[node.Host] = struct{}{}
		nodes = append(nodes, node)
	}

	if mode != store.CustomICEModeOff && len(nodes) == 0 && len(stunURLs) == 0 {
		return store.CustomICEConfig{}, errors.New("at least one custom STUN or TURN server is required when custom ICE is enabled")
	}
	return store.CustomICEConfig{
		Mode:      mode,
		STUNURLs:  stunURLs,
		TurnNodes: nodes,
	}, nil
}

func normalizeCustomTURNNode(raw customTURNNodeRequest, existingByHost map[string]store.CustomTURNNode) (store.CustomTURNNode, error) {
	urls := make([]string, 0, max(len(raw.URLs), 2))
	seenURL := make(map[string]struct{})
	addURL := func(u string) {
		if _, ok := seenURL[u]; ok {
			return
		}
		seenURL[u] = struct{}{}
		urls = append(urls, u)
	}

	host := ""
	if len(raw.URLs) == 0 && strings.TrimSpace(raw.Host) != "" {
		expanded, h, err := normalizeCustomTURNEntry(raw.Host)
		if err != nil {
			return store.CustomTURNNode{}, err
		}
		host = h
		for _, u := range expanded {
			addURL(u)
		}
	} else {
		for _, entry := range raw.URLs {
			trimmed := strings.TrimSpace(entry)
			if trimmed == "" {
				continue
			}
			expanded, h, err := normalizeCustomTURNEntry(trimmed)
			if err != nil {
				return store.CustomTURNNode{}, err
			}
			if host == "" {
				host = h
			} else if h != host {
				return store.CustomTURNNode{}, fmt.Errorf("all URLs in one TURN node must share host %q (got %q)", host, h)
			}
			for _, u := range expanded {
				addURL(u)
			}
		}
	}
	if host == "" || len(urls) == 0 {
		return store.CustomTURNNode{}, errors.New("TURN node host or URL is required")
	}
	if len(urls) > maxCustomURLsPerNode {
		return store.CustomTURNNode{}, fmt.Errorf("TURN node %q exceeds maximum %d URLs", host, maxCustomURLsPerNode)
	}

	label := strings.TrimSpace(raw.Label)
	if utf8.RuneCountInString(label) > maxCustomLabelRunes {
		return store.CustomTURNNode{}, fmt.Errorf("TURN node label must be at most %d characters", maxCustomLabelRunes)
	}
	if containsControlRune(label) {
		return store.CustomTURNNode{}, errors.New("TURN node label contains invalid control characters")
	}

	maxKbps := raw.MaxKbps
	if maxKbps != 0 && (maxKbps < minCustomTURNMaxKbps || maxKbps > maxCustomTURNMaxKbps) {
		return store.CustomTURNNode{}, fmt.Errorf("TURN max_kbps must be 0 or between %d and %d", minCustomTURNMaxKbps, maxCustomTURNMaxKbps)
	}

	authType := strings.ToLower(strings.TrimSpace(raw.AuthType))
	if authType == "" {
		authType = store.CustomTURNAuthSecret
	}
	prev, hasPrev := existingByHost[host]

	out := store.CustomTURNNode{
		Host:     host,
		Label:    label,
		URLs:     urls,
		MaxKbps:  maxKbps,
		AuthType: authType,
	}
	switch authType {
	case store.CustomTURNAuthSecret:
		secret := strings.TrimSpace(raw.AuthSecret)
		if secret == "" && hasPrev && prev.AuthType == store.CustomTURNAuthSecret {
			secret = prev.AuthSecret
		}
		if len(secret) < minCustomSecretLen || len(secret) > maxCustomAuthFieldLen {
			return store.CustomTURNNode{}, fmt.Errorf("TURN auth_secret for %q must be %d..%d characters", host, minCustomSecretLen, maxCustomAuthFieldLen)
		}
		if containsControlRune(secret) {
			return store.CustomTURNNode{}, errors.New("TURN auth_secret contains invalid control characters")
		}
		out.AuthSecret = secret
	case store.CustomTURNAuthStatic:
		username := strings.TrimSpace(raw.Username)
		password := strings.TrimSpace(raw.Password)
		if password == "" && hasPrev && prev.AuthType == store.CustomTURNAuthStatic && prev.Username == username {
			password = prev.Password
		}
		if username == "" || len(username) > maxCustomAuthFieldLen || containsControlRune(username) {
			return store.CustomTURNNode{}, fmt.Errorf("TURN static username for %q is required and must be valid", host)
		}
		if password == "" || len(password) > maxCustomAuthFieldLen || containsControlRune(password) {
			return store.CustomTURNNode{}, fmt.Errorf("TURN static password for %q is required and must be valid", host)
		}
		out.Username = username
		out.Password = password
	default:
		return store.CustomTURNNode{}, errors.New("TURN auth_type must be secret or static")
	}
	return out, nil
}

func normalizeCustomSTUNURL(raw string) (string, error) {
	if containsWhitespaceOrControl(raw) {
		return "", fmt.Errorf("invalid STUN URL %q", raw)
	}
	lower := strings.ToLower(raw)
	scheme := "stun"
	rest := raw
	switch {
	case strings.HasPrefix(lower, "stuns:"):
		scheme = "stuns"
		rest = raw[len("stuns:"):]
	case strings.HasPrefix(lower, "stun:"):
		scheme = "stun"
		rest = raw[len("stun:"):]
	case strings.Contains(lower, "://"):
		return "", fmt.Errorf("STUN URL %q must use stun: or stuns: scheme", raw)
	case strings.Contains(lower, ":") && !strings.HasPrefix(raw, "["):
		// Allow bare host:port like 203.0.113.10:3478, reject unknown scheme like http:foo.
		prefix, portStr, _ := strings.Cut(raw, ":")
		if _, err := strconv.Atoi(portStr); err != nil || prefix == "" {
			return "", fmt.Errorf("STUN URL %q must use stun: or stuns: scheme", raw)
		}
	}
	host, port, err := parseICEHostPort(rest, defaultSTUNPort(scheme))
	if err != nil {
		return "", fmt.Errorf("invalid STUN endpoint %q: %w", raw, err)
	}
	return scheme + ":" + net.JoinHostPort(host, strconv.Itoa(port)), nil
}

func normalizeCustomTURNEntry(raw string) ([]string, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || containsWhitespaceOrControl(trimmed) {
		return nil, "", fmt.Errorf("invalid TURN address %q", raw)
	}
	lower := strings.ToLower(trimmed)
	var scheme, rest string
	explicitScheme := false
	switch {
	case strings.HasPrefix(lower, "turns:"):
		scheme = "turns"
		rest = trimmed[len("turns:"):]
		explicitScheme = true
	case strings.HasPrefix(lower, "turn:"):
		scheme = "turn"
		rest = trimmed[len("turn:"):]
		explicitScheme = true
	default:
		if strings.Contains(lower, "://") {
			return nil, "", fmt.Errorf("TURN URL %q must use turn: or turns: scheme", raw)
		}
		rest = trimmed
	}

	hostPart, query, hasQuery := strings.Cut(rest, "?")
	defPort := 3478
	if scheme == "turns" {
		defPort = 5349
	}
	host, port, err := parseICEHostPort(hostPart, defPort)
	if err != nil {
		return nil, "", fmt.Errorf("invalid TURN endpoint %q: %w", raw, err)
	}
	joined := net.JoinHostPort(host, strconv.Itoa(port))
	if !explicitScheme {
		return []string{
			"turn:" + joined + "?transport=udp",
			"turn:" + joined + "?transport=tcp",
		}, host, nil
	}
	if hasQuery {
		q := strings.ToLower(strings.TrimSpace(query))
		switch q {
		case "transport=udp", "transport=tcp":
			return []string{scheme + ":" + joined + "?" + q}, host, nil
		default:
			return nil, "", fmt.Errorf("unsupported TURN query %q in %q (use transport=udp or transport=tcp)", query, raw)
		}
	}
	if scheme == "turns" {
		return []string{"turns:" + joined + "?transport=tcp"}, host, nil
	}
	return []string{
		"turn:" + joined + "?transport=udp",
		"turn:" + joined + "?transport=tcp",
	}, host, nil
}

func defaultSTUNPort(scheme string) int {
	if scheme == "stuns" {
		return 5349
	}
	return 3478
}

func parseICEHostPort(raw string, defaultPort int) (string, int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, "/\\@#") {
		return "", 0, errors.New("invalid host")
	}
	var host string
	port := defaultPort
	if h, p, err := net.SplitHostPort(trimmed); err == nil {
		host = strings.Trim(h, "[]")
		parsedPort, perr := strconv.Atoi(p)
		if perr != nil || parsedPort < 1 || parsedPort > 65535 {
			return "", 0, errors.New("port must be 1..65535")
		}
		port = parsedPort
	} else {
		// Reject unbracketed IPv6 or malformed host:port.
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			host = strings.TrimSuffix(strings.TrimPrefix(trimmed, "["), "]")
		} else if strings.Contains(trimmed, ":") {
			return "", 0, errors.New("invalid host:port")
		} else {
			host = trimmed
		}
	}
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return "", 0, errors.New("empty host")
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String(), port, nil
	}
	if len(host) > 253 || strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") || strings.Contains(host, "..") {
		return "", 0, errors.New("invalid hostname")
	}
	for _, r := range host {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.') {
			return "", 0, errors.New("hostname contains unsupported characters")
		}
	}
	return host, port, nil
}

func containsWhitespaceOrControl(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func containsControlRune(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func (s *Server) buildICEResponseForUser(ctx context.Context, userID, identityID string, ttl time.Duration, now time.Time) iceResponse {
	serverUser, serverCred := auth.TURNCredentials(s.cfg.TURNSecret, identityID, ttl, now)
	baseResp := iceResponse{
		URLs:       s.iceURLs(),
		TurnNodes:  s.turnNodes(),
		Username:   serverUser,
		Credential: serverCred,
		ExpiresAt:  now.Add(ttl).Unix(),
	}
	if userID == "" || s.store == nil {
		return baseResp
	}
	customCfg, err := s.store.GetUserCustomICE(ctx, userID, s.cfg.EffectiveDataKey())
	if err != nil {
		if s.log != nil {
			s.log.Warn("load user custom ICE failed; falling back to server default", "user_id", userID, "err", err)
		}
		return baseResp
	}
	if customCfg.Mode == "" || customCfg.Mode == store.CustomICEModeOff {
		return baseResp
	}

	customNodes := make([]iceTURNNode, 0, len(customCfg.TurnNodes))
	for _, n := range customCfg.TurnNodes {
		var u, c string
		if n.AuthType == store.CustomTURNAuthStatic {
			u, c = n.Username, n.Password
		} else {
			u, c = auth.TURNCredentials(n.AuthSecret, identityID, ttl, now)
		}
		customNodes = append(customNodes, iceTURNNode{
			Host:       n.Host,
			Label:      n.Label,
			URLs:       append([]string(nil), n.URLs...),
			MaxKbps:    n.MaxKbps,
			Username:   u,
			Credential: c,
			Custom:     true,
		})
	}

	if customCfg.Mode == store.CustomICEModeCustomOnly {
		stunURLs := append([]string(nil), customCfg.STUNURLs...)
		if len(stunURLs) == 0 && len(customNodes) > 0 {
			if derived := deriveSTUNFromCustomNode(customNodes[0]); derived != "" {
				stunURLs = append(stunURLs, derived)
			}
		}
		if len(stunURLs) == 0 {
			stunURLs = s.stunOnlyURLs()
		}
		allURLs := make([]string, 0, len(stunURLs)+len(customNodes)*2)
		allURLs = append(allURLs, stunURLs...)
		for _, n := range customNodes {
			allURLs = append(allURLs, n.URLs...)
		}
		topUser, topCred := "", ""
		if len(customNodes) > 0 {
			topUser = customNodes[0].Username
			topCred = customNodes[0].Credential
		}
		return iceResponse{
			URLs:       allURLs,
			TurnNodes:  customNodes,
			Username:   topUser,
			Credential: topCred,
			ExpiresAt:  now.Add(ttl).Unix(),
		}
	}

	// Merge mode: prepend custom STUN & TURN nodes ahead of server defaults,
	// deduplicating by URL/host and attaching per-node credentials so both
	// custom and official TURN servers work concurrently.
	stunSeen := make(map[string]struct{}, len(customCfg.STUNURLs)+len(s.cfg.STUNURLs))
	mergedSTUN := make([]string, 0, len(customCfg.STUNURLs)+len(s.cfg.STUNURLs))
	for _, raw := range append(append([]string(nil), customCfg.STUNURLs...), s.cfg.STUNURLs...) {
		if _, dup := stunSeen[raw]; dup {
			continue
		}
		stunSeen[raw] = struct{}{}
		mergedSTUN = append(mergedSTUN, raw)
	}

	hostSeen := make(map[string]struct{}, len(customNodes)+len(baseResp.TurnNodes))
	mergedNodes := make([]iceTURNNode, 0, len(customNodes)+len(baseResp.TurnNodes))
	for _, n := range customNodes {
		hostSeen[n.Host] = struct{}{}
		mergedNodes = append(mergedNodes, n)
	}
	for _, n := range baseResp.TurnNodes {
		if _, dup := hostSeen[n.Host]; dup {
			continue
		}
		hostSeen[n.Host] = struct{}{}
		n.Username = serverUser
		n.Credential = serverCred
		mergedNodes = append(mergedNodes, n)
	}

	allURLs := make([]string, 0, len(mergedSTUN)+len(mergedNodes)*2)
	allURLs = append(allURLs, mergedSTUN...)
	for _, n := range mergedNodes {
		allURLs = append(allURLs, n.URLs...)
	}
	return iceResponse{
		URLs:       allURLs,
		TurnNodes:  mergedNodes,
		Username:   serverUser,
		Credential: serverCred,
		ExpiresAt:  now.Add(ttl).Unix(),
	}
}

func deriveSTUNFromCustomNode(node iceTURNNode) string {
	for _, raw := range node.URLs {
		lower := strings.ToLower(strings.TrimSpace(raw))
		if strings.HasPrefix(lower, "turn:") {
			hostPart, _, _ := strings.Cut(raw[len("turn:"):], "?")
			if h, p, err := parseICEHostPort(hostPart, 3478); err == nil {
				return "stun:" + net.JoinHostPort(h, strconv.Itoa(p))
			}
		}
	}
	if node.Host != "" {
		return "stun:" + net.JoinHostPort(node.Host, "3478")
	}
	return ""
}
