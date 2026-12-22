module github.com/kumi-blocks/tools/examples/service-go

go 1.27.0

toolchain go1.27.5

require (
	github.com/caarlos0/env/v11 v11.4.2
	github.com/danielgtaylor/huma/v2 v2.41.0
	github.com/kumi-blocks/libs/kumi-auth/go v0.1.0
	github.com/kumi-blocks/libs/kumi-core/go v0.1.0
	github.com/kumi-blocks/libs/kumi-openapi/go v0.1.0
	github.com/kumi-blocks/libs/kumi-tenancy/go v0.1.0
	github.com/kumi-blocks/libs/kumi-testkit/go v0.1.0
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/go-jose/go-jose/v4 v4.1.5 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/pgx/v5 v5.13.0 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/kumi-blocks/libs/kumi-events/go v0.1.0-snapshot.1 // indirect
	github.com/kumi-blocks/libs/kumi-store/go v0.1.0-snapshot.1.0.20261222180031-e3a47d06cf8f // indirect
	github.com/pierrec/lz4/v4 v4.1.34 // indirect
	github.com/twmb/franz-go v1.22.4 // indirect
	github.com/twmb/franz-go/pkg/kadm v1.20.1 // indirect
	github.com/twmb/franz-go/pkg/kmsg v1.15.2 // indirect
	go.opentelemetry.io/auto/sdk v1.2.2 // indirect
	go.opentelemetry.io/otel v1.48.0 // indirect
	go.opentelemetry.io/otel/log v1.48.0 // indirect
	go.opentelemetry.io/otel/metric v1.48.0 // indirect
	go.opentelemetry.io/otel/trace v1.48.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace (
	github.com/kumi-blocks/libs/kumi-auth/go => ../../../libs/kumi-auth/go
	github.com/kumi-blocks/libs/kumi-core/go => ../../../libs/kumi-core/go
	github.com/kumi-blocks/libs/kumi-events/go => ../../../libs/kumi-events/go
	github.com/kumi-blocks/libs/kumi-openapi/go => ../../../libs/kumi-openapi/go
	github.com/kumi-blocks/libs/kumi-store/go => ../../../libs/kumi-store/go
	github.com/kumi-blocks/libs/kumi-tenancy/go => ../../../libs/kumi-tenancy/go
	github.com/kumi-blocks/libs/kumi-testkit/go => ../../../libs/kumi-testkit/go
)
