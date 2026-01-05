package goproxy_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	. "github.com/pseudomuto/goproxy"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

const testModulePath = "example.com/test"

func TestProtocol_List(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)

	store := NewMockStore(ctrl)
	proto := &DefaultProtocol{}
	proto.SetStore(store)

	t.Run("sorted versions", func(t *testing.T) {
		store.EXPECT().
			GetVersions(gomock.Any(), testModulePath).
			Return([]*ModuleVersion{
				{Version: "v0.1.1"},
				{Version: "v0.1.0"},
			}, nil)

		vs, err := proto.List(t.Context(), testModulePath)
		require.NoError(t, err)
		require.Equal(t, []string{"v0.1.0", "v0.1.1"}, vs)
	})

	t.Run("store error", func(t *testing.T) {
		// store error
		store.EXPECT().
			GetVersions(gomock.Any(), testModulePath).
			Return(nil, errors.New("boom"))

		vs, err := proto.List(t.Context(), testModulePath)
		require.Nil(t, vs)
		require.ErrorContains(t, err, "boom")
	})
}

func TestProtocol_Version(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)

	store := NewMockStore(ctrl)
	proto := &DefaultProtocol{}
	proto.SetStore(store)

	t.Run("Version", func(t *testing.T) {
		now := time.Now().UTC().Truncate(time.Second)
		store.EXPECT().
			Get(gomock.Any(), testModulePath, "v0.1.0").
			Return(&ModuleVersion{
				CreatedAt: now,
				Version:   "v0.1.0",
			}, nil)

		v, err := proto.Version(t.Context(), testModulePath, "v0.1.0")
		require.NoError(t, err)
		require.Equal(t, &VersionInfo{
			Time:    &now,
			Version: "v0.1.0",
		}, v)
	})

	t.Run("store error", func(t *testing.T) {
		store.EXPECT().
			Get(gomock.Any(), testModulePath, "v0.1.0").
			Return(nil, errors.New("boom"))

		v, err := proto.Version(t.Context(), testModulePath, "v0.1.0")
		require.Nil(t, v)
		require.ErrorContains(t, err, "boom")
	})
}

func TestProtocol_Latest(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)

	store := NewMockStore(ctrl)
	proto := &DefaultProtocol{}
	proto.SetStore(store)

	t.Run("latest version", func(t *testing.T) {
		store.EXPECT().
			GetVersions(gomock.Any(), testModulePath).
			Return([]*ModuleVersion{
				{Version: "v0.1.1"},
				{Version: "v0.1.0"},
			}, nil)

		v, err := proto.Latest(t.Context(), testModulePath)
		require.NoError(t, err)
		require.Equal(t, "v0.1.1", v.Version)
	})
}

func TestProtocol_Module(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)

	store := NewMockStore(ctrl)
	proto := &DefaultProtocol{}
	proto.SetStore(store)

	uri := "https://example.com/test/go.mod"

	t.Run("writes go.mod file", func(t *testing.T) {
		store.EXPECT().
			Get(gomock.Any(), testModulePath, "v0.1.0").
			Return(&ModuleVersion{ModURI: uri}, nil)

		var buf bytes.Buffer
		store.EXPECT().
			ReadFile(gomock.Any(), &buf, uri).
			DoAndReturn(func(ctx context.Context, w io.Writer, url string) error {
				fmt.Fprint(w, "data")
				return nil
			})

		require.NoError(t, proto.Module(t.Context(), &buf, testModulePath, "v0.1.0"))
		require.Equal(t, "data", buf.String())
	})

	t.Run("no mod file", func(t *testing.T) {
		store.EXPECT().
			Get(gomock.Any(), testModulePath, "v0.1.0").
			Return(&ModuleVersion{Path: testModulePath}, nil)

		var buf bytes.Buffer
		require.NoError(t, proto.Module(t.Context(), &buf, testModulePath, "v0.1.0"))
		require.Equal(t, "module "+testModulePath+"\n", buf.String())
	})

	t.Run("store error", func(t *testing.T) {
		store.EXPECT().
			Get(gomock.Any(), testModulePath, "v0.1.0").
			Return(nil, errors.New("boom"))

		require.ErrorContains(
			t,
			proto.Module(t.Context(), nil, testModulePath, "v0.1.0"),
			"boom",
		)
	})

	t.Run("store read error", func(t *testing.T) {
		store.EXPECT().
			Get(gomock.Any(), testModulePath, "v0.1.0").
			Return(&ModuleVersion{ModURI: uri}, nil)

		var buf bytes.Buffer
		store.EXPECT().
			ReadFile(gomock.Any(), &buf, uri).
			Return(errors.New("kaboom"))

		require.ErrorContains(
			t,
			proto.Module(t.Context(), &buf, testModulePath, "v0.1.0"),
			"kaboom",
		)
	})
}

func TestProtocol_Zip(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)

	store := NewMockStore(ctrl)
	proto := &DefaultProtocol{}
	proto.SetStore(store)

	t.Run("writes zip file", func(t *testing.T) {
		uri := "https://example.com/test/module.zip"
		store.EXPECT().
			Get(gomock.Any(), testModulePath, "v0.1.0").
			Return(&ModuleVersion{ZipURI: uri}, nil)

		var buf bytes.Buffer
		store.EXPECT().
			ReadFile(gomock.Any(), &buf, uri).
			DoAndReturn(func(ctx context.Context, w io.Writer, url string) error {
				fmt.Fprint(w, "data")
				return nil
			})

		require.NoError(t, proto.Zip(t.Context(), &buf, testModulePath, "v0.1.0"))
		require.Equal(t, "data", buf.String())
	})

	t.Run("store error", func(t *testing.T) {
		store.EXPECT().
			Get(gomock.Any(), testModulePath, "v0.1.0").
			Return(nil, errors.New("boom"))

		require.ErrorContains(
			t,
			proto.Zip(t.Context(), nil, testModulePath, "v0.1.0"),
			"boom",
		)
	})

	t.Run("store read error", func(t *testing.T) {
		uri := "https://example.com/test/module.zip"
		store.EXPECT().
			Get(gomock.Any(), testModulePath, "v0.1.0").
			Return(&ModuleVersion{ZipURI: uri}, nil)

		var buf bytes.Buffer
		store.EXPECT().
			ReadFile(gomock.Any(), &buf, uri).
			Return(errors.New("kaboom"))

		require.ErrorContains(
			t,
			proto.Zip(t.Context(), &buf, testModulePath, "v0.1.0"),
			"kaboom",
		)
	})
}
