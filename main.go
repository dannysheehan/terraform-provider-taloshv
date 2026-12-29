package main

import (
	"context"
	"log"

	"github.com/dannysheehan/terraform-provider-taloshv/internal/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
)

func main() {
	err := providerserver.Serve(context.Background(), provider.New, providerserver.ServeOpts{
		Address: "registry.terraform.io/dannysheehan/taloshv",
	})
	if err != nil {
		log.Fatal(err)
	}
}
