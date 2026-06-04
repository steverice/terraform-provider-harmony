package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/steverice/terraform-provider-harmony/internal/provider"
)

// version is set at build time via -ldflags; "dev" for local builds.
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run the provider with support for debuggers like delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/steverice/harmony",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err.Error())
	}
}
