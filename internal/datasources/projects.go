package datasources

import (
	"context"
	"fmt"
	"sort"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	mazevault "mazevault.com/sdks/go"
)

var _ datasource.DataSource = &ProjectsDataSource{}

func NewProjectsDataSource() datasource.DataSource { return &ProjectsDataSource{} }

type ProjectsDataSource struct{ client *mazevault.Client }

type ProjectsDataModel struct {
	OrganizationID types.String  `tfsdk:"organization_id"`
	Projects       []ProjectItem `tfsdk:"projects"`
}

type ProjectItem struct {
	ID             types.String `tfsdk:"id"`
	Name           types.String `tfsdk:"name"`
	Type           types.String `tfsdk:"type"`
	OrganizationID types.String `tfsdk:"organization_id"`
}

func (d *ProjectsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_projects"
}

func (d *ProjectsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists the projects the provider token can read, optionally narrowed to one organization. Ordered by name, then id.",
		Attributes: map[string]schema.Attribute{
			"organization_id": schema.StringAttribute{Optional: true, MarkdownDescription: "Only projects of this organization."},
			"projects": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":              schema.StringAttribute{Computed: true},
						"name":            schema.StringAttribute{Computed: true},
						"type":            schema.StringAttribute{Computed: true},
						"organization_id": schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *ProjectsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *ProjectsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data ProjectsDataModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projects, err := d.client.ListProjects()
	if err != nil {
		resp.Diagnostics.AddError("List Projects Error", fmt.Sprintf("Unable to list projects: %s", err))
		return
	}
	org := data.OrganizationID.ValueString()
	items := make([]ProjectItem, 0, len(projects))
	for _, p := range projects {
		if org != "" && p.OrganizationID != org {
			continue
		}
		items = append(items, ProjectItem{
			ID:             types.StringValue(p.ID),
			Name:           types.StringValue(p.Name),
			Type:           types.StringValue(p.Type),
			OrganizationID: types.StringValue(p.OrganizationID),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Name.ValueString() != items[j].Name.ValueString() {
			return items[i].Name.ValueString() < items[j].Name.ValueString()
		}
		return items[i].ID.ValueString() < items[j].ID.ValueString()
	})
	data.Projects = items
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
