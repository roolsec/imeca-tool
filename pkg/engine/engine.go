// Package engine defines the analytical engine interface and IMECA mathematical model implementation.
package engine

import (
	"context"

	"imeca/pkg/schema"
)

// Engine defines the contract for analytical calculation models.
type Engine interface {
	CalculateCriticality(ctx context.Context, proj *schema.Project, withCM bool) ([]schema.MatrixResult, error)
	BuildMatrixGrid(ctx context.Context, proj *schema.Project) (*schema.MatrixGrid, error)
	DiscretizeScore(score float64, maxScale float64, matrixSize int) int
	EvaluateCellColor(p int, s int, z int) string

	BuildPreProbTable(ctx context.Context, proj *schema.Project) (*schema.AssessmentTableViewSet, error)
	BuildPreSevTable(ctx context.Context, proj *schema.Project) (*schema.AssessmentTableViewSet, error)
	BuildPostProbTable(ctx context.Context, proj *schema.Project) (*schema.AssessmentTableViewSet, error)
	BuildPostSevTable(ctx context.Context, proj *schema.Project) (*schema.AssessmentTableViewSet, error)
}
