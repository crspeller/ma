package workspace

import (
	"context"

	co "github.com/christopher/co"
)

type Manager interface {
	Create(ctx context.Context, opts CreateOptions) (*co.Workspace, error)
	Get(id string) (*co.Workspace, error)
	List() ([]*co.Workspace, error)
	Cleanup(ctx context.Context, id string) error
	UpdateMetadata(id string, metadata Metadata) error
	Sync(ctx context.Context) error
}

type CreateOptions struct {
	ID         string
	ProjectID  string
	BranchName string
	Metadata   Metadata
}

type Metadata map[string]string
