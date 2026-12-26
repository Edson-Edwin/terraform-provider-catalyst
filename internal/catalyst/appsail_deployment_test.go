// SPDX-License-Identifier: MPL-2.0
package catalyst

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestAppSailDeploymentSafety(t *testing.T) {
	desired := AppSailDeployment{AppSailMetadata: AppSailMetadata{Name: "example", Stack: "node22"}}
	auth := true
	desired.Configuration.Auth = &auth
	desired.Configuration.Command = "node index.js"
	desired.Configuration.Port = 9000
	desired.Configuration.Memory = 128
	desired.Configuration.Environment.Variables = map[string]string{}
	for _, scenario := range []string{"existing_name", "denied_list", "malformed_create", "ambiguous_write"} {
		t.Run(scenario, func(t *testing.T) {
			writes := 0
			c := testClient(t, Config{AccessToken: "test"}, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" {
					switch scenario {
					case "existing_name":
						writeResponse(t, w, `{"status":"success","data":[{"id":"123","name":"example","stack":"node22","type":"basicio"}]}`)
					case "denied_list":
						w.WriteHeader(403)
						writeResponse(t, w, "server-secret")
					default:
						writeResponse(t, w, `{"status":"success","data":[]}`)
					}
					return
				}
				writes++
				if scenario == "malformed_create" {
					writeResponse(t, w, `{"status":"success","data":{"id":"789","configuration":{"memory":{}}}}`)
				} else {
					w.WriteHeader(503)
					writeResponse(t, w, "server-secret")
				}
			})
			result, err := c.DeployAppSail(t.Context(), "456", "", desired, []byte("fixture"))
			if err == nil || strings.Contains(err.Error(), "server-secret") {
				t.Fatalf("expected sanitized failure: %v", err)
			}
			if scenario == "existing_name" || scenario == "denied_list" {
				if writes != 0 {
					t.Fatal("unsafe upsert")
				}
			} else if writes != 1 {
				t.Fatal("write retried")
			}
			if scenario == "malformed_create" && (result == nil || result.ID != "789") {
				t.Fatal("created identity lost")
			}
		})
	}
	c := testClient(t, Config{AccessToken: "test"}, func(w http.ResponseWriter, r *http.Request) { t.Fatal("cancelled waiter made request") })
	c.deploymentWrites <- struct{}{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.DeployAppSail(ctx, "456", "", desired, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation ignored: %v", err)
	}
}
func TestAppSailAbsenceRequiresVerifiedParentAndListing(t *testing.T) {
	for _, scenario := range []string{"absent", "parent_denied", "still_listed", "null_absent", "null_still_listed"} {
		t.Run(scenario, func(t *testing.T) {
			c := testClient(t, Config{AccessToken: "test"}, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/baas/v1/project/456":
					if scenario == "parent_denied" {
						w.WriteHeader(403)
						return
					}
					writeResponse(t, w, `{"status":"success","data":{"id":"456","project_name":"test"}}`)
				case "/baas/v1/project/456/appsail":
					if scenario == "still_listed" || scenario == "null_still_listed" {
						writeResponse(t, w, `{"status":"success","data":[{"id":"123","name":"example","stack":"node22","type":"basicio"}]}`)
					} else {
						writeResponse(t, w, `{"status":"success","data":[]}`)
					}
				default:
					if strings.HasPrefix(scenario, "null_") {
						writeResponse(t, w, `{"status":"success","data":null}`)
					} else {
						w.WriteHeader(404)
						writeResponse(t, w, `{"status":"failure","data":{"error_code":"INVALID_ID"}}`)
					}
				}
			})
			c.wait = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
			ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
			defer cancel()
			_, err := c.GetAppSailDeployment(ctx, "456", "123")
			if errors.Is(err, ErrAppSailNotFound) != (scenario == "absent" || scenario == "null_absent") {
				t.Fatalf("wrong absence classification: %v", err)
			}
		})
	}
}

func TestAppSailArtifactPropagationAndCancellation(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelled), func(t *testing.T) {
			downloads, waits := 0, 0
			c := testClient(t, Config{AccessToken: "test"}, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/download") {
					downloads++
					if downloads == 1 {
						w.WriteHeader(404)
						return
					}
					writeResponse(t, w, "PK\x03\x04fixture")
					return
				}
				writeResponse(t, w, `{"status":"success","data":{"id":"123","name":"example","stack":"node22","type":"basicio"}}`)
			})
			c.wait = func(ctx context.Context, _ time.Duration) error {
				waits++
				if cancelled {
					return context.Canceled
				}
				return nil
			}
			hash, err := c.AppSailSHA256(t.Context(), "456", "123")
			if cancelled {
				if !errors.Is(err, context.Canceled) || downloads != 1 {
					t.Fatalf("cancellation ignored: %v", err)
				}
			} else if err != nil || len(hash) != 64 || downloads != 2 {
				t.Fatalf("propagation failed: %v", err)
			}
			if waits != 1 {
				t.Fatal("unexpected retry count")
			}
		})
	}
}

func TestAppSailReadSurvivesTransientNullAndMissingListing(t *testing.T) {
	reads, listings := 0, 0
	body := `{"id":"123","name":"example","stack":"node22","type":"basicio","configuration":{"memory":128,"startup_command":"node index.js","port":9000,"catalyst_auth":true}}`
	c := testClient(t, Config{AccessToken: "test"}, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/baas/v1/project/456":
			writeResponse(t, w, `{"status":"success","data":{"id":"456","project_name":"test"}}`)
		case "/baas/v1/project/456/appsail":
			listings++
			if listings < 3 {
				writeResponse(t, w, `{"status":"success","data":[]}`)
			} else {
				writeResponse(t, w, `{"status":"success","data":[`+body+`]}`)
			}
		default:
			reads++
			if reads == 1 {
				writeResponse(t, w, `{"status":"success","data":null}`)
			} else {
				writeResponse(t, w, `{"status":"success","data":`+body+`}`)
			}
		}
	})
	c.wait = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	result, err := c.GetAppSailDeployment(t.Context(), "456", "123")
	if err != nil || result == nil || result.ID != "123" || reads != 2 {
		t.Fatalf("temporarily hidden AppSail was lost: %+v %v", result, err)
	}
}

func TestAppSailWaitRequiresConsecutiveMatches(t *testing.T) {
	reads, waits := 0, 0
	artifact := "PK\x03\x04fixture"
	digest := sha256.Sum256([]byte(artifact))
	c := testClient(t, Config{AccessToken: "test"}, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/download") {
			writeResponse(t, w, artifact)
			return
		}
		reads++
		memory := 256
		if reads == 1 || reads == 3 {
			memory = 128
		}
		writeResponse(t, w, fmt.Sprintf(`{"status":"success","data":{"id":"123","name":"example","stack":"node22","configuration":{"memory":%d,"startup_command":"node index.js","port":9000,"catalyst_auth":true,"environment":{"variables":{}}}}}`, memory))
	})
	c.wait = func(ctx context.Context, _ time.Duration) error { waits++; return ctx.Err() }
	auth := true
	desired := AppSailDeployment{AppSailMetadata: AppSailMetadata{Name: "example", Stack: "node22"}}
	desired.Configuration.Memory = 256
	desired.Configuration.Command = "node index.js"
	desired.Configuration.Port = 9000
	desired.Configuration.Auth = &auth
	result, err := c.WaitAppSailDeployment(t.Context(), "456", "123", desired, hex.EncodeToString(digest[:]))
	if err != nil || result == nil || reads != 6 || waits != 5 {
		t.Fatalf("unstable deployment accepted: reads=%d waits=%d err=%v", reads, waits, err)
	}
}

func TestAppSailDeleteReconcilesDefinitive404Only(t *testing.T) {
	for _, status := range []int{404, 503} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			writes := 0
			deleted := false
			c := testClient(t, Config{AccessToken: "test"}, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == "DELETE":
					writes++
					if writes == 1 {
						w.WriteHeader(status)
						writeResponse(t, w, "server-secret")
						return
					}
					deleted = true
					writeResponse(t, w, `{"status":"success","data":{"id":"123"}}`)
				case r.URL.Path == "/baas/v1/project/456":
					writeResponse(t, w, `{"status":"success","data":{"id":"456","project_name":"test"}}`)
				case strings.HasSuffix(r.URL.Path, "/appsail"):
					if deleted {
						writeResponse(t, w, `{"status":"success","data":[]}`)
					} else {
						writeResponse(t, w, `{"status":"success","data":[{"id":"123","name":"fixture","stack":"node22"}]}`)
					}
				default:
					if deleted {
						writeResponse(t, w, `{"status":"success","data":null}`)
					} else {
						writeResponse(t, w, `{"status":"success","data":{"id":"123","name":"fixture","stack":"node22"}}`)
					}
				}
			})
			c.wait = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
			err := c.DeleteAppSail(t.Context(), "456", "123")
			if status == 404 {
				if err != nil || writes != 2 {
					t.Fatalf("temporary deletion 404 not reconciled: %v", err)
				}
				if err = c.WaitAppSailDeleted(t.Context(), "456", "123"); err != nil {
					t.Fatal(err)
				}
			} else if err == nil || writes != 1 || strings.Contains(err.Error(), "server-secret") {
				t.Fatal("ambiguous deletion replayed or response body leaked")
			}
		})
	}
}

func TestAppSailStableRefreshRejectsAStaleReplica(t *testing.T) {
	reads, downloads := 0, 0
	c := testClient(t, Config{AccessToken: "test"}, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/download") {
			downloads++
			writeResponse(t, w, "PK\x03\x04fixture")
			return
		}
		reads++
		memory := 256
		if reads == 2 {
			memory = 128
		}
		writeResponse(t, w, fmt.Sprintf(`{"status":"success","data":{"id":"123","name":"example","stack":"java25","deployment_type":"javase","url":"https://example.invalid","configuration":{"memory":%d,"startup_command":"java -jar website.jar","port":9000,"catalyst_auth":true,"login_redirect":"/home"}}}`, memory))
	})
	c.wait = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	got, hash, err := c.ReadStableAppSailDeployment(t.Context(), "456", "123", nil, "")
	if err != nil || got == nil || got.Configuration.Memory != 256 || got.Platform != "javase" || got.Configuration.LoginRedirect != "/home" || len(hash) != 64 || reads != 5 || downloads != 5 {
		t.Fatalf("stale refresh was not reconciled: reads=%d downloads=%d error=%v", reads, downloads, err)
	}
}

func TestAppSailStableRefreshSavedSnapshot(t *testing.T) {
	artifact := "PK\x03\x04fixture"
	driftedArtifact := "PK\x03\x04changed"
	if len(artifact) != len(driftedArtifact) {
		t.Fatal("artifact drift fixture must preserve byte length")
	}
	digest := sha256.Sum256([]byte(artifact))
	savedHash := hex.EncodeToString(digest[:])
	auth := true
	saved := AppSailDeployment{AppSailMetadata: AppSailMetadata{ID: "123", Name: "example", Stack: "java25", Platform: "javase", URL: "https://example.invalid"}, Configuration: AppSailConfiguration{Command: "java -jar website.jar", LoginRedirect: "/", Port: 9000, Auth: &auth, Memory: 256}}
	saved.Configuration.Environment.Variables = map[string]string{"MODE": "test"}
	for _, tc := range []struct {
		name   string
		mutate func(*AppSailDeployment)
	}{
		{name: "unchanged"},
		{name: "same-size artifact drift"},
		{name: "name drift", mutate: func(d *AppSailDeployment) { d.Name = "changed" }},
		{name: "stack drift", mutate: func(d *AppSailDeployment) { d.Stack = "java21" }},
		{name: "platform drift", mutate: func(d *AppSailDeployment) { d.Platform = "war" }},
		{name: "URL drift", mutate: func(d *AppSailDeployment) { d.URL = "https://changed.invalid" }},
		{name: "memory drift", mutate: func(d *AppSailDeployment) { d.Configuration.Memory = 128 }},
		{name: "command drift", mutate: func(d *AppSailDeployment) { d.Configuration.Command = "java -jar changed.jar" }},
		{name: "redirect drift", mutate: func(d *AppSailDeployment) { d.Configuration.LoginRedirect = "/home" }},
		{name: "port drift", mutate: func(d *AppSailDeployment) { d.Configuration.Port = 8080 }},
		{name: "auth drift", mutate: func(d *AppSailDeployment) { disabled := false; d.Configuration.Auth = &disabled }},
		{name: "environment drift", mutate: func(d *AppSailDeployment) {
			d.Configuration.Environment.Variables = map[string]string{"MODE": "changed"}
		}},
		{name: "transient first observation"},
		{name: "import"},
		{name: "incomplete saved auth"},
		{name: "incomplete saved environment"},
		{name: "incomplete saved URL"},
		{name: "denied metadata"},
		{name: "denied artifact"},
		{name: "cancelled drift"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prior := saved
			current := saved
			if tc.mutate != nil {
				tc.mutate(&current)
			}
			wantArtifact := artifact
			if tc.name == "same-size artifact drift" || tc.name == "cancelled drift" {
				wantArtifact = driftedArtifact
			}
			reads, downloads, waits := 0, 0, 0
			client, err := New(Config{AccessToken: "test"}, &http.Client{Transport: retryTransport(func(req *http.Request) (*http.Response, error) {
				status := http.StatusOK
				body := wantArtifact
				if strings.HasSuffix(req.URL.Path, "/download") {
					downloads++
					if tc.name == "denied artifact" {
						status, body = http.StatusForbidden, "server-secret"
					}
				} else {
					reads++
					observed := current
					if tc.name == "transient first observation" && reads == 1 {
						observed.Configuration.Memory = 128
					}
					payload, err := json.Marshal(map[string]any{"status": "success", "data": observed})
					if err != nil {
						return nil, err
					}
					body = string(payload)
					if tc.name == "denied metadata" {
						status, body = http.StatusForbidden, "server-secret"
					}
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
			})})
			if err != nil {
				t.Fatal(err)
			}
			client.wait = func(ctx context.Context, _ time.Duration) error {
				waits++
				if tc.name == "cancelled drift" {
					return context.Canceled
				}
				return ctx.Err()
			}
			priorSnapshot := &prior
			switch tc.name {
			case "import":
				priorSnapshot = nil
			case "incomplete saved auth":
				prior.Configuration.Auth = nil
			case "incomplete saved environment":
				prior.Configuration.Environment.Variables = nil
			case "incomplete saved URL":
				prior.URL = ""
			}
			got, hash, err := client.ReadStableAppSailDeployment(t.Context(), "456", "123", priorSnapshot, savedHash)
			if tc.name == "cancelled drift" || strings.HasPrefix(tc.name, "denied") {
				if err == nil || got != nil || hash != "" || strings.Contains(err.Error(), "server-secret") {
					t.Fatal("failed observation returned state or leaked response content")
				}
				if tc.name == "cancelled drift" && !errors.Is(err, context.Canceled) {
					t.Fatalf("cancellation was not propagated: %v", err)
				}
				return
			}
			wantDigest := sha256.Sum256([]byte(wantArtifact))
			if err != nil || got == nil || !reflect.DeepEqual(*got, current) || hash != hex.EncodeToString(wantDigest[:]) {
				t.Fatalf("refresh failed to return the confirmed snapshot: %v", err)
			}
			wantReads := 3
			switch tc.name {
			case "unchanged":
				wantReads = 1
			case "transient first observation":
				wantReads = 4
			}
			if reads != wantReads || downloads != wantReads || waits != wantReads-1 {
				t.Fatalf("observations: reads=%d, downloads=%d, waits=%d, want=%d observations", reads, downloads, waits, wantReads)
			}
		})
	}
}
func TestAppSailLoginRedirectValidation(t *testing.T) {
	for _, value := range []string{"", "/", "/index.html", "/app/dashboard"} {
		if !ValidAppSailLoginRedirect(value) {
			t.Errorf("valid redirect rejected %q", value)
		}
	}
	for _, value := range []string{"https://example.com", "//example.com", "login", "/login?token=value", "/login#fragment", "/a\\b", "/\r\n"} {
		if ValidAppSailLoginRedirect(value) {
			t.Errorf("unsafe redirect accepted %q", value)
		}
	}
}
