// Package buildinfo carries the immutable source revision a binary was built from.
//
// The values are injected at link time (see the Dockerfile) so a running service can always report
// the exact commit it was built from. "unknown" means the build did not provide a revision.
package buildinfo

// Unknown is the value reported when the build did not inject a revision.
const Unknown = "unknown"

// Revision is the full Git commit SHA of the source tree, set with -ldflags "-X".
var Revision = Unknown

// Service is the OpenTelemetry service.name of this binary.
const Service = "masih-awam-workspace"

// Known reports whether the binary carries a real source revision.
func Known() bool { return Revision != "" && Revision != Unknown }
