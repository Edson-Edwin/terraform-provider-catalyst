// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type CurrentUserDataSource struct{ infrastructureDetailClient }

type currentUserModel struct {
	ProjectID     types.String `tfsdk:"project_id"`
	UserAvailable types.Bool   `tfsdk:"user_available"`
	UserID        types.String `tfsdk:"user_id"`
	RoleID        types.String `tfsdk:"role_id"`
	RoleName      types.String `tfsdk:"role_name"`
	UserType      types.String `tfsdk:"user_type"`
	Status        types.String `tfsdk:"status"`
}

var _ datasource.DataSourceWithConfigure = &CurrentUserDataSource{}
var _ datasource.DataSourceWithValidateConfig = &CurrentUserDataSource{}

func NewCurrentUserDataSource() datasource.DataSource { return &CurrentUserDataSource{} }

func (d *CurrentUserDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_current_user"
}

func (d *CurrentUserDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Read the application user associated with the provider credentials in an existing project. Requires `ZohoCatalyst.projects.users.READ`. A successful lookup can return no application user. In that case, `user_available` is false and all user fields are null. Require an expected user ID in a postcondition to assert identity. Role, type and status fields are null when omitted by Catalyst. Email, personal names and profile data are excluded from state.",
		Attributes: map[string]schema.Attribute{
			"project_id":     schema.StringAttribute{Required: true, MarkdownDescription: "Existing Catalyst project's positive numeric ID as a string."},
			"user_available": schema.BoolAttribute{Computed: true, MarkdownDescription: "True when Catalyst returned an application user record for these credentials in the selected project."},
			"user_id":        schema.StringAttribute{Computed: true, MarkdownDescription: "Current application user ID as a precision-preserving string, or null when no record was returned."},
			"role_id":        schema.StringAttribute{Computed: true, MarkdownDescription: "Assigned role ID as a string, when reported."},
			"role_name":      schema.StringAttribute{Computed: true, MarkdownDescription: "Assigned role name, when reported."},
			"user_type":      schema.StringAttribute{Computed: true, MarkdownDescription: "Account type reported by Catalyst, such as App Administrator or App User."},
			"status":         schema.StringAttribute{Computed: true, MarkdownDescription: "Application account status, when reported."},
		},
	}
}

func (d *CurrentUserDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var data currentUserModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	validateCatalystIDs(&resp.Diagnostics, map[string]types.String{"project_id": data.ProjectID})
}

func (d *CurrentUserDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data currentUserModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if d.client == nil {
		resp.Diagnostics.AddError("Missing Catalyst client", "Configure provider credentials before reading the current user.")
		return
	}
	user, err := d.client.GetCurrentUser(ctx, data.ProjectID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read the current Catalyst user", err.Error())
		return
	}
	data = currentUserModel{ProjectID: data.ProjectID, UserAvailable: types.BoolValue(user != nil)}
	if user != nil {
		data.UserID = types.StringValue(string(user.ID))
		data.UserType = types.StringPointerValue(user.Type)
		data.Status = types.StringPointerValue(user.Status)
		if user.Role != nil {
			data.RoleID = optionalString(string(user.Role.ID))
			data.RoleName = types.StringPointerValue(user.Role.Name)
		}
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
