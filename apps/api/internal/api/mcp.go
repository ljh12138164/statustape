package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"statustape/internal/db"
)

const (
	mcpMaxBodyBytes = 16 * 1024
	mcpReadTimeout  = 2500 * time.Millisecond
)

var mcpSupportedProtocols = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func (s *Server) handleMCPServerCard(w http.ResponseWriter, r *http.Request) {
	origin := s.publicOrigin(r)
	w.Header().Set("Content-Type", "application/mcp-server-card+json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"$schema":     "https://static.modelcontextprotocol.io/schemas/v1/server-card.schema.json",
		"name":        "statustape/public-radar",
		"title":       "StatusTape",
		"version":     "1.0.0",
		"description": "Read-only real-time status, incident archive, and SLA/MTTR rankings for AI & developer infrastructure.",
		"websiteUrl":  origin + "/mcp-guide/",
		"remotes": []map[string]any{{
			"type":                      "streamable-http",
			"url":                       origin + "/mcp",
			"supportedProtocolVersions": mcpSupportedProtocols,
		}},
	})
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")

	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, mcpMaxBodyBytes+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "failed to read request body"},
		})
		return
	}
	if len(body) > mcpMaxBodyBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32600, Message: "request body exceeds 16 KiB limit"},
		})
		return
	}

	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil || req.JSONRPC != "2.0" || req.Method == "" {
		writeJSON(w, http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32600, Message: "invalid JSON-RPC 2.0 request"},
		})
		return
	}

	if (len(req.ID) == 0 || string(req.ID) == "null") && strings.HasPrefix(req.Method, "notifications/") {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	resp := s.dispatchMCP(r.Context(), req)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) dispatchMCP(ctx context.Context, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		proto := mcpSupportedProtocols[0]
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		for _, v := range mcpSupportedProtocols {
			if params.ProtocolVersion == v {
				proto = v
				break
			}
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": proto,
				"capabilities": map[string]any{
					"tools": map[string]any{"listChanged": false},
				},
				"serverInfo": map[string]any{
					"name":    "statustape/public-radar",
					"title":   "StatusTape",
					"version": "1.0.0",
				},
				"instructions": "Query real-time official service status, archived incidents, and 30/90/365-day SLA/MTTR rankings for AI and developer infrastructure.",
			},
		}

	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}

	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{"tools": mcpTools()},
		}

	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || params.Name == "" {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "invalid tools/call params"}}
		}
		return s.callMCPTool(ctx, req.ID, params.Name, params.Arguments)

	default:
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found"}}
	}
}

func mcpTools() []map[string]any {
	return []map[string]any{
		{
			"name":        "get_service_status",
			"description": "Check real-time official operational status, affected components, and active incidents for 26 tracked AI and developer infrastructure providers (openai, anthropic, gcp-gemini, cursor, xai, github, cloudflare, aws, stripe, supabase, render, vercel, etc.). Use to verify whether HTTP 529/503/522 errors are official outages. Returns overall_status, uptime_30d_pct, uptime_90d_pct, mttr_minutes_90d, and ISO timestamp. Read-only; does not check local network routing or API billing quotas.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"service_slug": map[string]any{"type": "string", "description": "Service slug such as openai, anthropic, gcp-gemini, cursor, xai, github, cloudflare, aws, stripe"},
				},
				"required": []string{"service_slug"},
			},
		},
		{
			"name":        "list_recent_incidents",
			"description": "List archived official outage and degradation incidents filtered by service_slug, category (ai|dev|cloud|collab), days (1-365), or min_impact (none|minor|major|critical). Returns incident id, service_slug, title, impact, status, duration_minutes, started_at, and canonical archive URL. Read-only; for developer free-tier quota cuts use FreeTape (free.ljhboard.cn).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"service_slug": map[string]any{"type": "string"},
					"category":     map[string]any{"type": "string", "enum": []string{"ai", "dev", "cloud", "collab"}},
					"days":         map[string]any{"type": "integer", "minimum": 1, "maximum": 365},
					"min_impact":   map[string]any{"type": "string", "enum": []string{"none", "minor", "major", "critical"}},
				},
			},
		},
		{
			"name":        "compare_sla_rankings",
			"description": "Compare 30/90/365-day uptime percentage (uptime_pct), outage count, total downtime_minutes, and median MTTR (mttr_minutes) across tracked AI and developer infrastructure providers. Read-only; does not compare API token pricing (use CloudTape at cloud.ljhboard.cn).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"category": map[string]any{"type": "string", "enum": []string{"ai", "dev", "cloud", "collab"}},
					"days":     map[string]any{"type": "integer", "enum": []int{30, 90, 365}},
				},
			},
		},
	}
}

func (s *Server) callMCPTool(ctx context.Context, id json.RawMessage, name string, rawArgs json.RawMessage) rpcResponse {
	select {
	case s.mcpGate <- struct{}{}:
		defer func() { <-s.mcpGate }()
	default:
		return rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: -32000, Message: "server busy; retry shortly"}}
	}

	readCtx, cancel := context.WithTimeout(ctx, mcpReadTimeout)
	defer cancel()

	var payload any
	switch name {
	case "get_service_status":
		var args struct {
			ServiceSlug string `json:"service_slug"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		slug := strings.ToLower(strings.TrimSpace(args.ServiceSlug))
		if slug == "" {
			return rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: -32602, Message: "service_slug is required"}}
		}
		det, err := s.store.GetServiceDetail(readCtx, slug, 30, 10)
		if errors.Is(err, db.ErrNotFound) {
			return rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: -32602, Message: fmt.Sprintf("unknown service_slug %q", slug)}}
		}
		if err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: -32000, Message: err.Error()}}
		}
		payload = det

	case "list_recent_incidents":
		var args struct {
			ServiceSlug string `json:"service_slug"`
			Category    string `json:"category"`
			Days        int    `json:"days"`
			MinImpact   string `json:"min_impact"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		if args.Days <= 0 {
			args.Days = 30
		}
		incs, err := s.store.ListIncidents(readCtx, db.IncidentFilter{
			Service:  strings.TrimSpace(args.ServiceSlug),
			Category: strings.TrimSpace(args.Category),
			Days:     args.Days,
			Limit:    30,
		})
		if err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: -32000, Message: err.Error()}}
		}
		payload = map[string]any{"count": len(incs), "incidents": incs}

	case "compare_sla_rankings":
		var args struct {
			Category string `json:"category"`
			Days     int    `json:"days"`
		}
		_ = json.Unmarshal(rawArgs, &args)
		if args.Days != 30 && args.Days != 90 && args.Days != 365 {
			args.Days = 90
		}
		rows, err := s.store.GetRankings(readCtx, args.Days, strings.TrimSpace(args.Category))
		if err != nil {
			return rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: -32000, Message: err.Error()}}
		}
		payload = map[string]any{"days": args.Days, "rankings": rows}

	default:
		return rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: -32601, Message: "unknown tool " + name}}
	}

	b, _ := json.Marshal(payload)
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result: map[string]any{
			"content":           []map[string]any{{"type": "text", "text": string(b)}},
			"structuredContent": payload,
		},
	}
}
