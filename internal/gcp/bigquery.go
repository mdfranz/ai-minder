package gcp

import (
	"context"
	"fmt"
	"strings"

	"cloud.google.com/go/bigquery"
	"google.golang.org/api/iterator"
)

type SpendRow struct {
	UsageDate string  `bigquery:"usage_date" json:"usage_date"`
	ProjectID string  `bigquery:"project_id" json:"project_id"`
	Service   string  `bigquery:"service" json:"service"`
	Cost      float64 `bigquery:"cost" json:"cost"`
	Currency  string  `bigquery:"currency" json:"currency"`
}

func QueryDailySpend(ctx context.Context, billingProject, billingDataset string) ([]SpendRow, error) {
	client, err := bigquery.NewClient(ctx, billingProject)
	if err != nil {
		return nil, fmt.Errorf("creating BigQuery client: %w", err)
	}
	defer client.Close()

	// Try standard billing export table first
	rows, err := runQuery(ctx, client, billingProject, billingDataset, "gcp_billing_export_v1_*")
	if err != nil && (strings.Contains(err.Error(), "Not found") || strings.Contains(err.Error(), "not found")) {
		// Fallback to detailed resource billing export table
		return runQuery(ctx, client, billingProject, billingDataset, "gcp_billing_export_resource_v1_*")
	}

	return rows, err
}

func runQuery(ctx context.Context, client *bigquery.Client, project, dataset, tableName string) ([]SpendRow, error) {
	sql := fmt.Sprintf(`
		SELECT
		  FORMAT_TIMESTAMP('%%Y-%%m-%%d', usage_start_time) AS usage_date,
		  project.id AS project_id,
		  service.description AS service,
		  SUM(cost) AS cost,
		  currency
		FROM
		  `+"`%s.%s.%s`"+`
		WHERE
		  _PARTITIONTIME >= TIMESTAMP_SUB(CURRENT_TIMESTAMP(), INTERVAL 30 DAY)
		GROUP BY
		  usage_date,
		  project_id,
		  service,
		  currency
		ORDER BY
		  usage_date DESC,
		  cost DESC
		LIMIT 100
	`, project, dataset, tableName)

	q := client.Query(sql)
	it, err := q.Read(ctx)
	if err != nil {
		return nil, err
	}

	var results []SpendRow
	for {
		var row SpendRow
		err := it.Next(&row)
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading query results: %w", err)
		}
		results = append(results, row)
	}

	return results, nil
}
