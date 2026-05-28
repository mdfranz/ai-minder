package gcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	apikeys "cloud.google.com/go/apikeys/apiv2"
	"cloud.google.com/go/apikeys/apiv2/apikeyspb"
	"google.golang.org/api/iterator"
)

type APIKeyRow struct {
	Project         string    `json:"project"`
	ProjectNumber   string    `json:"project_number"`
	DisplayName     string    `json:"display_name"`
	UID             string    `json:"uid"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	Services        []string  `json:"services"`
	ProjectLastUsed time.Time `json:"project_last_used,omitempty"`
}

func ListAPIKeys(ctx context.Context, projectID string) ([]APIKeyRow, error) {
	client, err := apikeys.NewClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating apikeys client: %w", err)
	}
	defer client.Close()

	var rows []APIKeyRow
	it := client.ListKeys(ctx, &apikeyspb.ListKeysRequest{
		Parent: fmt.Sprintf("projects/%s/locations/global", projectID),
	})
	for {
		key, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("listing API keys for %s: %w", projectID, err)
		}

		row := APIKeyRow{
			Project:     projectID,
			DisplayName: key.DisplayName,
			UID:         key.Uid,
			CreatedAt:   key.CreateTime.AsTime(),
			UpdatedAt:   key.UpdateTime.AsTime(),
			Services:    extractServices(key.Restrictions),
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func extractServices(r *apikeyspb.Restrictions) []string {
	if r == nil {
		return []string{"unrestricted"}
	}
	if len(r.ApiTargets) == 0 {
		return []string{"unrestricted"}
	}
	var svcs []string
	for _, t := range r.ApiTargets {
		svc := t.Service
		if len(t.Methods) > 0 {
			svc += " [" + strings.Join(t.Methods, ",") + "]"
		}
		svcs = append(svcs, svc)
	}
	return svcs
}
