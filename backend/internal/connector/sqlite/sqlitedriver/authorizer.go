package sqlitedriver

import (
	"database/sql"
	"sync"
	"unsafe"

	"modernc.org/libc"
	sqlite3 "modernc.org/sqlite/lib"
)

// Authorizer is the engine-level SQLite authorization callback. It is invoked
// by SQLite during statement compilation for every operation that can touch
// files, schemas, functions, pragmas, or attached databases. Returning
// sqlite3.SQLITE_OK permits the operation; any other value denies it (SQLITE_DENY).
type Authorizer func(action int, arg1, arg2, arg3, arg4 string) int

// RegisterAuthorizedDriver registers a database/sql driver that installs auth
// on every connection immediately after open, before any request SQL runs.
func RegisterAuthorizedDriver(name string, auth Authorizer) {
	if auth == nil {
		panic("sqlitedriver: nil authorizer")
	}
	sql.Register(name, &Driver{udfs: make(map[string]*userDefinedFunction), policy: auth})
}

var (
	authorizerMu   sync.Mutex
	authorizerNext uintptr = 1
	authorizers            = map[uintptr]Authorizer{}
)

func registerAuthorizer(auth Authorizer) uintptr {
	authorizerMu.Lock()
	defer authorizerMu.Unlock()
	id := authorizerNext
	authorizerNext++
	authorizers[id] = auth
	return id
}

func unregisterAuthorizer(id uintptr) {
	if id == 0 {
		return
	}
	authorizerMu.Lock()
	delete(authorizers, id)
	authorizerMu.Unlock()
}

func lookupAuthorizer(id uintptr) Authorizer {
	authorizerMu.Lock()
	defer authorizerMu.Unlock()
	return authorizers[id]
}

// sqliteAuthorizerTrampoline is converted to a C function pointer via the
// same layout used elsewhere in the pure-Go SQLite bindings.
func sqliteAuthorizerTrampoline(tls *libc.TLS, pArg uintptr, action int32, a1, a2, a3, a4 uintptr) (rc int32) {
	auth := lookupAuthorizer(pArg)
	if auth == nil {
		return sqlite3.SQLITE_DENY
	}
	defer func() {
		if recover() != nil {
			rc = sqlite3.SQLITE_DENY
		}
	}()
	arg := func(p uintptr) string {
		if p == 0 {
			return ""
		}
		return libc.GoString(p)
	}
	return int32(auth(int(action), arg(a1), arg(a2), arg(a3), arg(a4)))
}

func (c *conn) installAuthorizer(policy Authorizer) error {
	id := registerAuthorizer(policy)
	authPtr := *(*uintptr)(unsafe.Pointer(&struct {
		f func(*libc.TLS, uintptr, int32, uintptr, uintptr, uintptr, uintptr) int32
	}{sqliteAuthorizerTrampoline}))
	rc := sqlite3.Xsqlite3_set_authorizer(c.tls, c.db, authPtr, id)
	if rc != sqlite3.SQLITE_OK {
		unregisterAuthorizer(id)
		return c.errstr(rc)
	}
	c.authID = id
	return nil
}

func (c *conn) removeAuthorizerLocked() {
	if c.authID == 0 || c.tls == nil || c.db == 0 {
		return
	}
	_ = sqlite3.Xsqlite3_set_authorizer(c.tls, c.db, 0, 0)
	unregisterAuthorizer(c.authID)
	c.authID = 0
}
