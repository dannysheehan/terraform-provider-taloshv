package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/resource"
)

// Release builds set version with the Go linker.
var version = "dev"

type taloshv struct{}

func New() provider.Provider { return &taloshv{} }

func (*taloshv) Metadata(_ context.Context, _ provider.MetadataRequest, r *provider.MetadataResponse) {
	r.TypeName = "taloshv"
	r.Version = version
}

func (*taloshv) Schema(context.Context, provider.SchemaRequest, *provider.SchemaResponse) {}

func (*taloshv) Configure(context.Context, provider.ConfigureRequest, *provider.ConfigureResponse) {}

func (*taloshv) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{func() resource.Resource { return &virtualMachine{} }}
}

func (*taloshv) DataSources(context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{func() datasource.DataSource { return &host{} }}
}
