package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
)

type upsertTestSuiteInput struct {
	ProjectID       string                 `json:"projectId" jsonschema:"The unique project identifier"`
	ExpectedVersion *int64                 `json:"expectedVersion,omitempty" jsonschema:"Optional OCC version for safe concurrent edits"`
	ID              string                 `json:"id,omitempty" jsonschema:"Test suite ID (omit to create)"`
	Name            string                 `json:"name" jsonschema:"Test suite display name"`
	FolderID        string                 `json:"folderId,omitempty" jsonschema:"Optional folder ID"`
	Layer           string                 `json:"layer" jsonschema:"Target layer: interface, logic, handlers, or repository"`
	TargetID        string                 `json:"targetId" jsonschema:"Element ID of the screen, clientAction, serverAction, or repositoryAction under test"`
	OperationID     string                 `json:"operationId,omitempty" jsonschema:"Optional operation ID for exposed services"`
	Cases           []studio.TestCaseInput `json:"cases" jsonschema:"One or more AAA test cases. For logic/handlers/repository: provide inputs and/or initialState (Arrange) + meaningful assertions (variableField, feedbackContains, outputField, errorContains, succeeded=false). For interface: provide steps (expectText, expectVisible, expectUrl, click, fill). Assertion-free or succeeded=true-only tests are rejected by TrueChange."`
}

func registerTestTools(s *mcp.Server, deps Dependencies) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "tests_upsert_suite",
		Title:       "Create or Update Unit Test Suite",
		Description: "Create or update a Studio unit/integration testSuite targeting a screen, clientAction, serverAction, or repositoryAction. Follow AAA (Arrange via inputs/initialState, Act, Assert via variableField/feedbackContains/outputField/errorContains or interface steps). Assertion-free and succeeded=true-only tautology tests fail the meaningful-assertion critical test gate; numerical coverage is optional diagnostic metadata.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in upsertTestSuiteInput) (*mcp.CallToolResult, mutationOutput, error) {
		return mutateProject(ctx, deps, in.ProjectID, in.ExpectedVersion, func(doc map[string]any) error {
			_, err := studio.UpsertTestSuite(doc, studio.UpsertTestSuiteInput{
				ID:          in.ID,
				Name:        in.Name,
				FolderID:    in.FolderID,
				Layer:       in.Layer,
				TargetID:    in.TargetID,
				OperationID: in.OperationID,
				Cases:       in.Cases,
			})
			return err
		})
	})
}
