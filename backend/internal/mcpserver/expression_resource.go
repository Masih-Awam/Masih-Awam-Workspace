package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

func registerExpressionCatalogResource(s *mcp.Server) {
	s.AddResource(&mcp.Resource{
		URI:         "workspace://catalogs/expressions",
		Name:        "Studio Expression Catalog",
		Description: "Built-in expression functions (Text, Math, Date and Time, Conversion, Logic) and operators.",
		MIMEType:    "application/json",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return jsonResource(req.Params.URI, studio.ExpressionCatalog())
	})
}
