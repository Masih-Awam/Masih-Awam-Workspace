package webui

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"
)

type errSubFS struct{}

func (errSubFS) Open(string) (fs.File, error) { return nil, fs.ErrNotExist }
func (errSubFS) Sub(string) (fs.FS, error)    { return nil, errors.New("sub failed") }

func TestDistFS(t *testing.T) {
	// Default embedded FS state (true if apps/dist was synced, false otherwise).
	_, _ = DistFS()

	orig := embedded
	defer func() { embedded = orig }()

	// Error returned by fs.Sub -> (nil, false)
	embedded = errSubFS{}
	if got, ok := DistFS(); ok || got != nil {
		t.Fatalf("expected (nil, false) on fs.Sub error, got (%v, %v)", got, ok)
	}

	// Missing dist/index.html inside FS -> (nil, false)
	embedded = fstest.MapFS{"other/file.txt": {Data: []byte("x")}}
	if got, ok := DistFS(); ok || got != nil {
		t.Fatalf("expected (nil, false) when dist/index.html missing, got (%v, %v)", got, ok)
	}

	// Empty embedded FS -> (nil, false)
	embedded = fstest.MapFS{}
	if got, ok := DistFS(); ok || got != nil {
		t.Fatalf("expected (nil, false) on empty FS, got (%v, %v)", got, ok)
	}

	// Present dist/index.html -> returns sub FS and true
	embedded = fstest.MapFS{"dist/index.html": {Data: []byte("<html></html>")}}
	gotFS, ok := DistFS()
	if !ok || gotFS == nil {
		t.Fatalf("expected (fs, true), got (%v, %v)", gotFS, ok)
	}
	if data, err := fs.ReadFile(gotFS, "index.html"); err != nil || string(data) != "<html></html>" {
		t.Fatalf("failed reading embedded index.html: %v %q", err, data)
	}
}
