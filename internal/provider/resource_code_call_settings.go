package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/abtme/terraform-provider-apipbx/internal/client"
)

// apipbx_code_call_settings: which extensions may place code calls (POST /v1/me/code-calls: ring a UK number and read it a
// one-time code) and how many, a singleton (needs a platform key, apipbx 9b522d2 or later). The whole list is what you
// configure: an extension left out can no longer place them.

type codeCallSettingsResource struct{ c *client.Client }

type codeCallSettingsModel struct {
	ID         types.String `tfsdk:"id"`
	Extensions types.List   `tfsdk:"extensions"`
	PerHour    types.Int64  `tfsdk:"per_hour"`
	PerNumber  types.Int64  `tfsdk:"per_number_per_hour"`
	Available  types.Bool   `tfsdk:"available"`
}

var codeCallExtType = types.ObjectType{AttrTypes: map[string]attr.Type{"tenant_id": types.Int64Type, "extension": types.StringType, "announcement": types.Int64Type}}

func NewCodeCallSettingsResource() resource.Resource { return &codeCallSettingsResource{} }

func (r *codeCallSettingsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_code_call_settings"
}

func (r *codeCallSettingsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Code calls: which extensions may have the server ring a UK landline or mobile and read a one-time code (POST /v1/me/code-calls, with " +
			"the extension's own key), and how many an hour. A singleton, needs a platform key (apipbx 9b522d2 or later). The call goes out through the " +
			"extension's outbound routes with its caller id and is in its tenant's call records (kind code_call). The list is replaced as a whole; an " +
			"empty list turns code calls off. Destroying this resource leaves the settings as they are. Import with \"code-calls\".",
		Attributes: map[string]schema.Attribute{
			"id": idAttr(),
			"extensions": schema.ListNestedAttribute{Required: true, Description: "The extensions that may place code calls (at most 50).",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"tenant_id":    schema.Int64Attribute{Required: true, Description: "The extension's tenant."},
					"extension":    schema.StringAttribute{Required: true, Description: "The extension's number (it must exist in the tenant)."},
					"announcement": schema.Int64Attribute{Optional: true, Computed: true, Default: int64default.StaticInt64(0), Description: "The tenant's announcement played before the digits (\"your code is\"); 0 for none."},
				}}},
			"per_hour": schema.Int64Attribute{Optional: true, Computed: true, Description: "The most code calls an hour from each extension, 1-1000 (default 20).",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}},
			"per_number_per_hour": schema.Int64Attribute{Optional: true, Computed: true, Description: "The most code calls an hour to any one number, 1-10 (default 3).",
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}},
			"available": schema.BoolAttribute{Computed: true, Description: "False where the server cannot place calls (apipbxd has no manager connection); the settings are kept anyway."},
		}}
}

func (r *codeCallSettingsResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	clientFrom(req.ProviderData, &r.c)
}

// settings is what the plan asks for; a limit not configured keeps the server's.
func (m codeCallSettingsModel) settings(ctx context.Context, cur client.CodeCallSettings) (client.CodeCallSettings, error) {
	out := client.CodeCallSettings{Extensions: []client.CodeCallExtension{}, PerHour: cur.PerHour, PerNumber: cur.PerNumber}
	var exts []struct {
		TenantID     types.Int64  `tfsdk:"tenant_id"`
		Extension    types.String `tfsdk:"extension"`
		Announcement types.Int64  `tfsdk:"announcement"`
	}
	if d := m.Extensions.ElementsAs(ctx, &exts, false); d.HasError() {
		return out, fmt.Errorf("extensions: %v", d.Errors())
	}
	for _, e := range exts {
		out.Extensions = append(out.Extensions, client.CodeCallExtension{TenantID: e.TenantID.ValueInt64(), Extension: e.Extension.ValueString(), Announcement: e.Announcement.ValueInt64()})
	}
	if !m.PerHour.IsNull() && !m.PerHour.IsUnknown() {
		out.PerHour = m.PerHour.ValueInt64()
	}
	if !m.PerNumber.IsNull() && !m.PerNumber.IsUnknown() {
		out.PerNumber = m.PerNumber.ValueInt64()
	}
	return out, nil
}

func (m *codeCallSettingsModel) set(s client.CodeCallSettings) {
	m.ID = types.StringValue("code-calls")
	var els []attr.Value
	for _, e := range s.Extensions {
		els = append(els, types.ObjectValueMust(codeCallExtType.AttrTypes, map[string]attr.Value{
			"tenant_id": types.Int64Value(e.TenantID), "extension": types.StringValue(e.Extension), "announcement": types.Int64Value(e.Announcement)}))
	}
	m.Extensions = types.ListValueMust(codeCallExtType, els)
	if els == nil {
		m.Extensions = types.ListValueMust(codeCallExtType, []attr.Value{})
	}
	m.PerHour = types.Int64Value(s.PerHour)
	m.PerNumber = types.Int64Value(s.PerNumber)
	m.Available = types.BoolValue(s.Available)
}

func (r *codeCallSettingsResource) write(ctx context.Context, m *codeCallSettingsModel) error {
	cur, err := r.c.GetCodeCalls(ctx)
	if err != nil {
		return err
	}
	want, err := m.settings(ctx, cur)
	if err != nil {
		return err
	}
	got, err := r.c.PutCodeCalls(ctx, want)
	if err != nil {
		return err
	}
	m.set(got)
	return nil
}

func (r *codeCallSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var m codeCallSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.write(ctx, &m); err != nil {
		resp.Diagnostics.AddError("set the code-call settings", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *codeCallSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var m codeCallSettingsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.write(ctx, &m); err != nil {
		resp.Diagnostics.AddError("update the code-call settings", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *codeCallSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m codeCallSettingsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	st, err := r.c.GetCodeCalls(ctx)
	if err != nil {
		readFailed(ctx, "code-call settings", err, resp)
		return
	}
	m.set(st)
	resp.Diagnostics.Append(resp.State.Set(ctx, m)...)
}

func (r *codeCallSettingsResource) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
	// the settings belong to the server: destroying the resource only stops managing them
}

func (r *codeCallSettingsResource) ImportState(ctx context.Context, _ resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), "code-calls")...)
}
