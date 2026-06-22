# Why home-harmony exists

> Founding charter, 2026-06-22. The provider itself predates the package (first commits 2026-06-03/04); this charter formalizes the existing `~/code/harmony` repo as a registered home-IT domain package. Long-form design rationale: `~/code/agent-specs/2026-06-03-harmony-cloud-edit-iac-design.md`.

## Purpose

home-harmony owns the **declarative source + apply procedure for the MyHarmony cloud configuration** of the Logitech Harmony Hub: activities, button maps, device roles, input targets, command sequences — authored as Terraform (`terraform-provider-harmony`) and pushed through the owner's own MyHarmony account (`StartCompile` → `SetRemoteSyncRequired` → the hub pulls the compiled result). It is the *supply/apply* side for the **config-authoring plane**.

## Why it exists

The Harmony control plane splits across two planes that the ownership model's §3 originally collapsed into one (see the §3 amendment proposal, `~/code/agent-specs/2026-06-22-home-architecture-ownership-s3-harmony-plane-split.md`):

- **Runtime / actuation plane** — start an activity, send a command, read current-activity state. This is the hub's local websocket (read/control only) and is `home-assistant`'s: HA actuates and consumes Harmony state, and holds the *read-only* `harmony-config-snapshot` drift/durable artifact.
- **Config-authoring plane** — *what* the activities/buttons/devices are. There is **no local config-write path** (config is cloud-canonical); the only write path is the MyHarmony cloud authoring services. No registered package owned this plane.

By the control-plane rule (ownership-model §3) ownership follows whoever holds a thing's truth-plane + apply-plane, not its topic ("media") or the host it runs from. The config-authoring plane was unowned, and it clears the significant-domain test (§4): an apply-plane no existing package's mechanism can cover (the cloud compile+push IaC path), its own cadence + commit stream + consumer (HA's snapshot layer reads it), and more than one artifact type (provider source, resource schemas, examples, impact). So it is founded as its own package rather than annexed to `home-assistant` (which holds a *different* plane) or `home-media` (which holds an unrelated one — FUD server-side services).

## Boundary

Ownership follows the **control plane** — who holds the declarative source + apply procedure — not the topic or the device. home-harmony owns the Harmony *config intent + cloud convergence*. It does **not** own runtime actuation or live state (that is `home-assistant`'s), and it does not own the hub hardware as host-truth (the guardian's, if anything). The seam to `home-assistant` is clean and declared: home-harmony is the authoritative *source* of config; HA's `harmony-config-snapshot` is a *read-only consumer* of that source plus the runtime control surface. `home-guardian` may detect drift between declared config and hub state and propose; it does not apply. It consumes home-harmony's impact declaration by ID.

## Non-goals (v1)

- **No new devices / no IR learning.** The provider mutates *existing* config only. Adding a device or a new IR codeset needs the cloud IR database, which Logitech no longer serves — out of scope and unrecoverable (this is the irreversibility behind the `hub-config-corruption` impact).
- **No runtime control.** Starting activities, sending commands, reacting to hub state are `home-assistant`'s, not this package's.
- **No autonomous apply.** `terraform apply` is `heads-up` and human-gated, pinned to `max` (state-file locality), and requires a pre-apply MyHarmony/Concordance backup as the only restore net.
