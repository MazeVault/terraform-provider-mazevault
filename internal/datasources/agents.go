package datasources

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ datasource.DataSource = &AgentsDataSource{}

func NewAgentsDataSource() datasource.DataSource { return &AgentsDataSource{} }

type AgentsDataSource struct{ client *mazevault.Client }

type AgentsDataModel struct {
	Hostname types.String `tfsdk:"hostname"`
	Status   types.String `tfsdk:"status"`
	Agents   []AgentItem  `tfsdk:"agents"`
}

type AgentItem struct {
	ID                          types.String `tfsdk:"id"`
	Name                        types.String `tfsdk:"name"`
	Hostname                    types.String `tfsdk:"hostname"`
	OSType                      types.String `tfsdk:"os_type"`
	OSVersion                   types.String `tfsdk:"os_version"`
	AgentVersion                types.String `tfsdk:"agent_version"`
	Status                      types.String `tfsdk:"status"`
	UpdateChannel               types.String `tfsdk:"update_channel"`
	LastSeen                    types.String `tfsdk:"last_seen"`
	DiscoveredCertificatesCount types.Int64  `tfsdk:"discovered_certificates_count"`
	OrganizationID              types.String `tfsdk:"organization_id"`
}

func (d *AgentsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agents"
}

func (d *AgentsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the registered MazeVault agents, optionally filtered by hostname and status. " +
			"Needs the `agent:admin` permission (the same the Agents page uses; there is no read-only agent permission). " +
			"Agents register themselves from a deployment's bootstrap token (`mazevault_deployment`): use this data source to pick up " +
			"the id of an agent that enrolled on a host, for deployment targets (`mazevault_certificate_rotation_target` type `agent_file` / " +
			"`agent_keystore`, `mazevault_secret_rotation_target` type `agent_sync`) and for `mazevault_agent_project_binding`.",
		Attributes: map[string]schema.Attribute{
			"hostname": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Only agents with this hostname (exact, case-insensitive). An agent reports its hostname when it registers.",
			},
			"status": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Only agents in this status: `pending`, `active`, `inactive` or `revoked`.",
			},
			"agents": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "The matching agents, ordered by hostname then id.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                            schema.StringAttribute{Computed: true},
						"name":                          schema.StringAttribute{Computed: true},
						"hostname":                      schema.StringAttribute{Computed: true},
						"os_type":                       schema.StringAttribute{Computed: true},
						"os_version":                    schema.StringAttribute{Computed: true},
						"agent_version":                 schema.StringAttribute{Computed: true},
						"status":                        schema.StringAttribute{Computed: true},
						"update_channel":                schema.StringAttribute{Computed: true},
						"last_seen":                     schema.StringAttribute{Computed: true, MarkdownDescription: "RFC 3339; empty when the agent never checked in."},
						"discovered_certificates_count": schema.Int64Attribute{Computed: true},
						"organization_id":               schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *AgentsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*mazevault.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *mazevault.Client, got: %T", req.ProviderData))
		return
	}
	d.client = c
}

func (d *AgentsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data AgentsDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	agents, err := d.client.ListAgents()
	if err != nil {
		resp.Diagnostics.AddError("List Agents Error", fmt.Sprintf("Unable to list agents (the token needs agent:admin): %s", err))
		return
	}
	hostname := strings.TrimSpace(data.Hostname.ValueString())
	status := strings.TrimSpace(data.Status.ValueString())
	items := make([]AgentItem, 0, len(agents))
	for _, a := range agents {
		if hostname != "" && !strings.EqualFold(a.Hostname, hostname) {
			continue
		}
		if status != "" && !strings.EqualFold(a.Status, status) {
			continue
		}
		items = append(items, agentItem(a))
	}
	sortAgentItems(items)
	data.Agents = items
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func agentItem(a mazevault.Agent) AgentItem {
	lastSeen := ""
	if a.LastSeen != nil {
		lastSeen = a.LastSeen.UTC().Format(time.RFC3339)
	}
	return AgentItem{
		ID:                          types.StringValue(a.ID),
		Name:                        types.StringValue(a.Name),
		Hostname:                    types.StringValue(a.Hostname),
		OSType:                      types.StringValue(a.OSType),
		OSVersion:                   types.StringValue(a.OSVersion),
		AgentVersion:                types.StringValue(a.AgentVersion),
		Status:                      types.StringValue(a.Status),
		UpdateChannel:               types.StringValue(a.UpdateChannel),
		LastSeen:                    types.StringValue(lastSeen),
		DiscoveredCertificatesCount: types.Int64Value(int64(a.DiscoveredCertificatesCount)),
		OrganizationID:              types.StringValue(a.OrganizationID),
	}
}

// sortAgentItems orders by hostname then id, so a filtered list is stable across refreshes.
func sortAgentItems(items []AgentItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Hostname.ValueString() != items[j].Hostname.ValueString() {
			return items[i].Hostname.ValueString() < items[j].Hostname.ValueString()
		}
		return items[i].ID.ValueString() < items[j].ID.ValueString()
	})
}
