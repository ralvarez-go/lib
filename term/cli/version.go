package cli

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/spf13/cobra"
)

// Build metadata. A release sets these with -ldflags; a plain `go build` or
// `go run` leaves the defaults, and [VersionString] falls back to what
// debug.ReadBuildInfo records.
var (
	// Version is the release tag, e.g. "v1.2.3".
	Version = "dev"
	// Commit is the short VCS revision.
	Commit = "unknown"
	// BuildDate is the RFC 3339 build time.
	BuildDate = "unknown"
)

const (
	// revisionChars is how many characters of the VCS revision a version line
	// shows.
	revisionChars = 7
	// devVersion is the placeholder a plain `go build` leaves in Version.
	devVersion = "dev"
	// unknownValue is the placeholder a plain `go build` leaves in Commit and
	// BuildDate.
	unknownValue = "unknown"
)

// VersionString is the one-line detail every binary prints for --version:
// version, commit, build date and the Go runtime it was built with. A field
// left at its default is filled from the module's build info, so a binary
// installed with `go install` reports its tag and revision without ldflags.
func VersionString() string {
	version, commit, built := Version, Commit, BuildDate
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return formatVersion(version, commit, built)
	}
	if version == devVersion {
		version = moduleVersion(info)
	}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			commit = firstKnown(commit, shortRevision(setting.Value))
		case "vcs.time":
			built = firstKnown(built, setting.Value)
		}
	}
	return formatVersion(version, commit, built)
}

// SetupVersion gives root a --version flag whose output starts with name, so
// the API server, the MCP server and the CLI of one product all report from
// the same variables.
func SetupVersion(root *cobra.Command, name string) {
	line := VersionString()
	root.Version = line
	root.SetVersionTemplate(name + " " + line + "\n")
}

// moduleVersion is info's module version, or devVersion when the binary was
// built from a checkout.
func moduleVersion(info *debug.BuildInfo) string {
	version := strings.TrimSuffix(info.Main.Version, "+dirty")
	if version == "" || version == "(devel)" {
		return devVersion
	}
	return version
}

// shortRevision cuts rev to the length a version line shows, leaving it alone
// when it is already shorter or empty.
func shortRevision(rev string) string {
	if len(rev) < revisionChars {
		return rev
	}
	return rev[:revisionChars]
}

// firstKnown returns candidate when current is still the build default.
func firstKnown(current, candidate string) string {
	if current != unknownValue || candidate == "" {
		return current
	}
	return candidate
}

// formatVersion is the one line both the fallback and the build-info path
// render.
func formatVersion(version, commit, built string) string {
	return fmt.Sprintf("%s (commit %s, built %s, %s)", version, commit, built, runtime.Version())
}
