package studio

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// TestCaseInput defines one test case inside a Studio testSuite element.
type TestCaseInput struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	TargetID     string           `json:"targetId,omitempty"`
	RoleID       string           `json:"roleId,omitempty"`
	Inputs       map[string]any   `json:"inputs,omitempty"`
	InitialState map[string]any   `json:"initialState,omitempty"`
	AuthInputs   map[string]any   `json:"authInputs,omitempty"`
	Stubs        []map[string]any `json:"stubs,omitempty"`
	DbStub       map[string]any   `json:"dbStub,omitempty"`
	Steps        []map[string]any `json:"steps,omitempty"`
	Assertions   []map[string]any `json:"assertions,omitempty"`
}

// UpsertTestSuiteInput defines a Studio unit/integration testSuite for a screen, action, or handler.
type UpsertTestSuiteInput struct {
	ID          string          `json:"id,omitempty"`
	Name        string          `json:"name"`
	FolderID    string          `json:"folderId,omitempty"`
	Layer       string          `json:"layer"`
	TargetID    string          `json:"targetId"`
	OperationID string          `json:"operationId,omitempty"`
	Cases       []TestCaseInput `json:"cases"`
}

var validTestLayers = map[string]bool{
	"interface":  true,
	"logic":      true,
	"handlers":   true,
	"repository": true,
}

// UpsertTestSuite creates or updates a canonical `testSuite` element in a project document.
func UpsertTestSuite(doc map[string]any, in UpsertTestSuiteInput) (map[string]any, error) {
	if doc == nil {
		return nil, ErrInvalidDocument
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, fmt.Errorf("%w: testSuite name is required", domain.ErrInvalidProject)
	}
	layer := strings.TrimSpace(in.Layer)
	if !validTestLayers[layer] {
		return nil, fmt.Errorf("%w: invalid layer %q (must be interface, logic, handlers, or repository)", domain.ErrInvalidProject, in.Layer)
	}
	targetID := strings.TrimSpace(in.TargetID)
	if targetID == "" {
		return nil, fmt.Errorf("%w: targetId is required", domain.ErrInvalidProject)
	}
	targetFound := false
	for _, el := range sliceOfMaps(doc["elements"]) {
		if strField(el, "id") == targetID {
			targetFound = true
			break
		}
	}
	if !targetFound {
		return nil, fmt.Errorf("%w: targetId %q not found", domain.ErrInvalidProject, targetID)
	}
	if len(in.Cases) == 0 {
		return nil, fmt.Errorf("%w: at least one test case is required", domain.ErrInvalidProject)
	}

	cases := make([]any, 0, len(in.Cases))
	for idx, c := range in.Cases {
		cid := strings.TrimSpace(c.ID)
		if cid == "" {
			cid = fmt.Sprintf("case-%d", idx+1)
		}
		cname := strings.TrimSpace(c.Name)
		if cname == "" {
			return nil, fmt.Errorf("%w: test case %d name is required", domain.ErrInvalidProject, idx+1)
		}
		tc := map[string]any{
			"id":   cid,
			"name": cname,
		}
		if c.TargetID != "" {
			tc["targetId"] = c.TargetID
		} else {
			tc["targetId"] = targetID
		}
		if c.RoleID != "" {
			tc["roleId"] = c.RoleID
		}
		if c.Inputs != nil {
			tc["inputs"] = c.Inputs
		} else {
			tc["inputs"] = map[string]any{}
		}
		if len(c.InitialState) > 0 {
			tc["initialState"] = c.InitialState
		}
		if c.AuthInputs != nil {
			tc["authInputs"] = c.AuthInputs
		}
		if len(c.Stubs) > 0 {
			tc["stubs"] = c.Stubs
		}
		if len(c.DbStub) > 0 {
			tc["dbStub"] = c.DbStub
		}
		if len(c.Steps) > 0 {
			tc["steps"] = c.Steps
		}
		if c.Assertions != nil {
			tc["assertions"] = c.Assertions
		} else {
			tc["assertions"] = []any{}
		}
		cases = append(cases, tc)
	}

	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = "ts-" + uuid.NewString()[:8]
	}
	methodology := "whitebox"
	if layer == "interface" || layer == "handlers" {
		methodology = "blackbox"
	}
	suite := map[string]any{
		"id":          id,
		"kind":        "testSuite",
		"name":        name,
		"layer":       layer,
		"methodology": methodology,
		"targetId":    targetID,
		"cases":       cases,
	}
	if in.FolderID != "" {
		suite["folderId"] = in.FolderID
	}
	if in.OperationID != "" {
		suite["operationId"] = in.OperationID
	}
	upsertElement(doc, suite)
	return suite, nil
}
