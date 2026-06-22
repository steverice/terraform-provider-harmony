# terraform-provider-harmony

A Terraform provider for **declaratively managing an existing Logitech Harmony Hub
configuration** — remap buttons within activities, retarget which device/input an
activity drives, rename, reorder, and tweak command sequences — via the owner's own
MyHarmony cloud account.

> **Status: design + scaffold.** The provider plumbing and resource schemas are being
> built; the live cloud calls are stubbed behind a backup-and-confirm gate (see Safety).
> Design spec: [`~/code/agent-specs/2026-06-03-harmony-cloud-edit-iac-design.md`](../agent-specs/2026-06-03-harmony-cloud-edit-iac-design.md).

## How it works

There is **no local config-write path** on the hub (the local websocket API is
read/control only; config is cloud-canonical). The supported write path is the
MyHarmony cloud's own authoring services:

```
edit (Save*) → CompileManager.StartCompile (server compiles) → RemoteManager.SetRemoteSyncRequired → hub pulls
```

You author the *source* config; the cloud compiles it server-side; the hub pulls the
compiled result through its normal sync. There is **no client-side blob to reverse and
no signature to forge** — the legitimate authenticated path does the compile and serve.

This complements the **read-only config-as-code** layer in `home-assistant`
(`just harmony-config-snapshot` — sanitized snapshot + drift detection), which is the
durable artifact that survives the cloud's eventual end-of-life.

## Resource model

| Address | Maps to | Purpose |
|---|---|---|
| `data.harmony_config` | `GetActivities` / `GetMyDevices` / `GetButtonMaps` | Read current cloud config (import / drift) |
| `harmony_activity` | `ActivityManager.SaveActivities` | Rename, reorder, roles (device→role), enter/leave actions |
| `harmony_button_map` | `UserButtonMappingManager.SaveButtonMaps` | Per-(activity/device,surface) button→command bindings + sequences |
| `harmony_device` | `DeviceManager.UpdateMyData` | Device command-set tweaks (mostly import + light edit) |
| `harmony_sync` | `StartCompile` → `SetRemoteSyncRequired` → poll `GetSyncStatus` | Compile + push; `replace_triggered_by` the config resources |

See [`examples/main.tf`](examples/main.tf) for the intended HCL shape.

## Authentication

Auth is the owner's own MyHarmony account — the same `AuthenticationService.Login`
(ASP.NET forms auth → session cookie) the official client performs. Provide credentials
via env (`HARMONY_EMAIL` / `HARMONY_PASSWORD`) or a **gitignored** `*.tfvars` sourced
from 1Password. Credentials are never logged or committed.

## Build & local use (dev_overrides)

```sh
make build            # produces ./terraform-provider-harmony
```

Point Terraform at the local binary (no registry publish) via `~/.terraformrc`:

```hcl
provider_installation {
  dev_overrides { "steverice/harmony" = "/Users/smrice/code/terraform-provider-harmony" }
  direct {}
}
```

Then `terraform plan` in `examples/` uses the locally built provider. The real-world
home-IT config that consumes this provider lives in the **`home-harmony`** package
(`~/code/home-harmony`, `terraform/`) — this repo is just the tool.

## Safety

The hub config **cannot be rebuilt** if corrupted (the cloud no longer serves new-device
IR codes). Therefore:

- **`terraform plan` is the dry-run** — always review the plan before `apply`.
- **Take a backup before any `apply`** — MyHarmony app export and/or a Concordance
  snapshot — as a restore net.
- `terraform apply` carries apply-discipline (`heads-up` per the home-IT `home-infra`
  convention) — coordinate like any state-mutating op.

## Scope

In: mutating **existing** config (buttons, roles, inputs, names, order, sequences).
Out: adding new devices or new IR codes (needs the cloud IR database + IR-learning).

## Legitimacy

This is interoperability work on the owner's **own hardware and own account**
(right-to-repair on a discontinued product). The cloud contract was recovered by
statically decompiling the owner's own MyHarmony client; the runtime path is the
owner's own authenticated account login. No traffic interception, TLS-pinning bypass,
credential capture, or signature forging is used or required.

## Development

```sh
make help     # list targets
make check    # lint + unit tests (run before every commit)
make format   # auto-fix gofmt
```

See [`CONTRIBUTING.md`](CONTRIBUTING.md) for setup, commit conventions (conventional
commits + gitmoji), and the PR process, and [`ARCHITECTURE.md`](ARCHITECTURE.md) for the
design. Agent-oriented notes are in [`AGENTS.md`](AGENTS.md).

## License

[MPL-2.0](LICENSE).
