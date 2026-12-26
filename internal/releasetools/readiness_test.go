// SPDX-License-Identifier: MPL-2.0
package releasetools

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadinessFailsClosed(t *testing.T) {
	for _, scenario := range []string{"valid", "other_branch", "old_head", "pending", "dirty", "new_failed_rerun", "missing"} {
		t.Run(scenario, func(t *testing.T) {
			runs := []WorkflowRun{{Head: "head", HeadBranch: "main", Path: ".github/workflows/test.yml", Event: "push", Status: "completed", Conclusion: "success", Number: 1, Attempt: 1}}
			dirty := false
			public, security := true, true
			secrets := []string{"GPG_PRIVATE_KEY", "PASSPHRASE"}
			switch scenario {
			case "other_branch":
				runs[0].HeadBranch = "development"
			case "old_head":
				runs[0].Head = "old"
			case "pending":
				runs[0].Status = "in_progress"
			case "dirty":
				dirty = true
			case "new_failed_rerun":
				r := runs[0]
				r.Attempt = 2
				r.Conclusion = "failure"
				runs = append(runs, r)
			case "missing":
				public, security = false, false
				secrets = nil
				runs = nil
				dirty = true
			}
			checks := EvaluateReadiness(public, "head", dirty, runs, secrets, security)
			passed := true
			for _, check := range checks {
				passed = passed && check.Passed
			}
			if passed != (scenario == "valid") {
				t.Fatal("stale, missing or failed evidence passed")
			}
			if scenario == "missing" {
				for _, check := range checks {
					if check.Passed {
						t.Fatal("missing evidence passed a gate")
					}
				}
			}
		})
	}
}

func TestReadinessSigningMode(t *testing.T) {
	const pin = "0123456789ABCDEF0123456789ABCDEF01234567"
	const key = "pub:::::::::\nfpr:::::::::" + pin + ":\n"
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".github", "workflows", "release.yml"), []byte("env:\n  EXPECTED_FINGERPRINT: \""+pin+"\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, mode, keys string
		passed           bool
	}{
		{"local", "local", key, true},
		{"wrong key", "local", strings.Replace(key, pin, strings.Repeat("F", 40), 1), false},
		{"two keys", "local", key + key, false},
		{"secret key", "local", strings.Replace(key, "pub", "sec", 1), false},
		{"subkey only", "local", strings.Replace(key, "pub", "sub", 1), false},
		{"missing key", "local", "", false},
		{"unknown", "other", key, false},
		{"denied", "denied", key, false},
		{"unset", "", key, true},
		{"missing secrets", "", key, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			command := func(name string, args ...string) ([]byte, error) {
				switch name + " " + strings.Join(args, " ") {
				case "gh variable list --repo owner/repo --json name":
					if tc.mode == "denied" {
						return nil, errors.New("denied")
					}
					if tc.mode == "" {
						return []byte("[]"), nil
					}
					return []byte(`[{"name":"CATALYST_RELEASE_SIGNING"}]`), nil
				case "gh variable get CATALYST_RELEASE_SIGNING --repo owner/repo --json value":
					return []byte(`{"value":"` + tc.mode + `"}`), nil
				case "gh secret list --repo owner/repo --json name":
					if tc.mode != "" {
						t.Fatal("unexpected hosted signing check")
					}
					if tc.name == "missing secrets" {
						return []byte("[]"), nil
					}
					return []byte(`[{"name":"GPG_PRIVATE_KEY"},{"name":"PASSPHRASE"}]`), nil
				case "gpg --batch --show-keys --with-colons release-signing-key.asc":
					if tc.mode != "local" {
						t.Fatal("unexpected public key check")
					}
					return []byte(tc.keys), nil
				default:
					t.Fatalf("unexpected command %s %v", name, args)
					return nil, nil
				}
			}
			if got := signingReadiness(root, "owner/repo", command); got.Passed != tc.passed {
				t.Fatalf("unexpected gate: %+v", got)
			}
		})
	}
}
