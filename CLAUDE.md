# Repo-local hints for Claude

This is **`terraform-provider-harmony`** — a Terraform provider (Go) for declaratively
managing an existing Logitech Harmony Hub's MyHarmony cloud configuration. Read
`README.md` first. Provider source address / published identity: `steverice/harmony`.

## This is a tool, NOT a home-IT package

This repo is a reusable provider with its own release/version/distribution lifecycle —
the same kind of thing as `terraform-provider-unifi`. It is **not** a registered home-IT
package and is **not** in `home-architecture/config.yaml`. The home-IT package that
*uses* this provider is **`home-harmony`** at `~/code/home-harmony` (registered there); it
holds the WHY/INTERFACE/runbooks, the Terraform root module that authors the real hub
config, and the apply discipline. Config intent lives there; provider code lives here.

(History: until 2026-06-22 this repo also carried the `home-harmony` package layer; that
layer was split out to `~/code/home-harmony`. See its README for the split note.)

## Working in this repo

- **Build / test:** Go via `GNUmakefile` — `make build` (produces `./terraform-provider-harmony`),
  `make vet`, `make test`. `make testacc` runs acceptance tests that hit the **LIVE**
  MyHarmony cloud + a real hub — never run without a current hub-config backup.
- **Tool versions:** pinned in `.tool-versions` (Go + Terraform); run `mise install`.
- **Local consumption:** point Terraform at the built binary via `~/.terraformrc`
  `dev_overrides { "steverice/harmony" = "/Users/smrice/code/terraform-provider-harmony" }`.
  The consuming root module lives in the `home-harmony` package.
- **Commit conventions** (per global CLAUDE.md): no hard line breaks; named entities in
  backticks; end with `Co-Authored-By` line.
- **Always `git pull --rebase` before push.** No force-push.

## Legitimacy

Interoperability work on the owner's **own** account + hardware (right-to-repair on a
discontinued product). The cloud contract was recovered by statically decompiling the
owner's own MyHarmony client; the runtime path is the owner's own authenticated login.
No traffic interception, TLS-pinning bypass, credential capture, or signature forging is
used or required. See README "Legitimacy".
