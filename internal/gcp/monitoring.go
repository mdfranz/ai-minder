package gcp

import (
	"context"
	"fmt"
	"time"

	monitoring "cloud.google.com/go/monitoring/apiv3/v2"
	"cloud.google.com/go/monitoring/apiv3/v2/monitoringpb"
	"google.golang.org/api/iterator"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type UsageRow struct {
	Project     string    `json:"project"`
	Service     string    `json:"service"`
	QuotaMetric string    `json:"quota_metric"`
	Location    string    `json:"location"`
	Value       float64   `json:"value"`
	Timestamp   time.Time `json:"timestamp"`
}

func FetchUsageMetrics(ctx context.Context, projectID string, start, end time.Time, services []string, alignPeriod time.Duration) ([]UsageRow, error) {
	client, err := monitoring.NewMetricClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating monitoring client: %w", err)
	}
	defer client.Close()

	var allRows []UsageRow
	for _, svc := range services {
		rows, err := fetchForService(ctx, client, projectID, start, end, svc, alignPeriod)
		if err != nil {
			return nil, err
		}
		allRows = append(allRows, rows...)
	}
	return allRows, nil
}

func fetchForService(ctx context.Context, client *monitoring.MetricClient, projectID string, start, end time.Time, service string, alignPeriod time.Duration) ([]UsageRow, error) {
	filter := fmt.Sprintf(
		`metric.type = "serviceruntime.googleapis.com/quota/rate/net_usage" AND resource.labels.service = "%s"`,
		service,
	)
	req := &monitoringpb.ListTimeSeriesRequest{
		Name:   fmt.Sprintf("projects/%s", projectID),
		Filter: filter,
		Interval: &monitoringpb.TimeInterval{
			StartTime: timestamppb.New(start),
			EndTime:   timestamppb.New(end),
		},
		Aggregation: &monitoringpb.Aggregation{
			AlignmentPeriod:    durationpb.New(alignPeriod),
			PerSeriesAligner:   monitoringpb.Aggregation_ALIGN_RATE,
			CrossSeriesReducer: monitoringpb.Aggregation_REDUCE_SUM,
			GroupByFields:      []string{"resource.labels.service", "metric.labels.quota_metric", "resource.labels.location"},
		},
		View: monitoringpb.ListTimeSeriesRequest_FULL,
	}

	var rows []UsageRow
	it := client.ListTimeSeries(ctx, req)
	for {
		ts, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("listing time series for %s: %w", service, err)
		}

		for _, pt := range ts.Points {
			var val float64
			if tv := pt.Value.GetDoubleValue(); tv != 0 {
				val = tv
			} else {
				val = float64(pt.Value.GetInt64Value())
			}
			rows = append(rows, UsageRow{
				Project:     projectID,
				Service:     ts.Resource.Labels["service"],
				QuotaMetric: ts.Metric.Labels["quota_metric"],
				Location:    ts.Resource.Labels["location"],
				Value:       val,
				Timestamp:   pt.Interval.EndTime.AsTime(),
			})
		}
	}
	return rows, nil
}
