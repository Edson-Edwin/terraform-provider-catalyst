// SPDX-License-Identifier: MPL-2.0
package provider

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestSmartTrainMaterialLifecycle(t *testing.T) {
	clearEnvironment(t)
	t.Setenv("CATALYST_ORGANIZATION_ID", "321")
	t.Setenv("CATALYST_ACCESS_TOKEN", "offline-test")
	const route = "/baas/v1/project/123/convokraft/api/v1/bots/456/rag_training_data?type=DEVELOPED"
	const address = "catalyst_smarttrain_material.test"
	const baseURL = "https://example.com/guide"
	const firstID = "9007199254740993123"
	const secondID = "9007199254740993124"
	var mu sync.Mutex
	var id, title string
	var creates, deletes int
	p := &CatalystProvider{httpClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		if req.URL.RequestURI() != route || req.Header.Get("CATALYST-ORG") != "321" || req.Header.Get("X-CATALYST-projectid") != "123" || req.Header.Get("X-CATALYST-Environment") != "Development" {
			return nil, fmt.Errorf("unexpected SmartTrain routing")
		}
		status, body := 200, ""
		switch req.Method {
		case http.MethodGet:
			body = `{"rag_training_data":[{"id":"12", "title":"Unrelated", "source":"URL", "url":"https://example.com/other"}]}`
			if id != "" {
				body = strings.Replace(body, `}]}`, fmt.Sprintf(`},{"id":%q,"title":%q,"source":"URL","url":%q,"status":"TRAINING","created_by":{"email":"excluded@example.com"}}]}`, id, title, baseURL+"/"), 1)
			}
		case http.MethodPost, http.MethodDelete:
			var request struct {
				Items []map[string]string `json:"rag_training_data"`
			}
			if json.NewDecoder(req.Body).Decode(&request) != nil || len(request.Items) != 1 {
				return nil, fmt.Errorf("expected one SmartTrain material per write")
			}
			if req.Method == http.MethodPost {
				if id != "" || request.Items[0]["url"] != baseURL || request.Items[0]["title"] == "" || len(request.Items[0]) != 2 {
					return nil, fmt.Errorf("unexpected SmartTrain create request")
				}
				creates++
				id, title = firstID, request.Items[0]["title"]
				if creates == 2 {
					id = secondID
				}
				status, body = 202, fmt.Sprintf(`{"status":"SUCCESS","code":"SUCCESS","info":{"files":[{"id":%q,"url":%q}]}}`, id, baseURL+"/")
			} else {
				if id == "" || request.Items[0]["id"] != id || len(request.Items[0]) != 1 {
					return nil, fmt.Errorf("unexpected SmartTrain deletion request")
				}
				deletes++
				id = ""
				body = `{"status":"SUCCESS","code":"SUCCESS"}`
			}
		default:
			return nil, fmt.Errorf("unexpected method %s", req.Method)
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	config := func(title string) string {
		return fmt.Sprintf(`provider "catalyst" {}
resource "catalyst_smarttrain_material" "test" {
  project_id = "123"
  bot_id     = "456"
  url        = %q
  title      = %q
}`, baseURL, title)
	}
	initial, changed := config("Initial"), config("Renamed")
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){"catalyst": providerserver.NewProtocol6WithError(p)},
		Steps: []resource.TestStep{
			{Config: initial, Check: resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(address, "id", firstID), resource.TestCheckResourceAttr(address, "url", baseURL), resource.TestCheckResourceAttr(address, "status", "TRAINING"))},
			{ResourceName: address, ImportState: true, ImportStateId: "123/456/" + firstID, ImportStateVerify: true, ImportStateVerifyIgnore: []string{"url"}, ImportStateCheck: func(states []*terraform.InstanceState) error {
				if len(states) != 1 || states[0].Attributes["url"] != baseURL+"/" {
					return fmt.Errorf("import did not preserve the canonical SmartTrain URL")
				}
				return nil
			}},
			{Config: changed, Check: resource.TestCheckResourceAttr(address, "id", secondID)},
			{Config: changed, PlanOnly: true},
		},
	})
	mu.Lock()
	defer mu.Unlock()
	if id != "" || creates != 2 || deletes != 2 {
		t.Fatalf("unexpected SmartTrain lifecycle: created %d, deleted %d, managed fixture present %t", creates, deletes, id != "")
	}
}

func TestSmartTrainMaterialPartialCreateRetainsIdentity(t *testing.T) {
	clearEnvironment(t)
	t.Setenv("CATALYST_ORGANIZATION_ID", "123")
	const resourceType = "catalyst_smarttrain_material"
	const id = "9007199254740993123"
	const materialURL = "https://example.com/guide"
	var posts, deletes int
	var created, denied, visible bool
	visibleTitle := "Guide"
	p := &CatalystProvider{httpClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		status, body := 200, `{"rag_training_data":[]}`
		switch req.Method {
		case http.MethodPost:
			posts++
			created = true
			status, body = 202, fmt.Sprintf(`{"status":"SUCCESS","code":"SUCCESS","info":{"files":[{"id":%q,"url":%q}]}}`, id, materialURL)
		case http.MethodGet:
			if created && !denied {
				denied = true
				status, body = 403, `{"status":"failure"}`
			} else if visible {
				body = fmt.Sprintf(`{"rag_training_data":[{"id":%q,"title":%q,"source":"URL","url":%q,"status":"TRAINING"}]}`, id, visibleTitle, materialURL)
			}
		case http.MethodDelete:
			deletes++
			return nil, fmt.Errorf("unexpected deletion of unconfirmed material")
		default:
			return nil, fmt.Errorf("unexpected method %s", req.Method)
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	server := providerserver.NewProtocol6(p)()
	configured, err := server.ConfigureProvider(t.Context(), &tfprotov6.ConfigureProviderRequest{Config: jsonConfig(t, map[string]any{"access_token": "test"})})
	if err != nil {
		t.Fatal(err)
	}
	checkDiagnostics(t, configured.Diagnostics)
	values := map[string]any{"project_id": "123", "bot_id": "456", "title": "Guide", "url": materialURL}
	applied, err := server.ApplyResourceChange(t.Context(), &tfprotov6.ApplyResourceChangeRequest{TypeName: resourceType, PriorState: jsonConfig(t, nil), PlannedState: boundResourceState(t, values), Config: jsonConfig(t, values)})
	if err != nil || !hasError(applied.Diagnostics) || applied.NewState == nil {
		t.Fatal("expected creation error with recovery state")
	}
	schemas, err := server.GetProviderSchema(t.Context(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	checkIdentity := func(state *tfprotov6.DynamicValue) map[string]tftypes.Value {
		t.Helper()
		if state == nil {
			t.Fatal("state missing")
		}
		decoded, err := state.Unmarshal(schemas.ResourceSchemas[resourceType].ValueType())
		if err != nil || decoded.IsNull() {
			t.Fatal("recovery state missing")
		}
		var attrs map[string]tftypes.Value
		if err = decoded.As(&attrs); err != nil {
			t.Fatal(err)
		}
		var foundID string
		if err = attrs["id"].As(&foundID); err != nil || foundID != id {
			t.Fatal("created identity was lost")
		}
		return attrs
	}
	checkState := func(state *tfprotov6.DynamicValue, pending bool) {
		t.Helper()
		attrs := checkIdentity(state)
		var foundPending bool
		if err := attrs["creation_pending"].As(&foundPending); err != nil || foundPending != pending {
			t.Fatalf("incorrect visibility marker: %t", foundPending)
		}
	}
	checkState(applied.NewState, true)
	// Terraform can restart the provider between the interrupted apply and refresh.
	server = providerserver.NewProtocol6(p)()
	configured, err = server.ConfigureProvider(t.Context(), &tfprotov6.ConfigureProviderRequest{Config: jsonConfig(t, map[string]any{"access_token": "test"})})
	if err != nil {
		t.Fatal(err)
	}
	checkDiagnostics(t, configured.Diagnostics)
	read, err := server.ReadResource(t.Context(), &tfprotov6.ReadResourceRequest{TypeName: resourceType, CurrentState: applied.NewState})
	if err != nil || !hasError(read.Diagnostics) {
		t.Fatal("unconfirmed material absence was accepted during refresh")
	}
	checkState(read.NewState, true)
	destroy, err := server.ApplyResourceChange(t.Context(), &tfprotov6.ApplyResourceChangeRequest{TypeName: resourceType, PriorState: read.NewState, PlannedState: jsonConfig(t, nil), Config: jsonConfig(t, nil)})
	if err != nil || !hasError(destroy.Diagnostics) {
		t.Fatal("unconfirmed material absence was accepted during destroy")
	}
	checkState(destroy.NewState, true)
	visible = true
	visibleTitle = "Different material title"
	read, err = server.ReadResource(t.Context(), &tfprotov6.ReadResourceRequest{TypeName: resourceType, CurrentState: destroy.NewState})
	if err != nil || !hasError(read.Diagnostics) {
		t.Fatal("mismatched unconfirmed material was accepted")
	}
	checkState(read.NewState, true)
	destroy, err = server.ApplyResourceChange(t.Context(), &tfprotov6.ApplyResourceChangeRequest{TypeName: resourceType, PriorState: read.NewState, PlannedState: jsonConfig(t, nil), Config: jsonConfig(t, nil)})
	if err != nil || !hasError(destroy.Diagnostics) || deletes != 0 {
		t.Fatal("destroy attempted to delete a mismatched unconfirmed material")
	}
	checkState(destroy.NewState, true)
	visibleTitle = "Guide"
	read, err = server.ReadResource(t.Context(), &tfprotov6.ReadResourceRequest{TypeName: resourceType, CurrentState: destroy.NewState})
	if err != nil || hasError(read.Diagnostics) {
		t.Fatal("visible material could not be recovered")
	}
	checkState(read.NewState, false)
	visible = false
	read, err = server.ReadResource(t.Context(), &tfprotov6.ReadResourceRequest{TypeName: resourceType, CurrentState: read.NewState})
	if err != nil || hasError(read.Diagnostics) {
		t.Fatal("confirmed material external deletion could not be reconciled")
	}
	decoded, err := read.NewState.Unmarshal(schemas.ResourceSchemas[resourceType].ValueType())
	if err != nil || !decoded.IsNull() {
		t.Fatal("external deletion retained stale identity")
	}
	// Legacy state cannot prove visibility until a successful refresh.
	values["id"] = id
	legacy := boundResourceState(t, values)
	read, err = server.ReadResource(t.Context(), &tfprotov6.ReadResourceRequest{TypeName: resourceType, CurrentState: legacy})
	if err != nil || !hasError(read.Diagnostics) {
		t.Fatal("absent legacy material identity was discarded during refresh")
	}
	if !checkIdentity(read.NewState)["creation_pending"].IsNull() {
		t.Fatal("legacy material visibility was assumed")
	}
	destroy, err = server.ApplyResourceChange(t.Context(), &tfprotov6.ApplyResourceChangeRequest{TypeName: resourceType, PriorState: read.NewState, PlannedState: jsonConfig(t, nil), Config: jsonConfig(t, nil)})
	if err != nil || !hasError(destroy.Diagnostics) {
		t.Fatal("absent legacy material identity was discarded during destroy")
	}
	if !checkIdentity(destroy.NewState)["creation_pending"].IsNull() {
		t.Fatal("legacy material visibility was assumed during destroy")
	}
	// A successful refresh of the legacy state resolves its unknown marker.
	visible = true
	read, err = server.ReadResource(t.Context(), &tfprotov6.ReadResourceRequest{TypeName: resourceType, CurrentState: destroy.NewState})
	if err != nil || hasError(read.Diagnostics) {
		t.Fatal("legacy state could not be refreshed")
	}
	checkState(read.NewState, false)
	if posts != 1 || deletes != 0 {
		t.Fatalf("unexpected mutations: %d registrations and %d deletions", posts, deletes)
	}
}
