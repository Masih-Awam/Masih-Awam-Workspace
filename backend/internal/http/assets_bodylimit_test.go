package httpapi_test

import (
	"bytes"
	"net"
	"net/http"
	"runtime"
	"testing"
	"time"

	httpapi "github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/http"
)

// A body far over the limit is refused without being held in memory first: the server's body limit, which an upload needs,
// must not become a way to make it allocate that much for any request.
func TestLargeBodiesAreRefusedWithoutBeingBuffered(t *testing.T) {
	e := newEnv(t, httpapi.Options{ProjectsDir: t.TempDir()})
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	go func() { _ = e.app.Listener(ln) }()
	time.Sleep(150 * time.Millisecond)
	base := "http://" + ln.Addr().String()

	for _, tc := range []struct {
		name string
		size int
	}{
		{"a body just over the small-JSON limit", 200 << 10},
		{"a body over the server's body limit", 40 << 20},
	} {
		body := bytes.Repeat([]byte("a"), tc.size)
		req, _ := http.NewRequest("POST", base+"/api/v1/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", issuer)
		var before, after runtime.MemStats
		body = nil // the request holds its own copy
		runtime.GC()
		runtime.ReadMemStats(&before)
		resp, err := http.DefaultClient.Do(req)
		runtime.ReadMemStats(&after)
		// Refused with 413, or the connection is closed while the client is still sending: either way it was not accepted.
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode != 413 {
				t.Errorf("%s: status %d, want 413", tc.name, resp.StatusCode)
			}
		}
		// Whatever the server allocated, it is far less than a copy of the body.
		if grew := int(after.TotalAlloc-before.TotalAlloc) >> 20; tc.size >= 20<<20 && grew > tc.size>>20/2 {
			t.Errorf("%s: %d MiB allocated while refusing a %d MiB body", tc.name, grew, tc.size>>20)
		}
	}
}
