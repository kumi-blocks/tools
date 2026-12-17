module github.com/kumi-blocks/tools/kumi-license

go 1.27.0

toolchain go1.27.5

require (
	github.com/kumi-blocks/libs/kumi-core/go v0.1.0
	github.com/kumi-blocks/libs/kumi-keys/go v0.1.0
	github.com/kumi-blocks/libs/kumi-license/go v0.1.0
	github.com/kumi-blocks/libs/kumi-tenancy/go v0.1.0
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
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
)

replace github.com/kumi-blocks/libs/kumi-core/go => ../../libs/kumi-core/go

replace github.com/kumi-blocks/libs/kumi-events/go => ../../libs/kumi-events/go

replace github.com/kumi-blocks/libs/kumi-hashira-client/go => ../../libs/kumi-hashira-client/go

replace github.com/kumi-blocks/libs/kumi-keys/go => ../../libs/kumi-keys/go

replace github.com/kumi-blocks/libs/kumi-license/go => ../../libs/kumi-license/go

replace github.com/kumi-blocks/libs/kumi-store/go => ../../libs/kumi-store/go

replace github.com/kumi-blocks/libs/kumi-tenancy/go => ../../libs/kumi-tenancy/go

replace github.com/kumi-blocks/libs/kumi-testkit/go => ../../libs/kumi-testkit/go
