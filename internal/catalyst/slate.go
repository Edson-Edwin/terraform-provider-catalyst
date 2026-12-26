// SPDX-License-Identifier: MPL-2.0

package catalyst

import (
	"context"
	"errors"
	"slices"
	"strings"
)

// SlateApp contains the public application identity and supported configuration metadata.
type SlateApp struct {
	ID      ID      `json:"id"`
	Name    string  `json:"name"`
	AppType *string `json:"app_type"`
	Config  struct {
		Framework      *string `json:"framework"`
		NodeRuntime    *string `json:"node_runtime"`
		BuildPath      *string `json:"build_path"`
		RootPath       *string `json:"root_path"`
		DeploymentName *string `json:"deployment_name"`
	} `json:"app_config"`
}

// ListSlateApps uses the same project-scoped list endpoint and field names as
// the official CLI. Commands and environment variables are omitted from the projection.
func (c *Client) ListSlateApps(ctx context.Context, projectID string) ([]SlateApp, error) {
	if !ValidID(projectID) {
		return nil, errors.New("project id must be a positive integer written as a string")
	}
	type slateAppResponse struct {
		SlateApp
		ProjectDetails *struct {
			ID ID `json:"id"`
		} `json:"project_details"`
	}
	response, err := getList[slateAppResponse](ctx, c, "/slate/v1/project/"+projectID+"/app")
	if err != nil {
		return nil, err
	}
	items := make([]SlateApp, 0, len(response))
	seen := make(map[ID]bool, len(response))
	for _, item := range response {
		if !ValidID(string(item.ID)) || strings.TrimSpace(item.Name) == "" || seen[item.ID] ||
			(item.ProjectDetails != nil && string(item.ProjectDetails.ID) != projectID) {
			return nil, errors.New("the Catalyst API returned incomplete, duplicate, or mismatched Slate app metadata")
		}
		seen[item.ID] = true
		items = append(items, item.SlateApp)
	}
	slices.SortFunc(items, func(a, b SlateApp) int { return strings.Compare(string(a.ID), string(b.ID)) })
	return items, nil
}
