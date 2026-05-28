package gcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	logging "cloud.google.com/go/logging/apiv2"
	"cloud.google.com/go/logging/apiv2/loggingpb"
	"google.golang.org/api/iterator"
	audit "google.golang.org/genproto/googleapis/cloud/audit"
	"google.golang.org/protobuf/proto"
)

// generativelanguage.googleapis.com does not support service-level audit logging
// so only aiplatform.googleapis.com produces entries in Cloud Logging.
var aiServices = []string{
	"aiplatform.googleapis.com",
}

// LastProjectAIUsage returns the timestamp of the most recent AI service log
// entry found in Cloud Logging for the given project. Returns zero time if no
// entries are found (e.g. Data Access audit logs not enabled).
func LastProjectAIUsage(ctx context.Context, projectID string) (time.Time, error) {
	client, err := logging.NewClient(ctx)
	if err != nil {
		return time.Time{}, fmt.Errorf("creating logging client: %w", err)
	}
	defer client.Close()

	var svcFilters []string
	for _, svc := range aiServices {
		svcFilters = append(svcFilters,
			fmt.Sprintf(`protoPayload.serviceName="%s"`, svc),
		)
	}
	filter := "(" + strings.Join(svcFilters, " OR ") + ")"

	req := &loggingpb.ListLogEntriesRequest{
		ResourceNames: []string{fmt.Sprintf("projects/%s", projectID)},
		Filter:        filter,
		OrderBy:       "timestamp desc",
		PageSize:      1,
	}

	it := client.ListLogEntries(ctx, req)
	entry, err := it.Next()
	if err == iterator.Done {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("querying logs for %s: %w", projectID, err)
	}
	return entry.Timestamp.AsTime(), nil
}

type AuditAuthEntry struct {
	Timestamp        time.Time
	Project          string
	Service          string
	Method           string
	PrincipalEmail   string
	PrincipalSubject string
	ThirdParty       map[string]string
	CallerIP         string
}

// FetchAuditAuthInfo returns recent audit log entries for AI services,
// extracting authentication fields to determine how callers are identified.
func FetchAuditAuthInfo(ctx context.Context, projectID string, limit int32) ([]AuditAuthEntry, error) {
	client, err := logging.NewClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating logging client: %w", err)
	}
	defer client.Close()

	var svcFilters []string
	for _, svc := range aiServices {
		svcFilters = append(svcFilters, fmt.Sprintf(`protoPayload.serviceName="%s"`, svc))
	}
	filter := "(" + strings.Join(svcFilters, " OR ") + ")"

	req := &loggingpb.ListLogEntriesRequest{
		ResourceNames: []string{fmt.Sprintf("projects/%s", projectID)},
		Filter:        filter,
		OrderBy:       "timestamp desc",
		PageSize:      limit,
	}

	var entries []AuditAuthEntry
	it := client.ListLogEntries(ctx, req)
	for {
		entry, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("querying logs for %s: %w", projectID, err)
		}

		ae := AuditAuthEntry{
			Timestamp: entry.Timestamp.AsTime(),
			Project:   projectID,
		}

		if pp, ok := entry.Payload.(*loggingpb.LogEntry_ProtoPayload); ok {
			var al audit.AuditLog
			if err := proto.Unmarshal(pp.ProtoPayload.Value, &al); err == nil {
				ae.Service = al.ServiceName
				ae.Method = al.MethodName
				if ai := al.AuthenticationInfo; ai != nil {
					ae.PrincipalEmail = ai.PrincipalEmail
					ae.PrincipalSubject = ai.PrincipalSubject
					if tp := ai.ThirdPartyPrincipal; tp != nil {
						ae.ThirdParty = make(map[string]string)
						for k, v := range tp.Fields {
							ae.ThirdParty[k] = fmt.Sprintf("%v", v.AsInterface())
						}
					}
				}
				if ri := al.RequestMetadata; ri != nil {
					ae.CallerIP = ri.CallerIp
				}
			}
		}

		entries = append(entries, ae)
	}
	return entries, nil
}
