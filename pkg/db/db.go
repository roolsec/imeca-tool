// Package db provides atomic JSON file storage operations for IMECA projects.
package db

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	defaultStorageDir = "data/projects"
)

var (
	// ErrProjectNotFound indicates that a project with the given ID was not found in storage.
	ErrProjectNotFound = errors.New("project not found")
	// ErrEmptyProjectID indicates that an empty project ID was provided.
	ErrEmptyProjectID = errors.New("project id cannot be empty")
	// ErrEmptyPayload indicates that an empty payload was provided.
	ErrEmptyPayload = errors.New("payload cannot be empty")
	// ErrInvalidProjectID indicates an invalid or unsafe project ID.
	ErrInvalidProjectID = errors.New("invalid project id")
)

// DataStore handles data access operations using local JSON files.
type DataStore struct {
	mu  sync.RWMutex
	dir string
}

// NewDataStore initializes a new DataStore instance managing JSON project files.
func NewDataStore(storagePath string) (*DataStore, error) {
	dir := defaultStorageDir
	if storagePath != "" {
		cleaned := filepath.Clean(storagePath)
		if filepath.Ext(cleaned) != "" {
			dir = filepath.Join(filepath.Dir(cleaned), strings.TrimSuffix(filepath.Base(cleaned), filepath.Ext(cleaned))+"_projects")
		} else {
			dir = cleaned
		}
	}

	if err := os.MkdirAll(dir, 0750); err != nil {
		return nil, err
	}

	return &DataStore{
		dir: dir,
	}, nil
}

func validateID(id string) error {
	if id == "" {
		return ErrEmptyProjectID
	}
	if strings.Contains(id, "/") || strings.Contains(id, "\\") || strings.Contains(id, "..") {
		return ErrInvalidProjectID
	}
	return nil
}

// LoadProjectData reads a project JSON file from storage.
func (ds *DataStore) LoadProjectData(ctx context.Context, id string) ([]byte, error) {
	if errCtx := ctx.Err(); errCtx != nil {
		return nil, errCtx
	}
	if errID := validateID(id); errID != nil {
		return nil, errID
	}

	ds.mu.RLock()
	defer ds.mu.RUnlock()

	targetPath := filepath.Join(ds.dir, id+".json")
	data, err := os.ReadFile(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrProjectNotFound
		}
		return nil, err
	}

	return data, nil
}

// ProjectExists checks whether a project with the given ID exists in storage.
func (ds *DataStore) ProjectExists(ctx context.Context, id string) (bool, error) {
	if errCtx := ctx.Err(); errCtx != nil {
		return false, errCtx
	}
	if errID := validateID(id); errID != nil {
		return false, errID
	}

	ds.mu.RLock()
	defer ds.mu.RUnlock()

	targetPath := filepath.Join(ds.dir, id+".json")
	_, err := os.Stat(targetPath)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// SaveProjectData inserts or updates a project record in atomic JSON storage.
func (ds *DataStore) SaveProjectData(ctx context.Context, id string, raw []byte) error {
	if errCtx := ctx.Err(); errCtx != nil {
		return errCtx
	}
	if id == "" {
		return ErrEmptyProjectID
	}
	if len(raw) == 0 {
		return ErrEmptyPayload
	}

	var payload struct {
		Name       string  `json:"name"`
		MaxScale   float64 `json:"max_scale"`
		MatrixSize int     `json:"matrix_size"`
	}
	if errUnmarshal := json.Unmarshal(raw, &payload); errUnmarshal != nil {
		return errUnmarshal
	}

	if errID := validateID(id); errID != nil {
		return errID
	}

	ds.mu.Lock()
	defer ds.mu.Unlock()

	targetPath := filepath.Join(ds.dir, id+".json")
	tmpPath := targetPath + ".tmp"

	if errWrite := os.WriteFile(tmpPath, raw, 0600); errWrite != nil {
		os.Remove(tmpPath)
		return errWrite
	}

	if errRename := os.Rename(tmpPath, targetPath); errRename != nil {
		os.Remove(tmpPath)
		return errRename
	}

	return nil
}

// DeleteProjectData removes a project record from storage.
func (ds *DataStore) DeleteProjectData(ctx context.Context, id string) error {
	if errCtx := ctx.Err(); errCtx != nil {
		return errCtx
	}
	if errID := validateID(id); errID != nil {
		return errID
	}

	ds.mu.Lock()
	defer ds.mu.Unlock()

	targetPath := filepath.Join(ds.dir, id+".json")
	err := os.Remove(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ErrProjectNotFound
		}
		return err
	}

	return nil
}

// ListAllProjectData retrieves all project records from storage.
func (ds *DataStore) ListAllProjectData(ctx context.Context) (map[string][]byte, error) {
	if errCtx := ctx.Err(); errCtx != nil {
		return nil, errCtx
	}

	ds.mu.RLock()
	defer ds.mu.RUnlock()

	entries, err := os.ReadDir(ds.dir)
	if err != nil {
		return nil, err
	}

	result := make(map[string][]byte, len(entries))
	for _, entry := range entries {
		if errCtx := ctx.Err(); errCtx != nil {
			return nil, errCtx
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".json")
		filePath := filepath.Join(ds.dir, entry.Name())
		data, errRead := os.ReadFile(filePath)
		if errRead != nil {
			return nil, errRead
		}
		result[id] = data
	}

	return result, nil
}

// Close releases resources held by DataStore.
func (ds *DataStore) Close() error {
	return nil
}
