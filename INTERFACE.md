# `home-harmony` interface

Supply/apply side for the **MyHarmony cloud configuration** of the Logitech Harmony Hub — activities, button maps, device roles, input targets, command sequences — authored declaratively via `terraform-provider-harmony` and pushed through the owner's own MyHarmony account. Owns the *config-authoring* control plane; `home-assistant` owns the disjoint *runtime/actuation* plane and a read-only config snapshot. See [`WHY.md`](WHY.md).

## Status

**Founded 2026-06-22** (provider scaffolded 2026-06-03). Provider plumbing + resource schemas built; live cloud writes gated behind `allow_writes` + a backup-and-confirm discipline. Design spec: `~/code/agent-specs/2026-06-03-harmony-cloud-edit-iac-design.md`.

## Surface

`internal/`, `examples/`, `expectations/`, `INTERFACE.md`, `WHY.md`, `README.md`, `main.go`, `GNUmakefile`, `justfile`.

## Capabilities

- **Read current Harmony cloud config** — import / drift inspection via the `harmony_config` data source (`GetActivities` / `GetMyDevices` / `GetButtonMaps`).
- **Author config changes declaratively** — `harmony_activity`, `harmony_button_map`, `harmony_device` resources express the desired config as HCL; pull-modify-save semantics carry unlisted fields through untouched.
- **Compile + push to the hub** — the `harmony_sync` resource runs the one non-CRUD step (`StartCompile` → `SetRemoteSyncRequired` → poll `GetSyncStatus`); the hub pulls the compiled result through its normal sync.

## Operations

| Op | Tag | Summary | Procedure |
|---|---|---|---|
| `read-harmony-config` | `read-only` | Read current cloud config for import / drift (`data.harmony_config`, `terraform plan`) | `examples/main.tf`, README "Resource model" |
| `apply-harmony-config` | `heads-up` | `terraform apply`: mutate existing config + compile + push. **Host-pinned to `max`** (Terraform state-file locality, as `home-network`). Requires a pre-apply MyHarmony/Concordance backup. | README "Build & local use" + "Safety" |
| `hub-config-corruption` | `read-only` | `impact` declaration: cost of a botched apply corrupting hub config; consumed by `home-guardian` via ID `home-harmony:hub-config-corruption` (ownership-model §9.2) | `expectations/hub-config-corruption.impact.md` |

The `expectations/` surface holds `impact` artifacts (ownership-model §5/§9.2): domain-owned declarations of what a guardian-watched violation *costs*. They are `read-only` — produced here, consumed by `home-guardian` by ID, never copied into its record.

## Owned identifiers

- **Terraform provider source address:** `steverice/harmony` (consumed via `dev_overrides` until any registry publish).
- **Resource / data-source types:** `harmony_config` (data), `harmony_activity`, `harmony_button_map`, `harmony_device`, `harmony_sync`.
- **Impact ID:** `home-harmony:hub-config-corruption`.
- **Credentials:** the owner's MyHarmony account, sourced from 1Password (via `HARMONY_EMAIL` / `HARMONY_PASSWORD` env or a gitignored `*.tfvars`); never logged or committed.

## What I expect from peers

- `home-assistant` holds the **runtime/actuation** plane (local websocket control + live hub state) and a **read-only** `harmony-config-snapshot` (drift detection + the durable artifact that survives the cloud's end-of-life). It consumes this package's config as the authoritative *source* but does not author it — the write path is here.
- `home-guardian` may detect drift between this package's declared config and live hub state and **propose**; it does not apply. It consumes my `impact` declaration (`home-harmony:hub-config-corruption`) by ID and overlays priority + disposition (ownership-model §6); it must not inline the impact cost into its own record.
- `home-architecture` carries the package registry entry and the credentials-vault access convention.

## Update discipline

After non-trivial work, audit per `~/code/home-architecture/runbooks/audit-interface.md`.
