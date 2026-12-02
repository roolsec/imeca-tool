// Package repository provides data access abstraction for project persistence.
package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"imeca/pkg/db"
	"imeca/pkg/schema"
)

// ProjectRepository defines storage methods for IMECA projects.
type ProjectRepository interface {
	CreateProject(ctx context.Context, proj *schema.Project) error
	GetProject(ctx context.Context, id string) (*schema.Project, error)
	SaveProject(ctx context.Context, proj *schema.Project) error
	DeleteProject(ctx context.Context, id string) error
	ListProjects(ctx context.Context) ([]*schema.Project, error)
	ProjectExists(ctx context.Context, id string) (bool, error)
	Close() error
}

// repository implements ProjectRepository using the Data Access Layer.
type repository struct {
	dataStore *db.DataStore
}

// NewProjectRepository initializes the underlying storage and constructs a ProjectRepository.
func NewProjectRepository(dbPath ...string) (ProjectRepository, error) {
	path := ""
	if len(dbPath) > 0 {
		path = dbPath[0]
	}
	store, errStore := db.NewDataStore(path)
	if errStore != nil {
		return nil, errStore
	}
	return &repository{
		dataStore: store,
	}, nil
}

// Close closes the underlying storage connection.
func (r *repository) Close() error {
	return r.dataStore.Close()
}

// ProjectExists checks whether a project with the given ID exists in storage.
func (r *repository) ProjectExists(ctx context.Context, id string) (bool, error) {
	if id == "" {
		return false, nil
	}
	return r.dataStore.ProjectExists(ctx, id)
}

// CreateProject persists a new project record.
func (r *repository) CreateProject(ctx context.Context, proj *schema.Project) error {
	return r.SaveProject(ctx, proj)
}

// GetProject retrieves a project by its unique ID.
func (r *repository) GetProject(ctx context.Context, id string) (*schema.Project, error) {
	if id == "" {
		return nil, errors.New("project id cannot be empty")
	}

	raw, err := r.dataStore.LoadProjectData(ctx, id)
	if err != nil {
		return nil, err
	}

	var proj schema.Project
	if errUnmarshal := json.Unmarshal(raw, &proj); errUnmarshal != nil {
		return nil, errUnmarshal
	}
	return &proj, nil
}

// SaveProject persists changes to an existing project.
func (r *repository) SaveProject(ctx context.Context, proj *schema.Project) error {
	if proj == nil || proj.ID == "" {
		return errors.New("invalid project data")
	}

	proj.UpdatedAt = time.Now()
	raw, err := json.Marshal(proj)
	if err != nil {
		return err
	}

	return r.dataStore.SaveProjectData(ctx, proj.ID, raw)
}

// DeleteProject removes a project permanently from storage.
func (r *repository) DeleteProject(ctx context.Context, id string) error {
	if id == "" {
		return errors.New("project id cannot be empty")
	}

	return r.dataStore.DeleteProjectData(ctx, id)
}

// ListProjects returns a slice of all stored projects.
func (r *repository) ListProjects(ctx context.Context) ([]*schema.Project, error) {
	rawMap, err := r.dataStore.ListAllProjectData(ctx)
	if err != nil {
		return nil, err
	}

	projects := make([]*schema.Project, 0, len(rawMap))
	for _, raw := range rawMap {
		var proj schema.Project
		if errUnmarshal := json.Unmarshal(raw, &proj); errUnmarshal != nil {
			return nil, errUnmarshal
		}
		projects = append(projects, &proj)
	}
	return projects, nil
}
