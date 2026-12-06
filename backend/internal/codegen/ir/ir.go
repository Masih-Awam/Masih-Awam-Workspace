// Package codegen parses Studio project JSON into a language-agnostic Intermediate Representation (IR)
// and emits Clean Architecture source code, migrations, tests, and ZIP archives.
package ir

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"
)

// IRFolder mirrors a Studio ProjectFolder (scoped to a tree section, max depth 2).
type IRFolder struct {
	ID       string
	Name     string
	Scope    string
	ParentID string
}

// IRMigration represents one versioned up/down SQL migration from the Studio Migration Journal.
type IRMigration struct {
	Version   int
	Name      string
	Summary   string
	Status    string
	Engine    string
	UpSQL     string
	DownSQL   string
	CreatedAt string
}

// IRExternalDatabase represents an imported external Database project connected to this service.
type IRExternalDatabase struct {
	ID       string
	Name     string
	Engine   string
	Host     string
	Port     int
	Database string
	Username string
	Schema   string
}

// IRProject is the normalized language-agnostic representation of a Studio project.
type IRProject struct {
	ID                     string
	Slug                   string
	Name                   string
	Description            string
	Kind                   string
	StackID                string
	FrameworkID            string
	DatabaseEngine         string
	DatabaseHost           string
	DatabasePort           int
	DatabaseName           string
	DatabaseUser           string
	DatabaseSchema         string
	HasExplicitDatabase    bool
	InternalDatabaseEngine string
	InternalDatabaseHost   string
	InternalDatabasePort   int
	InternalDatabaseName   string
	InternalDatabaseUser   string
	InternalDatabaseSchema string
	ExternalDatabases      []IRExternalDatabase
	DatabaseSourceID       string
	DatabaseSourceName     string
	Environments           []IREnvVar
	ServerVariables        []IRParam
	RedisEnabled           bool
	RedisHost              string
	RedisPort              int
	ImportedProjectIDs     []string
	ImportedTables         []ImportedTableRef
	Folders                []IRFolder
	Migrations             []IRMigration
	Entities               []IREntity
	Structures             []IRStructure
	Roles                  []string
	RoleDefs               []IRRole
	Queries                []IRQuery
	RepositoryActions      []IRFlow
	ServerActions          []IRFlow
	Workflows              []IRFlow
	Timers                 []IRTimer
	Handlers               []IRHandler
	TestSuites             []IRTestSuite
	Screens                []IRScreen
	Blocks                 []IRBlock
	ClientActions          []IRFlow
	ClientVariables        []IRParam
	SessionVariables       []IRParam
	ServiceImports         []IRServiceImport
	UIUXImports            []IRUIUXImport
	// FontStylesheets are the Google Fonts stylesheets the screens' classes name fonts from.
	FontStylesheets []string
	// PrototypeCSS holds the linked UI/UX prototype's stylesheet CSS (`:root`, `[data-theme="dark"]`, `@media`, custom classes).
	PrototypeCSS string
	// UIUXShell is the shared HTML5 App Shell for UI/UX prototype screens with shell == "app".
	UIUXShell string
	// BundledFontCSS is true when local bundled fonts CSS is emitted at public/assets/fonts.css.
	BundledFontCSS bool
	// Assets are the project's images, fonts and files, which screens point at by name.
	Assets []IRAsset
}

// IRAsset is one resource of the project: an uploaded file (Data / StorageKey) or a file kept at an address (URL).
type IRAsset struct {
	ID         string
	Name       string
	Kind       string // "image", "font" or "file"
	MimeType   string
	FileName   string
	StorageKey string
	Data       []byte
	URL        string
}

// IRUIUXImport represents a linked UI/UX Prototype project used as a design/AI reference.
type IRUIUXImport struct {
	ProjectID string `json:"projectId"`
}

// IRWidget represents a UI widget node on a Screen or Block.
type IRWidget struct {
	ID       string            `json:"id"`
	Type     string            `json:"type"`
	Name     string            `json:"name"`
	Classes  string            `json:"classes"`
	Props    map[string]string `json:"props"`
	Children []IRWidget        `json:"children"`
}

// IRScreen represents a frontend Screen page.
type IRScreen struct {
	ID       string
	Name     string
	FolderID string
	Route    string
	Access   string
	HTML     string
	Shell    string
	Inputs   []IRParam
	Locals   []IRParam
	Handlers map[string]string
	Widgets  []IRWidget
}

// IRBlock represents a reusable UI Block component.
type IRBlock struct {
	ID       string
	Name     string
	FolderID string
	Inputs   []IRParam
	Locals   []IRParam
	Events   []IREventDef
	Handlers map[string]string
	Widgets  []IRWidget
}

// IREventDef is an event a block can tell its parent about.
type IREventDef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// IRServiceImport represents a connected backend project imported into a frontend project.
type IRServiceImport struct {
	ProjectID string `json:"projectId"`
	ServiceID string `json:"serviceId"`
	Name      string `json:"name"`
}

type IREntity struct {
	ID         string
	Name       string
	FolderID   string
	TableName  string
	Schema     string
	IsStatic   bool
	TrackTimes bool
	Attributes []IRAttribute
}

type IRAttribute struct {
	ID         string
	Name       string
	ColName    string
	DataType   string
	Length     int
	Mandatory  bool
	AutoNumber bool
	Unique     bool
	Default    string
	RefEntity  string
}

type IRStructure struct {
	ID         string
	Name       string
	Layer      string
	FolderID   string
	Attributes []IRParam
}

type IRTypeRef struct {
	DataType       string
	RefEntityID    string
	RefStructureID string
}

type IRParam struct {
	ID             string
	Name           string
	DataType       string
	RefEntityID    string
	RefStructureID string
	Item           *IRTypeRef
	// Value is a variable's starting value, as JSON for a structure or a list.
	Value string
}

type ImportedTableRef struct {
	ProjectID string
	EntityID  string
	FolderID  string
}

type IRFlow struct {
	ID       string
	Name     string
	Kind     string
	FolderID string
	OwnerID  string
	Inputs   []IRParam
	Outputs  []IRParam
	Locals   []IRParam
	Nodes    []IRNode
	Edges    []IREdge
}

type IRNode struct {
	ID          string
	Type        string
	Name        string
	Props       map[string]string
	Assignments []IRAssignment
}

type IRAssignment struct {
	VariableID string
	Field      string
	Value      string
}

type IREdge struct {
	ID   string
	From string
	Port string
	To   string
}

type IRQuery struct {
	ID       string
	Name     string
	FolderID string
	SQL      string
	ReadOnly bool
	Inputs   []IRParam
}

type IRTimer struct {
	ID       string
	Name     string
	FolderID string
	Schedule string
	Cron     string
	ActionID string
}

type IRHandler struct {
	ID           string
	Name         string
	FolderID     string
	Protocol     string
	BasePath     string
	AuthActionID string
	Ops          []IRHandlerOp
}

type IRHandlerOp struct {
	ID             string
	Name           string
	Method         string
	Path           string
	ActionID       string
	AuthRole       string
	AllowAnonymous bool
}

type IREnvVar struct {
	ID       string
	Name     string
	DataType string
	Value    string
}

type IRTestSuite struct {
	ID          string
	Name        string
	FolderID    string
	Layer       string
	TargetID    string
	OperationID string
	Cases       []IRTestCase
}

type IRRole struct {
	ID   string
	Name string
}

type IRTestActionStub struct {
	ID           string         `json:"id"`
	CalleeID     string         `json:"calleeId"`
	Behavior     string         `json:"behavior"`
	Outputs      map[string]any `json:"outputs"`
	ErrorMessage string         `json:"errorMessage"`
}

type IRTestDbStub struct {
	Behavior     string           `json:"behavior"`
	Rows         []map[string]any `json:"rows"`
	ID           string           `json:"id"`
	ErrorMessage string           `json:"errorMessage"`
}

type IRTestAssertion struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Target   string `json:"target"`
	Operator string `json:"operator"`
	Expected string `json:"expected"`
}

type IRTestCase struct {
	ID         string
	Name       string
	TargetID   string
	RoleID     string
	Inputs     map[string]any
	AuthInputs map[string]any
	Stubs      []IRTestActionStub
	DbStub     *IRTestDbStub
	Assertions []IRTestAssertion
}

type rawProjectDoc struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	StackID     string `json:"stackId"`
	FrameworkID string `json:"frameworkId"`
	Database    *struct {
		Engine   string `json:"engine"`
		Host     string `json:"host"`
		Port     int    `json:"port"`
		Database string `json:"database"`
		Schema   string `json:"schema"`
		Username string `json:"username"`
	} `json:"database"`
	Redis *struct {
		Enabled bool   `json:"enabled"`
		Host    string `json:"host"`
		Port    int    `json:"port"`
	} `json:"redis"`
	Imports []struct {
		ProjectID string `json:"projectId"`
		EntityID  string `json:"entityId"`
		FolderID  string `json:"folderId"`
	} `json:"imports"`
	ServiceImports  []IRServiceImport `json:"serviceImports"`
	UIUXImports     []IRUIUXImport    `json:"uiuxImports"`
	FontStylesheets []string          `json:"fontStylesheets"`
	PrototypeCSS    string            `json:"prototypeCss"`
	UIUXShell       string            `json:"uiuxShell"`
	Folders         []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Scope    string `json:"scope"`
		ParentID string `json:"parentId"`
	} `json:"folders"`
	Elements []json.RawMessage `json:"elements"`
}

type rawElementHeader struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	FolderID string `json:"folderId"`
}

// ParseProjectJSON converts a Studio Project JSON payload into an IRProject.
func ParseProjectJSON(projectID, rawJSON string) (IRProject, error) {
	var doc rawProjectDoc
	if err := json.Unmarshal([]byte(rawJSON), &doc); err != nil {
		return IRProject{}, fmt.Errorf("parse project json: %w", err)
	}
	if doc.ID == "" {
		doc.ID = projectID
	}
	framework := doc.FrameworkID
	if framework == "" && doc.StackID == "nodejs" {
		framework = "express"
	}
	dbEngine := "postgres"
	var dbHost, dbName, dbUser, dbSchema string
	var dbPort int
	hasExplicitDB := false
	if doc.Database != nil && doc.Database.Engine != "" {
		dbEngine = doc.Database.Engine
		dbHost = doc.Database.Host
		dbPort = doc.Database.Port
		dbName = doc.Database.Database
		dbUser = doc.Database.Username
		dbSchema = doc.Database.Schema
		hasExplicitDB = true
	}
	redisEnabled := doc.Redis != nil && doc.Redis.Enabled
	redisHost := "redis"
	redisPort := 6379
	if doc.Redis != nil {
		if doc.Redis.Host != "" {
			redisHost = doc.Redis.Host
		}
		if doc.Redis.Port > 0 {
			redisPort = doc.Redis.Port
		}
	}

	internalEngine := ""
	internalHost := ""
	internalPort := 0
	internalName := ""
	internalUser := ""
	internalSchema := ""
	if doc.Database != nil {
		internalEngine = doc.Database.Engine
		if internalEngine == "" {
			internalEngine = dbEngine
		}
		internalHost = doc.Database.Host
		internalPort = doc.Database.Port
		internalName = doc.Database.Database
		internalUser = doc.Database.Username
		internalSchema = doc.Database.Schema
	} else if doc.Kind == "backend" || doc.Kind == "fullstack" {
		internalEngine = "sqlite"
		internalName = "data/app.db"
	}

	ir := IRProject{
		ID:                     doc.ID,
		Slug:                   ToKebab(doc.Name),
		Name:                   doc.Name,
		Description:            doc.Description,
		Kind:                   doc.Kind,
		StackID:                doc.StackID,
		FrameworkID:            framework,
		DatabaseEngine:         dbEngine,
		DatabaseHost:           dbHost,
		DatabasePort:           dbPort,
		DatabaseName:           dbName,
		DatabaseUser:           dbUser,
		DatabaseSchema:         dbSchema,
		HasExplicitDatabase:    hasExplicitDB,
		InternalDatabaseEngine: internalEngine,
		InternalDatabaseHost:   internalHost,
		InternalDatabasePort:   internalPort,
		InternalDatabaseName:   internalName,
		InternalDatabaseUser:   internalUser,
		InternalDatabaseSchema: internalSchema,
		RedisEnabled:           redisEnabled,
		RedisHost:              redisHost,
		RedisPort:              redisPort,
	}
	if ir.Slug == "" {
		ir.Slug = "masih-awam-app"
	}
	seenImported := map[string]bool{}
	for _, imp := range doc.Imports {
		if imp.ProjectID != "" {
			ir.ImportedTables = append(ir.ImportedTables, ImportedTableRef{
				ProjectID: imp.ProjectID,
				EntityID:  imp.EntityID,
				FolderID:  imp.FolderID,
			})
			if !seenImported[imp.ProjectID] {
				seenImported[imp.ProjectID] = true
				ir.ImportedProjectIDs = append(ir.ImportedProjectIDs, imp.ProjectID)
			}
		}
	}
	if len(doc.ServiceImports) > 0 {
		ir.ServiceImports = append(ir.ServiceImports, doc.ServiceImports...)
	}
	if len(doc.UIUXImports) > 0 {
		ir.UIUXImports = append(ir.UIUXImports, doc.UIUXImports...)
	}
	ir.UIUXShell = doc.UIUXShell
	ir.PrototypeCSS = doc.PrototypeCSS
	for _, u := range doc.FontStylesheets {
		if strings.HasPrefix(u, "https://fonts.googleapis.com/") && len(u) <= 600 {
			ir.FontStylesheets = append(ir.FontStylesheets, u)
		}
	}
	for _, f := range doc.Folders {
		ir.Folders = append(ir.Folders, IRFolder{
			ID:       f.ID,
			Name:     f.Name,
			Scope:    f.Scope,
			ParentID: f.ParentID,
		})
	}

	entityNames := map[string]string{}
	for _, rawEl := range doc.Elements {
		var hdr rawElementHeader
		if err := json.Unmarshal(rawEl, &hdr); err != nil {
			continue
		}
		if hdr.Kind == "entity" {
			entityNames[hdr.ID] = hdr.Name
		}
	}

	for _, rawEl := range doc.Elements {
		var hdr rawElementHeader
		if err := json.Unmarshal(rawEl, &hdr); err != nil {
			continue
		}
		switch hdr.Kind {
		case "asset":
			var a struct {
				AssetKind  string `json:"assetKind"`
				MimeType   string `json:"mimeType"`
				FileName   string `json:"fileName"`
				StorageKey string `json:"storageKey"`
				DataURL    string `json:"dataUrl"`
				URL        string `json:"url"`
			}
			if err := json.Unmarshal(rawEl, &a); err != nil {
				continue
			}
			asset := IRAsset{
				ID:         hdr.ID,
				Name:       hdr.Name,
				Kind:       a.AssetKind,
				MimeType:   a.MimeType,
				FileName:   SafeAssetFileName(a.FileName, hdr.Name, a.MimeType),
				StorageKey: strings.TrimSpace(a.StorageKey),
			}
			if payload, mime, ok := splitDataURL(a.DataURL); ok {
				if decoded, err := base64.StdEncoding.DecodeString(payload); err == nil {
					asset.Data = decoded
					if asset.MimeType == "" {
						asset.MimeType = mime
					}
				}
			}
			if strings.HasPrefix(a.URL, "https://") || strings.HasPrefix(a.URL, "http://") {
				asset.URL = a.URL
			}
			if asset.Kind == "font" && strings.HasPrefix(asset.URL, "https://fonts.googleapis.com/") && len(asset.URL) <= 600 {
				ir.FontStylesheets = append(ir.FontStylesheets, asset.URL)
			}
			if len(asset.Data) > 0 || asset.URL != "" || asset.StorageKey != "" {
				ir.Assets = append(ir.Assets, asset)
			}
		case "role":
			ir.Roles = append(ir.Roles, hdr.Name)
			ir.RoleDefs = append(ir.RoleDefs, IRRole{ID: hdr.ID, Name: hdr.Name})
		case "entity":
			var ent struct {
				ID         string `json:"id"`
				Name       string `json:"name"`
				Schema     string `json:"schema"`
				IsStatic   bool   `json:"isStatic"`
				TrackTimes bool   `json:"trackTimes"`
				Attributes []struct {
					ID          string `json:"id"`
					Name        string `json:"name"`
					DataType    string `json:"dataType"`
					Length      int    `json:"length"`
					Mandatory   bool   `json:"mandatory"`
					AutoNumber  bool   `json:"autoNumber"`
					Unique      bool   `json:"unique"`
					DefaultVal  string `json:"defaultValue"`
					RefEntityID string `json:"refEntityId"`
				} `json:"attributes"`
			}
			if err := json.Unmarshal(rawEl, &ent); err == nil {
				e := IREntity{
					ID:         ent.ID,
					Name:       ent.Name,
					FolderID:   hdr.FolderID,
					TableName:  ToSnake(ent.Name),
					Schema:     ent.Schema,
					IsStatic:   ent.IsStatic,
					TrackTimes: ent.TrackTimes,
				}
				for _, a := range ent.Attributes {
					e.Attributes = append(e.Attributes, IRAttribute{
						ID:         a.ID,
						Name:       a.Name,
						ColName:    ToSnake(a.Name),
						DataType:   a.DataType,
						Length:     a.Length,
						Mandatory:  a.Mandatory,
						AutoNumber: a.AutoNumber,
						Unique:     a.Unique,
						Default:    a.DefaultVal,
						RefEntity:  entityNames[a.RefEntityID],
					})
				}
				ir.Entities = append(ir.Entities, e)
			}
		case "structure":
			var st struct {
				ID         string     `json:"id"`
				Name       string     `json:"name"`
				Layer      string     `json:"layer"`
				Attributes []rawParam `json:"attributes"`
			}
			if err := json.Unmarshal(rawEl, &st); err == nil {
				layer := st.Layer
				if layer != "repository" {
					layer = "logic"
				}
				s := IRStructure{ID: st.ID, Name: st.Name, Layer: layer, FolderID: hdr.FolderID}
				for _, a := range st.Attributes {
					s.Attributes = append(s.Attributes, a.toIRParam())
				}
				ir.Structures = append(ir.Structures, s)
			}
		case "sqlQuery":
			var q struct {
				ID       string     `json:"id"`
				Name     string     `json:"name"`
				SQL      string     `json:"sql"`
				ReadOnly bool       `json:"readOnly"`
				Inputs   []rawParam `json:"inputs"`
			}
			if err := json.Unmarshal(rawEl, &q); err == nil {
				iq := IRQuery{ID: q.ID, Name: q.Name, FolderID: hdr.FolderID, SQL: q.SQL, ReadOnly: q.ReadOnly}
				for _, in := range q.Inputs {
					iq.Inputs = append(iq.Inputs, in.toIRParam())
				}
				ir.Queries = append(ir.Queries, iq)
			}
		case "serverAction", "workflow", "repositoryAction":
			var fl struct {
				ID      string     `json:"id"`
				Name    string     `json:"name"`
				Kind    string     `json:"kind"`
				Inputs  []rawParam `json:"inputs"`
				Outputs []rawParam `json:"outputs"`
				Locals  []rawParam `json:"locals"`
				Nodes   []struct {
					ID          string            `json:"id"`
					Type        string            `json:"type"`
					Name        string            `json:"name"`
					Props       map[string]string `json:"props"`
					Assignments []struct {
						VariableID string `json:"variableId"`
						Field      string `json:"field"`
						Value      string `json:"value"`
					} `json:"assignments"`
				} `json:"nodes"`
				Edges []IREdge `json:"edges"`
			}
			if err := json.Unmarshal(rawEl, &fl); err == nil {
				f := IRFlow{ID: fl.ID, Name: fl.Name, Kind: fl.Kind, FolderID: hdr.FolderID, Edges: fl.Edges}
				for _, p := range fl.Inputs {
					f.Inputs = append(f.Inputs, p.toIRParam())
				}
				for _, p := range fl.Outputs {
					f.Outputs = append(f.Outputs, p.toIRParam())
				}
				for _, p := range fl.Locals {
					f.Locals = append(f.Locals, p.toIRParam())
				}
				for _, n := range fl.Nodes {
					node := IRNode{ID: n.ID, Type: n.Type, Name: n.Name, Props: n.Props}
					for _, a := range n.Assignments {
						node.Assignments = append(node.Assignments, IRAssignment{VariableID: a.VariableID, Field: a.Field, Value: a.Value})
					}
					f.Nodes = append(f.Nodes, node)
				}
				if fl.Kind == "workflow" {
					ir.Workflows = append(ir.Workflows, f)
				} else if fl.Kind == "repositoryAction" {
					ir.RepositoryActions = append(ir.RepositoryActions, f)
				} else if fl.Kind == "serverAction" {
					ir.ServerActions = append(ir.ServerActions, f)
				}
			}
		case "timer":
			var tm struct {
				ID       string `json:"id"`
				Name     string `json:"name"`
				Schedule string `json:"schedule"`
				Cron     string `json:"cron"`
				ActionID string `json:"actionId"`
			}
			if err := json.Unmarshal(rawEl, &tm); err == nil {
				ir.Timers = append(ir.Timers, IRTimer{
					ID:       tm.ID,
					Name:     tm.Name,
					FolderID: hdr.FolderID,
					Schedule: tm.Schedule,
					Cron:     tm.Cron,
					ActionID: tm.ActionID,
				})
			}
		case "exposedService":
			var svc struct {
				ID       string `json:"id"`
				Name     string `json:"name"`
				Protocol string `json:"protocol"`
				Address  string `json:"address"`
				Auth     *struct {
					Type         string `json:"type"`
					AuthActionID string `json:"authActionId"`
				} `json:"auth"`
				Operations []struct {
					ID             string `json:"id"`
					Name           string `json:"name"`
					Method         string `json:"method"`
					HTTPMethod     string `json:"httpMethod"`
					Path           string `json:"path"`
					Route          string `json:"route"`
					ActionID       string `json:"actionId"`
					Role           string `json:"role"`
					AllowAnonymous bool   `json:"allowAnonymous"`
				} `json:"operations"`
			}
			if err := json.Unmarshal(rawEl, &svc); err == nil {
				authActionID := ""
				if svc.Auth != nil && svc.Auth.Type == "action" {
					authActionID = svc.Auth.AuthActionID
				}
				h := IRHandler{
					ID:           svc.ID,
					Name:         svc.Name,
					FolderID:     hdr.FolderID,
					Protocol:     svc.Protocol,
					BasePath:     svc.Address,
					AuthActionID: authActionID,
				}
				for _, op := range svc.Operations {
					method := strings.ToUpper(strings.TrimSpace(op.HTTPMethod))
					if method == "" {
						method = strings.ToUpper(strings.TrimSpace(op.Method))
					}
					if method == "" {
						method = "GET"
					}
					opPath := strings.TrimSpace(op.Route)
					if opPath == "" {
						opPath = strings.TrimSpace(op.Path)
					}
					h.Ops = append(h.Ops, IRHandlerOp{
						ID:             op.ID,
						Name:           op.Name,
						Method:         method,
						Path:           opPath,
						ActionID:       op.ActionID,
						AuthRole:       op.Role,
						AllowAnonymous: op.AllowAnonymous,
					})
				}
				ir.Handlers = append(ir.Handlers, h)
			}
		case "siteProperty":
			var ev struct {
				ID       string `json:"id"`
				Name     string `json:"name"`
				DataType string `json:"dataType"`
				Value    string `json:"value"`
			}
			if err := json.Unmarshal(rawEl, &ev); err == nil && strings.TrimSpace(ev.Name) != "" {
				ir.Environments = append(ir.Environments, IREnvVar{
					ID:       ev.ID,
					Name:     ev.Name,
					DataType: ev.DataType,
					Value:    ev.Value,
				})
			}
		case "serverVariable":
			var sv rawParam
			if err := json.Unmarshal(rawEl, &sv); err == nil && strings.TrimSpace(sv.Name) != "" {
				ir.ServerVariables = append(ir.ServerVariables, sv.toIRParam())
			}
		case "clientAction":
			var rf struct {
				ID      string     `json:"id"`
				Name    string     `json:"name"`
				OwnerID string     `json:"ownerId"`
				Inputs  []rawParam `json:"inputs"`
				Outputs []rawParam `json:"outputs"`
				Locals  []rawParam `json:"locals"`
				Nodes   []IRNode   `json:"nodes"`
				Edges   []IREdge   `json:"edges"`
			}
			if err := json.Unmarshal(rawEl, &rf); err == nil {
				flow := IRFlow{
					ID:       rf.ID,
					Name:     rf.Name,
					Kind:     "clientAction",
					FolderID: hdr.FolderID,
					OwnerID:  rf.OwnerID,
					Nodes:    rf.Nodes,
					Edges:    rf.Edges,
				}
				for _, p := range rf.Inputs {
					flow.Inputs = append(flow.Inputs, p.toIRParam())
				}
				for _, p := range rf.Outputs {
					flow.Outputs = append(flow.Outputs, p.toIRParam())
				}
				for _, p := range rf.Locals {
					flow.Locals = append(flow.Locals, p.toIRParam())
				}
				ir.ClientActions = append(ir.ClientActions, flow)
			}
		case "screen":
			var sc struct {
				ID       string            `json:"id"`
				Name     string            `json:"name"`
				Route    string            `json:"route"`
				Access   string            `json:"access"`
				HTML     string            `json:"html"`
				Shell    string            `json:"shell"`
				Inputs   []rawParam        `json:"inputs"`
				Locals   []rawParam        `json:"locals"`
				Handlers map[string]string `json:"handlers"`
				Widgets  []IRWidget        `json:"widgets"`
			}
			if err := json.Unmarshal(rawEl, &sc); err == nil {
				screen := IRScreen{
					ID:       sc.ID,
					Name:     sc.Name,
					FolderID: hdr.FolderID,
					Route:    sc.Route,
					Access:   sc.Access,
					HTML:     sc.HTML,
					Shell:    sc.Shell,
					Handlers: sc.Handlers,
					Widgets:  sc.Widgets,
				}
				for _, p := range sc.Inputs {
					screen.Inputs = append(screen.Inputs, p.toIRParam())
				}
				for _, p := range sc.Locals {
					screen.Locals = append(screen.Locals, p.toIRParam())
				}
				ir.Screens = append(ir.Screens, screen)
			}
		case "block":
			var bl struct {
				ID       string            `json:"id"`
				Name     string            `json:"name"`
				Inputs   []rawParam        `json:"inputs"`
				Locals   []rawParam        `json:"locals"`
				Events   []IREventDef      `json:"events"`
				Handlers map[string]string `json:"handlers"`
				Widgets  []IRWidget        `json:"widgets"`
			}
			if err := json.Unmarshal(rawEl, &bl); err == nil {
				block := IRBlock{
					ID:       bl.ID,
					Name:     bl.Name,
					FolderID: hdr.FolderID,
					Events:   bl.Events,
					Handlers: bl.Handlers,
					Widgets:  bl.Widgets,
				}
				for _, p := range bl.Inputs {
					block.Inputs = append(block.Inputs, p.toIRParam())
				}
				for _, p := range bl.Locals {
					block.Locals = append(block.Locals, p.toIRParam())
				}
				ir.Blocks = append(ir.Blocks, block)
			}
		case "clientVariable":
			var cv rawParam
			if err := json.Unmarshal(rawEl, &cv); err == nil && strings.TrimSpace(cv.Name) != "" {
				ir.ClientVariables = append(ir.ClientVariables, cv.toIRParam())
			}
		case "sessionVariable":
			var sv rawParam
			if err := json.Unmarshal(rawEl, &sv); err == nil && strings.TrimSpace(sv.Name) != "" {
				ir.SessionVariables = append(ir.SessionVariables, sv.toIRParam())
			}
		case "testSuite":
			var ts struct {
				ID          string `json:"id"`
				Name        string `json:"name"`
				Layer       string `json:"layer"`
				TargetID    string `json:"targetId"`
				OperationID string `json:"operationId"`
				Cases       []struct {
					ID         string             `json:"id"`
					Name       string             `json:"name"`
					TargetID   string             `json:"targetId"`
					RoleID     string             `json:"roleId"`
					Inputs     map[string]any     `json:"inputs"`
					AuthInputs map[string]any     `json:"authInputs"`
					Stubs      []IRTestActionStub `json:"stubs"`
					DbStub     *IRTestDbStub      `json:"dbStub"`
					Assertions []IRTestAssertion  `json:"assertions"`
				} `json:"cases"`
			}
			if err := json.Unmarshal(rawEl, &ts); err == nil {
				suite := IRTestSuite{
					ID:          ts.ID,
					Name:        ts.Name,
					FolderID:    hdr.FolderID,
					Layer:       ts.Layer,
					TargetID:    ts.TargetID,
					OperationID: ts.OperationID,
				}
				for _, c := range ts.Cases {
					suite.Cases = append(suite.Cases, IRTestCase{
						ID:         c.ID,
						Name:       c.Name,
						TargetID:   c.TargetID,
						RoleID:     c.RoleID,
						Inputs:     c.Inputs,
						AuthInputs: c.AuthInputs,
						Stubs:      c.Stubs,
						DbStub:     c.DbStub,
						Assertions: c.Assertions,
					})
				}
				ir.TestSuites = append(ir.TestSuites, suite)
			}
		}
	}
	return ir, nil
}

var nonAlnumRe = regexp.MustCompile(`[^A-Za-z0-9]+`)

func splitWords(s string) []string {
	cleaned := nonAlnumRe.ReplaceAllString(s, " ")
	var words []string
	for _, part := range strings.Fields(cleaned) {
		var cur strings.Builder
		for i, r := range part {
			if i > 0 && unicode.IsUpper(r) && !unicode.IsUpper(rune(part[i-1])) {
				if cur.Len() > 0 {
					words = append(words, cur.String())
					cur.Reset()
				}
			}
			cur.WriteRune(r)
		}
		if cur.Len() > 0 {
			words = append(words, cur.String())
		}
	}
	return words
}

func ToPascal(s string) string {
	words := splitWords(s)
	var b strings.Builder
	for _, w := range words {
		if len(w) == 0 {
			continue
		}
		b.WriteString(strings.ToUpper(w[:1]) + strings.ToLower(w[1:]))
	}
	if b.Len() == 0 {
		return "Item"
	}
	return b.String()
}

func ToCamel(s string) string {
	p := ToPascal(s)
	if len(p) == 0 {
		return "item"
	}
	return strings.ToLower(p[:1]) + p[1:]
}

func ToKebab(s string) string {
	words := splitWords(s)
	for i := range words {
		words[i] = strings.ToLower(words[i])
	}
	return strings.Join(words, "-")
}

func ToSnake(s string) string {
	words := splitWords(s)
	for i := range words {
		words[i] = strings.ToLower(words[i])
	}
	return strings.Join(words, "_")
}

func MapTSType(dt string) string {
	switch strings.ToLower(strings.TrimSpace(dt)) {
	case "integer", "longinteger", "long_integer", "decimal", "currency":
		return "number"
	case "boolean":
		return "boolean"
	case "date", "datetime", "date_time", "time", "text", "email", "phonenumber", "phone_number", "environment":
		return "string"
	case "binary":
		return "Uint8Array"
	case "identifier":
		return "number | string"
	case "list":
		return "unknown[]"
	case "record", "structure":
		return "Record<string, unknown>"
	default:
		return "string"
	}
}

type rawTypeRef struct {
	DataType       string `json:"dataType"`
	RefEntityID    string `json:"refEntityId"`
	RefStructureID string `json:"refStructureId"`
}

type rawParam struct {
	ID             string      `json:"id"`
	Name           string      `json:"name"`
	DataType       string      `json:"dataType"`
	RefEntityID    string      `json:"refEntityId"`
	RefStructureID string      `json:"refStructureId"`
	Item           *rawTypeRef `json:"item"`
	Value          string      `json:"value"`
}

func (rp rawParam) toIRParam() IRParam {
	out := IRParam{
		ID:             rp.ID,
		Name:           rp.Name,
		DataType:       rp.DataType,
		RefEntityID:    rp.RefEntityID,
		RefStructureID: rp.RefStructureID,
		Value:          rp.Value,
	}
	if rp.Item != nil {
		out.Item = &IRTypeRef{
			DataType:       rp.Item.DataType,
			RefEntityID:    rp.Item.RefEntityID,
			RefStructureID: rp.Item.RefStructureID,
		}
	}
	return out
}

func (ir IRProject) FindStructure(id string) (IRStructure, bool) {
	if id == "" {
		return IRStructure{}, false
	}
	for _, s := range ir.Structures {
		if s.ID == id {
			return s, true
		}
	}
	return IRStructure{}, false
}

func (ir IRProject) FindEntity(id string) (IREntity, bool) {
	if id == "" {
		return IREntity{}, false
	}
	for _, e := range ir.Entities {
		if e.ID == id {
			return e, true
		}
	}
	return IREntity{}, false
}

func (ir IRProject) RoleNameByID(id string) string {
	for _, r := range ir.RoleDefs {
		if r.ID == id {
			return r.Name
		}
	}
	return id
}

func (ir IRProject) FindServerAction(id string) (IRFlow, bool) {
	for _, sa := range ir.ServerActions {
		if sa.ID == id {
			return sa, true
		}
	}
	return IRFlow{}, false
}

func (ir IRProject) FindRepositoryAction(id string) (IRFlow, bool) {
	for _, ra := range ir.RepositoryActions {
		if ra.ID == id {
			return ra, true
		}
	}
	return IRFlow{}, false
}

func (ir IRProject) FindWorkflow(id string) (IRFlow, bool) {
	for _, wf := range ir.Workflows {
		if wf.ID == id {
			return wf, true
		}
	}
	return IRFlow{}, false
}

func (ir IRProject) FindEnvVar(id string) (IREnvVar, bool) {
	for _, ev := range ir.Environments {
		if ev.ID == id {
			return ev, true
		}
	}
	return IREnvVar{}, false
}

func (ir IRProject) EntityIdentifierTSType(entityID string) string {
	ent, ok := ir.FindEntity(entityID)
	if !ok {
		return "number | string"
	}
	for _, a := range ent.Attributes {
		if strings.EqualFold(a.Name, "id") {
			return MapTSType(a.DataType)
		}
	}
	return "number"
}

func MapSQLType(dt, engine string) string {
	switch strings.ToLower(strings.TrimSpace(dt)) {
	case "integer":
		return "INTEGER"
	case "longinteger":
		return "BIGINT"
	case "decimal", "currency":
		return "NUMERIC(18,2)"
	case "boolean":
		if engine == "mysql" || engine == "mariadb" {
			return "TINYINT(1)"
		}
		return "BOOLEAN"
	case "date":
		return "DATE"
	case "datetime":
		return "TIMESTAMP"
	default:
		return "TEXT"
	}
}

// FolderPath resolves a Studio folderId (including up to 2 levels of nesting) into a clean kebab-case subpath.
func (ir IRProject) FolderPath(folderID string) string {
	if folderID == "" {
		return ""
	}
	byID := make(map[string]IRFolder, len(ir.Folders))
	for _, f := range ir.Folders {
		byID[f.ID] = f
	}
	var parts []string
	seen := map[string]bool{}
	curID := folderID
	for curID != "" && !seen[curID] && len(parts) < 3 {
		seen[curID] = true
		f, ok := byID[curID]
		if !ok {
			break
		}
		slug := ToKebab(f.Name)
		if slug != "" {
			parts = append([]string{slug}, parts...)
		}
		curID = f.ParentID
	}
	return path.Join(parts...)
}

// JoinFilePath joins baseDir, optional folderSubpath, and fileName using clean forward slashes.
func JoinFilePath(baseDir, folderSubpath, fileName string) string {
	if folderSubpath == "" {
		return path.Join(baseDir, fileName)
	}
	return path.Join(baseDir, folderSubpath, fileName)
}

// RelativeImport computes an ESM-compatible relative import path (always starting with "./" or "../")
// from fromFilePath to targetFilePath (e.g. "src/repository/entities/hr/leave.repository.ts" -> "src/data/entities/hr/leave.entity.js").
func RelativeImport(fromFilePath, targetFilePath string) string {
	fromDir := path.Dir(fromFilePath)
	rel := relativePosix(fromDir, targetFilePath)
	if !strings.HasPrefix(rel, ".") {
		rel = "./" + rel
	}
	return rel
}

func relativePosix(fromDir, target string) string {
	fromParts := strings.Split(path.Clean(fromDir), "/")
	toParts := strings.Split(path.Clean(target), "/")
	common := 0
	for common < len(fromParts) && common < len(toParts) && fromParts[common] == toParts[common] {
		common++
	}
	var out []string
	for i := common; i < len(fromParts); i++ {
		if fromParts[i] != "." && fromParts[i] != "" {
			out = append(out, "..")
		}
	}
	out = append(out, toParts[common:]...)
	return strings.Join(out, "/")
}

// MergeDatabaseProject merges an imported Database project's engine, folders, entities, and structures into p.
func (p *IRProject) MergeDatabaseProject(dbIR IRProject) {
	if !p.HasExplicitDatabase && dbIR.DatabaseEngine != "" {
		p.DatabaseEngine = dbIR.DatabaseEngine
		if p.DatabaseHost == "" {
			p.DatabaseHost = dbIR.DatabaseHost
		}
		if p.DatabasePort == 0 {
			p.DatabasePort = dbIR.DatabasePort
		}
		if p.DatabaseName == "" {
			p.DatabaseName = dbIR.DatabaseName
		}
		if p.DatabaseUser == "" {
			p.DatabaseUser = dbIR.DatabaseUser
		}
		if p.DatabaseSchema == "" {
			p.DatabaseSchema = dbIR.DatabaseSchema
		}
	}
	if p.DatabaseSourceID == "" {
		p.DatabaseSourceID = dbIR.ID
		p.DatabaseSourceName = dbIR.Name
	}

	extExists := false
	for _, existing := range p.ExternalDatabases {
		if existing.ID == dbIR.ID {
			extExists = true
			break
		}
	}
	if !extExists && dbIR.ID != "" {
		extEngine := dbIR.DatabaseEngine
		if extEngine == "" {
			extEngine = dbIR.StackID
		}
		if extEngine == "" {
			extEngine = "postgres"
		}
		p.ExternalDatabases = append(p.ExternalDatabases, IRExternalDatabase{
			ID:       dbIR.ID,
			Name:     dbIR.Name,
			Engine:   extEngine,
			Host:     dbIR.DatabaseHost,
			Port:     dbIR.DatabasePort,
			Database: dbIR.DatabaseName,
			Username: dbIR.DatabaseUser,
			Schema:   dbIR.DatabaseSchema,
		})
	}

	seenFolders := make(map[string]bool, len(p.Folders))
	for _, f := range p.Folders {
		seenFolders[f.ID] = true
	}
	for _, f := range dbIR.Folders {
		if f.ID != "" && !seenFolders[f.ID] {
			seenFolders[f.ID] = true
			p.Folders = append(p.Folders, f)
		}
	}

	importFolders := make(map[string]string)
	explicitEntityIDs := make(map[string]bool)
	hasWildcardImport := false
	for _, ref := range p.ImportedTables {
		if ref.ProjectID != dbIR.ID {
			continue
		}
		if ref.EntityID == "" {
			hasWildcardImport = true
			continue
		}
		explicitEntityIDs[ref.EntityID] = true
		if ref.FolderID != "" {
			importFolders[ref.EntityID] = ref.FolderID
		}
	}

	seenEntities := make(map[string]bool, len(p.Entities))
	for _, e := range p.Entities {
		seenEntities[strings.ToLower(e.Name)] = true
	}
	for _, e := range dbIR.Entities {
		if len(explicitEntityIDs) > 0 && !hasWildcardImport && !explicitEntityIDs[e.ID] {
			continue
		}
		key := strings.ToLower(e.Name)
		if key != "" && !seenEntities[key] {
			seenEntities[key] = true
			if fid, ok := importFolders[e.ID]; ok {
				e.FolderID = fid
			}
			p.Entities = append(p.Entities, e)
		}
	}

	seenStructures := make(map[string]bool, len(p.Structures))
	for _, s := range p.Structures {
		seenStructures[strings.ToLower(s.Name)] = true
	}
	for _, s := range dbIR.Structures {
		key := strings.ToLower(s.Name)
		if key != "" && !seenStructures[key] {
			seenStructures[key] = true
			p.Structures = append(p.Structures, s)
		}
	}
}

// HTMLEscapeText escapes text for safe embedding inside HTML/JSX elements and attributes.
func HTMLEscapeText(s string) string {
	r := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	)
	return r.Replace(s)
}

// splitDataURL reads `data:<mime>;base64,<payload>`.
func splitDataURL(value string) (payload, mime string, ok bool) {
	rest, found := strings.CutPrefix(value, "data:")
	if !found {
		return "", "", false
	}
	head, body, found := strings.Cut(rest, ",")
	if !found || !strings.HasSuffix(head, ";base64") {
		return "", "", false
	}
	return body, strings.TrimSuffix(head, ";base64"), true
}

var assetNameChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// SafeAssetFileName is a file name that is safe on disk and in a URL, with an extension from the file or its type.
func SafeAssetFileName(fileName, name, mime string) string {
	base := strings.TrimSpace(fileName)
	if base == "" {
		base = name
	}
	base = assetNameChars.ReplaceAllString(path.Base(base), "-")
	base = strings.Trim(base, "-.")
	if base == "" {
		base = "asset"
	}
	if path.Ext(base) == "" {
		switch mime {
		case "image/png":
			base += ".png"
		case "image/jpeg":
			base += ".jpg"
		case "image/webp":
			base += ".webp"
		case "image/svg+xml":
			base += ".svg"
		case "image/gif":
			base += ".gif"
		case "font/woff2":
			base += ".woff2"
		}
	}
	return base
}
