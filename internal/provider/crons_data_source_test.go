// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

func TestCronsDataSourceThroughTerraform(t *testing.T) {
	const name = "catalyst_crons"
	const circuit = `{"id":9007199254740993124,"cron_name":"circuit","cron_type":"Calendar","cron_execution_type":"pre-defined","cron_status":true,"project_details":{"id":"123"},"job_meta":{"target_type":"Circuit","jobpool_id":9007199254740993125,"target_details":{"id":"9007199254740993126"},"params":{"token":"private-payload"}}}`
	const webhook = `{"id":"2","cron_name":"hook","cron_type":"FutureSchedule","cron_execution_type":"dynamic","cron_status":false,"project_details":{"id":123},"job_meta":{"target_type":"Webhook","jobpool_id":"456","target_details":{"target_name":"https://private-payload"}},"created_by":{"email_id":"private-payload"}}`
	for _, tc := range []struct {
		name, projectID, body string
		status                int
		expected              []any
	}{
		{"metadata projection and sort", "123", `{"status":"success","data":[` + circuit + `,` + webhook + `]}`, 200, []any{
			map[string]any{"id": "2", "name": "hook", "schedule_type": "FutureSchedule", "execution_type": "dynamic", "enabled": false, "target_type": "Webhook", "job_pool_id": "456", "target_id": nil},
			map[string]any{"id": "9007199254740993124", "name": "circuit", "schedule_type": "Calendar", "execution_type": "pre-defined", "enabled": true, "target_type": "Circuit", "job_pool_id": "9007199254740993125", "target_id": "9007199254740993126"},
		}},
		{"empty", "123", `{"status":"success","data":[]}`, 200, []any{}},
		{"wrong project", "123", `{"status":"success","data":[` + strings.Replace(circuit, `"project_details":{"id":"123"}`, `"project_details":{"id":"99"}`, 1) + `]}`, 200, nil},
		{"duplicate", "123", `{"status":"success","data":[` + circuit + `,` + circuit + `]}`, 200, nil},
		{"denied", "123", "private-payload", 403, nil},
		{"invalid project", "../123", "", 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearEnvironment(t)
			calls := 0
			server := providerserver.NewProtocol6(&CatalystProvider{httpClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				if tc.status == 0 || req.Method != http.MethodGet || req.URL.String() != "https://api.catalyst.zoho.in/baas/v1/project/123/job_scheduling/cron" ||
					req.Header.Get("CATALYST-ORG") != "321" || req.Header.Get("Environment") != "Development" || req.Header.Get("Authorization") != "Zoho-oauthtoken fixture" {
					t.Fatal("unexpected Catalyst cron inventory request")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
			})}})()
			configured, err := server.ConfigureProvider(t.Context(), &tfprotov6.ConfigureProviderRequest{Config: jsonConfig(t, map[string]any{"access_token": "fixture", "data_center": "in", "organization_id": "321"})})
			if err != nil {
				t.Fatal(err)
			}
			checkDiagnostics(t, configured.Diagnostics)
			config := jsonConfig(t, map[string]any{"project_id": tc.projectID})
			validated, err := server.ValidateDataResourceConfig(t.Context(), &tfprotov6.ValidateDataResourceConfigRequest{TypeName: name, Config: config})
			if err != nil || hasError(validated.Diagnostics) != (tc.status == 0) || calls != 0 {
				t.Fatalf("unexpected validation result: %v", err)
			}
			read, err := server.ReadDataSource(t.Context(), &tfprotov6.ReadDataSourceRequest{TypeName: name, Config: config})
			if err != nil {
				t.Fatal(err)
			}
			if (tc.status == 0 && calls != 0) || (tc.status != 0 && calls != 1) {
				t.Fatalf("unexpected request count: %d", calls)
			}
			if tc.expected == nil {
				if !hasError(read.Diagnostics) {
					t.Fatal("expected a failed inventory read")
				}
				for _, diagnostic := range read.Diagnostics {
					if strings.Contains(diagnostic.Detail, "private-payload") {
						t.Fatal("diagnostic leaked an API response")
					}
				}
				return
			}
			checkDiagnostics(t, read.Diagnostics)
			providerSchema, err := server.GetProviderSchema(t.Context(), &tfprotov6.GetProviderSchemaRequest{})
			if err != nil {
				t.Fatal(err)
			}
			if read.State == nil {
				t.Fatal("read returned no Terraform state")
			}
			stateType := providerSchema.DataSourceSchemas[name].ValueType()
			actual, err := read.State.Unmarshal(stateType)
			if err != nil {
				t.Fatal(err)
			}
			expected, err := jsonConfig(t, map[string]any{"project_id": tc.projectID, "crons": tc.expected}).Unmarshal(stateType)
			if err != nil || !expected.Equal(actual) {
				t.Fatalf("unexpected inventory state: %v (%v)", actual, err)
			}
		})
	}
}
