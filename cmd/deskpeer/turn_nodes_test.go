package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"syngnat.top/deskpeer/internal/client"
)

func TestLocalPrefsPersistsPreferredTURNNode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ui-prefs.json")
	prefs := defaultLocalUIPrefs()
	prefs.PreferredTURNNode = " 129.204.155.85 "
	if err := saveLocalPrefsToPath(path, prefs); err != nil {
		t.Fatal(err)
	}
	loaded := loadLocalPrefsFromPath(path)
	if loaded.PreferredTURNNode != "129.204.155.85" {
		t.Fatalf("PreferredTURNNode = %q, want 129.204.155.85", loaded.PreferredTURNNode)
	}

	prefs.PreferredTURNNode = "invalid host/path"
	if err := saveLocalPrefsToPath(path, prefs); err != nil {
		t.Fatal(err)
	}
	loaded = loadLocalPrefsFromPath(path)
	if loaded.PreferredTURNNode != "" {
		t.Fatalf("invalid PreferredTURNNode = %q, want empty (auto)", loaded.PreferredTURNNode)
	}
}

func TestAppResolveTURNForSessionAutoAndManual(t *testing.T) {
	a := &app{localPrefs: defaultLocalUIPrefs()}
	creds := client.ICECredentials{
		URLs: []string{
			"stun:43.139.148.5:3478",
			"turn:43.139.148.5:3478?transport=udp",
			"turn:129.204.155.85:3478?transport=udp",
		},
		TurnNodes: []client.TURNNode{
			{Host: "43.139.148.5", Label: "广州 1", URLs: []string{"turn:43.139.148.5:3478?transport=udp"}},
			{Host: "129.204.155.85", Label: "广州 MH", URLs: []string{"turn:129.204.155.85:3478?transport=udp"}},
		},
	}
	a.storeTURNProbes(creds.TurnNodes, []client.TURNProbeResult{
		{Host: "43.139.148.5", Reachable: true, RTT: 42 * time.Millisecond, Transport: "udp"},
		{Host: "129.204.155.85", Reachable: true, RTT: 8 * time.Millisecond, Transport: "udp"},
	})

	// Auto mode picks the faster cached probe.
	gotCreds, chosen := a.resolveTURNForSession(context.Background(), creds, true)
	if chosen != "129.204.155.85" {
		t.Fatalf("auto chosen = %q, want 129.204.155.85", chosen)
	}
	for _, u := range gotCreds.URLs {
		if strings.Contains(u, "turn:43.139.148.5") {
			t.Fatalf("unexpected non-selected TURN url %q in %v", u, gotCreds.URLs)
		}
	}

	// Manual mode overrides auto choice.
	a.localPrefs.PreferredTURNNode = "43.139.148.5"
	gotCreds, chosen = a.resolveTURNForSession(context.Background(), creds, true)
	if chosen != "43.139.148.5" {
		t.Fatalf("manual chosen = %q, want 43.139.148.5", chosen)
	}
	for _, u := range gotCreds.URLs {
		if strings.Contains(u, "turn:129.204.155.85") {
			t.Fatalf("unexpected non-selected TURN url %q in %v", u, gotCreds.URLs)
		}
	}

	// P2P mode leaves credentials untouched and returns empty chosen host.
	p2pCreds, chosen := a.resolveTURNForSession(context.Background(), creds, false)
	if chosen != "" || len(p2pCreds.URLs) != len(creds.URLs) {
		t.Fatalf("p2p chosen=%q urls=%v", chosen, p2pCreds.URLs)
	}
}

func TestBuildBridgeTURNNodesAndLabelFormatting(t *testing.T) {
	prevLocale := appLocale
	appLocale = func() string { return "zh-Hans" }
	t.Cleanup(func() { appLocale = prevLocale })

	a := &app{localPrefs: defaultLocalUIPrefs()}
	a.localPrefs.PreferredTURNNode = "129.204.155.85"
	a.turnActiveHost = "129.204.155.85"
	nodes := []client.TURNNode{
		{Host: "43.139.148.5", Label: "广州 1", URLs: []string{"turn:43.139.148.5:3478?transport=udp"}},
		{Host: "129.204.155.85", Label: "广州 MH", URLs: []string{"turn:129.204.155.85:3478?transport=udp"}},
	}
	a.storeTURNProbes(nodes, []client.TURNProbeResult{
		{Host: "43.139.148.5", Reachable: false, Err: "timeout"},
		{Host: "129.204.155.85", Reachable: true, RTT: 9 * time.Millisecond, Transport: "udp"},
	})

	pref, items, activeLbl, probing := a.buildBridgeTURNNodes()
	if pref != "129.204.155.85" || activeLbl != "广州 MH" || probing {
		t.Fatalf("pref=%q activeLbl=%q probing=%v", pref, activeLbl, probing)
	}
	if len(items) != 2 {
		t.Fatalf("items len = %d, want 2", len(items))
	}
	if items[0].Selected || items[0].Reachable || !items[0].Probed {
		t.Fatalf("item[0] = %+v", items[0])
	}
	if !items[1].Selected || !items[1].Active || !items[1].Reachable || items[1].RTTMs != 9 {
		t.Fatalf("item[1] = %+v", items[1])
	}

	if got := formatTURNNodeChoiceLabel(turnNodeChoice{Host: "43.139.148.5", Label: "广州 1", Probed: true, Reachable: false}); !strings.Contains(got, "广州 1") {
		t.Fatalf("unavailable label = %q", got)
	}
	if got := formatTURNNodeChoiceLabel(turnNodeChoice{Host: "129.204.155.85", Label: "广州 MH", Probed: true, Reachable: true, RTTMs: 9}); got != "广州 MH (9 ms)" {
		t.Fatalf("reachable label = %q", got)
	}
}

func TestSessionBitrateRangeAndPresetsFollowTURNNodeBandwidth(t *testing.T) {
	cases := []struct {
		name         string
		relayCapKbps int
		wantMin      int
		wantMax      int
		wantAuto     int
		wantPresets  []int
		wantLabel    string
	}{
		{
			name:         "3M TURN node",
			relayCapKbps: 2400,
			wantMin:      1,
			wantMax:      2,
			wantAuto:     2,
			wantPresets:  []int{1, 2},
			wantLabel:    "TURN ≤ 2.4 Mbps",
		},
		{
			name:         "4M TURN node",
			relayCapKbps: 3200,
			wantMin:      1,
			wantMax:      2,
			wantAuto:     2,
			wantPresets:  []int{1, 2},
			wantLabel:    "TURN ≤ 3.2 Mbps",
		},
		{
			name:         "5M TURN node (4 Mbps cap)",
			relayCapKbps: 4000,
			wantMin:      1,
			wantMax:      3,
			wantAuto:     3,
			wantPresets:  []int{1, 2, 3},
			wantLabel:    "TURN ≤ 4 Mbps",
		},
		{
			name:         "7.5M TURN node (6 Mbps cap)",
			relayCapKbps: 6000,
			wantMin:      4,
			wantMax:      5,
			wantAuto:     5,
			wantPresets:  []int{4, 5},
			wantLabel:    "TURN ≤ 6 Mbps",
		},
		{
			name:         "20M TURN node",
			relayCapKbps: 16000,
			wantMin:      4,
			wantMax:      16,
			wantAuto:     14,
			wantPresets:  []int{4, 8, 16},
			wantLabel:    "TURN ≤ 16 Mbps",
		},
		{
			name:         "200M TURN node",
			relayCapKbps: 160000,
			wantMin:      4,
			wantMax:      100,
			wantAuto:     24,
			wantPresets:  []int{8, 24, 50, 100},
			wantLabel:    "TURN ≤ 100 Mbps",
		},
		{
			name:         "1G TURN node",
			relayCapKbps: 800000,
			wantMin:      4,
			wantMax:      100,
			wantAuto:     24,
			wantPresets:  []int{8, 24, 50, 100},
			wantLabel:    "TURN ≤ 100 Mbps",
		},
		{
			name:         "P2P unlimited",
			relayCapKbps: 0,
			wantMin:      4,
			wantMax:      100,
			wantAuto:     24,
			wantPresets:  []int{8, 24, 50, 100},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotMin, gotMax, gotAuto := sessionBitrateRange(tc.relayCapKbps, 100, 24)
			if gotMin != tc.wantMin || gotMax != tc.wantMax || gotAuto != tc.wantAuto {
				t.Fatalf("range = (%d, %d, %d), want (%d, %d, %d)", gotMin, gotMax, gotAuto, tc.wantMin, tc.wantMax, tc.wantAuto)
			}
			presets := bitratePresetSteps(gotMin, gotMax)
			if len(presets) != len(tc.wantPresets) {
				t.Fatalf("presets = %v, want %v", presets, tc.wantPresets)
			}
			for i := range presets {
				if presets[i] != tc.wantPresets[i] {
					t.Fatalf("presets = %v, want %v", presets, tc.wantPresets)
				}
			}
			if tc.wantLabel != "" {
				if got := formatTURNBitrateCapLabel(tc.relayCapKbps, gotMax); got != tc.wantLabel {
					t.Fatalf("label = %q, want %q", got, tc.wantLabel)
				}
			}
		})
	}
}

func TestControllerSessionTURNBitratePreservesP2PPrefAndUnlocksHighBW(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	a := newSettingsTestApp(appearanceDark)
	a.quitting.Store(true)
	a.accountPrefs.BitrateCapMbps = 50
	a.turnNodes = []client.TURNNode{
		{Host: "129.204.155.85", Label: "广州 MH (3M)", MaxKbps: 2400},
		{Host: "43.139.148.5", Label: "广州 1 (4M)", MaxKbps: 3200},
		{Host: "10.0.0.200", Label: "广州 200M", MaxKbps: 160000},
	}

	// On 3M TURN node: slider is 1..2 Mbps, defaults to Auto (2 Mbps), Sharp Text disabled,
	// and changing manual bitrate to 1M does NOT overwrite saved P2P 50M preference.
	cs3M := &controllerSession{app: a, forceRelay: true, turnHost: "129.204.155.85"}
	cur, minV, maxV, _, isAuto, label := cs3M.bitrateDisplaySnapshot()
	if cur != 2 || minV != 1 || maxV != 2 || !isAuto || label != "TURN ≤ 2.4 Mbps" {
		t.Fatalf("3M snapshot = (cur=%d min=%d max=%d auto=%v label=%q)", cur, minV, maxV, isAuto, label)
	}
	if !cs3M.sharpTextDisabledForRelay() {
		t.Fatalf("expected Sharp Text disabled on 3M TURN")
	}
	if got := cs3M.effectiveSessionMaxBitrateKbps(); got != 0 {
		t.Fatalf("3M auto effective kbps = %d, want 0", got)
	}
	cs3M.applyBitrateCapMbps(1)
	if a.accountPrefs.BitrateCapMbps != 50 {
		t.Fatalf("saved P2P BitrateCapMbps clobbered to %d, want 50", a.accountPrefs.BitrateCapMbps)
	}
	if got := cs3M.effectiveSessionMaxBitrateKbps(); got != 1000 {
		t.Fatalf("3M manual 1M effective kbps = %d, want 1000", got)
	}
	cur, _, _, _, isAuto, _ = cs3M.bitrateDisplaySnapshot()
	if cur != 1 || isAuto {
		t.Fatalf("3M manual snapshot = (cur=%d auto=%v), want (1, false)", cur, isAuto)
	}

	// On 200M TURN node: slider unlocks 4..100 Mbps, Sharp Text enabled, saved 50M applies.
	cs200M := &controllerSession{app: a, forceRelay: true, turnHost: "10.0.0.200"}
	cur, minV, maxV, _, isAuto, label = cs200M.bitrateDisplaySnapshot()
	if cur != 50 || minV != 4 || maxV != 100 || isAuto || label != "TURN ≤ 100 Mbps" {
		t.Fatalf("200M snapshot = (cur=%d min=%d max=%d auto=%v label=%q)", cur, minV, maxV, isAuto, label)
	}
	if cs200M.sharpTextDisabledForRelay() {
		t.Fatalf("expected Sharp Text enabled on 200M TURN")
	}
	if got := cs200M.effectiveSessionMaxBitrateKbps(); got != 50000 {
		t.Fatalf("200M effective kbps = %d, want 50000", got)
	}
	cs200M.applyBitrateCapMbps(100)
	if got := cs200M.effectiveSessionMaxBitrateKbps(); got != 100000 {
		t.Fatalf("200M manual 100M effective kbps = %d, want 100000", got)
	}
}

func TestTURNUncappedCustomNodeUnlocksBitrateAndSharpText(t *testing.T) {
	setupSettingsTestLocale(t, "en")
	isolateThemeHooksForTest(t)

	a := newSettingsTestApp(appearanceDark)
	a.quitting.Store(true)
	a.accountPrefs.BitrateCapMbps = 60
	a.turnNodes = []client.TURNNode{
		{Host: "43.139.148.5", Label: "Official 4M", Custom: false, MaxKbps: 3200},
		{Host: "203.0.113.10", Label: "My Uncapped TURN", Custom: true, MaxKbps: 0},
	}

	// Uncapped custom TURN node (Custom: true, MaxKbps: 0): unlocks 4..100 Mbps slider and SharpText444.
	csCustom := &controllerSession{app: a, forceRelay: true, turnHost: "203.0.113.10"}
	if capKbps := csCustom.activeTURNBitrateCapKbps(); capKbps != client.DefaultUncappedCustomTURNMaxKbps {
		t.Fatalf("uncapped custom TURN capKbps = %d, want %d", capKbps, client.DefaultUncappedCustomTURNMaxKbps)
	}
	cur, minV, maxV, _, isAuto, label := csCustom.bitrateDisplaySnapshot()
	if cur != 60 || minV != 4 || maxV != 100 || isAuto || label != "TURN ≤ 100 Mbps" {
		t.Fatalf("uncapped custom TURN snapshot = (cur=%d min=%d max=%d auto=%v label=%q), want (60, 4, 100, false, TURN ≤ 100 Mbps)", cur, minV, maxV, isAuto, label)
	}
	if csCustom.sharpTextDisabledForRelay() {
		t.Fatal("expected SharpText444 enabled on uncapped custom TURN node")
	}
	csCustom.applyBitrateCapMbps(100)
	if got := csCustom.effectiveSessionMaxBitrateKbps(); got != 100000 {
		t.Fatalf("uncapped custom TURN 100M effective kbps = %d, want 100000", got)
	}

	// 4M official node (Custom: false, MaxKbps: 3200): slider stays capped at 1..2 Mbps
	// (85% video payload ceiling = 2.72 Mbps) so users cannot pick 3M video-only and exceed
	// the 3.2M coturn policer; SharpText444 remains disabled.
	csOfficial := &controllerSession{app: a, forceRelay: true, turnHost: "43.139.148.5"}
	cur, minV, maxV, _, isAuto, label = csOfficial.bitrateDisplaySnapshot()
	if cur != 2 || minV != 1 || maxV != 2 || !isAuto || label != "TURN ≤ 3.2 Mbps" {
		t.Fatalf("4M official TURN snapshot = (cur=%d min=%d max=%d auto=%v label=%q), want (2, 1, 2, true, TURN ≤ 3.2 Mbps)", cur, minV, maxV, isAuto, label)
	}
	csOfficial.applyBitrateCapMbps(3)
	if got := csOfficial.effectiveSessionMaxBitrateKbps(); got != 2000 {
		t.Fatalf("4M official TURN clamped manual bitrate = %d kbps, want 2000", got)
	}
	if !csOfficial.sharpTextDisabledForRelay() {
		t.Fatal("expected SharpText444 disabled on 4M official TURN node")
	}
}
