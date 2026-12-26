// SPDX-License-Identifier: MPL-2.0

package catalyst

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

// GetCurrentUser reads the authenticated principal's access metadata within one project.
// A successful response containing an explicit null data field returns nil, nil.
func (c *Client) GetCurrentUser(ctx context.Context, projectID string) (*AuthUserAccess, error) {
	path, err := inventoryPath(projectID, "project-user/current")
	if err != nil {
		return nil, err
	}
	res, err := c.get(ctx, path)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, apiResponseError("Catalyst current user lookup", res)
	}
	var result struct {
		Status string          `json:"status"`
		Data   json.RawMessage `json:"data"`
	}
	if decode(res.Body, &result) != nil || result.Status != "success" || len(result.Data) == 0 {
		return nil, errors.New("the Catalyst API returned an invalid current user response")
	}
	if string(result.Data) == "null" {
		return nil, nil
	}
	var user struct {
		AuthUserAccess
		ProjectID *ID `json:"project_id"`
	}
	if json.Unmarshal(result.Data, &user) != nil || !ValidID(string(user.ID)) {
		return nil, errors.New("the Catalyst API returned invalid current user metadata")
	}
	if user.ProjectID != nil && string(*user.ProjectID) != projectID {
		return nil, errors.New("the Catalyst API returned a current user for a different project")
	}
	return &user.AuthUserAccess, nil
}
