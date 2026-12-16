package mcpserver

import (
	"context"
	_ "embed"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// FiscalNoteUIURI is the SEP-1865 MCP App resource URI for the interactive
	// Foresight Fiscal Note card. The preview tools point _meta.ui.resourceUri
	// at it so MCP Apps hosts (Claude.ai and other SEP-1865 hosts) can render
	// the card inline beside the tool result.
	FiscalNoteUIURI = "ui://foresight/fiscal-note.html"
	// MCPAppMIMEType is the MCP Apps HTML profile MIME type (SEP-1865).
	MCPAppMIMEType = "text/html;profile=mcp-app"
)

// fiscalNoteHTML is the self-contained card: one HTML file with inline CSS
// and JS, no CDN, no web fonts and no external requests, so it renders inside
// a strict CSP sandboxed iframe.
//
//go:embed ui/fiscal_note.html
var fiscalNoteHTML string

// fiscalNoteToolMeta is the _meta block on preview tools that tells an MCP
// Apps host which UI resource to load for the tool's result. Both the nested
// SEP-1865 shape ("ui".resourceUri) and the flat key are included so hosts on
// either draft pick it up.
func fiscalNoteToolMeta() mcp.Meta {
	return mcp.Meta{
		"ui": map[string]any{
			"resourceUri": FiscalNoteUIURI,
		},
		"ui/resourceUri": FiscalNoteUIURI,
	}
}

// registerFiscalNoteUI registers the embedded Fiscal Note card resource on
// srv. It is called in both hosted public HTTP mode and local stdio mode.
func registerFiscalNoteUI(srv *mcp.Server) {
	srv.AddResource(&mcp.Resource{
		URI:         FiscalNoteUIURI,
		Name:        "Foresight Fiscal Note Card",
		Description: "Interactive Foresight fiscal note card with red flags, before/after diff viewer, balance changes, and proposal switcher.",
		MIMEType:    MCPAppMIMEType,
		Meta: mcp.Meta{
			"ui": map[string]any{
				"prefersBorder": true,
			},
		},
	}, func(_ context.Context, _ *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      FiscalNoteUIURI,
				MIMEType: MCPAppMIMEType,
				Text:     fiscalNoteHTML,
				Meta: mcp.Meta{
					"ui": map[string]any{
						"prefersBorder": true,
						"csp": map[string]any{
							"connectDomains":  []string{},
							"resourceDomains": []string{},
						},
					},
				},
			}},
		}, nil
	})
}
