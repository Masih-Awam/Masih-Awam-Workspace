// Package buildinfo carries the immutable release version and source revision a binary was built from.
//
// The values are injected at link time so a running service and the native CLI can always report the
// exact release version and commit they were built from. "unknown" means the build did not provide
// a value; DisplayVersion reports "dev" for unversioned development builds.
package buildinfo

// Unknown is the value reported when the build did not inject a revision or version.
const Unknown = "unknown"

// Revision is the full Git commit SHA of the source tree, set with -ldflags "-X".
var Revision = Unknown

// Version is the release version (for example "0.1.1") injected with -ldflags "-X".
var Version = Unknown

// Service is the OpenTelemetry service.name of this binary.
const Service = "masih-awam-workspace"

// Known reports whether the binary carries a real source revision.
func Known() bool { return Revision != "" && Revision != Unknown }

// VersionKnown reports whether the binary carries a real release version.
func VersionKnown() bool { return Version != "" && Version != Unknown }

// DisplayVersion returns the injected release version or "dev" for unversioned builds.
func DisplayVersion() string {
	if VersionKnown() {
		return Version
	}
	return "dev"
}

// Identity returns the human-readable version and source revision pair.
func Identity() string {
	return DisplayVersion() + " (commit " + Revision + ")"
}
