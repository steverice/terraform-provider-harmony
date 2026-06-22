# Architecture

## Overview

`terraform-provider-harmony` lets you declaratively manage an **existing** Logitech
Harmony Hub's configuration — remap buttons within activities, retarget which device/input
an activity drives, rename, reorder, tweak command sequences — through the owner's own
MyHarmony cloud account.

There is **no local config-write path** on the hub: the local websocket API is
read/control only, and the configuration is cloud-canonical. The supported write path is
the MyHarmony cloud's own authoring services. You author the *source* config; the cloud
compiles it server-side; the hub pulls the compiled result through its normal sync. There
is no client-side blob to reverse and no signature to forge — the legitimate
authenticated path does the compile and serve (see README "Legitimacy").

## Directory structure

- `main.go` — provider entrypoint; serves the plugin.
- `internal/harmony/` — the MyHarmony **cloud client**, independent of Terraform:
  - `contract.go` — endpoints, SOAPActions, and DataContract namespaces, validated
    against the recovered WSDL.
  - `auth.go` — ASP.NET forms authentication (`AuthenticationService.Login`) → session
    cookie.
  - `soap.go` (+ `soap_test.go`) — SOAP transport and per-operation DTO marshaling.
  - `client.go` — high-level client composing auth + transport into typed operations.
- `internal/provider/` — the **Terraform provider** (`terraform-plugin-framework`):
  - `provider.go` — provider schema/config (`email`, `password`, `remote_id`, `hub_ip`,
    `allow_writes`).
  - `config_data_source.go` — `data.harmony_config` (read: activities, devices, button maps).
  - `activity_resource.go` — `harmony_activity`.
  - `button_map_resource.go` — `harmony_button_map`.
  - `sync_resource.go` — `harmony_sync` (compile + push).
- `examples/main.tf` — generic usage example with placeholder IDs.

## Key design decisions

- **Cloud round-trip is the only write path.** Verified across multiple libraries that the
  hub has no local write surface; the authenticated cloud authoring path is the sole
  option, and it works against the owner's own account. This shapes the whole provider:
  resources map to `Save*` cloud calls, not local hub calls.
- **Transport / Terraform separation.** `internal/harmony` knows the cloud contract and
  nothing about Terraform; `internal/provider` maps HCL to client calls. This keeps the
  recovered protocol testable in isolation and the provider thin.
- **Pull-modify-save.** Button-map and activity edits read current cloud state, apply only
  the listed changes, and write the merged result back — so unlisted fields are preserved,
  never clobbered. This is the safety property that makes partial edits non-destructive.
- **Compile + push as a discrete resource.** `harmony_sync` runs the one non-CRUD step and
  is re-run via `replace_triggered_by` on the config resources, rather than each resource
  pushing independently — so a plan batches edits then compiles once.
- **Writes gated behind `allow_writes` (default false).** Live `svcs.myharmony.com`
  mutations require explicit opt-in; the default posture is read/plan only.

## Data flow (an apply)

```
data.harmony_config  ──read──▶  GetActivities / GetMyDevices / GetButtonMaps
                                        │
harmony_activity / harmony_button_map ──┤ pull-modify-save
   │                                    ▼
   └──▶ SaveActivities / SaveButtonMaps (gated by allow_writes)
                                        │
harmony_sync ──▶ StartCompile ──▶ SetRemoteSyncRequired ──▶ poll GetSyncStatus
                                        │
                                        ▼
                          the hub pulls the compiled config on its next sync
```

Authentication (`auth.go`) runs first for any operation: forms login → session cookie,
reused across the calls in a plan.
