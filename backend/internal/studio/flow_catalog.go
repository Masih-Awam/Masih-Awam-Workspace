package studio

import (
	"slices"
	"strings"
)

// FlowNodeDef describes a canonical Studio flow node aligned 1:1 with apps/src/domain/flow-nodes.ts.
type FlowNodeDef struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Description    string            `json:"description"`
	Category       string            `json:"category"` // Control | Data | Logic | Service | Other
	Layers         []string          `json:"layers"`
	HasInput       bool              `json:"hasInput"`
	Ports          []string          `json:"ports"`
	InPalette      bool              `json:"inPalette"`
	BlockOnly      bool              `json:"blockOnly,omitempty"`
	NeedsServer    bool              `json:"needsServerLogic,omitempty"`
	Protocol       string            `json:"protocol,omitempty"`
	PropertySchema map[string]string `json:"propertySchema,omitempty"`
}

// LegacyFlowNodeAliases documents removed/shorthand flow node IDs and their canonical replacements.
var LegacyFlowNodeAliases = map[string][]string{
	"httpRequest": {"callExternalService", "callServiceOperation"},
}

var (
	layerLogicOnly    = []string{"serverAction"}
	layerWorkflowOnly = []string{"workflow"}
	layerServerLogic  = []string{"serverAction", "workflow"}
	layerClientOnly   = []string{"clientAction"}
	layerAnyLogic     = []string{"serverAction", "clientAction", "workflow"}
	layerDataOnly     = []string{"repositoryAction"}
	layerServiceOnly  = []string{"externalService"}
	layerOutsideLogic = []string{"repositoryAction", "externalService"}
	layerActionFlows  = []string{"serverAction", "repositoryAction", "externalService", "clientAction"}
	layerEveryFlow    = []string{"serverAction", "repositoryAction", "externalService", "clientAction", "workflow"}
)

var canonicalFlowNodeDefs = []FlowNodeDef{
	// --- 7 Service protocol nodes ---
	{
		ID:          "restService",
		Name:        "REST",
		Description: "External REST service connection and operation configuration.",
		Category:    "Service",
		Layers:      layerServiceOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		Protocol:    "rest",
	},
	{
		ID:          "grpcService",
		Name:        "gRPC",
		Description: "External gRPC service connection and RPC configuration.",
		Category:    "Service",
		Layers:      layerServiceOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		Protocol:    "grpc",
	},
	{
		ID:          "mcpService",
		Name:        "MCP",
		Description: "External Model Context Protocol (MCP) service connection configuration.",
		Category:    "Service",
		Layers:      layerServiceOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		Protocol:    "mcp",
	},
	{
		ID:          "httpStreamService",
		Name:        "HTTP Stream",
		Description: "External HTTP streaming (SSE/NDJSON) service connection configuration.",
		Category:    "Service",
		Layers:      layerServiceOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		Protocol:    "httpStream",
	},
	{
		ID:          "websocketService",
		Name:        "WebSocket",
		Description: "External WebSocket service connection configuration.",
		Category:    "Service",
		Layers:      layerServiceOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		Protocol:    "websocket",
	},
	{
		ID:          "mqttService",
		Name:        "MQTT",
		Description: "External MQTT broker publish/subscribe configuration.",
		Category:    "Service",
		Layers:      layerServiceOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		Protocol:    "mqtt",
	},
	{
		ID:          "amqpService",
		Name:        "AMQP",
		Description: "External AMQP broker publish/consume configuration.",
		Category:    "Service",
		Layers:      layerServiceOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		Protocol:    "amqp",
	},

	// --- 31 explicit core NodeTypes ---
	{
		ID:          "start",
		Name:        "Start",
		Description: "Entry node of a flow.",
		Category:    "Control",
		Layers:      layerEveryFlow,
		HasInput:    false,
		Ports:       []string{"out"},
		InPalette:   false,
	},
	{
		ID:          "end",
		Name:        "End",
		Description: "Normal termination node of a flow.",
		Category:    "Control",
		Layers:      layerEveryFlow,
		HasInput:    true,
		Ports:       []string{},
		InPalette:   true,
	},
	{
		ID:          "assign",
		Name:        "Assign",
		Description: "Assigns expressions to local or output variables.",
		Category:    "Data",
		Layers:      layerEveryFlow,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"assignments": "Array of { target, value } variable assignment expressions",
		},
	},
	{
		ID:          "if",
		Name:        "If",
		Description: "Conditional branch with true and false outgoing edges.",
		Category:    "Control",
		Layers:      layerEveryFlow,
		HasInput:    true,
		Ports:       []string{"true", "false"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"condition": "Boolean expression evaluated to choose true or false port",
		},
	},
	{
		ID:          "switch",
		Name:        "Switch",
		Description: "Multi-way conditional branch; exits are each configured case plus otherwise.",
		Category:    "Control",
		Layers:      layerEveryFlow,
		HasInput:    true,
		Ports:       []string{"otherwise"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"cases": "Ordered list of { id, label, condition } branches; outgoing port matches case id or 'otherwise'",
		},
	},
	{
		ID:          "forEach",
		Name:        "For Each",
		Description: "Iterates over a list variable using 'each' for loop body and 'done' when finished.",
		Category:    "Control",
		Layers:      layerEveryFlow,
		HasInput:    true,
		Ports:       []string{"each", "done"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"source": "Record list variable reference",
		},
	},
	{
		ID:          "raiseException",
		Name:        "Raise Exception",
		Description: "Raises a typed HTTP/domain exception mapped to RFC 9457 Problem Details.",
		Category:    "Control",
		Layers:      layerActionFlows,
		HasInput:    true,
		Ports:       []string{},
		InPalette:   true,
		PropertySchema: map[string]string{
			"status":    "HTTP status code (serverAction only, e.g. 400, 401, 403, 404, 409, 422, 500)",
			"message":   "Message expression (serverAction, clientAction, workflow)",
			"challenge": "Optional WWW-Authenticate header value (serverAction only)",
		},
	},
	{
		ID:          "exceptionHandler",
		Name:        "Exception Handler",
		Description: "Entry node for catching exceptions in repositoryAction and externalService flows.",
		Category:    "Control",
		Layers:      layerOutsideLogic,
		HasInput:    false,
		Ports:       []string{"out"},
		InPalette:   true,
	},
	{
		ID:          "runServerAction",
		Name:        "Run Server Action",
		Description: "Invokes a serverAction in the project (serverAction, workflow, or full-stack clientAction).",
		Category:    "Logic",
		Layers:      layerAnyLogic,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		NeedsServer: true,
		PropertySchema: map[string]string{
			"actionId": "Target serverAction element ID",
			"inputs":   "Map of 'in:<paramId>' to expression",
			"outputs":  "Map of 'out:<paramId>' to target variable",
		},
	},
	{
		ID:          "runClientAction",
		Name:        "Run Client Action",
		Description: "Invokes another clientAction.",
		Category:    "Logic",
		Layers:      layerClientOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"actionId": "Target clientAction element ID",
			"inputs":   "Map of 'in:<paramId>' to expression",
			"outputs":  "Map of 'out:<paramId>' to target variable",
		},
	},
	{
		ID:          "runRepositoryAction",
		Name:        "Run Repository Action",
		Description: "Invokes a repositoryAction from serverAction logic.",
		Category:    "Logic",
		Layers:      layerLogicOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"actionId": "Target repositoryAction element ID",
			"inputs":   "Map of 'in:<paramId>' to expression",
			"outputs":  "Map of 'out:<paramId>' to target variable",
		},
	},
	{
		ID:          "entityAction",
		Name:        "Table Action",
		Description: "Runs a single-table CRUD action inside a repositoryAction.",
		Category:    "Data",
		Layers:      layerDataOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"entityId": "Target entity element ID",
			"action":   "CRUD action: get, list, create, update, delete, createOrUpdate",
			"filter":   "Optional record filter expression",
			"values":   "Record values expression for writes",
		},
	},
	{
		ID:          "aggregate",
		Name:        "Aggregate",
		Description: "Structured, database-agnostic multi-source query with joins, filters, grouping, metrics, sorting, and output pagination.",
		Category:    "Data",
		Layers:      layerDataOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"entityId":       "Primary source entity ID",
			"alias":          "Alias for the primary source table",
			"sources":        "Logical source table list (primary entityId/alias plus joined sources)",
			"joins":          "Array of { type: 'inner'|'left'|'right', entityId, alias, on } join specs",
			"filters":        "Array of WHERE filter predicates (field, op, value/param)",
			"groupBy":        "Comma-separated or structured list of grouping columns",
			"metrics":        "Array of aggregations ({ fn: 'count'|'sum'|'avg'|'min'|'max', field, alias })",
			"sorts":          "Array of ORDER BY specs ({ field, dir: 'asc'|'desc' })",
			"output":         "Output projection/structure mapping returned by the aggregate",
			"limit":          "Maximum rows to return (alias for maxRecords)",
			"maxRecords":     "Maximum rows to return",
			"offset":         "Number of rows to skip",
			"distinct":       "Boolean ('true'|'false') for DISTINCT rows",
			"includeDeleted": "Boolean ('true'|'false') to include soft-deleted rows",
		},
	},
	{
		ID:          "sql",
		Name:        "SQL",
		Description: "Executes a parameterized SQL query against a target entity's database inside a repositoryAction.",
		Category:    "Data",
		Layers:      layerDataOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"entityId": "Target entity ID identifying the database connection",
			"sql":      "Parameterized SQL query text using @param placeholders",
			"params":   "Map/list of SQL parameter bindings",
			"readOnly": "Boolean ('true'|'false') for read-only transaction",
			"maxRows":  "Maximum number of rows returned",
		},
	},
	{
		ID:          "navigate",
		Name:        "Navigate",
		Description: "Navigates to another screen in a clientAction.",
		Category:    "Control",
		Layers:      layerClientOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"screenId": "Target screen element ID",
		},
	},
	{
		ID:          "feedbackMessage",
		Name:        "Feedback Message",
		Description: "Shows a toast notification in a clientAction.",
		Category:    "Other",
		Layers:      layerClientOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"message":     "Quoted expression or variable for notification message",
			"messageType": "info | success | warning | error",
		},
	},
	{
		ID:          "runLater",
		Name:        "Run Later",
		Description: "Enqueues an asynchronous serverAction with retry/backoff policy.",
		Category:    "Logic",
		Layers:      layerLogicOnly,
		HasInput:    true,
		Ports:       []string{"scheduled", "exhausted"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"actionId": "Target serverAction element ID",
			"inputs":   "Map of 'in:<paramId>' to expression",
			"wait":     "Initial delay duration",
			"backoff":  "Backoff strategy",
			"maxWait":  "Maximum delay duration between retries",
			"attempts": "Maximum number of retry attempts",
		},
	},
	{
		ID:          "checkRole",
		Name:        "Check Role",
		Description: "Branches on whether the caller holds the specified role.",
		Category:    "Logic",
		Layers:      layerLogicOnly,
		HasInput:    true,
		Ports:       []string{"denied", "granted"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"roleId": "Target role element ID",
		},
	},
	{
		ID:          "crypto",
		Name:        "Crypto",
		Description: "Performs hashing, password verification, signing, or token operations.",
		Category:    "Logic",
		Layers:      layerLogicOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"operation":   "Cryptographic operation identifier",
			"algorithm":   "Cryptographic algorithm identifier",
			"input":       "Input expression",
			"hash":        "Stored hash expression for verification",
			"secretEnvId": "Environment variable element ID holding secret key",
			"expiresIn":   "Token expiration in seconds",
		},
	},
	{
		ID:          "wait",
		Name:        "Wait",
		Description: "Pauses a workflow for a duration or until an external event arrives.",
		Category:    "Control",
		Layers:      layerWorkflowOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"mode":        "duration | event",
			"wait":        "Wait duration",
			"eventName":   "External event name to await",
			"timeout":     "Timeout duration",
			"testOutcome": "Outcome used during test runs",
		},
	},
	{
		ID:          "humanApproval",
		Name:        "Approval",
		Description: "Suspends a workflow awaiting approval or rejection by a role.",
		Category:    "Logic",
		Layers:      layerWorkflowOnly,
		HasInput:    true,
		Ports:       []string{"approved", "rejected"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"roleId":      "Approver role element ID",
			"summary":     "Task summary expression",
			"useTimeout":  "Boolean ('true'|'false') to enable timeout",
			"timeout":     "Approval timeout duration",
			"testOutcome": "Outcome used during test runs",
		},
	},
	{
		ID:          "startWorkflow",
		Name:        "Start Workflow",
		Description: "Starts a workflow instance from a serverAction or another workflow.",
		Category:    "Logic",
		Layers:      layerServerLogic,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"workflowId": "Target workflow element ID",
			"inputs":     "Map of 'in:<paramId>' to expression",
		},
	},
	{
		ID:          "triggerEvent",
		Name:        "Trigger Event",
		Description: "Emits a declared event from a clientAction belonging to a reusable block.",
		Category:    "Logic",
		Layers:      layerClientOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		BlockOnly:   true,
		PropertySchema: map[string]string{
			"eventId": "Block event ID",
			"args":    "Map of 'arg:<paramId>' to expression",
		},
	},
	{
		ID:          "callServiceOperation",
		Name:        "Call Service Operation",
		Description: "Calls an exposed backend service operation from a clientAction.",
		Category:    "Logic",
		Layers:      layerClientOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"serviceId":   "Exposed service element ID",
			"operationId": "Operation ID within the exposed service",
			"inputs":      "Map of 'in:<paramId>' to expression",
			"outputs":     "Map of 'out:<paramId>' to target variable",
		},
	},
	{
		ID:          "callExternalService",
		Name:        "Call External Service",
		Description: "Invokes an operation on an externalService from repositoryAction or externalService flows.",
		Category:    "Data",
		Layers:      layerOutsideLogic,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"serviceId":   "External service element ID",
			"operationId": "Operation ID within the external service",
			"inputs":      "Map of 'in:<paramId>' to expression",
			"outputs":     "Map of 'out:<paramId>' to target variable",
			"keepGoing":   "Boolean ('true'|'false') to continue on 4xx responses instead of raising",
		},
	},
	{
		ID:          "jsonSerialize",
		Name:        "JSON Serialize",
		Description: "Serializes a variable or structure to JSON text.",
		Category:    "Data",
		Layers:      layerOutsideLogic,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"data": "Variable reference to serialize",
		},
	},
	{
		ID:          "jsonDeserialize",
		Name:        "JSON Deserialize",
		Description: "Deserializes JSON text into a typed target variable.",
		Category:    "Data",
		Layers:      layerOutsideLogic,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"json":   "Source JSON text variable/expression",
			"target": "Target variable reference",
		},
	},
	{
		ID:          "httpInformational",
		Name:        "Informational Response",
		Description: "Sends a 1xx informational HTTP response status in a serverAction.",
		Category:    "Control",
		Layers:      layerLogicOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"status": "1xx HTTP status code",
		},
	},
	{
		ID:          "httpResponse",
		Name:        "HTTP Response",
		Description: "Sends an explicit HTTP status, optional body, and optional Location header in a serverAction.",
		Category:    "Control",
		Layers:      layerLogicOnly,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"status":   "HTTP status code",
			"body":     "Optional response body expression",
			"location": "Optional Location header expression",
		},
	},
	{
		ID:          "log",
		Name:        "Log Message",
		Description: "Emits a structured log entry with severity.",
		Category:    "Other",
		Layers:      layerEveryFlow,
		HasInput:    true,
		Ports:       []string{"out"},
		InPalette:   true,
		PropertySchema: map[string]string{
			"message":  "Log message expression",
			"severity": "debug | info | warn | error",
		},
	},
	{
		ID:          "comment",
		Name:        "Comment",
		Description: "Non-executable annotation node on a flow canvas.",
		Category:    "Other",
		Layers:      layerEveryFlow,
		HasInput:    false,
		Ports:       []string{},
		InPalette:   true,
		PropertySchema: map[string]string{
			"text": "Annotation text",
		},
	},
}

var flowNodeDefIndex = func() map[string]FlowNodeDef {
	idx := make(map[string]FlowNodeDef, len(canonicalFlowNodeDefs))
	for _, def := range canonicalFlowNodeDefs {
		idx[def.ID] = def
	}
	return idx
}()

// FlowNodeDefs returns copies of all canonical Studio flow node definitions (31 core + 7 service).
func FlowNodeDefs() []FlowNodeDef {
	out := make([]FlowNodeDef, len(canonicalFlowNodeDefs))
	for i, def := range canonicalFlowNodeDefs {
		out[i] = cloneFlowNodeDef(def)
	}
	return out
}

// LookupFlowNodeDef returns the canonical flow node definition for nodeType if known.
func LookupFlowNodeDef(nodeType string) (FlowNodeDef, bool) {
	def, ok := flowNodeDefIndex[strings.TrimSpace(nodeType)]
	if !ok {
		return FlowNodeDef{}, false
	}
	return cloneFlowNodeDef(def), true
}

// IsValidFlowNodePort reports whether port is a valid outgoing edge port for nodeType.
// For "switch", both "otherwise" and any non-empty case port ID are accepted.
func IsValidFlowNodePort(nodeType, port string) bool {
	def, ok := flowNodeDefIndex[strings.TrimSpace(nodeType)]
	if !ok {
		return false
	}
	p := strings.TrimSpace(port)
	if p == "" {
		return false
	}
	if def.ID == "switch" {
		return true
	}
	return slices.Contains(def.Ports, p)
}

func cloneFlowNodeDef(def FlowNodeDef) FlowNodeDef {
	out := def
	out.Layers = slices.Clone(def.Layers)
	out.Ports = slices.Clone(def.Ports)
	if def.PropertySchema != nil {
		out.PropertySchema = make(map[string]string, len(def.PropertySchema))
		for k, v := range def.PropertySchema {
			out.PropertySchema[k] = v
		}
	}
	return out
}
