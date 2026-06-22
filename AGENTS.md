# Agent guide — terraform-provider-harmony

A Terraform provider (Go) for declaratively managing an existing Logitech Harmony Hub's
MyHarmony cloud configuration. Provider source address / published identity:
`steverice/harmony`. Read `README.md` for usage and `ARCHITECTURE.md` for the design.

## This is a tool, NOT a home-IT package

This repo is a reusable provider with its own release/version/distribution lifecycle —
the same kind of thing as `terraform-provider-unifi`. It is **not** a registered home-IT
package and is **not** in `home-architecture/config.yaml`. The home-IT package that
*uses* this provider is **`home-harmony`** at `~/code/home-harmony` (registered there); it
holds the WHY/INTERFACE/runbooks, the Terraform root module that authors the real hub
config, and the apply discipline. Config intent lives there; provider code lives here.

(History: until 2026-06-22 this repo also carried the `home-harmony` package layer; that
layer was split out to `~/code/home-harmony`. See its README for the split note.)

## Project structure

```
main.go                              provider entrypoint (plugin serve)
internal/harmony/                    the MyHarmony cloud client (transport, not Terraform)
  contract.go                        endpoints, SOAPActions, DataContract namespaces (validated vs the WSDL)
  auth.go                            ASP.NET forms login -> session cookie
  soap.go / soap_test.go            SOAP transport + per-op DTO marshaling
  client.go                          high-level client over the above
internal/provider/                   the Terraform provider (terraform-plugin-framework)
  provider.go                        provider schema + config (email/password/remote_id/hub_ip/allow_writes)
  config_data_source.go             data.harmony_config (GetActivities/GetMyDevices/GetButtonMaps)
  activity_resource.go              harmony_activity (SaveActivities)
  button_map_resource.go            harmony_button_map (SaveButtonMaps, pull-modify-save)
  sync_resource.go                  harmony_sync (StartCompile -> SetRemoteSyncRequired -> poll)
examples/main.tf                     generic usage example (placeholder IDs)
```

## Key conventions

- **`internal/harmony` is transport-only** — it knows the cloud contract and speaks
  SOAP/JSON; it has no Terraform types. **`internal/provider` is Terraform-only** — it
  maps HCL to client calls. Keep that boundary; don't leak `terraform-plugin-framework`
  types into `internal/harmony`.
- **Pull-modify-save** for `harmony_button_map` / `harmony_activity`: read current state,
  apply only the listed changes, write back — unlisted fields are carried through, never
  wiped.
- **Compile + push is one resource** (`harmony_sync`), triggered via `replace_triggered_by`
  on the config resources — not folded into each resource's apply.

## Architecture rules (invariants)

- **All live `svcs.myharmony.com` calls are gated behind the provider's `allow_writes`
  attribute (default false).** Never default-enable live writes.
- **No MITM / no blob reversing / no signature forging.** The only paths used are the
  owner's own authenticated forms login + the documented cloud authoring services. See
  README "Legitimacy".
- **Acceptance tests hit the live cloud + a real hub and are irreversible** without a
  backup — never wired into CI; local-only with a current backup.

## Code quality standards

Standard Go norms: `gofmt -s` clean, `go vet` clean, errors wrapped with `%w`, no naked
returns in non-trivial funcs (enforced by `golangci-lint` — see `.golangci.yaml`).
`make lint` runs gofmt-check + `go vet` + `golangci-lint` (when installed); `make format`
auto-fixes.

## Testing

- `make test` — unit tests (`go test ./... -count=1`), no live calls. `internal/harmony`
  carries the contract/transport tests (`soap_test.go`).
- `make testacc` — acceptance tests (`TF_ACC=1`). **LIVE cloud + real hub. Take a
  MyHarmony export / Concordance backup first.** Local-only; not in CI.

## Commits and releases

- **Conventional commits + gitmoji** (see `CONTRIBUTING.md` for the type/emoji table).
  Pre-commit hooks validate the message and may not run in agent environments — validate
  the format yourself. Per the global agent rules: no hard line breaks in messages, wrap
  named code entities in backticks, end with the `Co-Authored-By` trailer.
- Run `make check` (lint + test) before every commit.
- **Releases are not yet automated** — there is no registry publish / goreleaser pipeline
  yet (the provider is consumed via `dev_overrides`). Do not hand-edit a version or a
  `CHANGELOG.md`; if/when releases are set up they will be CI-driven.

## External tool dependencies

| Tool | Used for | Required? |
|---|---|---|
| Go (see `go.mod` / `.tool-versions`) | build, vet, test | required |
| `terraform` | exercising `examples/` against the dev-override binary | optional |
| `golangci-lint` | extra lint pass in `make lint` / CI | optional locally, used in CI |
| `pre-commit` + `commitizen` + `cz-conventional-gitmoji` | commit-message validation | optional locally, used in CI |
