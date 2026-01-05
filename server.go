// Package goproxy provides a configurable implementation of the Go module proxy protocol.
//
// See https://go.dev/ref/mod#goproxy-protocol for protocol details.
package goproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"

	"golang.org/x/mod/module"
)

const (
	contentType = "Content-Type"

	applicationJSON = "application/json; charset=utf-8"
	binary          = "application/octet-stream"
	textPlain       = "text/plain; charset=utf-8"
)

type (
	// Server is an HTTP handler that implements the Go module proxy protocol.
	Server struct {
		pathPrefix string
		proto      Protocol
		store      Store
	}

	// Option configures a Server.
	Option func(*Server)
)

// NewServer creates a new Server with the given Store and options.
// Uses DefaultProtocol if none is specified via WithProtocol.
func NewServer(store Store, opts ...Option) *Server {
	svr := &Server{
		proto: &DefaultProtocol{},
		store: store,
	}

	for _, opt := range opts {
		opt(svr)
	}

	svr.proto.SetStore(svr.store)
	return svr
}

// WithPathPrefix sets the prefix of all paths, allowing the server to be hosted on a subpath.
//
// For example, `WithPathPrefix("/goproxy")` would serve `/goproxy/example.com/test/@latest`.
func WithPathPrefix(p string) Option {
	return func(svr *Server) { svr.pathPrefix = p }
}

// WithProtocol sets a custom Protocol implementation.
func WithProtocol(p Protocol) Option {
	return func(svr *Server) { svr.proto = p }
}

// ServeHTTP handles HTTP requests for the Go module proxy protocol.
func (s *Server) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	mPath, route, ok := strings.Cut(req.URL.Path, "/@")
	if !ok {
		http.Error(w, "unknown route: "+req.URL.Path, http.StatusInternalServerError)
		return
	}

	mPath = strings.TrimPrefix(mPath, s.pathPrefix)
	modPath, err := module.UnescapePath(strings.TrimPrefix(mPath, "/"))
	if err != nil {
		http.Error(w, fmt.Sprintf(
			"invalid module: %s, %v",
			mPath,
			err,
		), http.StatusInternalServerError)
		return
	}

	// NB: latest and v/list don't have a version param.
	switch route {
	case "latest":
		s.latest(w, req, module.Version{Path: modPath})
		return
	case "v/list":
		s.list(w, req, module.Version{Path: modPath})
		return
	}

	ver := strings.TrimPrefix(route, "v/")
	modVersion := ver
	if pos := strings.LastIndexByte(ver, '.'); pos > -1 {
		modVersion = ver[:pos]
	}

	modVersion, err = module.UnescapeVersion(modVersion)
	if err != nil {
		http.Error(w, fmt.Sprintf(
			"invalid version: %s, %v",
			ver,
			err,
		), http.StatusInternalServerError)
		return
	}

	mod := module.Version{
		Path:    modPath,
		Version: modVersion,
	}
	switch path.Ext(ver) {
	case ".info":
		s.info(w, req, mod)
	case ".mod":
		s.mod(w, req, mod)
	case ".zip":
		s.zip(w, req, mod)
	}
}

// info returns JSON-formatted metadata about a specific version of a module.
//
// GET: $base/$module/@v/$version.info
func (s *Server) info(w http.ResponseWriter, req *http.Request, m module.Version) {
	v, err := s.proto.Version(req.Context(), m.Path, m.Version)
	if err != nil {
		if errors.Is(err, ErrModuleNotFound) {
			http.NotFound(w, req)
			return
		}

		http.Error(w, "error fetching module info", http.StatusInternalServerError)
		return
	}

	bytes, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "error marshaling module info", http.StatusInternalServerError)
		return
	}

	w.Header().Set(contentType, applicationJSON)
	if _, err := w.Write(bytes); err != nil {
		http.Error(w, "error writing module info", http.StatusInternalServerError)
	}
}

// Returns JSON-formatted metadata about the latest known version of a module in the same format as info.
//
// GET: $base/$module/@latest
func (s *Server) latest(w http.ResponseWriter, req *http.Request, m module.Version) {
	v, err := s.proto.Latest(req.Context(), m.Path)
	if err != nil {
		if errors.Is(err, ErrModuleNotFound) {
			http.NotFound(w, req)
			return
		}

		http.Error(w, "error fetching module info", http.StatusInternalServerError)
		return
	}

	bytes, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "error marshaling module info", http.StatusInternalServerError)
		return
	}

	w.Header().Set(contentType, applicationJSON)
	if _, err := w.Write(bytes); err != nil {
		http.Error(w, "error writing module info", http.StatusInternalServerError)
	}
}

// List returns a list of known versions of the given module in plain text, one per line. This list should not include
// pseudo-versions.
//
// GET: $base/$module/@v/list
func (s *Server) list(w http.ResponseWriter, req *http.Request, m module.Version) {
	versions, err := s.proto.List(req.Context(), m.Path)
	if err != nil {
		if errors.Is(err, ErrModuleNotFound) {
			http.NotFound(w, req)
			return
		}

		http.Error(w, "error fetching module versions", http.StatusInternalServerError)
		return
	}

	data := strings.Join(versions, "\n")
	w.Header().Set(contentType, textPlain)
	if _, err := w.Write([]byte(data)); err != nil {
		http.Error(w, "error writing module versions", http.StatusInternalServerError)
	}
}

// mod returns the go.mod file for a specific version of a module. If the module does not have a go.mod file at the
// requested version, a file containing only a module statement with the requested module path must be returned.
//
// GET: $base/$module/@v/$version.mod
func (s *Server) mod(w http.ResponseWriter, req *http.Request, m module.Version) {
	w.Header().Set(contentType, textPlain)
	if err := s.proto.Module(req.Context(), w, m.Path, m.Version); err != nil {
		if errors.Is(err, ErrModuleNotFound) {
			http.NotFound(w, req)
			return
		}

		http.Error(w, "error fetching go.mod", http.StatusInternalServerError)
	}
}

// zip returns a zip file containing the contents of a specific version of a module. See Module zip files for details on
// how this zip file must be formatted.
//
// GET: $base/$module/@v/$version.zip
func (s *Server) zip(w http.ResponseWriter, req *http.Request, m module.Version) {
	w.Header().Set(contentType, binary)
	if err := s.proto.Zip(req.Context(), w, m.Path, m.Version); err != nil {
		if errors.Is(err, ErrModuleNotFound) {
			http.NotFound(w, req)
			return
		}

		http.Error(w, "error fetching module zip file", http.StatusInternalServerError)
	}
}
