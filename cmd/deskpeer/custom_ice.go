package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"syngnat.top/deskpeer/internal/client"
)

type customICEDraftNode struct {
	Host        string
	Label       string
	URLs        []string
	MaxKbps     int
	AuthType    string // "secret" | "static"
	AuthSecret  string
	HasSecret   bool
	Username    string
	Password    string
	HasPassword bool
}

type customICEState struct {
	loaded        bool
	loading       bool
	saving        bool
	mode          int // 0=off, 1=custom_only, 2=merge
	savedMode     int // last loaded/saved server mode (0=off, 1=custom_only, 2=merge)
	stunInput     string
	nodes         []customICEDraftNode
	draftHost     string
	draftLabel    string
	draftMaxMbps  string
	draftAuthType int // 0=secret, 1=static
	draftSecret   string
	showSecret    bool
	draftUsername string
	draftPassword string
	editingHost   string
	errText       string
	statusText    string
}

func (a *app) ensureCustomICEState() *customICEState {
	if a.customICE == nil {
		a.customICE = &customICEState{}
	}
	return a.customICE
}

func customICEModeToIndex(mode string) int {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case client.CustomICEModeCustomOnly:
		return 1
	case client.CustomICEModeMerge:
		return 2
	default:
		return 0
	}
}

func customICEModeFromIndex(idx int) string {
	if idx == 1 {
		return client.CustomICEModeCustomOnly
	}
	if idx == 2 {
		return client.CustomICEModeMerge
	}
	return client.CustomICEModeOff
}

func (s *customICEState) applyResponse(resp client.CustomICEResponse) {
	s.loaded = true
	s.mode = customICEModeToIndex(resp.Mode)
	s.savedMode = s.mode
	s.stunInput = strings.Join(resp.STUNURLs, ", ")
	s.nodes = make([]customICEDraftNode, 0, len(resp.TurnNodes))
	for _, n := range resp.TurnNodes {
		s.nodes = append(s.nodes, customICEDraftNode{
			Host:        n.Host,
			Label:       n.Label,
			URLs:        append([]string(nil), n.URLs...),
			MaxKbps:     n.MaxKbps,
			AuthType:    n.AuthType,
			HasSecret:   n.HasSecret,
			Username:    n.Username,
			HasPassword: n.HasPassword,
		})
	}
}

func (a *app) loadCustomICEAsync(force bool) {
	if a.user.ID == "" || a.guestMode || a.client == nil {
		return
	}
	st := a.ensureCustomICEState()
	if st.loading || (st.loaded && !force) {
		return
	}
	st.loading = true
	c := a.client
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		resp, err := c.GetCustomICE(ctx)
		if err != nil && sessionInvalid(err) {
			if refreshErr := a.refreshAccessToken(ctx); refreshErr == nil {
				resp, err = c.GetCustomICE(ctx)
			}
		}
		a.update(func() {
			cs := a.ensureCustomICEState()
			cs.loading = false
			if err != nil {
				var httpErr *client.HTTPError
				if errors.As(err, &httpErr) && httpErr.Status == http.StatusNotFound {
					cs.loaded = true
					return
				}
				return
			}
			cs.applyResponse(resp)
		})
	}()
}

func splitCommaEntries(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '\n' || r == ';'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func (s *customICEState) commitDraftNode() error {
	rawAddr := strings.TrimSpace(s.draftHost)
	if rawAddr == "" {
		return nil
	}
	entries := splitCommaEntries(rawAddr)
	if len(entries) == 0 {
		return nil
	}
	maxKbps := 0
	if rawMbps := strings.TrimSpace(s.draftMaxMbps); rawMbps != "" {
		mbps, err := strconv.Atoi(rawMbps)
		if err != nil || mbps < 0 || mbps > 1000 {
			return errors.New(tr("Bandwidth cap must be 0 or 1–1000 Mbps."))
		}
		maxKbps = mbps * 1000
	}
	authType := client.CustomTURNAuthSecret
	if s.draftAuthType == 1 {
		authType = client.CustomTURNAuthStatic
	}
	host := ""
	urls := make([]string, 0, len(entries))
	for _, e := range entries {
		lower := strings.ToLower(e)
		if strings.HasPrefix(lower, "turn:") || strings.HasPrefix(lower, "turns:") {
			urls = append(urls, e)
		} else if len(entries) == 1 {
			host = e
		} else {
			urls = append(urls, e)
		}
	}
	key := strings.ToLower(strings.TrimSpace(s.editingHost))
	if key == "" {
		if host != "" {
			key = strings.ToLower(strings.TrimSpace(strings.Split(host, ":")[0]))
		} else if len(urls) > 0 {
			key = strings.ToLower(strings.TrimSpace(urls[0]))
		}
	}

	var prev *customICEDraftNode
	prevIdx := -1
	for i := range s.nodes {
		if strings.EqualFold(s.nodes[i].Host, key) || (s.editingHost != "" && strings.EqualFold(s.nodes[i].Host, s.editingHost)) {
			prev = &s.nodes[i]
			prevIdx = i
			break
		}
	}

	node := customICEDraftNode{
		Host:       host,
		Label:      strings.TrimSpace(s.draftLabel),
		URLs:       urls,
		MaxKbps:    maxKbps,
		AuthType:   authType,
		AuthSecret: strings.TrimSpace(s.draftSecret),
		Username:   strings.TrimSpace(s.draftUsername),
		Password:   strings.TrimSpace(s.draftPassword),
	}
	if node.Host == "" && len(node.URLs) > 0 && prev != nil {
		node.Host = prev.Host
	}
	if node.Host == "" && len(node.URLs) > 0 {
		node.Host = node.URLs[0]
	}
	if authType == client.CustomTURNAuthSecret {
		if prev != nil && prev.HasSecret && node.AuthSecret == "" {
			node.HasSecret = true
		} else if len(node.AuthSecret) < 8 {
			return errors.New(tr("Shared secret must be at least 8 characters."))
		} else {
			node.HasSecret = true
		}
	} else {
		if node.Username == "" {
			return errors.New(tr("Static TURN username is required."))
		}
		if prev != nil && prev.HasPassword && prev.Username == node.Username && node.Password == "" {
			node.HasPassword = true
		} else if node.Password == "" {
			return errors.New(tr("Static TURN password is required."))
		} else {
			node.HasPassword = true
		}
	}

	if prevIdx >= 0 {
		s.nodes[prevIdx] = node
	} else {
		s.nodes = append(s.nodes, node)
	}
	s.clearDraft()
	return nil
}

func (s *customICEState) clearDraft() {
	s.draftHost, s.draftLabel, s.draftMaxMbps = "", "", ""
	s.draftSecret, s.draftUsername, s.draftPassword, s.editingHost = "", "", "", ""
}

func (s *customICEState) editNode(host string) {
	for _, n := range s.nodes {
		if strings.EqualFold(n.Host, host) {
			s.editingHost = n.Host
			if len(n.URLs) > 0 {
				s.draftHost = strings.Join(n.URLs, ", ")
			} else {
				s.draftHost = n.Host
			}
			s.draftLabel = n.Label
			if n.MaxKbps > 0 {
				s.draftMaxMbps = strconv.Itoa(n.MaxKbps / 1000)
			} else {
				s.draftMaxMbps = ""
			}
			if n.AuthType == client.CustomTURNAuthStatic {
				s.draftAuthType = 1
			} else {
				s.draftAuthType = 0
			}
			s.draftSecret = n.AuthSecret
			s.draftUsername = n.Username
			s.draftPassword = n.Password
			s.errText = ""
			return
		}
	}
}

func (s *customICEState) removeNode(host string) {
	kept := make([]customICEDraftNode, 0, len(s.nodes))
	for _, n := range s.nodes {
		if strings.EqualFold(n.Host, host) {
			continue
		}
		kept = append(kept, n)
	}
	s.nodes = kept
	if strings.EqualFold(s.editingHost, host) {
		s.clearDraft()
	}
}

func (s *customICEState) buildRequest() (client.CustomICERequest, error) {
	if s.mode > 0 {
		if err := s.commitDraftNode(); err != nil {
			return client.CustomICERequest{}, err
		}
	}
	req := client.CustomICERequest{
		Mode:      customICEModeFromIndex(s.mode),
		STUNURLs:  splitCommaEntries(s.stunInput),
		TurnNodes: make([]client.CustomTURNNodeInput, 0, len(s.nodes)),
	}
	for _, n := range s.nodes {
		in := client.CustomTURNNodeInput{
			Host:       n.Host,
			Label:      n.Label,
			URLs:       append([]string(nil), n.URLs...),
			MaxKbps:    n.MaxKbps,
			AuthType:   n.AuthType,
			AuthSecret: n.AuthSecret,
			Username:   n.Username,
			Password:   n.Password,
		}
		if len(in.URLs) > 0 {
			in.Host = ""
		}
		req.TurnNodes = append(req.TurnNodes, in)
	}
	return req, nil
}

func (a *app) saveCustomICE() {
	if a.user.ID == "" || a.guestMode || a.client == nil {
		return
	}
	st := a.ensureCustomICEState()
	if st.saving {
		return
	}
	req, err := st.buildRequest()
	if err != nil {
		st.errText = err.Error()
		st.statusText = ""
		return
	}
	st.saving = true
	st.errText = ""
	st.statusText = ""
	c := a.client
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		resp, saveErr := c.UpdateCustomICE(ctx, req)
		if saveErr != nil && sessionInvalid(saveErr) {
			if refreshErr := a.refreshAccessToken(ctx); refreshErr == nil {
				resp, saveErr = c.UpdateCustomICE(ctx, req)
			}
		}
		a.update(func() {
			cs := a.ensureCustomICEState()
			cs.saving = false
			if saveErr != nil {
				cs.errText = customICEErrorText(saveErr)
				return
			}
			cs.applyResponse(resp)
			cs.clearDraft()
			cs.statusText = tr("Saved and probing TURN nodes…")
			a.showToast(tr("Custom STUN/TURN saved"), badgeSuccess)
			a.refreshTURNNodesAsync(true)
		})
	}()
}

func (a *app) resetCustomICE() {
	if a.user.ID == "" || a.guestMode || a.client == nil {
		return
	}
	st := a.ensureCustomICEState()
	if st.saving {
		return
	}
	st.saving = true
	st.errText = ""
	st.statusText = ""
	c := a.client
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		resp, delErr := c.DeleteCustomICE(ctx)
		if delErr != nil && sessionInvalid(delErr) {
			if refreshErr := a.refreshAccessToken(ctx); refreshErr == nil {
				resp, delErr = c.DeleteCustomICE(ctx)
			}
		}
		a.update(func() {
			cs := a.ensureCustomICEState()
			cs.saving = false
			if delErr != nil {
				cs.errText = customICEErrorText(delErr)
				return
			}
			cs.applyResponse(resp)
			cs.clearDraft()
			cs.statusText = tr("Restored server default STUN/TURN.")
			a.showToast(tr("Custom STUN/TURN reset"), badgeNeutral)
			a.refreshTURNNodesAsync(true)
		})
	}()
}
