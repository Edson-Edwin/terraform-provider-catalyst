// SPDX-License-Identifier: MPL-2.0
package provider

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

func TestSensitiveJSONConfigValidation(t *testing.T) {
	const sentinel = "secret-sentinel-invalid-sensitive-json"
	for _, test := range []struct {
		resource string
		field    string
		values   map[string]any
		valid    string
		invalid  string
	}{
		{
			resource: "catalyst_datastore_row",
			field:    "values_json",
			values:   map[string]any{"project_id": "123", "table_id": "456"},
			valid:    `{"message":"` + sentinel + `"}`,
			invalid:  `{"message":"` + sentinel + `","message":"duplicate"}`,
		},
		{
			resource: "catalyst_nosql_item",
			field:    "keys_json",
			values:   map[string]any{"project_id": "123", "table_id": "456", "item_json": `{"pk":{"S":"` + sentinel + `"}}`},
			valid:    `{"pk":{"S":"` + sentinel + `"}}`,
			invalid:  `{"pk":{"S":"` + sentinel + `"},"pk":{"S":"duplicate"}}`,
		},
		{
			resource: "catalyst_nosql_item",
			field:    "item_json",
			values:   map[string]any{"project_id": "123", "table_id": "456", "keys_json": `{"pk":{"S":"` + sentinel + `"}}`},
			valid:    `{"pk":{"S":"` + sentinel + `"}}`,
			invalid:  `{"pk":{"S":"` + sentinel + `","N":"42"}}`,
		},
	} {
		t.Run(test.resource+"/"+test.field, func(t *testing.T) {
			server := providerserver.NewProtocol6(New("test")())()
			for _, input := range []struct {
				name  string
				value string
				valid bool
			}{
				{"valid", test.valid, true},
				{"malformed", `{"secret":"` + sentinel, false},
				{"trailing", test.valid + sentinel, false},
				{"invalid_domain_value", test.invalid, false},
			} {
				t.Run(input.name, func(t *testing.T) {
					test.values[test.field] = input.value
					response, err := server.ValidateResourceConfig(t.Context(), &tfprotov6.ValidateResourceConfigRequest{
						TypeName: test.resource,
						Config:   jsonConfig(t, test.values),
					})
					if err != nil {
						t.Fatal("unexpected validation transport error")
					}
					if hasError(response.Diagnostics) == input.valid {
						t.Fatal("unexpected validation result")
					}
					for _, d := range response.Diagnostics {
						if strings.Contains(d.Summary, sentinel) || strings.Contains(d.Detail, sentinel) {
							t.Fatal("validation diagnostic exposed sensitive JSON")
						}
					}
				})
			}
		})
	}
}

func TestSensitiveJSONSemanticEquality(t *testing.T) {
	const sentinel = "secret-sentinel-invalid-sensitive-json"
	for _, test := range []struct {
		name      string
		left      string
		right     string
		equal     bool
		malformed bool
	}{
		{"equivalent", `{"b":"` + sentinel + `","a":900719925474099312345}`, ` { "a": 900719925474099312345, "b": "` + sentinel + `" } `, true, false},
		{"distinct_numbers", `{"a":900719925474099312345}`, `{"a":900719925474099312346}`, false, false},
		{"invalid_json", `{"secret":"` + sentinel, `{}`, false, true},
		{"trailing_json", `{}`, `{} "` + sentinel + `"`, false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			left := newSensitiveJSONValue(test.left)
			right := newSensitiveJSONValue(test.right)
			equal, diags := left.StringSemanticEquals(t.Context(), right)
			if equal != test.equal || diags.HasError() != test.malformed {
				t.Fatal("unexpected semantic equality result")
			}
			if strings.Contains(left.String(), sentinel) || strings.Contains(right.String(), sentinel) {
				t.Fatal("human-readable value exposed sensitive JSON")
			}
			for _, d := range diags {
				if strings.Contains(d.Summary(), sentinel) || strings.Contains(d.Detail(), sentinel) {
					t.Fatal("semantic equality diagnostic exposed sensitive JSON")
				}
			}
		})
	}
}
