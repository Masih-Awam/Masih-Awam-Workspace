package ir

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

type rawProjectDoc struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Kind           string `json:"kind"`
	StackID        string `json:"stackId"`
	FrameworkID    string `json:"frameworkId"`
	DesignSystemID string `json:"designSystemId"`
	Database       *struct {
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
	ServiceImports      []IRServiceImport `json:"serviceImports"`
	FontStylesheets     []string          `json:"fontStylesheets"`
	PrototypeCSS        string            `json:"prototypeCss"`
	MotionScript        string            `json:"motionScript"`
	DependencyOverrides map[string]string `json:"dependencyOverrides"`
	Folders             []struct {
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
		DesignSystemID:         doc.DesignSystemID,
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
		DependencyOverrides:    doc.DependencyOverrides,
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
	ir.PrototypeCSS = doc.PrototypeCSS
	ir.MotionScript = doc.MotionScript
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
				if layer != "repository" && layer != "data" {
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
				switch fl.Kind {
				case "workflow":
					ir.Workflows = append(ir.Workflows, f)
				case "repositoryAction":
					ir.RepositoryActions = append(ir.RepositoryActions, f)
				case "serverAction":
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
				authType := ""
				authActionID := ""
				if svc.Auth != nil {
					authType = strings.TrimSpace(svc.Auth.Type)
					authActionID = strings.TrimSpace(svc.Auth.AuthActionID)
				}
				h := IRHandler{
					ID:           svc.ID,
					Name:         svc.Name,
					FolderID:     hdr.FolderID,
					Protocol:     svc.Protocol,
					BasePath:     svc.Address,
					AuthType:     authType,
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
				ID         string `json:"id"`
				Name       string `json:"name"`
				DataType   string `json:"dataType"`
				Value      string `json:"value"`
				Visibility string `json:"visibility"`
			}
			if err := json.Unmarshal(rawEl, &ev); err == nil && strings.TrimSpace(ev.Name) != "" {
				ir.Environments = append(ir.Environments, IREnvVar{
					ID:         ev.ID,
					Name:       ev.Name,
					DataType:   ev.DataType,
					Value:      ev.Value,
					Visibility: NormalizeEnvVisibility(ev.Visibility, ev.Name, ir.Kind),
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
				ID        string            `json:"id"`
				Name      string            `json:"name"`
				Route     string            `json:"route"`
				Access    string            `json:"access"`
				ColorMode string            `json:"colorMode"`
				HTML      string            `json:"html"`
				Shell     string            `json:"shell"`
				Inputs    []rawParam        `json:"inputs"`
				Locals    []rawParam        `json:"locals"`
				Handlers  map[string]string `json:"handlers"`
				Widgets   []IRWidget        `json:"widgets"`
			}
			if err := json.Unmarshal(rawEl, &sc); err == nil {
				screen := IRScreen{
					ID:        sc.ID,
					Name:      sc.Name,
					FolderID:  hdr.FolderID,
					Route:     sc.Route,
					Access:    sc.Access,
					ColorMode: sc.ColorMode,
					HTML:      sc.HTML,
					Shell:     sc.Shell,
					Handlers:  sc.Handlers,
					Widgets:   sc.Widgets,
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
		case "uiComponent":
			var uc struct {
				ID      string            `json:"id"`
				Name    string            `json:"name"`
				Widget  string            `json:"widget"`
				Shadcn  string            `json:"shadcn"`
				Props   map[string]string `json:"props"`
				Classes string            `json:"classes"`
			}
			if err := json.Unmarshal(rawEl, &uc); err == nil {
				ir.UiComponents = append(ir.UiComponents, IRUiComponent{
					ID:      uc.ID,
					Name:    uc.Name,
					Widget:  uc.Widget,
					Shadcn:  uc.Shadcn,
					Props:   uc.Props,
					Classes: uc.Classes,
				})
			}
		case "designTokens":
			var dt struct {
				Colors        map[string]string `json:"colors"`
				DarkColors    map[string]string `json:"darkColors"`
				StylePreset   string            `json:"stylePreset"`
				BorderWidth   string            `json:"borderWidth"`
				ShadowCard    string            `json:"shadowCard"`
				ShadowControl string            `json:"shadowControl"`
				BackdropBlur  string            `json:"backdropBlur"`
				Density       string            `json:"density"`
				Fonts         map[string]string `json:"fonts"`
				Radius        string            `json:"radius"`
				ContentWidth  string            `json:"contentWidth"`
				WideWidth     string            `json:"wideWidth"`
				IconLibrary   string            `json:"iconLibrary"`
				IconWeight    string            `json:"iconWeight"`
			}
			if err := json.Unmarshal(rawEl, &dt); err == nil {
				ir.DesignTokens = &IRDesignTokens{
					Colors:        dt.Colors,
					DarkColors:    dt.DarkColors,
					StylePreset:   dt.StylePreset,
					BorderWidth:   dt.BorderWidth,
					ShadowCard:    dt.ShadowCard,
					ShadowControl: dt.ShadowControl,
					BackdropBlur:  dt.BackdropBlur,
					Density:       dt.Density,
					Fonts:         dt.Fonts,
					Radius:        dt.Radius,
					ContentWidth:  dt.ContentWidth,
					WideWidth:     dt.WideWidth,
					IconLibrary:   dt.IconLibrary,
					IconWeight:    dt.IconWeight,
				}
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
					ID           string             `json:"id"`
					Name         string             `json:"name"`
					TargetID     string             `json:"targetId"`
					RoleID       string             `json:"roleId"`
					Inputs       map[string]any     `json:"inputs"`
					InitialState map[string]any     `json:"initialState"`
					AuthInputs   map[string]any     `json:"authInputs"`
					Stubs        []IRTestActionStub `json:"stubs"`
					DbStub       *IRTestDbStub      `json:"dbStub"`
					Steps        []IRPlaywrightStep `json:"steps"`
					Assertions   []IRTestAssertion  `json:"assertions"`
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
						ID:           c.ID,
						Name:         c.Name,
						TargetID:     c.TargetID,
						RoleID:       c.RoleID,
						Inputs:       c.Inputs,
						InitialState: c.InitialState,
						AuthInputs:   c.AuthInputs,
						Stubs:        c.Stubs,
						DbStub:       c.DbStub,
						Steps:        c.Steps,
						Assertions:   c.Assertions,
					})
				}
				ir.TestSuites = append(ir.TestSuites, suite)
			}
		}
	}
	ir.ResolveComponentWidgets()
	return ir, nil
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
