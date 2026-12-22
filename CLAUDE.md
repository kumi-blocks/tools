# This file

Only commands, conventions and traps that the code does not show. What a component does, and why, goes in the README or
in an ADR, never here. A new line here must name something an agent would get wrong without it.

# Commands

- `make lint test` at the root runs what CI runs. Both need network: `lint` fetches `actionlint` and the refs of `kumi-blocks/tools`, and `test` downloads the pinned `vacuum` and `oasdiff`.
- `lint` also needs `golangci-lint`, `shellcheck` and `yq` on the PATH.
- `kumi-license` has `replace` directives to `../../libs`: `make test` needs the `libs` repo cloned next to `tools`.
- One Go tool: `cd dev-issuer && GOWORK=off go test -race ./...` (same for `kumi-license`). `kumi-apitools` has its own `make lint test`.
- Release scripts: `scripts/release/test.sh`. OpenAPI scripts: `make test` sets the env that `scripts/openapi/test.sh` needs.

# Conventions

- Each of `dev-issuer`, `kumi-license`, `kumi-apitools` and `examples/service-go` is its own Go module. Build and test with `GOWORK=off`, never through a workspace `go.work`.
- Services pin `kumi-apitools` by version and `mk/api.mk` refuses a copy whose `kumi-apitools/VERSION` differs from the pin. A change there ships only by bumping `VERSION`, which the release turns into the tag `kumi-apitools/vX.Y.Z`.
- The workflows in `.github/workflows` are called by the `ci.yml`, `cd.yml` and `release.yml` of every other repository. Renaming or removing an input breaks all of them. `scripts/check-workflow-refs.sh` (in `make lint`) checks that every `kumi-blocks/tools/...@ref` call names a ref, a file and inputs that exist.
- Docs are in Portuguese. Code, comments and commit messages are in English.

# Gotchas

- `dev-issuer` signs with a key derived from a public seed. Anyone can mint tokens it accepts. Never point an environment at its JWKS.
- `kumi-license` never reads the signing key from a plain file, a flag or an env var. It takes the key on stdin (`-key-stdin`) or from the `kumi-keys` port.
- `*.pem`, `*.key`, `*.jwt` and the built binaries are gitignored. Keep it that way.
- CI uses one org GitHub App through the org secrets `KUMI_APP_ID` and `KUMI_APP_PRIVATE_KEY`. Each job mints a token scoped with `repositories:` to the repos it writes to; keep it that way. Everything else uses `github.token`: every repo is public.
- `scripts/set-ci-secrets.sh` writes those two org secrets (`--visibility all`) from `KUMI_APP_ID` and `KUMI_APP_KEY_FILE`, and writes nothing to disk. Run it with `DRY_RUN=1` first.

# Boundaries

- Nothing here runs in a customer environment. `kumi-license` is internal and its output goes to the customer, not the tool.
- License format and verification live in `libs/kumi-license`, not here. This repository only issues.
- Environment secrets belong to the `kumi-secrets` chart in `kumi-helm` (ADR 35), not to the CI secrets here.
