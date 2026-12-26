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

func TestCurrentUserDataSourceThroughTerraform(t *testing.T) {
	const name = "catalyst_current_user"
	for _, tc := range []struct {
		name, project, body string
		status              int
		expected            map[string]any
	}{
		{"administrator", "123", `{"status":"success","data":{"user_id":9007199254740993123,"role_details":{"role_id":"456","role_name":"App Administrator"},"user_type":"App Administrator","status":"ACTIVE","email_id":"private-value","first_name":"private-value","org_id":789}}`, 200,
			map[string]any{"project_id": "123", "user_available": true, "user_id": "9007199254740993123", "role_id": "456", "role_name": "App Administrator", "user_type": "App Administrator", "status": "ACTIVE"}},
		{"role missing", "123", `{"status":"success","data":{"user_id":"45","user_type":"App User","role_details":null}}`, 200,
			map[string]any{"project_id": "123", "user_available": true, "user_id": "45", "role_id": nil, "role_name": nil, "user_type": "App User", "status": nil}},
		{"role name only", "123", `{"status":"success","data":{"user_id":"45","role_details":{"role_name":"Operator"}}}`, 200,
			map[string]any{"project_id": "123", "user_available": true, "user_id": "45", "role_id": nil, "role_name": "Operator", "user_type": nil, "status": nil}},
		{"no application record", "123", `{"status":"success","data":null}`, 200,
			map[string]any{"project_id": "123", "user_available": false, "user_id": nil, "role_id": nil, "role_name": nil, "user_type": nil, "status": nil}},
		{"missing data", "123", `{"status":"success"}`, 200, nil},
		{"failed lookup", "123", `{"status":"failure","data":null}`, 200, nil},
		{"denied", "123", "private-value", 403, nil},
		{"bad project", "../bad", "", 0, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearEnvironment(t)
			calls := 0
			server := providerserver.NewProtocol6(&CatalystProvider{httpClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				if tc.status == 0 || req.Method != http.MethodGet || req.URL.String() != "https://api.catalyst.zoho.in/baas/v1/project/123/project-user/current" {
					t.Fatal("unexpected current user request")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
			})}})()
			configured, err := server.ConfigureProvider(t.Context(), &tfprotov6.ConfigureProviderRequest{Config: jsonConfig(t, map[string]any{"access_token": "fixture", "data_center": "in", "organization_id": "321"})})
			if err != nil {
				t.Fatal(err)
			}
			checkDiagnostics(t, configured.Diagnostics)
			config := jsonConfig(t, map[string]any{"project_id": tc.project})
			validated, err := server.ValidateDataResourceConfig(t.Context(), &tfprotov6.ValidateDataResourceConfigRequest{TypeName: name, Config: config})
			if err != nil || hasError(validated.Diagnostics) != (tc.status == 0) || calls != 0 {
				t.Fatalf("invalid validation result, calls=%d err=%v", calls, err)
			}
			read, err := server.ReadDataSource(t.Context(), &tfprotov6.ReadDataSourceRequest{TypeName: name, Config: config})
			if err != nil {
				t.Fatal(err)
			}
			if (tc.status == 0 && calls != 0) || (tc.status != 0 && calls != 1) {
				t.Fatalf("unexpected read count %d", calls)
			}
			if tc.expected == nil {
				if !hasError(read.Diagnostics) {
					t.Fatal("invalid current user request succeeded")
				}
				for _, d := range read.Diagnostics {
					if strings.Contains(d.Detail, "private-value") {
						t.Fatal("diagnostic exposed private user details")
					}
				}
				return
			}
			checkDiagnostics(t, read.Diagnostics)
			schemas, err := server.GetProviderSchema(t.Context(), &tfprotov6.GetProviderSchemaRequest{})
			if err != nil || read.State == nil {
				t.Fatalf("missing current user state or schema, err=%v", err)
			}
			stateType := schemas.DataSourceSchemas[name].ValueType()
			actual, err := read.State.Unmarshal(stateType)
			if err != nil {
				t.Fatal(err)
			}
			expected, err := jsonConfig(t, tc.expected).Unmarshal(stateType)
			if err != nil || !expected.Equal(actual) || strings.Contains(actual.String(), "private-value") {
				t.Fatal("current user state did not match the allowlisted access metadata")
			}
		})
	}
}
