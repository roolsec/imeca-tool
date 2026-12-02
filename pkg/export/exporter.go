package export

import (
	"context"

	"imeca/pkg/schema"
)

type exporter interface {
	Extension() string
	Export(ctx context.Context, proj *schema.Project, doc ReportDocument) (string, error)
}
