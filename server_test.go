package goproxy_test

//go:generate go tool mockgen -destination=mocks_test.go -package=goproxy_test . Protocol,Store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	. "github.com/pseudomuto/goproxy"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestServer_ServeHTTP(t *testing.T) {
	t.Parallel()

	t.Run("unknown route", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewServer(nil).ServeHTTP(w, get(t, "/whodis"))

		require.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("invalid version", func(t *testing.T) {
		w := httptest.NewRecorder()
		NewServer(nil).ServeHTTP(w, get(t, "/example/@v/nope"))

		require.Equal(t, http.StatusInternalServerError, w.Code)
	})
}

func TestServer_Latest(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		ret  *VersionInfo
		code int
		err  error
		exp  string
	}{
		{
			name: "version info",
			ret: &VersionInfo{
				Version: "v0.1.0",
			},
			code: http.StatusOK,
			exp:  `{"Version":"v0.1.0"}`,
		},
		{
			name: "not found",
			code: http.StatusNotFound,
			err:  fmt.Errorf("not found: %w", ErrModuleNotFound),
		},
		{
			name: "error",
			code: http.StatusInternalServerError,
			err:  errors.New("boom"),
		},
	}

	withServer(t, func(svr *Server, proto *MockProtocol) {
		for _, tt := range tests {
			proto.EXPECT().
				Latest(gomock.Any(), "example.com/test").
				Return(tt.ret, tt.err)

			w := httptest.NewRecorder()
			svr.ServeHTTP(w, get(t, "/example.com/test/@latest"))

			ct := "application/json; charset=utf-8"
			if tt.code != http.StatusOK {
				ct = "text/plain; charset=utf-8"
			}

			require.Equal(t, tt.code, w.Code, tt.name)
			require.Equal(t, ct, w.Header().Get("Content-Type"), tt.name)
			if tt.exp != "" {
				require.JSONEq(t, tt.exp, w.Body.String(), tt.name)
			}
		}
	})
}

func TestServer_List(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		ret  []string
		code int
		err  error
		exp  string
	}{
		{
			name: "print versions",
			ret:  []string{"v0.1.0", "v0.1.1"},
			code: http.StatusOK,
			exp:  "v0.1.0\nv0.1.1",
		},
		{
			name: "not found",
			code: http.StatusNotFound,
			err:  fmt.Errorf("not found: %w", ErrModuleNotFound),
		},
		{
			name: "error",
			code: http.StatusInternalServerError,
			err:  errors.New("boom"),
		},
	}

	withServer(t, func(svr *Server, proto *MockProtocol) {
		for _, tt := range tests {
			proto.EXPECT().
				List(gomock.Any(), "example.com/test").
				Return(tt.ret, tt.err)

			w := httptest.NewRecorder()
			svr.ServeHTTP(w, get(t, "/example.com/test/@v/list"))

			require.Equal(t, tt.code, w.Code, tt.name)
			require.Equal(t, "text/plain; charset=utf-8", w.Header().Get("Content-Type"), tt.name)
			if tt.exp != "" {
				require.Equal(t, tt.exp, w.Body.String(), tt.name)
			}
		}
	})
}

func TestServer_Info(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC().Truncate(time.Second)
	tests := []struct {
		name string
		ret  *VersionInfo
		code int
		err  error
		exp  string
	}{
		{
			name: "version info",
			ret: &VersionInfo{
				Version: "v0.1.0",
				Time:    &now,
			},
			code: http.StatusOK,
			exp:  fmt.Sprintf("{\"Version\":\"v0.1.0\",\"Time\":\"%s\"}", now.Format(time.RFC3339)),
		},
		{
			name: "not found",
			code: http.StatusNotFound,
			err:  fmt.Errorf("not found: %w", ErrModuleNotFound),
		},
		{
			name: "error",
			code: http.StatusInternalServerError,
			err:  errors.New("boom"),
		},
	}

	withServer(t, func(svr *Server, proto *MockProtocol) {
		for _, tt := range tests {
			proto.EXPECT().
				Version(gomock.Any(), "example.com/test", "v0.1.0").
				Return(tt.ret, tt.err)

			w := httptest.NewRecorder()
			svr.ServeHTTP(w, get(t, "/example.com/test/@v/v0.1.0.info"))

			ct := "application/json; charset=utf-8"
			if tt.code != http.StatusOK {
				ct = "text/plain; charset=utf-8"
			}

			require.Equal(t, tt.code, w.Code, tt.name)
			require.Equal(t, ct, w.Header().Get("Content-Type"), tt.name)
			if tt.exp != "" {
				require.JSONEq(t, tt.exp, w.Body.String(), tt.name)
			}
		}
	}, WithPathPrefix("/goproxy"))
}

func TestServer_GoMod(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		code int
		body string
		fn   func(io.Writer) error
	}{
		{
			name: "write zip",
			code: http.StatusOK,
			body: "go.mod content",
			fn: func(w io.Writer) error {
				fmt.Fprint(w, "go.mod content")
				return nil
			},
		},
		{
			name: "not found",
			code: http.StatusNotFound,
			fn: func(io.Writer) error {
				return fmt.Errorf("not found: %w", ErrModuleNotFound)
			},
		},
		{
			name: "error",
			code: http.StatusInternalServerError,
			fn: func(io.Writer) error {
				return errors.New("boom")
			},
		},
	}

	ct := "text/plain; charset=utf-8"

	withServer(t, func(svr *Server, proto *MockProtocol) {
		for _, tt := range tests {
			proto.EXPECT().
				Module(gomock.Any(), gomock.Any(), "example.com/test", "v0.1.0").
				DoAndReturn(func(ctx context.Context, w io.Writer, p, m string) error {
					return tt.fn(w)
				})

			w := httptest.NewRecorder()
			svr.ServeHTTP(w, get(t, "/example.com/test/@v/v0.1.0.mod"))

			require.Equal(t, tt.code, w.Code, tt.name)
			require.Equal(t, ct, w.Header().Get("Content-Type"), tt.name)
			if tt.body != "" {
				require.Equal(t, tt.body, w.Body.String(), tt.name)
			}
		}
	})
}

func TestServer_Zip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		code        int
		contentType string
		body        string
		fn          func(io.Writer) error
	}{
		{
			name:        "write zip",
			code:        http.StatusOK,
			contentType: "application/octet-stream",
			body:        "go.zip content",
			fn: func(w io.Writer) error {
				fmt.Fprint(w, "go.zip content")
				return nil
			},
		},
		{
			name: "not found",
			code: http.StatusNotFound,
			fn: func(io.Writer) error {
				return fmt.Errorf("not found: %w", ErrModuleNotFound)
			},
		},
		{
			name: "error",
			code: http.StatusInternalServerError,
			fn: func(io.Writer) error {
				return errors.New("boom")
			},
		},
	}

	withServer(t, func(svr *Server, proto *MockProtocol) {
		for _, tt := range tests {
			proto.EXPECT().
				Zip(gomock.Any(), gomock.Any(), "example.com/test", "v0.1.0").
				DoAndReturn(func(ctx context.Context, w io.Writer, p, m string) error {
					return tt.fn(w)
				})

			w := httptest.NewRecorder()
			svr.ServeHTTP(w, get(t, "/example.com/test/@v/v0.1.0.zip"))

			ct := tt.contentType
			if ct == "" {
				ct = "text/plain; charset=utf-8"
			}

			require.Equal(t, tt.code, w.Code, tt.name)
			require.Equal(t, ct, w.Header().Get("Content-Type"), tt.name)
			if tt.body != "" {
				require.Equal(t, tt.body, w.Body.String(), tt.name)
			}
		}
	})
}

func withServer(t *testing.T, fn func(*Server, *MockProtocol), opts ...Option) {
	t.Helper()

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	proto := NewMockProtocol(ctrl)
	proto.EXPECT().SetStore(gomock.Any()).AnyTimes()
	opts = append(opts, WithProtocol(proto))
	fn(NewServer(nil, opts...), proto)
}

func get(t *testing.T, path string) *http.Request {
	t.Helper()
	return httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
}
