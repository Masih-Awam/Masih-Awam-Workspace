// Package codegen parses Studio project JSON into a language-agnostic Intermediate Representation (IR)
// and emits Clean Architecture source code, migrations, tests, and ZIP archives.
package ir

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
	DependencyOverrides    map[string]string
	TestSuites             []IRTestSuite
	Screens                []IRScreen
	Blocks                 []IRBlock
	DesignSystemID         string
	UiComponents           []IRUiComponent
	DesignTokens           *IRDesignTokens
	ClientActions          []IRFlow
	ClientVariables        []IRParam
	SessionVariables       []IRParam
	ServiceImports         []IRServiceImport
	// FontStylesheets are the Google Fonts stylesheets the screens' classes name fonts from.
	FontStylesheets []string
	// PrototypeCSS holds a linked prototype stylesheet CSS (`:root`, `[data-theme="dark"]`, `@media`, custom classes).
	PrototypeCSS string
	// MotionScript holds optional GSAP/Three.js page choreography executed in 1-Click Publish React builds.
	MotionScript string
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

// IRWidget represents a UI widget node on a Screen or Block.
type IRWidget struct {
	ID          string            `json:"id"`
	Type        string            `json:"type"`
	Name        string            `json:"name"`
	Classes     string            `json:"classes"`
	Props       map[string]string `json:"props"`
	Children    []IRWidget        `json:"children"`
	ComponentID string            `json:"componentId,omitempty"`
	Shadcn      string            `json:"shadcn,omitempty"`
}

// IRUiComponent represents a reusable UI Component (including built-in shadcn/ui components).
type IRUiComponent struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Widget  string            `json:"widget"`
	Shadcn  string            `json:"shadcn,omitempty"`
	Props   map[string]string `json:"props"`
	Classes string            `json:"classes"`
}

// IRDesignTokens holds the theme colors, fonts, and border radius for a project.
type IRDesignTokens struct {
	Colors map[string]string `json:"colors"`
	// DarkColors overrides the dark palette by the same color names; a name left out keeps the derived dark value.
	DarkColors map[string]string `json:"darkColors,omitempty"`
	// StylePreset names the visual style (`data-style` on the page); empty when not set.
	StylePreset string `json:"stylePreset,omitempty"`
	// The structural tokens, as CSS values; empty when not set. Density is a multiplier (`1`, `0.85`).
	BorderWidth   string            `json:"borderWidth,omitempty"`
	ShadowCard    string            `json:"shadowCard,omitempty"`
	ShadowControl string            `json:"shadowControl,omitempty"`
	BackdropBlur  string            `json:"backdropBlur,omitempty"`
	Density       string            `json:"density,omitempty"`
	Fonts         map[string]string `json:"fonts"`
	Radius        string            `json:"radius"`
	ContentWidth  string            `json:"contentWidth"`
	WideWidth     string            `json:"wideWidth"`
	IconLibrary   string            `json:"iconLibrary,omitempty"`
	IconWeight    string            `json:"iconWeight,omitempty"`
}

// IRScreen represents a frontend Screen page.
type IRScreen struct {
	ID        string
	Name      string
	FolderID  string
	Route     string
	Access    string
	ColorMode string
	HTML      string
	Shell     string
	Inputs    []IRParam
	Locals    []IRParam
	Handlers  map[string]string
	Widgets   []IRWidget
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
	AuthType     string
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
	ID         string
	Name       string
	DataType   string
	Value      string
	Visibility EnvVisibility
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

type IRPlaywrightStep struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	Target string `json:"target"`
	Value  string `json:"value,omitempty"`
}

type IRTestCase struct {
	ID           string
	Name         string
	TargetID     string
	RoleID       string
	Inputs       map[string]any
	InitialState map[string]any
	AuthInputs   map[string]any
	Stubs        []IRTestActionStub
	DbStub       *IRTestDbStub
	Steps        []IRPlaywrightStep
	Assertions   []IRTestAssertion
}
