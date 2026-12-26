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

	"github.com/Edson-Edwin/terraform-provider-catalyst/internal/catalyst"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestCircuitCronLifecycle(t *testing.T) {
	clearEnvironment(t)
	t.Setenv("CATALYST_ORGANIZATION_ID", "123")
	t.Setenv("CATALYST_ACCESS_TOKEN", "offline-test")
	const cronPath = "/baas/v1/project/123/job_scheduling/cron"
	const address = "catalyst_circuit_cron.test"
	var mu sync.Mutex
	var stored *catalyst.Cron
	var creates, updates, deletes int
	p := &CatalystProvider{httpClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		status, body := 200, ""
		switch req.Method + " " + req.URL.Path {
		case "GET /baas/v1/project/123":
			body = `{"status":"success","data":{"id":"123","project_name":"test"}}`
		case "GET /baas/v1/project/123/job_scheduling/jobpool/456":
			body = `{"status":"success","data":{"id":"456","name":"pool","type":"Circuit"}}`
		case "POST " + cronPath, "PUT " + cronPath + "/900":
			var desired catalyst.Cron
			if err := json.NewDecoder(req.Body).Decode(&desired); err != nil {
				return nil, err
			}
			expectedZone := "GMT"
			if desired.Type == "Periodic" {
				expectedZone = ""
			}
			if desired.Job.TargetType != "Circuit" || desired.Job.PoolID != "456" || desired.Job.URL != "" ||
				desired.Job.SourceType != "Cron" || desired.Job.Params == nil ||
				desired.Schedule.Timezone != expectedZone || desired.Enabled == nil || *desired.Enabled {
				t.Error("unexpected Circuit cron request")
			}
			if req.Method == "POST" {
				creates++
				if desired.ID != "" || desired.Job.TargetID != "9007199254740993123" {
					t.Error("invalid create identity")
				}
				desired.ID = "900"
			} else {
				updates++
				if desired.ID != "900" || desired.Job.TargetID != "9007199254740993124" {
					t.Error("invalid update identity")
				}
			}
			if desired.Type == "OneTime" {
				if desired.EndTime != 0 || desired.Schedule.TimeOfExecution == nil {
					t.Error("one-time requests must include execution time and omit recurring end time")
				}
				desired.EndTime = -1
			}
			desired.Detail = desired.Schedule
			desired.Job.TargetDetails = &struct {
				ID catalyst.ID `json:"id"`
			}{ID: desired.Job.TargetID}
			desired.Job.TargetID = ""
			stored = &desired
		case "GET " + cronPath + "/900":
		case "DELETE " + cronPath + "/900":
			deletes++
			stored = nil
			body = `{"status":"success","data":{"id":"900"}}`
		default:
			return nil, fmt.Errorf("unexpected request %s %s", req.Method, req.URL.Path)
		}
		if body == "" && stored == nil {
			status, body = 404, `{"status":"failure","data":{"error_code":"INVALID_ID"}}`
		} else if body == "" {
			payload, err := json.Marshal(map[string]any{"status": "success", "data": stored})
			if err != nil {
				return nil, err
			}
			body = string(payload)
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	initial := circuitCronConfig("123", "456", "9007199254740993123", "tf_circuit_schedule", "0 9 * * *", 1893456000)
	updated := circuitCronConfig("123", "456", "9007199254740993124", "tf_circuit_schedule", "30 9 * * *", 1893456000)
	withParams := circuitCronWithParams(updated)
	variants := circuitCronScheduleVariants(withParams, 1893456000)
	steps := []resource.TestStep{
		{Config: initial, Check: resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(address, "enabled", "false"), resource.TestCheckResourceAttr(address, "circuit_id", "9007199254740993123"))},
		{ResourceName: address, ImportState: true, ImportStateId: "123/900", ImportStateVerify: true},
		{Config: withParams, Check: resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(address, "id", "900"), resource.TestCheckResourceAttr(address, "params.message", "fixture"))},
	}
	for _, variant := range variants {
		steps = append(steps,
			resource.TestStep{Config: variant.config, Check: resource.ComposeTestCheckFunc(resource.TestCheckResourceAttr(address, "id", "900"), resource.TestCheckResourceAttr(address, variant.attribute, variant.expected))},
			resource.TestStep{ResourceName: address, ImportState: true, ImportStateId: "123/900", ImportStateVerify: true},
			resource.TestStep{Config: variant.config, PlanOnly: true})
	}
	steps = append(steps, resource.TestStep{Config: updated, Check: resource.TestCheckResourceAttr(address, "params.%", "0")}, resource.TestStep{Config: updated, PlanOnly: true})
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: map[string]func() (tfprotov6.ProviderServer, error){"catalyst": providerserver.NewProtocol6WithError(p)},
		Steps:                    steps,
	})
	mu.Lock()
	defer mu.Unlock()
	if stored != nil || creates != 1 || updates != len(variants)+2 || deletes != 1 {
		t.Fatalf("unexpected lifecycle: created %d, updated %d, deleted %d, remaining %t", creates, updates, deletes, stored != nil)
	}
}

func circuitCronWithParams(config string) string {
	return strings.Replace(config, `  job_name    = "tf_circuit"`, `  job_name    = "tf_circuit"
  params      = { message = "fixture" }`, 1)
}

type circuitScheduleVariant struct {
	config, attribute, expected string
}

func circuitCronScheduleVariants(config string, endTime int64) []circuitScheduleVariant {
	replace := func(schedule string) string {
		return strings.Replace(config, `expression  = "30 9 * * *"`, schedule, 1)
	}
	oneTime := strings.Replace(replace(fmt.Sprintf("one_time_at = %d", endTime)), fmt.Sprintf("  end_time    = %d", endTime), "", 1)
	return []circuitScheduleVariant{
		{replace(`calendar_schedule = { repetition = "daily", hour = 5, minute = 30, second = 0 }`), "calendar_schedule.repetition", "daily"},
		{replace(`calendar_schedule = { repetition = "monthly", hour = 5, minute = 30, second = 0, days = [1, 15] }`), "calendar_schedule.repetition", "monthly"},
		{replace(`calendar_schedule = { repetition = "monthly", hour = 5, minute = 30, second = 0, weeks_of_month = [1, 3], week_days = [2] }`), "calendar_schedule.repetition", "monthly"},
		{replace(`calendar_schedule = { repetition = "yearly", hour = 5, minute = 30, second = 0, months = [1, 12], days = [1, 15] }`), "calendar_schedule.repetition", "yearly"},
		{replace(`calendar_schedule = { repetition = "yearly", hour = 5, minute = 30, second = 0, months = [1, 12], weeks_of_month = [1], week_days = [2] }`), "calendar_schedule.repetition", "yearly"},
		{replace(`interval_seconds = 3600`), "interval_seconds", "3600"},
		{oneTime, "one_time_at", fmt.Sprint(endTime)},
	}
}

func circuitCronConfig(project, pool, target, name, expression string, endTime int64) string {
	return fmt.Sprintf(`provider "catalyst" {}
resource "catalyst_circuit_cron" "test" {
  project_id  = %q
  job_pool_id = %q
  circuit_id  = %q
  name        = %q
  job_name    = "tf_circuit"
  expression  = %q
  end_time    = %d
}`, project, pool, target, name, expression, endTime)
}
