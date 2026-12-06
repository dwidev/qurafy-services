package sync

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
)

type fakeLayerBuilder struct {
	err   error
	calls int
}

func (f *fakeLayerBuilder) Build(context.Context) error {
	f.calls++
	return f.err
}

type fakeVersionBumper struct {
	err   error
	calls int
}

func (f *fakeVersionBumper) BumpContentVersion(context.Context) error {
	f.calls++
	return f.err
}

func testWorker(layer *fakeLayerBuilder, bumper *fakeVersionBumper) *Worker {
	return &Worker{
		layer:          layer,
		contentVersion: bumper,
		log:            slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

// A successful rebuild changes the read model, so the version must move and the
// old cache keys become garbage.
func TestBuildLayerBumpsVersionAfterSuccess(t *testing.T) {
	layer := &fakeLayerBuilder{}
	bumper := &fakeVersionBumper{}

	if err := testWorker(layer, bumper).buildLayer(context.Background(), Result{ChangesCount: 1}); err != nil {
		t.Fatalf("buildLayer: %v", err)
	}

	if layer.calls != 1 || bumper.calls != 1 {
		t.Errorf("layer calls, bumper calls = %d, %d; want 1, 1", layer.calls, bumper.calls)
	}
}

// An empty cycle does not rebuild, so there is nothing to invalidate.
func TestBuildLayerSkipsVersionWithoutChanges(t *testing.T) {
	layer := &fakeLayerBuilder{}
	bumper := &fakeVersionBumper{}

	if err := testWorker(layer, bumper).buildLayer(context.Background(), Result{}); err != nil {
		t.Fatalf("buildLayer: %v", err)
	}

	if layer.calls != 0 || bumper.calls != 0 {
		t.Errorf("layer calls, bumper calls = %d, %d; want 0, 0", layer.calls, bumper.calls)
	}
}

// A failed rebuild does not publish a new version: the next successful sync is
// the one that invalidates the cache.
func TestBuildLayerDoesNotBumpOnFailure(t *testing.T) {
	layer := &fakeLayerBuilder{err: errors.New("build failed")}
	bumper := &fakeVersionBumper{}

	if err := testWorker(layer, bumper).buildLayer(context.Background(), Result{ChangesCount: 1}); err == nil {
		t.Fatal("expected the build error to propagate")
	}

	if bumper.calls != 0 {
		t.Errorf("bumper calls = %d, want 0 after a failed build", bumper.calls)
	}
}

// A failing bump is logged, not returned: the build already wrote the read
// model, so failing the cycle would be misleading.
func TestBuildLayerIgnoresBumpFailure(t *testing.T) {
	layer := &fakeLayerBuilder{}
	bumper := &fakeVersionBumper{err: errors.New("redis down")}

	if err := testWorker(layer, bumper).buildLayer(context.Background(), Result{ChangesCount: 1}); err != nil {
		t.Fatalf("buildLayer returned the bump error: %v", err)
	}
}
