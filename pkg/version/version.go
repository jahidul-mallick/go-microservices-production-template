// Package version exposes build metadata injected at link time via -ldflags.
// See the Makefile's LDFLAGS for the wiring.
package version

import (
	"fmt"
	"runtime"
)

// These are overridden at build time:
//
//	-X github.com/.../pkg/version.Version=v1.2.3
var (
	// Version is the semantic version or git describe output.
	Version = "dev"
	// Commit is the short git SHA.
	Commit = "none"
	// BuildDate is the RFC3339 UTC build timestamp.
	BuildDate = "unknown"
)

// Info is a structured, serialisable view of the build metadata.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"build_date"`
	GoVersion string `json:"go_version"`
	Platform  string `json:"platform"`
}

// Get returns the current build information.
func Get() Info {
	return Info{
		Version:   Version,
		Commit:    Commit,
		BuildDate: BuildDate,
		GoVersion: runtime.Version(),
		Platform:  fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH),
	}
}

// String renders a single-line summary, useful for startup logs.
func (i Info) String() string {
	return fmt.Sprintf("version=%s commit=%s built=%s go=%s platform=%s",
		i.Version, i.Commit, i.BuildDate, i.GoVersion, i.Platform)
}
