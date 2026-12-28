//go:build !unix

package launch

import "os"

func fileUID(os.FileInfo) (uint32, bool) { return 0, false }
