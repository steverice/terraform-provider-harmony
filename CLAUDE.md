# Repo-local hints for Claude

This is a domain package in the home-IT system (`home-harmony`). Read `README.md` and `WHY.md` first. The published Terraform-provider identity stays `terraform-provider-harmony` / `steverice/harmony`; `home-harmony` is its home-IT *package* name.

## What this package owns

The **config-authoring** control plane for the Logitech Harmony Hub — MyHarmony cloud config authored as Terraform and pushed to the hub. It does **not** own runtime control or live hub state (that is `home-assistant`'s). See `WHY.md` for the plane split.

## Working in this repo

- **Meta:** domain package; the meta-package is `home-architecture` at `~/code/home-architecture/`. Cross-cutting conventions (commit style, repo layout, package registry, the ownership model) live there.
- **Build:** Go provider via `GNUmakefile` (`make build` / `make test` / `make vet`). `just` wraps the standard home-IT task interface (`setup`, `verify`, `update-deps`) on top.
- **Task runner:** `just`. Run `just --list`.
- **Tool versions:** pinned in `.tool-versions`; run `mise install`.
- **Commit conventions** (per global CLAUDE.md): no hard line breaks; named entities in backticks; end with `Co-Authored-By` line.
- **Always `git pull --rebase` before push.** No force-push.

## Apply discipline — read before any write

- `terraform apply` is a **`heads-up`** op, **host-pinned to `max`** (Terraform state-file locality, same rule as `home-network`).
- The hub config **cannot be rebuilt if corrupted** (the cloud no longer serves new-device IR codes) — see `expectations/hub-config-corruption.impact.md`. **Take a MyHarmony export / Concordance snapshot backup before every `apply`.** `terraform plan` is the dry-run; always review it first.
- Writes are gated behind the provider's `allow_writes` attribute; acceptance tests (`make testacc`) hit the **live** cloud and a real hub — never run without a current backup.
- Interoperability work on the owner's **own** account + hardware; no MITM, no blob reversing, no signature forging (see README "Legitimacy").

## When you might want to look at home-architecture

- For the package registry (`config.yaml`) and the ownership model (`docs/ownership-model.md`).
- For the umbrella `home-infra` skill and shared runbooks (`audit-interface.md`, `heads-up-prompt.md`).
