# goproxy

A custom, configurable implementation of the [Go proxy protocol].

[![CI](https://github.com/pseudomuto/goproxy/actions/workflows/ci.yaml/badge.svg)](https://github.com/pseudomuto/goproxy/actions/workflows/ci.yaml)
[![Go Reference](https://pkg.go.dev/badge/github.com/pseudomuto/goproxy.svg)](https://pkg.go.dev/github.com/pseudomuto/goproxy)
[![Go Report Card](https://goreportcard.com/badge/github.com/pseudomuto/goproxy)](https://goreportcard.com/report/github.com/pseudomuto/goproxy)
[![Coverage](https://codecov.io/gh/pseudomuto/goproxy/branch/main/graph/badge.svg)](https://codecov.io/gh/pseudomuto/goproxy)

## Usage

### Installation

```sh
go get github.com/pseudomuto/goproxy
```

### Store Interface

You must implement the `Store` interface to provide module data:

```go
type Store interface {
    Get(ctx context.Context, path, version string) (*ModuleVersion, error)
    GetVersions(ctx context.Context, path string) ([]*ModuleVersion, error)
    ReadFile(ctx context.Context, w io.Writer, uri string) error
}
```

- `Get` - fetch metadata for a specific version; return `ErrModuleNotFound` if not found
- `GetVersions` - return all known versions (Protocol handles sorting)
- `ReadFile` - stream file contents to writer (supports any URI scheme)

### Example

```go
package main

import (
    "context"
    "io"
    "net/http"

    "github.com/pseudomuto/goproxy"
)

type InMemoryStore struct {
    modules map[string]*goproxy.ModuleVersion
}

func (s *InMemoryStore) Get(ctx context.Context, path, version string) (*goproxy.ModuleVersion, error) {
    key := path + "@" + version
    if m, ok := s.modules[key]; ok {
        return m, nil
    }
    return nil, goproxy.ErrModuleNotFound
}

func (s *InMemoryStore) GetVersions(ctx context.Context, path string) ([]*goproxy.ModuleVersion, error) {
    var versions []*goproxy.ModuleVersion
    for _, m := range s.modules {
        if m.Path == path {
            versions = append(versions, m)
        }
    }
    return versions, nil
}

func (s *InMemoryStore) ReadFile(ctx context.Context, w io.Writer, uri string) error {
    // Fetch from your storage backend (S3, filesystem, etc.)
    return nil
}

func main() {
    store := &InMemoryStore{modules: make(map[string]*goproxy.ModuleVersion)}
    server := goproxy.NewServer(store)
    http.ListenAndServe(":8080", server)
}
```

### Custom Protocol

Use `WithProtocol(p)` to supply custom business logic for version handling, caching, or filtering:

```go
server := goproxy.NewServer(store, goproxy.WithProtocol(myProtocol))
```

The default protocol handles semver sorting, metadata construction, and go.mod generation.

## Implementation details

### How Go uses proxies

The `go` command uses the `GOPROXY` environment variable to locate modules. It accepts a
comma-separated list of proxy URLs, or the keywords `direct` (communicate with VCS) and `off`
(no network).

When multiple proxies are configured, Go tries each sequentially and falls through to the next
on 404 or 410 responses. Other errors stop the search.

Related environment variables:

- `GOPRIVATE` - modules that bypass proxies entirely
- `GONOPROXY` - modules that should never use proxies

### Using multiple proxies

```sh
GOPROXY=https://corp.example.com,https://proxy.golang.org,direct
```

In this example:

1. Go first queries the corporate proxy
2. Falls back to the public proxy on 404/410
3. Falls back to direct VCS access as a last resort

[Go proxy protocol]: https://go.dev/ref/mod#goproxy-protocol
