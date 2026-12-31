// Package projectdb is the contract between the app, the sandbox and the database connectors: the request and result
// types, and the checks every connector shares. It has no database driver.
package projectdb

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// ComputePlanFingerprint computes a deterministic SHA-256 fingerprint of a migration plan
// so connectors can enforce fingerprint preconditions before executing any DDL.
func ComputePlanFingerprint(engine string, stmts []Statement) string {
	payload, _ := json.Marshal(struct {
		Engine     string      `json:"engine"`
		Statements []Statement `json:"statements"`
	}{Engine: strings.ToLower(strings.TrimSpace(engine)), Statements: stmts})
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// Request is what the new-project form sends. The password is used for the test and never stored or logged.
type Request struct {
	Engine   string `json:"engine"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Database string `json:"database"`
	Username string `json:"username"`
	Password string `json:"password"`
	SSL      SSL    `json:"ssl"`
	// ProjectID scopes SQLite preflight/execution to the authorized project's storage root.
	// It is never trusted for authorization on its own; callers must verify ownership.
	ProjectID string `json:"projectId,omitempty"`
}

// ProbeProject is the isolated scratch scope used for new-project SQLite preflight when
// no project exists yet. It never migrates or reads legacy/other-project files.
const ProbeProject = "_probe"

// SSL carries the encryption mode and the PEM text of any certificates the user picked.
type SSL struct {
	Mode string `json:"mode"`
	CA   string `json:"ca"`
	Cert string `json:"cert"`
	Key  string `json:"key"`
}

type Result struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
	// Encrypted says whether the connection used TLS. The form does not print it; tests and callers can read it.
	Encrypted bool `json:"encrypted,omitempty"`
	// Schemas are the schemas of the database the user may use, read from the server after a PostgreSQL test.
	// The form offers exactly these, so a schema can only be picked if it really exists.
	Schemas []string `json:"schemas,omitempty"`
}

// Config limits what a connector may reach. A test is a request made on a user's behalf, so it only dials hosts the
// administrator listed, and only opens files below Dir.
type Config struct {
	// Hosts is the allow-list of server names a PostgreSQL connection may use (the shared database).
	Hosts []string
	// Dir is the folder SQLite project files live in.
	Dir string
	// Project scopes SQLite file resolution to a single project folder below Dir.
	// When empty, connectors operate directly in Dir for standalone CLI use and legacy tests.
	Project string
	// LegacyReadOnly is set only for an authorized read-only preflight of a uniquely
	// owned legacy SQLite file; it never authorizes migration or writes.
	LegacyReadOnly bool
	// ScopeRoot is the single writable project database directory passed by sandboxd
	// to the SQLite connector for kernel-level confinement.
	ScopeRoot string
}

// Column is one attribute of a project table, as the editor models it.
type Column struct {
	Name string `json:"name"`
	// Type is the editor's data type id: text, integer, longInteger, decimal, currency, boolean, date, time,
	// dateTime, email, phoneNumber, binary or identifier (a reference to another table).
	Type       string `json:"type"`
	Length     int    `json:"length"`
	Mandatory  bool   `json:"mandatory"`
	Default    string `json:"default"`
	AutoNumber bool   `json:"autoNumber"`
	Unique     bool   `json:"unique"`
	// RefTable names the table an identifier column points at; DeleteRule is protect, delete or ignore.
	RefSchema  string `json:"refSchema,omitempty"`
	RefTable   string `json:"refTable"`
	DeleteRule string `json:"deleteRule"`
	// System is "audit" for CreatedAt/UpdatedAt and "softDelete" for DeletedAt, columns the platform manages.
	System string `json:"system"`
}

// Table is a project table. Every table also gets an automatic "Id" primary key.
type Table struct {
	Schema  string   `json:"schema,omitempty"`
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
}

// Statement is one step of a plan.
type Statement struct {
	Schema string `json:"schema,omitempty"`
	Table  string `json:"table,omitempty"`
	Action string `json:"action"`
	// SQL is empty for a skipped table. It is generated here, never taken from the browser.
	SQL         string `json:"sql,omitempty"`
	DownSQL     string `json:"downSql,omitempty"`
	Destructive bool   `json:"destructive,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

// ApplyRequest asks to create a project's tables in a PostgreSQL schema.
type ApplyRequest struct {
	Connection Request `json:"connection"`
	Schema     string  `json:"schema"`
	Tables     []Table `json:"tables"`
	// DryRun only builds and returns the plan. Nothing is changed.
	DryRun bool `json:"dryRun"`
}

type ApplyResult struct {
	OK         bool        `json:"ok"`
	Message    string      `json:"message"`
	Applied    bool        `json:"applied"`
	Statements []Statement `json:"statements,omitempty"`
}

const (
	MaxField    = 256
	MaxPassword = 1024
	MaxPEM      = 32 * 1024
)

var hostName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)

// ComingSoon lists any engines without a connector yet (currently all 4 supported engines have connectors).
var ComingSoon = map[string]string{}

// Fail is a refusal with a message for the person filling in the form.
func Fail(format string, args ...any) Result { return Result{Message: fmt.Sprintf(format, args...)} }

func HasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// CheckHost validates a server name and applies the allow-list. It returns nil when the host may be used.
func CheckHost(cfg Config, host string) *Result {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" || len(host) > 253 || !hostName.MatchString(host) {
		r := Fail("Use a host name without spaces or slashes.")
		return &r
	}
	if len(cfg.Hosts) == 0 {
		r := Fail("No database servers are allowed yet. Ask the administrator to set PROJECT_DB_HOSTS.")
		return &r
	}
	if !slices.Contains(cfg.Hosts, host) {
		r := Fail("This server may not connect to %q. Allowed servers: %s.", host, strings.Join(cfg.Hosts, ", "))
		return &r
	}
	return nil
}

// ConfigFromEnv reads the limits a connector runs under. The sandbox passes them in the environment.
func ConfigFromEnv(getenv func(string) string) Config {
	cfg := Config{
		Dir:            getenv("PROJECT_DB_DIR"),
		Project:        getenv("PROJECT_DB_PROJECT"),
		LegacyReadOnly: getenv("PROJECT_DB_ALLOW_LEGACY_READ") == "1",
		ScopeRoot:      getenv("PROJECT_DB_SCOPE_ROOT"),
	}
	for _, h := range strings.Split(getenv("PROJECT_DB_HOSTS"), ",") {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			cfg.Hosts = append(cfg.Hosts, h)
		}
	}
	return cfg
}

// Item is one connector as the UI shows it.
type Item struct {
	Engine string `json:"engine"`
	Name   string `json:"name"`
	// Driver is the library the connector uses (pgx, go-sqlite); the versions below are that library's.
	Driver    string `json:"driver"`
	Bundled   string `json:"bundled"`
	Installed string `json:"installed,omitempty"`
	// Update is true when the bundled version is newer than the installed one. Skipped says it was declined.
	Update  bool `json:"update"`
	Skipped bool `json:"skipped"`

	// Explicit backend capability/version fields consumed by Workspace Settings.
	DriverVersion     string `json:"driverVersion,omitempty"`
	InstalledVersion  string `json:"installedVersion,omitempty"`
	TargetVersion     string `json:"targetVersion,omitempty"`
	Source            string `json:"source,omitempty"`
	Healthy           bool   `json:"healthy"`
	State             string `json:"state,omitempty"`
	Installable       bool   `json:"installable"`
	Updatable         bool   `json:"updatable"`
	Repairable        bool   `json:"repairable"`
	BlockedReason     string `json:"blockedReason,omitempty"`
	CompatibilityNote string `json:"compatibilityNote,omitempty"`
	InstalledSHA256   string `json:"installedSha256,omitempty"`
	TargetSHA256      string `json:"targetSha256,omitempty"`
	ErrorCode         string `json:"errorCode,omitempty"`
	HealthCheckedAt   string `json:"healthCheckedAt,omitempty"`
}

// ColumnInfo is a column of a real table, as the database reports it.
type ColumnInfo struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	// ReadOnly columns cannot be written here: the database fills them in (identity, auto number) or their type
	// cannot be edited as text.
	ReadOnly bool `json:"readOnly"`
}

// Data actions.
const (
	ActionTable    = "table"    // does the table exist, and what are its columns
	ActionList     = "list"     // one page of rows
	ActionInsert   = "insert"   // one new row
	ActionUpdate   = "update"   // change one row
	ActionDelete   = "delete"   // remove one row
	ActionApply    = "apply"    // create tables (dryRun previews them)
	ActionSchemas  = "schemas"  // list non-system schemas the user may access
	ActionSync     = "sync"     // full schema sync (create/alter/drop schemas, tables, columns, fks)
	ActionRollback = "rollback" // execute down SQL statements in one transaction
	ActionQuery    = "query"    // run an arbitrary SQL query from the DB client console
)

const (
	DefaultQueryRows     = 500
	MaxQueryRows         = 1000
	MaxQueryLength       = 64 * 1024
	MaxQueryPayloadBytes = 1400 * 1024
)

// DataRequest is one operation on a project's real database. The sandbox fills Connection from the stored one; the
// browser never supplies credentials for it. Table and column names are checked against the database itself.
type DataRequest struct {
	Action     string  `json:"action"`
	Connection Request `json:"connection"`
	Schema     string  `json:"schema"`
	Table      string  `json:"table"`
	// list
	Limit  int    `json:"limit,omitempty"`
	Offset int    `json:"offset,omitempty"`
	Search string `json:"search,omitempty"`
	Sort   string `json:"sort,omitempty"`
	Desc   bool   `json:"desc,omitempty"`
	// insert and update: column name to text value. An empty value means NULL for anything but text.
	Values map[string]string `json:"values,omitempty"`
	// update and delete: the row's Id.
	ID string `json:"id,omitempty"`
	// apply and sync
	Schemas                 []string    `json:"schemas,omitempty"`
	Tables                  []Table     `json:"tables,omitempty"`
	PreviousSchemas         []string    `json:"previousSchemas,omitempty"`
	PreviousTables          []Table     `json:"previousTables,omitempty"`
	RollbackStatements      []Statement `json:"rollbackStatements,omitempty"`
	ExpectedPlanFingerprint string      `json:"expectedPlanFingerprint,omitempty"`
	DryRun                  bool        `json:"dryRun,omitempty"`
	// query
	SQL      string    `json:"sql,omitempty"`
	Params   []*string `json:"params,omitempty"`
	ReadOnly bool      `json:"readOnly,omitempty"`
	MaxRows  int       `json:"maxRows,omitempty"`
}

// DataResult answers a DataRequest. Rows hold text; a nil cell is NULL.
type DataResult struct {
	OK      bool     `json:"ok"`
	Message string   `json:"message,omitempty"`
	Schemas []string `json:"schemas,omitempty"`
	// table
	Exists  bool         `json:"exists,omitempty"`
	Columns []ColumnInfo `json:"columns,omitempty"`
	// Writable is false for a table without an Id column: its rows can be read but not changed.
	Writable bool `json:"writable,omitempty"`
	// list
	Rows  [][]*string `json:"rows,omitempty"`
	Total int64       `json:"total,omitempty"`
	// insert
	ID string `json:"id,omitempty"`
	// apply
	Applied         bool        `json:"applied,omitempty"`
	PlanFingerprint string      `json:"planFingerprint,omitempty"`
	PlanMismatch    bool        `json:"planMismatch,omitempty"`
	Statements      []Statement `json:"statements,omitempty"`
	// query
	DurationMs   int64  `json:"durationMs,omitempty"`
	RowsAffected int64  `json:"rowsAffected,omitempty"`
	Truncated    bool   `json:"truncated,omitempty"`
	CommandTag   string `json:"commandTag,omitempty"`
}

// ConnectionInfo is what the sandbox says about a stored connection. It never contains the password or certificates.
type ConnectionInfo struct {
	Engine      string `json:"engine"`
	Host        string `json:"host,omitempty"`
	Port        int    `json:"port,omitempty"`
	Database    string `json:"database"`
	Username    string `json:"username,omitempty"`
	Schema      string `json:"schema,omitempty"`
	SSLMode     string `json:"sslMode,omitempty"`
	HasPassword bool   `json:"hasPassword"`
}

// SaveConnection is what the form's Save sends. Empty password and certificates keep the stored ones when the
// server identity (engine, host, port, database, user) is unchanged.
type SaveConnection struct {
	Request
	Schema string `json:"schema"`
}

// MaxPageSize bounds one page of rows.
const MaxPageSize = 200
