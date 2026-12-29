package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
)

func TestBuildVersion(t *testing.T) {
	var metadata provider.MetadataResponse
	New().Metadata(t.Context(), provider.MetadataRequest{}, &metadata)
	if version == "" || metadata.Version != version {
		t.Fatalf("provider version %q, want nonempty build version %q", metadata.Version, version)
	}
}
