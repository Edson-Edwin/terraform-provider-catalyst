// SPDX-License-Identifier: MPL-2.0

package catalyst

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestGetCurrentUser(t *testing.T) {
	const admin = `{"status":"success","data":{"user_id":9007199254740993123,"user_type":"App Administrator","status":"ACTIVE","role_details":{"role_id":"9007199254740993124","role_name":"App Administrator"},"email_id":"private-user","profile":{"name":"private-user"}}}`
	client := testClient(t, Config{AccessToken: "fixture", OrganizationID: "321", DataCenter: "in", Environment: "Development"}, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.RequestURI() != "/baas/v1/project/123/project-user/current" ||
			req.Header.Get("CATALYST-ORG") != "321" || req.Header.Get("Environment") != "Development" || req.Header.Get("Authorization") != "Zoho-oauthtoken fixture" {
			t.Error("incorrect current user request or scope")
		}
		writeResponse(t, w, admin)
	})
	user, err := client.GetCurrentUser(t.Context(), "123")
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != "9007199254740993123" || user.Role == nil || user.Role.ID != "9007199254740993124" || user.Type == nil || *user.Type != "App Administrator" {
		t.Fatal("incomplete administrator identity")
	}
	projected, err := json.Marshal(user)
	if err != nil || strings.Contains(string(projected), "private-user") {
		t.Fatal("current user access metadata retained profile fields")
	}
}

func TestGetCurrentUserNoApplicationRecord(t *testing.T) {
	client := testClient(t, Config{AccessToken: "fixture"}, func(w http.ResponseWriter, _ *http.Request) {
		writeResponse(t, w, `{"status":"success","data":null}`)
	})
	user, err := client.GetCurrentUser(t.Context(), "123")
	if err != nil || user != nil {
		t.Fatalf("expected an explicit absence of an application user, got error %v", err)
	}
}

func TestGetCurrentUserErrors(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"malformed", "private-user", 200},
		{"failure envelope", `{"status":"failure","data":{"user_id":42}}`, 200},
		{"missing identity", `{"status":"success","data":{"zuid":42}}`, 200},
		{"missing data", `{"status":"success"}`, 200},
		{"null on failure", `{"status":"failure","data":null}`, 200},
		{"null as string", `{"status":"success","data":"null"}`, 200},
		{"wrong shape", `{"status":"success","data":[]}`, 200},
		{"invalid identity", `{"status":"success","data":{"user_id":0}}`, 200},
		{"invalid role", `{"status":"success","data":{"user_id":1,"role_details":{"role_id":1.5}}}`, 200},
		{"wrong project", `{"status":"success","data":{"user_id":1,"project_id":"321"}}`, 200},
		{"denied", `{"status":"failure","data":{"message":"private-user"}}`, 403},
		{"missing", "private-user", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := testClient(t, Config{AccessToken: "fixture"}, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				writeResponse(t, w, tc.body)
			})
			user, err := client.GetCurrentUser(t.Context(), "123")
			if user != nil || err == nil || strings.Contains(err.Error(), "private-user") {
				t.Fatal("expected a sanitized error without identity data")
			}
		})
	}
}
