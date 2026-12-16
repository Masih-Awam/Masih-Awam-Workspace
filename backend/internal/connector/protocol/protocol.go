// Package protocol is how the sandbox talks to a connector program. A connector is a small executable for one
// database engine. It answers `--info` with who it is, and otherwise reads ONE JSON request on stdin, writes ONE
// JSON response on stdout and exits. Nothing else is shared, so a connector can be replaced, updated or killed.
package protocol

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"runtime/debug"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/projectdb"
)

// Info identifies a connector. Driver is the library that really talks to the database and Version is that
// library's version, read from the program itself, so "install" and "update" compare something true.
type Info struct {
	Engine  string `json:"engine"`
	Name    string `json:"name"`
	Driver  string `json:"driver"`
	Version string `json:"version"`
}

var readBuildInfo = debug.ReadBuildInfo

// ModuleVersion returns the version of a Go module this program was built with ("5.13.0" for pgx v5.13.0), or
// "unknown" when the build carries no module information.
func ModuleVersion(path string) string {
	info, ok := readBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, dep := range info.Deps {
		if dep.Path == path {
			if dep.Replace != nil {
				dep = dep.Replace
			}
			return strings.TrimSuffix(strings.TrimPrefix(dep.Version, "v"), "+incompatible")
		}
	}
	return "unknown"
}

// Request is what the sandbox writes to a connector's stdin.
type Request struct {
	Op   string                 `json:"op"` // "test" or "data"
	Test *projectdb.Request     `json:"test,omitempty"`
	Data *projectdb.DataRequest `json:"data,omitempty"`
}

// Response is what a connector writes to stdout.
type Response struct {
	Test *projectdb.Result     `json:"test,omitempty"`
	Data *projectdb.DataResult `json:"data,omitempty"`
}

// Tester is the one thing every connector can do.
type Tester interface {
	Test(ctx context.Context, req projectdb.Request) projectdb.Result
}

// Dataer is implemented by connectors that can read and change the rows of a project's tables.
type Dataer interface {
	Data(ctx context.Context, req projectdb.DataRequest) projectdb.DataResult
}

// MaxRequest bounds what a connector reads: a request is a connection and a table model, never a file.
const MaxRequest = 1 << 20

// Run is the whole of a connector's main(). It returns the process exit code.
func Run(info Info, tester Tester, args []string, in io.Reader, out io.Writer) int {
	if len(args) > 0 && args[0] == "--info" {
		return write(out, info)
	}
	var req Request
	dec := json.NewDecoder(io.LimitReader(in, MaxRequest))
	if err := dec.Decode(&req); err != nil {
		return write(out, errorResponse("The connector could not read the request."))
	}
	ctx := context.Background()
	switch req.Op {
	case "test":
		if req.Test == nil {
			return write(out, errorResponse("The request has nothing to test."))
		}
		res := tester.Test(ctx, *req.Test)
		return write(out, Response{Test: &res})
	case "data":
		dataer, ok := tester.(Dataer)
		if !ok {
			return write(out, Response{Data: &projectdb.DataResult{Message: fmt.Sprintf("Data for %s is coming soon.", info.Name)}})
		}
		if req.Data == nil {
			return write(out, errorResponse("The request has nothing to do."))
		}
		res := dataer.Data(ctx, *req.Data)
		return write(out, Response{Data: &res})
	}
	return write(out, errorResponse("The connector does not know that operation."))
}

func errorResponse(message string) Response {
	return Response{Test: &projectdb.Result{Message: message}}
}

func write(out io.Writer, v any) int {
	if err := json.NewEncoder(out).Encode(v); err != nil {
		return 1
	}
	return 0
}
