package goproxy

import (
	"context"
	"errors"
	"io"
	"time"
)

// ErrModuleNotFound is returned when a module or version is not found in the store.
var ErrModuleNotFound = errors.New("module not found")

type (
	// ModuleVersion contains metadata about a specific version of a module.
	ModuleVersion struct {
		// Path is the module path (e.g., "example.com/mymodule").
		Path string
		// Version is the semantic version string (e.g., "v1.0.0").
		Version string
		// ModURI is the URI to the go.mod file. If empty, a minimal go.mod is generated.
		ModURI string
		// ZipURI is the URI to the module zip file.
		ZipURI string
		// CreatedAt is when this version was created.
		CreatedAt time.Time
	}

	// Store provides access to module data. Implementations can fetch from any
	// backend (database, S3, filesystem, etc.).
	Store interface {
		// Get retrieves metadata for a specific module version.
		// Returns ErrModuleNotFound if the module or version does not exist.
		Get(ctx context.Context, path, version string) (*ModuleVersion, error)
		// GetVersions returns all known versions of a module.
		// The Protocol handles sorting.
		GetVersions(ctx context.Context, path string) ([]*ModuleVersion, error)
		// ReadFile streams the contents of a file (go.mod or zip) to the writer.
		ReadFile(ctx context.Context, w io.Writer, uri string) error
	}
)
