// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package mcp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDiscoveryEndpoints(t *testing.T) {
	h := &Handler{BaseURL: "https://mail.forke.space"}

	cases := []struct {
		name        string
		fn          http.HandlerFunc
		wantType    string
		wantContain string
	}{
		{"openapi", h.OpenAPI, "application/json", `"openapi": "3.1.0"`},
		{"api-catalog", h.APICatalog, "application/linkset+json", `"https://mail.forke.space/openapi.json"`},
		{"skill", h.Skill, "text/markdown", "name: forke-mail"},
		{"setup-prompt", h.SetupPrompt, "text/markdown", "FORKE_MAIL_API_KEY"},
		{"agent-skills", h.AgentSkillsIndex, "application/json", "schemas.agentskills.io/discovery/0.2.0/schema.json"},
		{"server-card", h.MCPServerCard, "application/json", `"transport":"http"`},
		{"mcp-json", h.ServerCard, "application/json", `"streamable-http"`},
		{"robots", h.Robots, "text/plain", "/.well-known/agent-skills/index.json"},
		{"llms", h.LLMs, "text/plain", "https://mail.forke.space/openapi.json"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tc.fn(w, httptest.NewRequest(http.MethodGet, "/", nil))
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
			}
			if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, tc.wantType) {
				t.Fatalf("content-type = %q, want %q", ct, tc.wantType)
			}
			if !strings.Contains(w.Body.String(), tc.wantContain) {
				t.Fatalf("body missing %q", tc.wantContain)
			}
		})
	}

	openW := httptest.NewRecorder()
	(&Handler{BaseURL: "http://127.0.0.1:8080"}).OpenAPI(openW, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	var spec map[string]any
	if err := json.Unmarshal(openW.Body.Bytes(), &spec); err != nil {
		t.Fatalf("unmarshal openapi: %v", err)
	}
	servers := spec["servers"].([]any)
	if servers[0].(map[string]any)["url"] != "http://127.0.0.1:8080" {
		t.Fatalf("unexpected server url: %v", servers)
	}

	skillW := httptest.NewRecorder()
	h.Skill(skillW, httptest.NewRequest(http.MethodGet, "/skill.md", nil))
	sum := sha256.Sum256(skillW.Body.Bytes())
	wantDigest := "sha256:" + hex.EncodeToString(sum[:])

	idxW := httptest.NewRecorder()
	h.AgentSkillsIndex(idxW, httptest.NewRequest(http.MethodGet, "/.well-known/agent-skills/index.json", nil))
	var idx struct {
		Skills []struct {
			URL    string `json:"url"`
			Digest string `json:"digest"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(idxW.Body.Bytes(), &idx); err != nil {
		t.Fatalf("unmarshal agent skills index: %v", err)
	}
	if len(idx.Skills) != 1 || idx.Skills[0].URL != "https://mail.forke.space/skill.md" || idx.Skills[0].Digest != wantDigest {
		t.Fatalf("unexpected agent skills index: %+v (want digest %s)", idx, wantDigest)
	}
}
