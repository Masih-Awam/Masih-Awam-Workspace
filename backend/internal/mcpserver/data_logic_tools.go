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
	Kind            string                 `json:"kind" jsonschema:"Flow kind: serverAction, repositoryAction, clientAction, or workflow"`
	Name            string                 `json:"name" jsonschema:"Action/workflow name"`
	OwnerID         string                 `json:"ownerId,omitempty" jsonschema:"Optional owner screen/block ID for clientAction"`
	FolderID        string                 `json:"folderId,omitempty" jsonschema:"Optional folder ID"`
	Inputs          []map[string]any       `json:"inputs,omitempty" jsonschema:"Input parameters"`
	Outputs         []map[string]any       `json:"outputs,omitempty" jsonschema:"Output parameters"`
	Locals          []map[string]any       `json:"locals,omitempty" jsonschema:"Local variables"`
	Nodes           []studio.FlowNodeInput `json:"nodes" jsonschema:"Flow nodes (missing x/y auto-laid out via DAG)"`
	Edges           []studio.FlowEdgeInput `json:"edges" jsonschema:"Directed edges connecting flow nodes"`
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
}
