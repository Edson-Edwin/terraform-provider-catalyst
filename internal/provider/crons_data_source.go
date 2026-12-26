// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type CronsDataSource struct{ infrastructureDetailClient }

var _ datasource.DataSourceWithConfigure = &CronsDataSource{}
var _ datasource.DataSourceWithValidateConfig = &CronsDataSource{}

type cronsModel struct {
	ProjectID types.String         `tfsdk:"project_id"`
	Crons     []cronInventoryModel `tfsdk:"crons"`
}

type cronInventoryModel struct {
	ID            types.String `tfsdk:"id"`
	Name          types.String `tfsdk:"name"`
	ScheduleType  types.String `tfsdk:"schedule_type"`
	ExecutionType types.String `tfsdk:"execution_type"`
	Enabled       types.Bool   `tfsdk:"enabled"`
	TargetType    types.String `tfsdk:"target_type"`
	JobPoolID     types.String `tfsdk:"job_pool_id"`
	TargetID      types.String `tfsdk:"target_id"`
}

func NewCronsDataSource() datasource.DataSource { return &CronsDataSource{} }

func (d *CronsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_crons"
}

func (d *CronsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "List existing pre-defined and dynamic Job Scheduling crons in a Catalyst project. Requires the `ZohoCatalyst.cron.READ` OAuth scope and access to the selected project. Returns cron identities, schedule types, and job target and pool identifiers. A target ID is null when Catalyst omits it, for example for a Webhook. The inventory includes schedule types outside the provider's managed resource support. Verified offline.",
		Attributes: map[string]schema.Attribute{
			"project_id": schema.StringAttribute{Required: true, MarkdownDescription: "Existing Catalyst project's positive numeric ID as a string."},
			"crons": schema.ListNestedAttribute{Computed: true, MarkdownDescription: "Existing crons sorted lexicographically by ID.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"id":             schema.StringAttribute{Computed: true, MarkdownDescription: "Cron ID as a precision-preserving string."},
					"name":           schema.StringAttribute{Computed: true, MarkdownDescription: "Cron name."},
					"schedule_type":  schema.StringAttribute{Computed: true, MarkdownDescription: "Schedule type reported by Catalyst, for example Calendar or CronExpression."},
					"execution_type": schema.StringAttribute{Computed: true, MarkdownDescription: "Execution classification reported by Catalyst: pre-defined or dynamic."},
					"enabled":        schema.BoolAttribute{Computed: true, MarkdownDescription: "Whether the cron is enabled."},
					"target_type":    schema.StringAttribute{Computed: true, MarkdownDescription: "Job target type reported by Catalyst."},
					"job_pool_id":    schema.StringAttribute{Computed: true, MarkdownDescription: "Job pool ID as a precision-preserving string."},
					"target_id":      schema.StringAttribute{Computed: true, MarkdownDescription: "Job target ID as a precision-preserving string, when available."},
				}}},
		},
	}
}

func (d *CronsDataSource) ValidateConfig(ctx context.Context, req datasource.ValidateConfigRequest, resp *datasource.ValidateConfigResponse) {
	var data cronsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	validateCatalystIDs(&resp.Diagnostics, map[string]types.String{"project_id": data.ProjectID})
}

func (d *CronsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data cronsModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if d.client == nil {
		resp.Diagnostics.AddError("Missing Catalyst client", "Configure provider credentials before listing crons.")
		return
	}
	crons, err := d.client.ListCrons(ctx, data.ProjectID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to list Catalyst crons", err.Error())
		return
	}
	data.Crons = make([]cronInventoryModel, 0, len(crons))
	for _, cron := range crons {
		target := types.StringNull()
		if cron.Job.TargetID != nil {
			target = types.StringValue(string(*cron.Job.TargetID))
		}
		data.Crons = append(data.Crons, cronInventoryModel{
			ID: types.StringValue(string(cron.ID)), Name: types.StringValue(cron.Name),
			ScheduleType: types.StringValue(cron.ScheduleType), ExecutionType: types.StringValue(cron.ExecutionType), Enabled: types.BoolPointerValue(cron.Enabled),
			TargetType: types.StringValue(cron.Job.TargetType), JobPoolID: types.StringValue(string(cron.Job.PoolID)), TargetID: target,
		})
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
