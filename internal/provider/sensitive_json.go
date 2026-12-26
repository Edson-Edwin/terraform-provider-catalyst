// SPDX-License-Identifier: MPL-2.0
package provider

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/attr/xattr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

var (
	_ basetypes.StringTypable                    = sensitiveJSONType{}
	_ basetypes.StringValuableWithSemanticEquals = sensitiveJSONValue{}
	_ xattr.ValidateableAttribute                = sensitiveJSONValue{}
)

// sensitiveJSONType preserves the Terraform string representation of normalized
// JSON while keeping supplied payloads out of validation diagnostics.
type sensitiveJSONType struct{ basetypes.StringType }

func (t sensitiveJSONType) String() string { return "sensitiveJSONType" }

func (t sensitiveJSONType) Equal(other attr.Type) bool {
	_, ok := other.(sensitiveJSONType)
	return ok
}

func (t sensitiveJSONType) ValueType(context.Context) attr.Value { return sensitiveJSONValue{} }

func (t sensitiveJSONType) ValueFromString(_ context.Context, value basetypes.StringValue) (basetypes.StringValuable, diag.Diagnostics) {
	return sensitiveJSONValue{StringValue: value}, nil
}

func (t sensitiveJSONType) ValueFromTerraform(ctx context.Context, value tftypes.Value) (attr.Value, error) {
	raw, err := t.StringType.ValueFromTerraform(ctx, value)
	if err != nil {
		return nil, errors.New("unable to decode sensitive JSON string")
	}
	stringValue, ok := raw.(basetypes.StringValue)
	if !ok {
		return nil, errors.New("unexpected sensitive JSON value type")
	}
	return sensitiveJSONValue{StringValue: stringValue}, nil
}

type sensitiveJSONValue struct{ basetypes.StringValue }

func newSensitiveJSONValue(value string) sensitiveJSONValue {
	return sensitiveJSONValue{StringValue: basetypes.NewStringValue(value)}
}

func (v sensitiveJSONValue) Type(context.Context) attr.Type { return sensitiveJSONType{} }

func (v sensitiveJSONValue) Equal(other attr.Value) bool {
	value, ok := other.(sensitiveJSONValue)
	return ok && v.StringValue.Equal(value.StringValue)
}

func (v sensitiveJSONValue) String() string {
	if v.IsNull() || v.IsUnknown() {
		return v.StringValue.String()
	}
	return "<sensitive>"
}

func (v sensitiveJSONValue) ValidateAttribute(_ context.Context, req xattr.ValidateAttributeRequest, resp *xattr.ValidateAttributeResponse) {
	if !v.IsNull() && !v.IsUnknown() && !json.Valid([]byte(v.ValueString())) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid JSON string", "Provide a valid JSON string.")
	}
}

func (v sensitiveJSONValue) StringSemanticEquals(ctx context.Context, other basetypes.StringValuable) (bool, diag.Diagnostics) {
	value, ok := other.(sensitiveJSONValue)
	if !ok {
		var diags diag.Diagnostics
		diags.AddError("Sensitive JSON comparison failed", "An unexpected value type was provided for sensitive JSON.")
		return false, diags
	}
	if v.IsNull() || v.IsUnknown() || value.IsNull() || value.IsUnknown() {
		return v.Equal(value), nil
	}
	if json.Valid([]byte(v.ValueString())) && json.Valid([]byte(value.ValueString())) {
		// Reuse the existing normalized JSON equality, including exact JSON
		// number representations, without forwarding its raw decoder errors.
		equal, diags := jsontypes.NewNormalizedValue(v.ValueString()).StringSemanticEquals(ctx, jsontypes.NewNormalizedValue(value.ValueString()))
		if !diags.HasError() {
			return equal, nil
		}
	}
	var diags diag.Diagnostics
	diags.AddError("Sensitive JSON comparison failed", "Unable to compare sensitive JSON values as valid JSON strings.")
	return false, diags
}
