// SPDX-License-Identifier: MPL-2.0

package catalyst

import (
	"context"
	"errors"
	"slices"
	"strings"
)

// CronInventoryEntry projects the identity and type metadata of a pre-defined or dynamic
// cron independently of the schedule details and job inputs used by managed resources.
type CronInventoryEntry struct {
	ID            ID     `json:"id"`
	Name          string `json:"cron_name"`
	ScheduleType  string `json:"cron_type"`
	ExecutionType string `json:"cron_execution_type"`
	Enabled       *bool  `json:"cron_status"`
	Project       struct {
		ID ID `json:"id"`
	} `json:"project_details"`
	Job struct {
		TargetType    string `json:"target_type"`
		PoolID        ID     `json:"jobpool_id"`
		TargetID      *ID    `json:"target_id"`
		TargetDetails struct {
			ID *ID `json:"id"`
		} `json:"target_details"`
	} `json:"job_meta"`
}

// ListCrons returns cron metadata in deterministic ID order.
func (c *Client) ListCrons(ctx context.Context, projectID string) ([]CronInventoryEntry, error) {
	path, err := cronPath(projectID, "")
	if err != nil {
		return nil, err
	}
	crons, err := getList[CronInventoryEntry](ctx, c, path)
	if err != nil {
		return nil, err
	}
	seen := make(map[ID]bool, len(crons))
	for i := range crons {
		cron := &crons[i]
		if string(cron.Project.ID) != projectID || !ValidID(string(cron.ID)) || seen[cron.ID] ||
			strings.TrimSpace(cron.Name) == "" || strings.TrimSpace(cron.ScheduleType) == "" ||
			(cron.ExecutionType != "pre-defined" && cron.ExecutionType != "dynamic") || cron.Enabled == nil ||
			strings.TrimSpace(cron.Job.TargetType) == "" || !ValidID(string(cron.Job.PoolID)) {
			return nil, errors.New("the Catalyst API returned incomplete, duplicate or mismatched cron metadata")
		}
		if nested := cron.Job.TargetDetails.ID; nested != nil {
			if cron.Job.TargetID != nil && *cron.Job.TargetID != *nested {
				return nil, errors.New("the Catalyst API returned mismatched scheduled target identities")
			}
			cron.Job.TargetID = nested
		}
		seen[cron.ID] = true
	}
	slices.SortFunc(crons, func(a, b CronInventoryEntry) int { return strings.Compare(string(a.ID), string(b.ID)) })
	return crons, nil
}
