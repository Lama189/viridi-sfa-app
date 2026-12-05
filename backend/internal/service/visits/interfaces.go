package visits

import (
	"context"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
)

type ClusteringClient interface {
	BuildClusters(ctx context.Context, points []*domain.RetailPoint, agentsCount int) ([]*domain.TerritoryCluster, error)
}
