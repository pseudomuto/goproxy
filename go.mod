module github.com/pseudomuto/goproxy

go 1.25.4

require (
	github.com/stretchr/testify v1.11.1
	go.uber.org/mock v0.6.0
	golang.org/x/mod v0.30.0
)

require (
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/google/go-cmp v0.7.0 // indirect
	github.com/pmezard/go-difflib v1.0.0 // indirect
	golang.org/x/sync v0.18.0 // indirect
	golang.org/x/tools v0.39.1-0.20251205192105-907593008619 // indirect
	golang.org/x/tools/gopls v0.21.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

tool (
	go.uber.org/mock/mockgen
	golang.org/x/tools/gopls/internal/analysis/modernize/cmd/modernize
)
