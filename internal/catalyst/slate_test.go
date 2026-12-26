// SPDX-License-Identifier: MPL-2.0

package catalyst

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

const slateAppFixture = `{"id":9007199254740993123,"name":"Example","app_type":"cli","project_details":{"id":"123"},"created_by":{"email_id":"private-metadata"},"app_config":{"framework":"react","node_runtime":"node22","build_path":"dist","root_path":"src","deployment_name":"development","install_command":"private-metadata","run_command":"private-metadata","build_command":"private-metadata","env_variables":["private-metadata"]}}`

func TestListSlateApps(t *testing.T) {
	client := testClient(t, Config{AccessToken: "fixture", Environment: "Development", OrganizationID: "123"}, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.RequestURI() != "/slate/v1/project/123/app" || r.Header.Get("Environment") != "Development" || r.Header.Get("CATALYST-ORG") != "123" {
			t.Error("incorrect Slate list request")
		}
		writeResponse(t, w, `{"status":"success","data":[`+slateAppFixture+`,{"id":"1234","name":"Legacy","app_config":null}]}`)
	})
	apps, err := client.ListSlateApps(t.Context(), "123")
	if err != nil || len(apps) != 2 || apps[0].ID != "1234" || apps[1].ID != "9007199254740993123" || apps[1].Name != "Example" || apps[0].Name != "Legacy" {
		t.Fatalf("incorrect Slate app identities or order: %v", err)
	}
	fields := []struct {
		value, absent *string
		want          string
	}{
		{apps[1].AppType, apps[0].AppType, "cli"},
		{apps[1].Config.Framework, apps[0].Config.Framework, "react"},
		{apps[1].Config.NodeRuntime, apps[0].Config.NodeRuntime, "node22"},
		{apps[1].Config.BuildPath, apps[0].Config.BuildPath, "dist"},
		{apps[1].Config.RootPath, apps[0].Config.RootPath, "src"},
		{apps[1].Config.DeploymentName, apps[0].Config.DeploymentName, "development"},
	}
	for _, field := range fields {
		if field.value == nil || *field.value != field.want || field.absent != nil {
			t.Fatalf("incorrect optional field for %q", field.want)
		}
	}
	projection, err := json.Marshal(apps)
	if err != nil || strings.Contains(string(projection), "private-metadata") {
		t.Fatal("Slate inventory retained excluded metadata")
	}
}

func TestListSlateAppsValidation(t *testing.T) {
	list := func(apps string) string { return `{"status":"success","data":[` + apps + `]}` }
	for _, scenario := range []struct {
		name, response string
		status         int
		valid          bool
	}{
		{"empty", list(""), 200, true},
		{"numeric project", list(strings.Replace(slateAppFixture, `"project_details":{"id":"123"}`, `"project_details":{"id":123}`, 1)), 200, true},
		{"absent project", list(`{"id":"1234","name":"Legacy"}`), 200, true},
		{"null project", list(`{"id":"1234","name":"Legacy","project_details":null}`), 200, true},
		{"wrong project", list(`{"id":"1234","name":"Other","project_details":{"id":"456"}}`), 200, false},
		{"missing project ID", list(`{"id":"1234","name":"Other","project_details":{}}`), 200, false},
		{"null project ID", list(`{"id":"1234","name":"Other","project_details":{"id":null}}`), 200, false},
		{"duplicate ID", list(slateAppFixture + `,{"id":"9007199254740993123","name":"Duplicate"}`), 200, false},
		{"bad ID", list(`{"id":1.5,"name":"Invalid"}`), 200, false},
		{"missing name", list(`{"id":1234}`), 200, false},
		{"blank name", list(`{"id":1234,"name":" "}`), 200, false},
		{"malformed config", list(`{"id":1234,"name":"Name","app_config":"private-metadata"}`), 200, false},
		{"malformed field", list(`{"id":1234,"name":"Name","app_config":{"framework":42}}`), 200, false},
		{"null list", `{"status":"success","data":null}`, 200, false},
		{"permissions", "private-metadata", 403, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			client := testClient(t, Config{AccessToken: "fixture"}, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(scenario.status)
				writeResponse(t, w, scenario.response)
			})
			items, err := client.ListSlateApps(t.Context(), "123")
			if scenario.valid && (err != nil || items == nil) {
				t.Fatalf("expected valid Slate metadata: %v", err)
			}
			if !scenario.valid && (err == nil || items != nil || strings.Contains(err.Error(), "private-metadata")) {
				t.Fatal("malformed or private response was accepted or leaked")
			}
		})
	}
	client := testClient(t, Config{AccessToken: "fixture"}, func(http.ResponseWriter, *http.Request) {
		t.Error("invalid project caused a request")
	})
	if _, err := client.ListSlateApps(t.Context(), "../123"); err == nil {
		t.Fatal("invalid project was accepted")
	}
}
