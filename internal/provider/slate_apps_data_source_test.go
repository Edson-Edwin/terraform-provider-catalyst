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

func TestSlateAppsDataSourceThroughTerraform(t *testing.T) {
	const name = "catalyst_slate_apps"
	const configuredApp = `{"id":9007199254740993123,"name":"Configured","app_type":"cli","project_details":{"id":"123"},"app_config":{"framework":"react","node_runtime":"node22","build_path":"dist","root_path":"src","deployment_name":"development","env_variables":["private-metadata"],"build_command":"private-metadata"},"modified_by":{"email_id":"private-metadata"}}`
	const legacyApp = `{"id":"1234","name":"Legacy","app_config":{"framework":null,"build_path":""}}`
	for _, tc := range []struct {
		name, body string
		expected   []any
	}{
		{"metadata and sort", `{"status":"success","data":[` + configuredApp + `,` + legacyApp + `]}`, []any{
			map[string]any{"id": "1234", "name": "Legacy", "app_type": nil, "framework": nil, "node_runtime": nil, "build_path": "", "root_path": nil, "deployment_name": nil},
			map[string]any{"id": "9007199254740993123", "name": "Configured", "app_type": "cli", "framework": "react", "node_runtime": "node22", "build_path": "dist", "root_path": "src", "deployment_name": "development"},
		}},
		{"empty", `{"status":"success","data":[]}`, []any{}},
		{"wrong project", `{"status":"success","data":[` + strings.Replace(configuredApp, `"project_details":{"id":"123"}`, `"project_details":{"id":"456"}`, 1) + `]}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clearEnvironment(t)
			server := providerserver.NewProtocol6(&CatalystProvider{httpClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.Method != http.MethodGet || req.URL.String() != "https://api.catalyst.zoho.in/slate/v1/project/123/app" || req.Header.Get("CATALYST-ORG") != "321" || req.Header.Get("Environment") != "Development" {
					t.Fatal("unexpected Slate app request")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body)), Header: make(http.Header)}, nil
			})}})()
			configured, err := server.ConfigureProvider(t.Context(), &tfprotov6.ConfigureProviderRequest{Config: jsonConfig(t, map[string]any{"access_token": "fixture", "data_center": "in", "organization_id": "321"})})
			if err != nil {
				t.Fatal(err)
			}
			checkDiagnostics(t, configured.Diagnostics)
			read, err := server.ReadDataSource(t.Context(), &tfprotov6.ReadDataSourceRequest{TypeName: name, Config: jsonConfig(t, map[string]any{"project_id": "123"})})
			if err != nil {
				t.Fatal(err)
			}
			if tc.expected == nil {
				if !hasError(read.Diagnostics) {
					t.Fatal("foreign project app was accepted")
				}
				for _, diagnostic := range read.Diagnostics {
					if strings.Contains(diagnostic.Detail, "private-metadata") {
						t.Fatal("diagnostic leaked API metadata")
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
				t.Fatal("missing Slate app state")
			}
			stateType := providerSchema.DataSourceSchemas[name].ValueType()
			actual, err := read.State.Unmarshal(stateType)
			if err != nil {
				t.Fatal(err)
			}
			expected, err := jsonConfig(t, map[string]any{"project_id": "123", "apps": tc.expected}).Unmarshal(stateType)
			if err != nil || !expected.Equal(actual) || strings.Contains(actual.String(), "private-metadata") {
				t.Fatal("unexpected or private Slate app state")
			}
		})
	}
}
