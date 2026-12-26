// SPDX-License-Identifier: MPL-2.0
package provider

import (
	"context"
	"errors"

	"github.com/Edson-Edwin/terraform-provider-catalyst/internal/catalyst"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapdefault"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type CircuitCronResource struct{ WebhookCronResource }

type circuitCronModel struct {
	RoutingScope  types.Object `tfsdk:"routing_scope"`
	ID            types.String `tfsdk:"id"`
	ProjectID     types.String `tfsdk:"project_id"`
	CircuitID     types.String `tfsdk:"circuit_id"`
	Name          types.String `tfsdk:"name"`
	Description   types.String `tfsdk:"description"`
	Expression    types.String `tfsdk:"expression"`
	Calendar      types.Object `tfsdk:"calendar_schedule"`
	OneTimeAt     types.Int64  `tfsdk:"one_time_at"`
	Interval      types.Int64  `tfsdk:"interval_seconds"`
	Timezone      types.String `tfsdk:"timezone"`
	Enabled       types.Bool   `tfsdk:"enabled"`
	EndTime       types.Int64  `tfsdk:"end_time"`
	JobPoolID     types.String `tfsdk:"job_pool_id"`
	JobName       types.String `tfsdk:"job_name"`
	Params        types.Map    `tfsdk:"params"`
	RetryCount    types.Int64  `tfsdk:"retry_count"`
	RetryInterval types.Int64  `tfsdk:"retry_interval"`
}

func NewCircuitCronResource() resource.Resource {
	return withEnvironmentScope(&CircuitCronResource{})
}

func (r *CircuitCronResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_circuit_cron"
}

func (r *CircuitCronResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	r.WebhookCronResource.Schema(ctx, req, resp)
	attributes := resp.Schema.Attributes
	for _, field := range []string{"url", "method", "headers", "body"} {
		delete(attributes, field)
	}
	attributes["circuit_id"] = schema.StringAttribute{Required: true, MarkdownDescription: "ID of an existing Circuit in this project. Catalyst validates the target when saving the schedule."}
	attributes["job_pool_id"] = schema.StringAttribute{Required: true, MarkdownDescription: "ID of an existing Circuit Job Pool in this project."}
	attributes["params"] = schema.MapAttribute{Optional: true, Computed: true, Sensitive: true, ElementType: types.StringType, MarkdownDescription: "Complete map of string inputs to the Circuit. Defaults to an empty map. Values are sensitive and remain in Terraform state.", Default: mapdefault.StaticValue(types.MapValueMust(types.StringType, map[string]attr.Value{}))}
	resp.Schema.MarkdownDescription = "Experimental. Manage a pre-defined expression, daily/monthly/yearly calendar, one-time or relative periodic schedule for an existing Circuit and Circuit Job Pool in Development. Select exactly one schedule mode. Recurring schedules require end_time; one-time schedules omit it. Supports string inputs through params. Creating and updating require an explicit organization and the US data center, the only region currently listed as supporting the Circuits component. Previously managed Japan or Saudi Arabia Development schedules can still be refreshed and destroyed using their original routing. Defaults to disabled; enabling may execute the Circuit and incur usage. Requires `ZohoCatalyst.cron.CREATE`, `.READ`, `.UPDATE`, and `.DELETE`, `ZohoCatalyst.jobpool.READ`, and `ZOHOCATALYST.projects.Read`. Import as `project_id/cron_id`. Lifecycle tested offline."
}

func (d circuitCronModel) shared() webhookCronModel {
	return webhookCronModel{ID: d.ID, ProjectID: d.ProjectID, JobPoolID: d.JobPoolID, Name: d.Name, JobName: d.JobName, Description: d.Description,
		Expression: d.Expression, Calendar: d.Calendar, OneTimeAt: d.OneTimeAt, Interval: d.Interval, Timezone: d.Timezone, EndTime: d.EndTime,
		Enabled: d.Enabled, Params: d.Params, RetryCount: d.RetryCount, RetryInterval: d.RetryInterval,
		Headers: types.MapValueMust(types.StringType, map[string]attr.Value{})}
}

func (r *CircuitCronResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data circuitCronModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	shared := data.shared()
	validateCronFields(shared, resp)
	validateCronSchedule(ctx, shared.schedule(), &resp.Diagnostics)
	if !data.CircuitID.IsNull() && !data.CircuitID.IsUnknown() && !catalyst.ValidID(data.CircuitID.ValueString()) {
		resp.Diagnostics.AddAttributeError(path.Root("circuit_id"), "Invalid Circuit ID", "Specify a positive integer written as a string.")
	}
}

func (r *CircuitCronResource) ready(diags *diag.Diagnostics, writing bool) bool {
	if !r.WebhookCronResource.ready(diags) {
		return false
	}
	dc, env, _, err := r.client.ResourceRoutingScope()
	if err != nil {
		diags.AddError("Missing Circuit cron routing scope", err.Error())
		return false
	}
	if writing {
		r.validateRoutingScope(dc, env, diags)
	} else if env != "Development" || (dc != "us" && dc != "jp" && dc != "sa") {
		diags.AddError("Circuit cron unavailable in this scope", "Use the original Development routing of the managed Circuit schedule.")
	}
	return !diags.HasError()
}

func (r *CircuitCronResource) validateRoutingScope(dc, env string, diags *diag.Diagnostics) {
	if env != "Development" || dc != "us" {
		diags.AddError("Circuit cron unavailable in this scope", "Use a US Development project with Catalyst Circuit scheduling support.")
	}
}

func (d circuitCronModel) api(ctx context.Context) (catalyst.Cron, diag.Diagnostics) {
	cron, diags := d.shared().api(ctx)
	cron.Job.TargetType = "Circuit"
	cron.Job.TargetID = catalyst.ID(d.CircuitID.ValueString())
	return cron, diags
}

func (d *circuitCronModel) populate(ctx context.Context, value *catalyst.Cron) diag.Diagnostics {
	shared := d.shared()
	diags := shared.populate(ctx, value)
	d.ID, d.CircuitID = shared.ID, types.StringValue(string(value.Job.TargetID))
	d.Name, d.Description = shared.Name, shared.Description
	d.Expression, d.Calendar, d.OneTimeAt, d.Interval = shared.Expression, shared.Calendar, shared.OneTimeAt, shared.Interval
	d.Timezone, d.EndTime, d.Enabled = shared.Timezone, shared.EndTime, shared.Enabled
	d.JobPoolID, d.JobName, d.Params = shared.JobPoolID, shared.JobName, shared.Params
	d.RetryCount, d.RetryInterval = shared.RetryCount, shared.RetryInterval
	return diags
}

func (r *CircuitCronResource) persist(ctx context.Context, data *circuitCronModel, creating bool, diags *diag.Diagnostics, state *tfsdk.State) {
	project, id := data.ProjectID.ValueString(), data.ID.ValueString()
	if !creating {
		if _, err := r.client.GetCircuitCron(ctx, project, id); err != nil {
			diags.AddError("Unable to verify current Circuit cron", err.Error())
			return
		}
	}
	desired, more := data.api(ctx)
	diags.Append(more...)
	if diags.HasError() {
		return
	}
	pool, err := r.client.GetJobPool(ctx, project, string(desired.Job.PoolID))
	if err != nil {
		diags.AddError("Unable to verify Circuit Job Pool", err.Error())
		return
	}
	if pool.Type != "Circuit" {
		diags.AddError("Invalid Circuit Job Pool", "Select an existing Circuit Job Pool in the same project.")
		return
	}
	var result *catalyst.Cron
	if creating {
		result, err = r.client.CreateCron(ctx, project, desired)
	} else {
		result, err = r.client.UpdateCron(ctx, project, id, desired)
	}
	if result != nil && ((result.Job.TargetType != "" && result.Job.TargetType != "Circuit") ||
		(result.Job.TargetID != "" && result.Job.TargetID != desired.Job.TargetID) ||
		(result.Job.PoolID != "" && result.Job.PoolID != desired.Job.PoolID)) {
		diags.AddError("Unexpected Circuit scheduling target", "Catalyst returned a different target or pool for the write. Review the schedule in Catalyst before retrying.")
		return
	}
	if err != nil {
		if creating && result != nil {
			data.ID = types.StringValue(string(result.ID))
			diags.Append(state.Set(ctx, data)...)
		}
		diags.AddError("Unable to persist Circuit cron", err.Error())
		return
	}
	diags.Append(data.populate(ctx, result)...)
	diags.Append(state.Set(ctx, data)...)
}

func (r *CircuitCronResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data circuitCronModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if !resp.Diagnostics.HasError() && r.ready(&resp.Diagnostics, true) {
		r.persist(ctx, &data, true, &resp.Diagnostics, &resp.State)
	}
}

func (r *CircuitCronResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data circuitCronModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if !resp.Diagnostics.HasError() && r.ready(&resp.Diagnostics, true) {
		r.persist(ctx, &data, false, &resp.Diagnostics, &resp.State)
	}
}

func (r *CircuitCronResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data circuitCronModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() || !r.ready(&resp.Diagnostics, false) {
		return
	}
	cron, err := r.client.GetCircuitCron(ctx, data.ProjectID.ValueString(), data.ID.ValueString())
	if errors.Is(err, catalyst.ErrCronNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to read Circuit cron", err.Error())
		return
	}
	resp.Diagnostics.Append(data.populate(ctx, cron)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *CircuitCronResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data circuitCronModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() || !r.ready(&resp.Diagnostics, false) {
		return
	}
	project, id := data.ProjectID.ValueString(), data.ID.ValueString()
	_, err := r.client.GetCircuitCron(ctx, project, id)
	if err == nil {
		err = r.client.DeleteCron(ctx, project, id)
	}
	if errors.Is(err, catalyst.ErrCronNotFound) {
		return
	}
	if err == nil {
		err = r.client.WaitCircuitCronDeleted(ctx, project, id)
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to confirm Circuit cron deletion", err.Error())
	}
}
