// SPDX-License-Identifier: MPL-2.0

package catalyst

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const cronInventoryCircuit = `{"id":9007199254740993124,"cron_name":"circuit","cron_type":"Calendar","cron_execution_type":"pre-defined","cron_status":true,"project_details":{"id":"123"},"job_meta":{"target_type":"Circuit","jobpool_id":9007199254740993125,"target_details":{"id":"9007199254740993126","target_name":"internal"},"params":{"token":"private-payload"},"headers":{"Authorization":"private-payload"}},"created_by":{"email_id":"private-payload"}}`
const cronInventoryWebhook = `{"id":"2","cron_name":"webhook","cron_type":"FutureSchedule","cron_execution_type":"dynamic","cron_status":false,"project_details":{"id":123},"job_meta":{"target_type":"Webhook","jobpool_id":"456","target_details":{"target_name":"https://private-payload"},"request_method":"get","url":"https://private-payload","params":{"nested":[1,2]}},"cron_detail":{"future_field":123}}`

func TestListCronsInventory(t *testing.T) {
	client := testClient(t, Config{AccessToken: "fixture", DataCenter: "in", Environment: "Development", OrganizationID: "789"}, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.Path != "/baas/v1/project/123/job_scheduling/cron" || req.URL.RawQuery != "" {
			t.Errorf("unexpected cron inventory request: %s %s", req.Method, req.URL)
		}
		if req.Header.Get("Authorization") != "Zoho-oauthtoken fixture" || req.Header.Get("CATALYST-ORG") != "789" || req.Header.Get("Environment") != "Development" {
			t.Error("missing routing or authorization headers")
		}
		writeResponse(t, w, `{"status":"success","data":[`+cronInventoryCircuit+`,`+cronInventoryWebhook+`]}`)
	})
	items, err := client.ListCrons(t.Context(), "123")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != "2" || items[1].ID != "9007199254740993124" {
		t.Fatal("incorrect inventory length or order")
	}
	if webhook := items[0]; webhook.ScheduleType != "FutureSchedule" || webhook.ExecutionType != "dynamic" || webhook.Enabled == nil || *webhook.Enabled || webhook.Job.TargetID != nil || webhook.Job.PoolID != "456" {
		t.Fatal("unsupported schedule type or webhook target metadata was not preserved")
	}
	if circuit := items[1]; circuit.ScheduleType != "Calendar" || circuit.Enabled == nil || !*circuit.Enabled || circuit.Job.PoolID != "9007199254740993125" || circuit.Job.TargetID == nil || *circuit.Job.TargetID != "9007199254740993126" {
		t.Fatal("invalid Circuit inventory metadata")
	}
	projection, err := json.Marshal(items)
	if err != nil || strings.Contains(string(projection), "private-payload") {
		t.Fatal("cron inventory retained excluded metadata")
	}
}

func TestListCronsInventoryValidation(t *testing.T) {
	list := func(items string) string { return `{"status":"success","data":[` + items + `]}` }
	for _, tc := range []struct {
		name, body string
		status     int
		valid      bool
	}{
		{"empty", list(""), 200, true},
		{"null target id", list(strings.Replace(cronInventoryWebhook, `"target_details":{"target_name":"https://private-payload"}`, `"target_details":{"id":null}`, 1)), 200, true},
		{"direct target id", list(strings.Replace(cronInventoryCircuit, `"target_details":{"id":"9007199254740993126","target_name":"internal"}`, `"target_id":9007199254740993126`, 1)), 200, true},
		{"null list", `{"status":"success","data":null}`, 200, false},
		{"malformed envelope", `{"status":"success","data":{}}`, 200, false},
		{"failure envelope", `{"status":"failure","data":[]}`, 200, false},
		{"duplicate", list(cronInventoryCircuit + "," + cronInventoryCircuit), 200, false},
		{"wrong project", list(strings.Replace(cronInventoryCircuit, `"project_details":{"id":"123"}`, `"project_details":{"id":"456"}`, 1)), 200, false},
		{"missing project", list(strings.Replace(cronInventoryCircuit, `"project_details":{"id":"123"},`, "", 1)), 200, false},
		{"missing enabled", list(strings.Replace(cronInventoryCircuit, `"cron_status":true,`, "", 1)), 200, false},
		{"bad cron id", list(strings.Replace(cronInventoryCircuit, `"id":9007199254740993124`, `"id":1.5`, 1)), 200, false},
		{"invalid pool id", list(strings.Replace(cronInventoryCircuit, `"jobpool_id":9007199254740993125`, `"jobpool_id":0`, 1)), 200, false},
		{"unknown execution type", list(strings.Replace(cronInventoryCircuit, `"pre-defined"`, `"future"`, 1)), 200, false},
		{"conflicting target identities", list(strings.Replace(cronInventoryCircuit, `"target_details":`, `"target_id":"42","target_details":`, 1)), 200, false},
		{"denied", "private-payload", 403, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := testClient(t, Config{AccessToken: "fixture"}, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				writeResponse(t, w, tc.body)
			})
			items, err := client.ListCrons(t.Context(), "123")
			if tc.valid && (err != nil || items == nil) {
				t.Fatalf("expected a complete inventory, got %v", err)
			}
			if !tc.valid && (err == nil || items != nil) {
				t.Fatal("invalid inventory was accepted")
			}
			if err != nil && strings.Contains(err.Error(), "private-payload") {
				t.Fatal("diagnostic leaked an API response")
			}
		})
	}
	t.Run("invalid project input", func(t *testing.T) {
		client := testClient(t, Config{AccessToken: "fixture"}, func(w http.ResponseWriter, _ *http.Request) {
			t.Error("invalid project input should be rejected before any request")
			w.WriteHeader(http.StatusBadRequest)
		})
		if _, err := client.ListCrons(t.Context(), "../123"); err == nil {
			t.Fatal("invalid project input was accepted")
		}
	})
}
