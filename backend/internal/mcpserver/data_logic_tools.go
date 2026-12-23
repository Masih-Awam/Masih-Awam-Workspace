package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

type upsertEntityMCPInput struct {
	ProjectID       string           `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64           `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ID              string           `json:"id,omitempty" jsonschema:"Entity ID (omit to generate; provide existing ID to update)"`
	Name            string           `json:"name" jsonschema:"Table/entity name"`
	Schema          string           `json:"schema,omitempty" jsonschema:"Optional PostgreSQL schema (default public)"`
	FolderID        string           `json:"folderId,omitempty" jsonschema:"Optional repository folder ID"`
	IsStatic        bool             `json:"isStatic,omitempty" jsonschema:"True for static/enum tables"`
	Access          string           `json:"access,omitempty" jsonschema:"read-only or read-write"`
	DeleteMode      string           `json:"deleteMode,omitempty" jsonschema:"hard or soft"`
	TrackTimes      bool             `json:"trackTimes,omitempty" jsonschema:"Track CreatedAt and UpdatedAt"`
	Attributes      []map[string]any `json:"attributes" jsonschema:"Entity columns/attributes"`
	Records         []map[string]any `json:"records,omitempty" jsonschema:"Static enum records"`
	SampleRecords   []map[string]any `json:"sampleRecords,omitempty" jsonschema:"Sample preview rows"`
}

type upsertStructureMCPInput struct {
	ProjectID       string           `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64           `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ID              string           `json:"id,omitempty" jsonschema:"Structure ID (omit to generate; provide existing ID to update)"`
	Name            string           `json:"name" jsonschema:"Structure DTO name"`
	Layer           string           `json:"layer,omitempty" jsonschema:"Structure layer: data, logic, or repository"`
	FolderID        string           `json:"folderId,omitempty" jsonschema:"Optional folder ID"`
	Attributes      []map[string]any `json:"attributes" jsonschema:"Structure fields (id, name, dataType, refEntityId, refStructureId, item)"`
}

type upsertVariableMCPInput struct {
	ProjectID        string         `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion  *int64         `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ID               string         `json:"id,omitempty" jsonschema:"Variable ID (omit to generate; provide existing ID to update)"`
	Kind             string         `json:"kind" jsonschema:"Variable kind: siteProperty, serverVariable, clientVariable, or sessionVariable"`
	Name             string         `json:"name" jsonschema:"Variable name (valid identifier: ^[A-Za-z][A-Za-z0-9_]*$)"`
	FolderID         string         `json:"folderId,omitempty" jsonschema:"Optional folder ID"`
	DataType         string         `json:"dataType" jsonschema:"Primitive type (text, integer, boolean, etc.), structure (with refStructureId -> layer: 'data'), or list (with item)."`
	Item             map[string]any `json:"item,omitempty" jsonschema:"Required when dataType is list: {dataType: 'text' | 'structure', refStructureId: '<data-structure-id>'}"`
	RefEntityID      string         `json:"refEntityId,omitempty" jsonschema:"Referenced entity ID"`
	RefStructureID   string         `json:"refStructureId,omitempty" jsonschema:"Referenced logic structure ID"`
	RefEnvironmentID string         `json:"refEnvironmentId,omitempty" jsonschema:"Referenced environment variable ID"`
	Value            string         `json:"value,omitempty" jsonschema:"Default/initial JSON value (object for structure, array for list)"`
	Visibility       string         `json:"visibility,omitempty" jsonschema:"Optional env visibility"`
}

type upsertFlowMCPInput struct {
	ProjectID       string                 `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64                 `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ID              string                 `json:"id,omitempty" jsonschema:"Flow ID (omit to generate; provide existing ID to update)"`
	Kind            string                 `json:"kind" jsonschema:"Flow kind: serverAction, repositoryAction, clientAction, workflow, or externalService"`
	Name            string                 `json:"name" jsonschema:"Action/workflow name"`
	OwnerID         string                 `json:"ownerId,omitempty" jsonschema:"Optional owner screen/block ID for clientAction"`
	FolderID        string                 `json:"folderId,omitempty" jsonschema:"Optional folder ID"`
	Inputs          []map[string]any       `json:"inputs,omitempty" jsonschema:"Input parameters"`
	Outputs         []map[string]any       `json:"outputs,omitempty" jsonschema:"Output parameters"`
	Locals          []map[string]any       `json:"locals,omitempty" jsonschema:"Local variables"`
	Nodes           []studio.FlowNodeInput `json:"nodes" jsonschema:"Flow nodes (missing x/y auto-laid out via DAG)"`
	Edges           []studio.FlowEdgeInput `json:"edges" jsonschema:"Directed edges connecting flow nodes"`
}

type mutateFlowMCPInput struct {
	ProjectID       string                `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64                `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	FlowID          string                `json:"flowId" jsonschema:"Target flow element ID"`
	Action          string                `json:"action" jsonschema:"Mutation action: insert_node, patch_node, move_node, remove_node, connect_edge, disconnect_edge, or auto_layout"`
	Node            *studio.FlowNodeInput `json:"node,omitempty" jsonschema:"Node definition (insert_node) or patch fields (patch_node)"`
	NodeID          string                `json:"nodeId,omitempty" jsonschema:"Target node ID (patch_node, move_node, remove_node)"`
	Name            *string               `json:"name,omitempty" jsonschema:"Updated node name (patch_node)"`
	Props           map[string]string     `json:"props,omitempty" jsonschema:"Node props to merge (patch_node)"`
	X               *float64              `json:"x,omitempty" jsonschema:"X coordinate (move_node, insert_node, patch_node)"`
	Y               *float64              `json:"y,omitempty" jsonschema:"Y coordinate (move_node, insert_node, patch_node)"`
	Reconnect       bool                  `json:"reconnect,omitempty" jsonschema:"When true on remove_node, stitch single incoming edge to single outgoing target"`
	Edge            *studio.FlowEdgeInput `json:"edge,omitempty" jsonschema:"Edge definition (connect_edge, disconnect_edge)"`
	EdgeID          string                `json:"edgeId,omitempty" jsonschema:"Edge ID (connect_edge, disconnect_edge)"`
	From            string                `json:"from,omitempty" jsonschema:"Source node ID (connect_edge, disconnect_edge)"`
	Port            string                `json:"port,omitempty" jsonschema:"Source outgoing port (connect_edge, disconnect_edge)"`
	To              string                `json:"to,omitempty" jsonschema:"Target node ID (connect_edge, disconnect_edge)"`
	AfterID         string                `json:"afterId,omitempty" jsonschema:"Optional node ID to splice the inserted node after (insert_node)"`
	AfterPort       string                `json:"afterPort,omitempty" jsonschema:"Optional outgoing port on afterId (insert_node)"`
}

type upsertTimerMCPInput struct {
	ProjectID       string `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64 `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ID              string `json:"id,omitempty" jsonschema:"Timer ID (omit to generate; provide existing ID to update)"`
	Name            string `json:"name" jsonschema:"Timer display name"`
	FolderID        string `json:"folderId,omitempty" jsonschema:"Optional folder ID"`
	ActionID        string `json:"actionId,omitempty" jsonschema:"Target serverAction ID to execute"`
	Schedule        string `json:"schedule,omitempty" jsonschema:"Schedule mode: whenPublished, daily, or cron (default daily)"`
	Time            string `json:"time,omitempty" jsonschema:"Daily execution time (e.g. 02:00)"`
	Cron            string `json:"cron,omitempty" jsonschema:"Cron expression when schedule=cron"`
	TimeoutMinutes  *int   `json:"timeoutMinutes,omitempty" jsonschema:"Execution timeout in minutes (default 5)"`
}

type upsertExposedServiceMCPInput struct {
	ProjectID       string           `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64           `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ID              string           `json:"id,omitempty" jsonschema:"Service ID (omit to generate; provide existing ID to update)"`
	Name            string           `json:"name" jsonschema:"Exposed REST service name"`
	BasePath        string           `json:"basePath" jsonschema:"Base URL path starting with / (e.g. /api/opname)"`
	FolderID        string           `json:"folderId,omitempty" jsonschema:"Optional folder ID"`
	Operations      []map[string]any `json:"operations" jsonschema:"REST operations (id, name, method, path, actionId, auth)"`
}

type upsertExternalServiceMCPInput struct {
	ProjectID       string           `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64           `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ID              string           `json:"id,omitempty" jsonschema:"External service ID (omit to generate; provide existing ID to update)"`
	Name            string           `json:"name" jsonschema:"External service display name"`
	Protocol        string           `json:"protocol,omitempty" jsonschema:"Protocol: rest, grpc, mcp, httpStream, websocket, mqtt, or amqp (default rest)"`
	Address         string           `json:"address" jsonschema:"Base URL, gRPC host:port, WebSocket URL, or broker URL"`
	FolderID        string           `json:"folderId,omitempty" jsonschema:"Optional folder ID"`
	TLS             map[string]any   `json:"tls,omitempty" jsonschema:"Optional TLS configuration"`
	Auth            map[string]any   `json:"auth,omitempty" jsonschema:"Optional authentication configuration"`
	Headers         []map[string]any `json:"headers,omitempty" jsonschema:"Default headers sent with every call"`
	Cookies         []map[string]any `json:"cookies,omitempty" jsonschema:"Default cookies sent with every call"`
	Operations      []map[string]any `json:"operations,omitempty" jsonschema:"Service operations (id, name, params, etc.)"`
}

type upsertEntityDiagramMCPInput struct {
	ProjectID          string                                    `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion    *int64                                    `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ID                 string                                    `json:"id,omitempty" jsonschema:"Diagram ID (omit to generate; provide existing ID to partially update)"`
	Name               string                                    `json:"name,omitempty" jsonschema:"Diagram display name (required on create; omit on update to preserve)"`
	FolderID           *string                                   `json:"folderId,omitempty" jsonschema:"Optional repository folder ID (empty string clears; omit to preserve)"`
	Positions          map[string]studio.DiagramPoint            `json:"positions,omitempty" jsonschema:"Entity node positions keyed by entity ID ({x, y})"`
	SchemaPositions    map[string]map[string]studio.DiagramPoint `json:"schemaPositions,omitempty" jsonschema:"Per-scope node positions (__overview__ or schema name) keyed by entity ID"`
	RelationshipRoutes map[string]studio.RelationshipRoute       `json:"relationshipRoutes,omitempty" jsonschema:"Visual-only relationship routing keyed by relationship ID ({axis: x|y, offset})"`
}

type upsertSqlQueryMCPInput struct {
	ProjectID       string  `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64  `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ID              string  `json:"id,omitempty" jsonschema:"SQL query ID (omit to generate; provide existing ID to partially update)"`
	Name            string  `json:"name,omitempty" jsonschema:"SQL query display name (required on create; omit on update to preserve)"`
	FolderID        *string `json:"folderId,omitempty" jsonschema:"Optional repository folder ID (empty string clears; omit to preserve)"`
	SQL             *string `json:"sql,omitempty" jsonschema:"SQL query text (omit on update to preserve)"`
	Schema          *string `json:"schema,omitempty" jsonschema:"Optional target database schema (empty string clears; omit to preserve)"`
	ReadOnly        *bool   `json:"readOnly,omitempty" jsonschema:"Whether the query is read-only (omit on update to preserve)"`
}

func registerDataLogicTools(s *mcp.Server, deps Dependencies) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "data_upsert_entity",
		Title:       "Upsert Database Entity",
		Description: "Create or update a database table/entity with attributes and static/sample records.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertEntityMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			el, err := studio.UpsertEntity(doc, studio.UpsertEntityInput{
				ID:            in.ID,
				Name:          in.Name,
				Schema:        in.Schema,
				FolderID:      in.FolderID,
				IsStatic:      in.IsStatic,
				Access:        in.Access,
				DeleteMode:    in.DeleteMode,
				TrackTimes:    in.TrackTimes,
				Attributes:    in.Attributes,
				Records:       in.Records,
				SampleRecords: in.SampleRecords,
			})
			if err != nil {
				return err
			}
			elementID, _ = el["id"].(string)
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, err
		}
		return nil, uiMutationOutput{ProjectID: res.ProjectID, ElementID: elementID, Version: res.Version, Status: res.Status}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "data_upsert_structure",
		Title:       "Upsert Structure DTO",
		Description: "Create or update a logic or repository Structure DTO for typed request/response contracts and screen locals.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertStructureMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			el, err := studio.UpsertStructure(doc, studio.UpsertStructureInput{
				ID:         in.ID,
				Name:       in.Name,
				Layer:      in.Layer,
				FolderID:   in.FolderID,
				Attributes: in.Attributes,
			})
			if err != nil {
				return err
			}
			elementID, _ = el["id"].(string)
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, err
		}
		return nil, uiMutationOutput{ProjectID: res.ProjectID, ElementID: elementID, Version: res.Version, Status: res.Status}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "data_upsert_variable",
		Title:       "Upsert Variable",
		Description: "Create or update a siteProperty, serverVariable, clientVariable, or sessionVariable. clientVariable/serverVariable/sessionVariable MUST use dataType: 'structure' (with refStructureId) or dataType: 'list' (with item: {dataType: 'structure', refStructureId}).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertVariableMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			el, err := studio.UpsertVariable(doc, studio.UpsertVariableInput{
				ID:               in.ID,
				Kind:             in.Kind,
				Name:             in.Name,
				FolderID:         in.FolderID,
				DataType:         in.DataType,
				Item:             in.Item,
				RefEntityID:      in.RefEntityID,
				RefStructureID:   in.RefStructureID,
				RefEnvironmentID: in.RefEnvironmentID,
				Value:            in.Value,
				Visibility:       in.Visibility,
			})
			if err != nil {
				return err
			}
			elementID, _ = el["id"].(string)
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, err
		}
		return nil, uiMutationOutput{ProjectID: res.ProjectID, ElementID: elementID, Version: res.Version, Status: res.Status}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "logic_upsert_flow",
		Title:       "Upsert Logic Flow",
		Description: "Create or update a serverAction, repositoryAction, clientAction, or workflow with validated edges and automatic DAG layout. Canonical assign format: {\"variableId\": \"<var-id>\", \"field\": \"<optional-field>\", \"value\": \"<expr>\"} (target: \"Var.field\" is also auto-resolved).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertFlowMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			el, err := studio.UpsertFlow(doc, studio.UpsertFlowInput{
				ID:       in.ID,
				Kind:     in.Kind,
				Name:     in.Name,
				OwnerID:  in.OwnerID,
				FolderID: in.FolderID,
				Inputs:   in.Inputs,
				Outputs:  in.Outputs,
				Locals:   in.Locals,
				Nodes:    in.Nodes,
				Edges:    in.Edges,
			})
			if err != nil {
				return err
			}
			elementID, _ = el["id"].(string)
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, err
		}
		return nil, uiMutationOutput{ProjectID: res.ProjectID, ElementID: elementID, Version: res.Version, Status: res.Status}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "api_upsert_exposed_service",
		Title:       "Upsert Exposed REST Service",
		Description: "Create or update an exposed REST API service with operations mapped to server actions.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertExposedServiceMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			el, err := studio.UpsertExposedService(doc, studio.UpsertExposedServiceInput{
				ID:         in.ID,
				Name:       in.Name,
				BasePath:   in.BasePath,
				FolderID:   in.FolderID,
				Operations: in.Operations,
			})
			if err != nil {
				return err
			}
			elementID, _ = el["id"].(string)
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, err
		}
		return nil, uiMutationOutput{ProjectID: res.ProjectID, ElementID: elementID, Version: res.Version, Status: res.Status}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "logic_mutate_flow",
		Title:       "Mutate Logic Flow Graph",
		Description: "Apply an incremental graph mutation (insert_node, patch_node, move_node, remove_node, connect_edge, disconnect_edge, auto_layout) to an existing flow while preserving untouched node IDs, coordinates, props, edges, and metadata.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in mutateFlowMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			id, err := studio.MutateFlowGraph(doc, studio.MutateFlowGraphInput{
				FlowID:    in.FlowID,
				Action:    in.Action,
				Node:      in.Node,
				NodeID:    in.NodeID,
				Name:      in.Name,
				Props:     in.Props,
				X:         in.X,
				Y:         in.Y,
				Reconnect: in.Reconnect,
				Edge:      in.Edge,
				EdgeID:    in.EdgeID,
				From:      in.From,
				Port:      in.Port,
				To:        in.To,
				AfterID:   in.AfterID,
				AfterPort: in.AfterPort,
			})
			if err != nil {
				return err
			}
			elementID = id
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, err
		}
		return nil, uiMutationOutput{ProjectID: res.ProjectID, ElementID: elementID, Version: res.Version, Status: res.Status}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "logic_upsert_timer",
		Title:       "Upsert Scheduled Timer",
		Description: "Create or update a scheduled timer element (whenPublished, daily, or cron) bound to a serverAction.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertTimerMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			el, err := studio.UpsertTimer(doc, studio.UpsertTimerInput{
				ID:             in.ID,
				Name:           in.Name,
				FolderID:       in.FolderID,
				ActionID:       in.ActionID,
				Schedule:       in.Schedule,
				Time:           in.Time,
				Cron:           in.Cron,
				TimeoutMinutes: in.TimeoutMinutes,
			})
			if err != nil {
				return err
			}
			elementID, _ = el["id"].(string)
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, err
		}
		return nil, uiMutationOutput{ProjectID: res.ProjectID, ElementID: elementID, Version: res.Version, Status: res.Status}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "api_upsert_external_service",
		Title:       "Upsert External Service",
		Description: "Create or update an external service integration element (REST, gRPC, MCP, HTTP Stream, WebSocket, MQTT, or AMQP).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertExternalServiceMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			el, err := studio.UpsertExternalService(doc, studio.UpsertExternalServiceInput{
				ID:         in.ID,
				Name:       in.Name,
				Protocol:   in.Protocol,
				Address:    in.Address,
				FolderID:   in.FolderID,
				TLS:        in.TLS,
				Auth:       in.Auth,
				Headers:    in.Headers,
				Cookies:    in.Cookies,
				Operations: in.Operations,
			})
			if err != nil {
				return err
			}
			elementID, _ = el["id"].(string)
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, err
		}
		return nil, uiMutationOutput{ProjectID: res.ProjectID, ElementID: elementID, Version: res.Version, Status: res.Status}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "data_upsert_entity_diagram",
		Title:       "Upsert Entity Diagram",
		Description: "Create or partially update an entity relationship diagram (positions, schemaPositions, relationshipRoutes).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertEntityDiagramMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			el, err := studio.UpsertEntityDiagram(doc, studio.EntityDiagramInput{
				ID:                 in.ID,
				Name:               in.Name,
				FolderID:           in.FolderID,
				Positions:          in.Positions,
				SchemaPositions:    in.SchemaPositions,
				RelationshipRoutes: in.RelationshipRoutes,
			})
			if err != nil {
				return err
			}
			elementID, _ = el["id"].(string)
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, err
		}
		return nil, uiMutationOutput{ProjectID: res.ProjectID, ElementID: elementID, Version: res.Version, Status: res.Status}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "data_upsert_sql_query",
		Title:       "Upsert SQL Query",
		Description: "Create or partially update a standalone SQL query element (sql, schema, readOnly).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertSqlQueryMCPInput) (*mcp.CallToolResult, uiMutationOutput, error) {
		var elementID string
		_, res, err := mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			el, err := studio.UpsertSqlQuery(doc, studio.SqlQueryInput{
				ID:       in.ID,
				Name:     in.Name,
				FolderID: in.FolderID,
				SQL:      in.SQL,
				Schema:   in.Schema,
				ReadOnly: in.ReadOnly,
			})
			if err != nil {
				return err
			}
			elementID, _ = el["id"].(string)
			return nil
		})
		if err != nil {
			return nil, uiMutationOutput{}, err
		}
		return nil, uiMutationOutput{ProjectID: res.ProjectID, ElementID: elementID, Version: res.Version, Status: res.Status}, nil
	})
}
