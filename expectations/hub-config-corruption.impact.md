---
id: home-harmony:hub-config-corruption
owner: home-harmony
class: data-destructive
reversibility: irreversible
---
A botched compile/push (a bad `harmony_sync`, or a resource edit that drops or mangles an activity, button map, or device role) can corrupt the live hub configuration. The MyHarmony cloud no longer serves new-device IR codesets, so a corrupted config **cannot be rebuilt from scratch** — hence `irreversible`. The only restore net is a *pre-apply* backup (MyHarmony app export and/or a Concordance snapshot); with that backup in hand a corruption is recoverable-with-effort, but the backup is a **manual discipline, not a structural guarantee** — skip it and the loss is permanent. This is why `apply-harmony-config` is `heads-up`, plan-first, and backup-gated. If a future change makes the config structurally restorable (e.g. an automated pre-apply export baked into the apply path), downgrade `reversibility` to `reversible-with-effort` in sync.
