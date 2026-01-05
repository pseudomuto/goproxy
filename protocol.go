package goproxy

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

type (
	// Protocol defines proxy operations as defined by the Go proxy protocol.
	// See: https://go.dev/ref/mod#goproxy-protocol
	Protocol interface {
		// SetStore sets the Store to be used for fulfilling requests.
		SetStore(s Store)

		// List returns a list of known versions of the given module in plain text, one per line. This list should not
		// include pseudo-versions.
		List(ctx context.Context, path string) ([]string, error)

		// Returns JSON-formatted metadata about a specific version of a module.
		Version(ctx context.Context, path, version string) (*VersionInfo, error)

		// Returns the go.mod file for a specific version of a module. If the module does not have a go.mod file at the
		// requested version, a file containing only a module statement with the requested module path must be returned.
		// Otherwise, the original, unmodified go.mod file must be returned.
		Module(ctx context.Context, w io.Writer, path, version string) error

		// Returns a zip file containing the contents of a specific version of a module.
		// See https://go.dev/ref/mod#zip-files for details on how this zip file must be formatted.
		Zip(ctx context.Context, w io.Writer, path, version string) error

		// Returns JSON-formatted metadata about the latest known version of a module in the same format as Version. The
		// latest version should be the version of the module that the go command should use if List is empty or no
		// listed version is suitable.
		Latest(ctx context.Context, path string) (*VersionInfo, error)
	}

	// VersionInfo defines details about a module version.
	VersionInfo struct {
		// Version is required and must contain a valid, canonical version.
		// See https://go.dev/ref/mod#glos-canonical-version
		Version string `json:"Version"`
		// Time is optional. It indicates the time when the version was created.
		Time *time.Time `json:"Time,omitempty"`
	}

	// DefaultProtocol is the default Protocol implementation. It handles semver
	// sorting, metadata construction, and go.mod generation.
	DefaultProtocol struct {
		st Store
	}
)

// SetStore sets the Store used for data retrieval.
func (p *DefaultProtocol) SetStore(s Store) {
	p.st = s
}

// List returns known versions of a module, sorted by semver.
func (p *DefaultProtocol) List(ctx context.Context, path string) ([]string, error) {
	mvs, err := p.st.GetVersions(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("failed to list versions for module: %s, %w", path, err)
	}

	versions := make([]string, len(mvs))
	for i := range mvs {
		versions[i] = mvs[i].Version
	}

	semver.Sort(versions)
	return versions, nil
}

// Version returns metadata for a specific module version.
func (p *DefaultProtocol) Version(ctx context.Context, path, version string) (*VersionInfo, error) {
	mv, err := p.st.Get(ctx, path, version)
	if err != nil {
		return nil, fmt.Errorf("failed to get module: %s@%s, %w", path, version, err)
	}

	return &VersionInfo{
		Version: mv.Version,
		Time:    &mv.CreatedAt,
	}, nil
}

// Module returns the go.mod file contents, generating a minimal one if ModURI is empty.
func (p *DefaultProtocol) Module(ctx context.Context, w io.Writer, path, version string) error {
	mv, err := p.st.Get(ctx, path, version)
	if err != nil {
		return fmt.Errorf("failed to get module: %s@%s, %w", path, version, err)
	}

	if mv.ModURI == "" {
		_, err := fmt.Fprintln(w, "module "+mv.Path)
		return err
	}

	if err := p.st.ReadFile(ctx, w, mv.ModURI); err != nil {
		return fmt.Errorf("failed reading go.mod: %s@%s, %w", path, version, err)
	}

	return nil
}

// Zip streams the module zip file to the writer.
func (p *DefaultProtocol) Zip(ctx context.Context, w io.Writer, path, version string) error {
	mv, err := p.st.Get(ctx, path, version)
	if err != nil {
		return fmt.Errorf("failed to get module: %s@%s, %w", path, version, err)
	}

	if err := p.st.ReadFile(ctx, w, mv.ZipURI); err != nil {
		return fmt.Errorf("failed reading zip: %s@%s, %w", path, version, err)
	}

	return nil
}

// Latest returns metadata for the latest version of a module.
func (p *DefaultProtocol) Latest(ctx context.Context, path string) (*VersionInfo, error) {
	mvs, err := p.st.GetVersions(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("failed to list versions for module: %s, %w", path, err)
	}

	slices.SortFunc(mvs, func(a, b *ModuleVersion) int {
		cmp := semver.Compare(a.Version, b.Version)
		if cmp != 0 {
			return cmp
		}

		return strings.Compare(a.Version, b.Version)
	})

	latest := mvs[len(mvs)-1]
	return &VersionInfo{
		Version: latest.Version,
		Time:    &latest.CreatedAt,
	}, nil
}
