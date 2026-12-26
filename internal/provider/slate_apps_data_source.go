// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/Edson-Edwin/terraform-provider-catalyst/internal/catalyst"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type SlateAppsDataSource struct{ infrastructureDetailClient }

var _ datasource.DataSourceWithConfigure = &SlateAppsDataSource{}
var _ datasource.DataSourceWithValidateConfig = &SlateAppsDataSource{}

type slateAppsModel struct {
	ProjectID types.String        `tfsdk:"project_id"`
	Apps      []slateAppItemModel `tfsdk:"apps"`
}

type slateAppItemModel struct {
	ID             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	AppType        types.String `tfsdk:"app_type"`
	Framework      types.String `tfsdk:"framework"`
	NodeRuntime    types.String `tfsdk:"node_runtime"`
	BuildPath      types.String `tfsdk:"build_path"`
	RootPath       types.String `tfsdk:"root_path"`
	DeploymentName types.String `tfsdk:"deployment_name"`
}

func NewSlateAppsDataSource() datasource.DataSource { return &SlateAppsDataSource{} }

func (d *SlateAppsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_slate_apps"
}

func (d *SlateAppsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "List existing Slate apps using the official CLI's Slate API. Requires `ZohoCatalyst.Slate.app.READ` and project access. Optional app configuration fields are null when Catalyst omits them. Results are sorted lexicographically by ID. Commands, environment variables, build logs and user profiles are omitted. Verified offline.",
		Attributes: map[string]schema.Attribute{
			"project_id": schema.StringAttribute{Required: true, MarkdownDescription: "Existing project's positive numeric ID, written as a string."},
			"apps": schema.ListNestedAttribute{Computed: true, MarkdownDescription: "Existing Slate apps sorted lexicographically by ID. An empty project returns an empty list.", NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
				"id":              schema.StringAttribute{Computed: true, MarkdownDescription: "Numeric app ID represented as a string without loss of precision."},
				"name":            schema.StringAttribute{Computed: true, MarkdownDescription: "Name reported by Catalyst."},
				"app_type":        schema.StringAttribute{Computed: true, MarkdownDescription: "App type reported by Catalyst."},
				"framework":       schema.StringAttribute{Computed: true, MarkdownDescription: "Configured application framework."},
				"node_runtime":    schema.StringAttribute{Computed: true, MarkdownDescription: "Configured Node.js runtime."},
				"build_path":      schema.StringAttribute{Computed: true, MarkdownDescription: "Configured build output path."},
				"root_path":       schema.StringAttribute{Computed: true, MarkdownDescription: "Configured application root path."},
				"deployment_name": schema.StringAttribute{Computed: true, MarkdownDescription: "Configured deployment name."},
			}}},
		},
	}
}

func (d *SlateAppsDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var id types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("project_id"), &id)...)
	if resp.Diagnostics.HasError() {
		return
	}
	validateCatalystIDs(&resp.Diagnostics, map[string]types.String{"project_id": id})
}

func (d *SlateAppsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data slateAppsModel
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("project_id"), &data.ProjectID)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !catalyst.ValidID(data.ProjectID.ValueString()) {
		resp.Diagnostics.AddAttributeError(path.Root("project_id"), "Invalid project ID", "Specify a known positive integer written as a string.")
		return
	}
	if d.client == nil {
		resp.Diagnostics.AddError("Missing Catalyst client", "Configure provider credentials before reading Slate apps.")
		return
	}
	apps, err := d.client.ListSlateApps(ctx, data.ProjectID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to list Catalyst Slate apps", err.Error())
		return
	}
	data.Apps = make([]slateAppItemModel, 0, len(apps))
	for _, app := range apps {
		data.Apps = append(data.Apps, slateAppItemModel{
			ID:             types.StringValue(string(app.ID)),
			Name:           types.StringValue(app.Name),
			AppType:        types.StringPointerValue(app.AppType),
			Framework:      types.StringPointerValue(app.Config.Framework),
			NodeRuntime:    types.StringPointerValue(app.Config.NodeRuntime),
			BuildPath:      types.StringPointerValue(app.Config.BuildPath),
			RootPath:       types.StringPointerValue(app.Config.RootPath),
			DeploymentName: types.StringPointerValue(app.Config.DeploymentName),
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
