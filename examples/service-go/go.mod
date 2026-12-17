module github.com/kumi-blocks/tools/examples/service-go

go 1.27.0

toolchain go1.27.5

require (
	github.com/caarlos0/env/v11 v11.4.2
	github.com/danielgtaylor/huma/v2 v2.41.0
	github.com/kumi-blocks/libs/kumi-apidocs/go v0.1.0
	github.com/kumi-blocks/libs/kumi-apierr/go v0.1.0
	github.com/kumi-blocks/libs/kumi-auth/go v0.1.0
	github.com/kumi-blocks/libs/kumi-core/go v0.1.0
	github.com/kumi-blocks/libs/kumi-tenancy/go v0.1.0
	github.com/kumi-blocks/libs/kumi-testkit/go v0.1.0
)

replace (
	github.com/kumi-blocks/libs/kumi-apidocs/go => ../../../libs/kumi-apidocs/go
	github.com/kumi-blocks/libs/kumi-apierr/go => ../../../libs/kumi-apierr/go
	github.com/kumi-blocks/libs/kumi-auth/go => ../../../libs/kumi-auth/go
	github.com/kumi-blocks/libs/kumi-core/go => ../../../libs/kumi-core/go
	github.com/kumi-blocks/libs/kumi-events/go => ../../../libs/kumi-events/go
	github.com/kumi-blocks/libs/kumi-store/go => ../../../libs/kumi-store/go
	github.com/kumi-blocks/libs/kumi-tenancy/go => ../../../libs/kumi-tenancy/go
	github.com/kumi-blocks/libs/kumi-testkit/go => ../../../libs/kumi-testkit/go
)
