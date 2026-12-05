package clustering

import (
	"context"
	"fmt"
	"time"

	territoriesv1 "github.com/Lama189/viridi-sfa-app/gen/go/territories/v1"
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Client struct {
	conn    *grpc.ClientConn
	client  territoriesv1.TerritoryClusteringServiceClient
	timeout time.Duration
}

func NewClient(addr string, timeout time.Duration) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("connect clustering grpc: %w", err)
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &Client{
		conn:    conn,
		client:  territoriesv1.NewTerritoryClusteringServiceClient(conn),
		timeout: timeout,
	}, nil
}

func (c *Client) Close() error {
	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

func (c *Client) BuildClusters(ctx context.Context, points []*domain.RetailPoint, agentsCount int) ([]*domain.TerritoryCluster, error) {
	if agentsCount <= 0 {
		return nil, domain.ErrInvalidEmployeesCount
	}
	if len(points) == 0 {
		return nil, nil
	}

	pointByID := make(map[uuid.UUID]*domain.RetailPoint, len(points))
	reqPoints := make([]*territoriesv1.RetailPointInput, 0, len(points))
	for _, p := range points {
		pointByID[p.ID] = p
		in := &territoriesv1.RetailPointInput{Id: p.ID.String()}
		if p.Latitude != nil {
			lat, _ := p.Latitude.Float64()
			in.Latitude = &lat
		}
		if p.Longitude != nil {
			lon, _ := p.Longitude.Float64()
			in.Longitude = &lon
		}
		reqPoints = append(reqPoints, in)
	}

	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.client.BuildClusters(callCtx, &territoriesv1.BuildClustersRequest{
		Points:      reqPoints,
		AgentsCount: int32(agentsCount),
	})
	if err != nil {
		return nil, fmt.Errorf("clustering grpc call: %w", err)
	}

	clusters := make([]*domain.TerritoryCluster, 0, len(resp.Clusters))
	for _, out := range resp.Clusters {
		clusterID, err := uuid.Parse(out.Id)
		if err != nil {
			clusterID = uuid.New()
		}
		rps := make([]*domain.RetailPoint, 0, len(out.RetailPointIds))
		for _, idStr := range out.RetailPointIds {
			rpID, err := uuid.Parse(idStr)
			if err != nil {
				continue
			}
			if rp, ok := pointByID[rpID]; ok {
				rps = append(rps, rp)
			}
		}
		clusters = append(clusters, &domain.TerritoryCluster{
			ID:              clusterID,
			RetailPoints:    rps,
			CenterLatitude:  decimal.NewFromFloat(out.CentroidLat),
			CenterLongitude: decimal.NewFromFloat(out.CentroidLon),
		})
	}
	return clusters, nil
}
