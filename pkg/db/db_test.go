package db_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"imeca/pkg/db"
)

func TestDataStoreValidationAndSanitization(t *testing.T) {
	tempDir := t.TempDir()
	dirtyPath := filepath.Join(tempDir, "subdir", "..", "sanitized.db")

	store, err := db.NewDataStore(dirtyPath)
	if err != nil {
		t.Fatalf("NewDataStore failed: %v", err)
	}
	defer func() {
		if errClose := store.Close(); errClose != nil {
			t.Fatalf("Close failed: %v", errClose)
		}
	}()

	ctx := context.Background()

	t.Run("EmptyIDValidation", func(t *testing.T) {
		if _, err := store.LoadProjectData(ctx, ""); !errors.Is(err, db.ErrEmptyProjectID) {
			t.Fatalf("expected ErrEmptyProjectID on LoadProjectData, got %v", err)
		}
		if _, err := store.ProjectExists(ctx, ""); !errors.Is(err, db.ErrEmptyProjectID) {
			t.Fatalf("expected ErrEmptyProjectID on ProjectExists, got %v", err)
		}
		if err := store.SaveProjectData(ctx, "", []byte(`{"name":"test"}`)); !errors.Is(err, db.ErrEmptyProjectID) {
			t.Fatalf("expected ErrEmptyProjectID on SaveProjectData, got %v", err)
		}
		if err := store.DeleteProjectData(ctx, ""); !errors.Is(err, db.ErrEmptyProjectID) {
			t.Fatalf("expected ErrEmptyProjectID on DeleteProjectData, got %v", err)
		}
	})

	t.Run("EmptyPayloadValidation", func(t *testing.T) {
		if err := store.SaveProjectData(ctx, "proj_1", nil); !errors.Is(err, db.ErrEmptyPayload) {
			t.Fatalf("expected ErrEmptyPayload on nil payload, got %v", err)
		}
		if err := store.SaveProjectData(ctx, "proj_1", []byte{}); !errors.Is(err, db.ErrEmptyPayload) {
			t.Fatalf("expected ErrEmptyPayload on empty slice payload, got %v", err)
		}
	})

	t.Run("MalformedJSONValidation", func(t *testing.T) {
		if err := store.SaveProjectData(ctx, "proj_bad", []byte(`{"name": invalid`)); err == nil {
			t.Fatal("expected error on malformed JSON, got nil")
		}
	})

	t.Run("ValidProjectLifecycle", func(t *testing.T) {
		payload := []byte(`{"name":"Valid Project","max_scale":100,"matrix_size":3}`)
		if err := store.SaveProjectData(ctx, "proj_1", payload); err != nil {
			t.Fatalf("SaveProjectData failed: %v", err)
		}

		exists, errExists := store.ProjectExists(ctx, "proj_1")
		if errExists != nil {
			t.Fatalf("ProjectExists failed: %v", errExists)
		}
		if !exists {
			t.Fatal("expected project to exist")
		}

		loaded, errLoad := store.LoadProjectData(ctx, "proj_1")
		if errLoad != nil {
			t.Fatalf("LoadProjectData failed: %v", errLoad)
		}
		if string(loaded) != string(payload) {
			t.Fatalf("expected payload %q, got %q", string(payload), string(loaded))
		}

		all, errList := store.ListAllProjectData(ctx)
		if errList != nil {
			t.Fatalf("ListAllProjectData failed: %v", errList)
		}
		if len(all) != 1 {
			t.Fatalf("expected 1 project in ListAllProjectData, got %d", len(all))
		}

		if errDel := store.DeleteProjectData(ctx, "proj_1"); errDel != nil {
			t.Fatalf("DeleteProjectData failed: %v", errDel)
		}

		if _, errNotFound := store.LoadProjectData(ctx, "proj_1"); !errors.Is(errNotFound, db.ErrProjectNotFound) {
			t.Fatalf("expected ErrProjectNotFound after deletion, got %v", errNotFound)
		}

		remaining, errRem := store.ListAllProjectData(ctx)
		if errRem != nil {
			t.Fatalf("ListAllProjectData after deletion failed: %v", errRem)
		}
		if len(remaining) != 0 {
			t.Fatalf("expected 0 orphaned project snapshots, got %d", len(remaining))
		}
	})
}
