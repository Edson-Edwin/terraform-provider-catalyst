// SPDX-License-Identifier: MPL-2.0
package releasetools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Gate struct {
	Name   string `json:"gate"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}
type WorkflowRun struct {
	Head       string `json:"head_sha"`
	HeadBranch string `json:"head_branch"`
	Path       string `json:"path"`
	Event      string `json:"event"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	Number     int    `json:"run_number"`
	Attempt    int    `json:"run_attempt"`
}

func EvaluateReadiness(public bool, head string, dirty bool, runs []WorkflowRun, secrets []string, security bool) []Gate {
	return evaluateReadiness(public, head, dirty, runs, hostedSigning(secrets), security)
}

func evaluateReadiness(public bool, head string, dirty bool, runs []WorkflowRun, signing Gate, security bool) []Gate {
	var latest *WorkflowRun
	for i := range runs {
		r := &runs[i]
		if r.Head != head || r.HeadBranch != "main" || r.Path != ".github/workflows/test.yml" || r.Event != "push" {
			continue
		}
		if latest == nil || r.Number > latest.Number || (r.Number == latest.Number && r.Attempt > latest.Attempt) {
			latest = r
		}
	}
	cleanDetail := "Working tree is clean."
	if dirty {
		cleanDetail = "Commit the reviewed changes before tagging."
	}
	return []Gate{
		{"clean_source", !dirty, cleanDetail},
		{"public_repository", public, "Terraform Registry requires a public source repository."},
		{"ci_for_head", latest != nil && latest.Status == "completed" && latest.Conclusion == "success", "Require successful main-branch push checks for the exact local HEAD. Full Terraform/platform/package checks run again before release signing."},
		signing,
		{"private_security_reporting", security, "Enable private vulnerability reporting or verify an alternative private contact."},
	}
}

func hostedSigning(names []string) Gate {
	return Gate{"signing_secret_names", slices.Contains(names, "GPG_PRIVATE_KEY") && slices.Contains(names, "PASSPHRASE"), "Checks hosted secret names only. Verify the signed draft separately."}
}

func signingReadiness(root, repo string, command func(string, ...string) ([]byte, error)) Gate {
	const selector = "CATALYST_RELEASE_SIGNING"
	unavailable := Gate{"signing_mode", false, "Unable to establish the repository signing mode."}
	// Read names first to distinguish an unset selector from a denied request.
	var names []struct{ Name string }
	raw, err := command("gh", "variable", "list", "--repo", repo, "--json", "name")
	if err != nil || json.Unmarshal(raw, &names) != nil || names == nil {
		return unavailable
	}
	for _, variable := range names {
		if variable.Name == "" {
			return unavailable
		}
		if variable.Name != selector {
			continue
		}
		raw, err = command("gh", "variable", "get", selector, "--repo", repo, "--json", "value")
		var mode struct{ Value string }
		if err != nil || json.Unmarshal(raw, &mode) != nil || mode.Value != "local" {
			return unavailable
		}
		workflow, readErr := os.ReadFile(filepath.Join(root, ".github", "workflows", "release.yml"))
		keys, keyErr := command("gpg", "--batch", "--show-keys", "--with-colons", "release-signing-key.asc")
		return Gate{"local_signing_public_key", readErr == nil && keyErr == nil && matchesSigningPin(workflow, keys), "The single public key must match the workflow fingerprint. Check ownership and verify the signed draft separately."}
	}
	raw, err = command("gh", "secret", "list", "--repo", repo, "--json", "name")
	if err != nil || json.Unmarshal(raw, &names) != nil || names == nil {
		return Gate{"signing_secret_names", false, "Hosted signing secret names could not be verified."}
	}
	var secrets []string
	for _, s := range names {
		secrets = append(secrets, s.Name)
	}
	return hostedSigning(secrets)
}

func matchesSigningPin(workflow, keys []byte) bool {
	pins := regexp.MustCompile(`(?m)^  EXPECTED_FINGERPRINT: "([0-9A-F]{40}|[0-9A-F]{64})"\r?$`).FindAllSubmatch(workflow, -1)
	if len(pins) != 1 {
		return false
	}
	// GnuPG prints each primary fingerprint immediately after its pub record.
	found, primary := false, false
	for line := range strings.SplitSeq(string(keys), "\n") {
		fields := strings.Split(line, ":")
		if primary {
			if len(fields) < 10 || fields[0] != "fpr" || fields[9] != string(pins[0][1]) {
				return false
			}
			found, primary = true, false
		}
		switch fields[0] {
		case "sec", "ssb":
			return false
		case "pub":
			if found {
				return false
			}
			primary = true
		}
	}
	return found
}

type ReadinessReport struct {
	CheckedAt  string   `json:"checked_at"`
	Repository string   `json:"repository"`
	Head       string   `json:"head"`
	Passed     bool     `json:"preflight_passed"`
	Checks     []Gate   `json:"checks"`
	Manual     []string `json:"remaining_manual_evidence"`
}

// Readiness makes explicit read-only hosted checks. Do not run while hosted CI is deferred.
func (t *Tools) Readiness(ctx context.Context, repo string) (*ReadinessReport, error) {
	if !regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`).MatchString(repo) {
		return nil, errors.New("repository must be OWNER/NAME")
	}
	command := func(name string, args ...string) ([]byte, error) {
		return t.command(ctx, time.Minute, t.Root, os.Environ(), name, args...)
	}
	head, err := command("git", "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	dirty, err := command("git", "status", "--porcelain")
	if err != nil {
		return nil, err
	}
	raw, err := command("gh", "api", "repos/"+repo)
	if err != nil {
		return nil, err
	}
	var remote struct {
		Visibility string `json:"visibility"`
	}
	if json.Unmarshal(raw, &remote) != nil {
		return nil, errors.New("invalid GitHub repository response")
	}
	headString := strings.TrimSpace(string(head))
	raw, err = command("gh", "api", "repos/"+repo+"/actions/runs?head_sha="+headString+"&per_page=100")
	if err != nil {
		return nil, err
	}
	var runs struct {
		Runs []WorkflowRun `json:"workflow_runs"`
	}
	if json.Unmarshal(raw, &runs) != nil {
		return nil, errors.New("invalid workflow response")
	}
	unknown := map[string]bool{}
	signing := signingReadiness(t.Root, repo, command)
	raw, err = command("gh", "api", "repos/"+repo+"/private-vulnerability-reporting")
	var security struct {
		Enabled bool `json:"enabled"`
	}
	if err != nil || json.Unmarshal(raw, &security) != nil {
		unknown["private_security_reporting"] = true
	}
	checks := evaluateReadiness(remote.Visibility == "public", headString, strings.TrimSpace(string(dirty)) != "", runs.Runs, signing, security.Enabled)
	passed := true
	for i := range checks {
		if unknown[checks[i].Name] {
			checks[i].Passed = false
			checks[i].Detail = "Unverified: API read unavailable; do not interpret this as disabled or absent."
		}
		passed = passed && checks[i].Passed
	}
	return &ReadinessReport{CheckedAt: time.Now().UTC().Format(time.RFC3339), Repository: repo, Head: headString, Passed: passed, Checks: checks, Manual: []string{"Review source and history for credentials before changing visibility.", "Verify signed draft downloads using the trusted maintainer fingerprint.", "Complete Registry registration and run the verify-registry command for the published version.", "Publish service and regional limits; preflight is not a coverage score."}}, nil
}
