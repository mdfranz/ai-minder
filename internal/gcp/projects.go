package gcp

import (
	"context"
	"fmt"
	"strings"

	resourcemanager "cloud.google.com/go/resourcemanager/apiv3"
	"cloud.google.com/go/resourcemanager/apiv3/resourcemanagerpb"
	"google.golang.org/api/iterator"
)

type ProjectInfo struct {
	ID          string
	Number      string
	DisplayName string
}

func ListAccessibleProjects(ctx context.Context) ([]ProjectInfo, error) {
	client, err := resourcemanager.NewProjectsClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating resource manager client: %w", err)
	}
	defer client.Close()

	var projects []ProjectInfo
	it := client.SearchProjects(ctx, &resourcemanagerpb.SearchProjectsRequest{})
	for {
		proj, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("listing projects: %w", err)
		}
		if proj.State == resourcemanagerpb.Project_ACTIVE {
			projects = append(projects, ProjectInfo{
				ID:          proj.ProjectId,
				Number:      strings.TrimPrefix(proj.Name, "projects/"),
				DisplayName: proj.DisplayName,
			})
		}
	}
	return projects, nil
}
