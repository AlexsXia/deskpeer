package main

import (
	"testing"

	"syngnat.top/deskpeer/internal/client"
)

func TestCustomICEStateAutoCommitsDraftAndPreservesSecretOnEdit(t *testing.T) {
	st := &customICEState{
		mode:         1, // custom_only
		stunInput:    "203.0.113.10:3478",
		draftHost:    "203.0.113.10:3478",
		draftLabel:   "HK 200M",
		draftMaxMbps: "160",
		draftSecret:  "my-super-secret-key",
	}
	req, err := st.buildRequest()
	if err != nil {
		t.Fatalf("buildRequest failed: %v", err)
	}
	if req.Mode != client.CustomICEModeCustomOnly || len(req.STUNURLs) != 1 || len(req.TurnNodes) != 1 {
		t.Fatalf("unexpected request: %+v", req)
	}
	if req.TurnNodes[0].MaxKbps != 160000 || req.TurnNodes[0].AuthSecret != "my-super-secret-key" {
		t.Fatalf("unexpected node: %+v", req.TurnNodes[0])
	}

	// Simulate masked server response, then edit label without re-entering secret.
	st.applyResponse(client.CustomICEResponse{
		Mode:     client.CustomICEModeMerge,
		STUNURLs: []string{"stun:203.0.113.10:3478"},
		TurnNodes: []client.CustomTURNNodeView{{
			Host:      "203.0.113.10",
			Label:     "HK 200M",
			URLs:      []string{"turn:203.0.113.10:3478?transport=udp"},
			MaxKbps:   160000,
			AuthType:  client.CustomTURNAuthSecret,
			HasSecret: true,
		}},
	})
	st.editNode("203.0.113.10")
	st.draftLabel = "HK 200M Updated"
	req2, err := st.buildRequest()
	if err != nil {
		t.Fatalf("edit without re-entering secret should succeed: %v", err)
	}
	if req2.Mode != client.CustomICEModeMerge || len(req2.TurnNodes) != 1 || req2.TurnNodes[0].Label != "HK 200M Updated" || req2.TurnNodes[0].AuthSecret != "" {
		t.Fatalf("unexpected edit request: %+v", req2)
	}
}
