// Copyright (c) 2026 Forke Inc. (https://www.forke.space/)
// Source-Available License (Non-Commercial / Fair Source).
// Open for inspection, learning, and non-commercial development.
// Commercial use, hosting, or resale without authorization is strictly prohibited.

package mcp

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"

	"forkemail/internal/httpx"
)

//go:embed install.sh
var installScript string

//go:embed openapi.json
var openapiSpec string

//go:embed skill.md
var skillMarkdown string

//go:embed setup-prompt.md
var setupPromptMarkdown string

var toolLevel = map[string]string{
	"send_email":      "Asks you first with a live key; runs directly with a test key",
	"delete_template": "Asks you first",
	"create_api_key":  "Asks you first",
	"send_broadcast":  "Asks you first (can't be undone)",
	"call_api":        "Depends on the endpoint (see Safety model)",
}

func toolsMarkdown() string {
	var b strings.Builder
	b.WriteString("| Tool | What it does | Level |\n| --- | --- | --- |\n")
	for _, t := range tools {
		level := toolLevel[t.Name]
		if level == "" {
			level = "Runs directly"
		}
		b.WriteString("| `" + t.Name + "` | " + strings.ReplaceAll(t.Description, "|", "/") + " | " + level + " |\n")
	}
	return b.String()
}

func (h *Handler) baseURL() string {
	if base := strings.TrimRight(h.BaseURL, "/"); base != "" {
		return base
	}
	return "https://mail.forke.space"
}

func (h *Handler) LLMs(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("Link", `</llms-full.txt>; rel="llms-full-txt", </openapi.json>; rel="service-desc", </skill.md>; rel="describedby"`)
	_, _ = w.Write([]byte(Guide))
}

func (h *Handler) Robots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(`User-agent: *
Allow: /$
Allow: /login/
Allow: /pricing/
Allow: /api/public/pricing$
Allow: /_next/static/
Allow: /forke-mark.png
Allow: /cookie-preferences.js
Allow: /cookie-preferences.css
Allow: /sitemap.xml
Allow: /llms.txt
Allow: /llms-full.txt
Allow: /openapi.json
Allow: /skill.md
Allow: /setup-prompt.md
Allow: /install.sh
Allow: /.well-known/mcp.json
Allow: /.well-known/mcp/server-card.json
Allow: /.well-known/api-catalog
Allow: /.well-known/agent-skills/index.json
Disallow: /

Sitemap: ` + h.baseURL() + `/sitemap.xml
`))
}

func (h *Handler) Sitemap(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>` + h.baseURL() + `/pricing/</loc></url>
</urlset>
`))
}

func (h *Handler) serverCardMetadata() map[string]any {
	base := h.baseURL()
	return map[string]any{
		"name":          "space.forke/mail",
		"title":         "Forke Mail",
		"version":       serverVersion,
		"description":   "Send transactional email and broadcasts, manage domains, templates, contacts and workflows. Risky actions ask the user first.",
		"websiteUrl":    DocsURL,
		"documentation": base + "/llms.txt",
		"remotes":       []map[string]any{{"type": "streamable-http", "url": base + "/mcp"}},
		"authentication": map[string]any{
			"type":     "oauth2",
			"metadata": base + "/.well-known/oauth-protected-resource",
		},
		"tools": toolNames(),
	}
}

func (h *Handler) ServerCard(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	httpx.JSON(w, http.StatusOK, h.serverCardMetadata())
}

func (h *Handler) MCPServerCard(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	card := h.serverCardMetadata()
	card["serverInfo"] = map[string]any{"name": "Forke Mail", "version": serverVersion}
	card["url"] = h.baseURL() + "/mcp"
	card["transport"] = "http"
	card["capabilities"] = map[string]any{"tools": true, "prompts": true}
	httpx.JSON(w, http.StatusOK, card)
}

func (h *Handler) OpenAPI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	body := strings.ReplaceAll(openapiSpec, `"https://mail.forke.space"`, `"`+h.baseURL()+`"`)
	_, _ = w.Write([]byte(body))
}

func (h *Handler) APICatalog(w http.ResponseWriter, _ *http.Request) {
	base := h.baseURL()
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "application/linkset+json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"linkset": []map[string]any{
			{
				"anchor": base + "/api",
				"service-desc": []map[string]string{
					{"href": base + "/openapi.json", "type": "application/vnd.oai.openapi+json"},
				},
				"service-doc": []map[string]string{
					{"href": "https://www.forke.space/docs/forke-mail-api", "type": "text/html"},
				},
				"status": []map[string]string{
					{"href": "https://status.forke.space/status.json", "type": "application/json"},
				},
			},
		},
	})
}

func (h *Handler) Skill(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(skillMarkdown))
}

func (h *Handler) SetupPrompt(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(setupPromptMarkdown))
}

func (h *Handler) AgentSkillsIndex(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	sum := sha256.Sum256([]byte(skillMarkdown))
	httpx.JSON(w, http.StatusOK, map[string]any{
		"$schema": "https://schemas.agentskills.io/discovery/0.2.0/schema.json",
		"skills": []map[string]any{
			{
				"name":        "forke-mail",
				"type":        "skill-md",
				"description": "Integrate and operate Forke Mail for transactional email, templates, broadcasts, webhooks, domains, CLI, and MCP.",
				"url":         h.baseURL() + "/skill.md",
				"digest":      "sha256:" + hex.EncodeToString(sum[:]),
			},
		},
	})
}

func toolNames() []string {
	out := make([]string, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.Name)
	}
	return out
}

const DocsURL = "https://www.forke.space/docs/forke-mail"

func (h *Handler) AgentsDocs(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, DocsURL, http.StatusMovedPermanently)
}

func (h *Handler) Install(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(installScript))
}
