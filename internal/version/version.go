// Package version says which build is running. The image sets it through the environment instead of the linker, so
// the binary only depends on the code.
package version

import "os"

var (
	// Version is the branch or tag the image was built from, dev without one.
	Version = env("WRAPPED_VERSION", "dev")
	// Commit is the commit the image was built from.
	Commit = env("WRAPPED_COMMIT", "unknown")
)

func env(name string, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
