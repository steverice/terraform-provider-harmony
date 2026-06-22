# Example: how to use the `steverice/harmony` provider.
#
# This is a GENERIC usage example with placeholder IDs. The real-world home-IT config
# that drives an actual hub lives in the `home-harmony` package (~/code/home-harmony,
# terraform/), which consumes this provider by source address.
#
# The provider drives the OWNER'S OWN MyHarmony account via the same authenticated cloud
# path the official app uses (no MITM, no reverse-engineered blob). The cloud compiles
# server-side; the hub pulls the result. See the design spec:
#   ~/code/agent-specs/2026-06-03-harmony-cloud-edit-iac-design.md

terraform {
  required_providers {
    harmony = {
      source = "steverice/harmony" # dev_overrides target; see README
    }
  }
}

variable "harmony_email" { type = string }
variable "harmony_password" {
  type      = string
  sensitive = true
}

# Auth = your own MyHarmony account. Prefer env (HARMONY_EMAIL / HARMONY_PASSWORD)
# or a gitignored *.tfvars sourced from 1Password — never commit credentials.
provider "harmony" {
  email     = var.harmony_email
  password  = var.harmony_password
  remote_id = "REPLACE_WITH_REMOTE_ID" # from data.harmony_config.current
  hub_ip    = "192.168.0.10"           # for local post-sync verification (read-only websocket)
}

# Read current cloud config — use for import and drift inspection.
data "harmony_config" "current" {}

# --- A button remap inside an activity ----------------------------------------
# button maps are pull-modify-save: unlisted buttons are carried through from
# current state, never wiped.
resource "harmony_button_map" "example" {
  activity_id = "00000000" # an activity id from data.harmony_config.current
  surface_id  = data.harmony_config.current.default_surface_id

  button {
    group   = "ColoredButtons"
    name    = "Red"
    device  = "00000001" # a device id from data.harmony_config.current
    command = "Direct"
  }
}

# --- An activity-level edit: rename + reorder + roles -------------------------
resource "harmony_activity" "example" {
  id    = "00000002"
  name  = "Example Activity"
  order = 1

  role {
    type   = "DisplayActivityRole"
    device = "00000003" # display device id
  }
  role {
    type   = "VolumeActivityRole"
    device = "00000001" # AVR device id
  }
}

# --- Compile + push to the hub -------------------------------------------------
# The one non-CRUD step: StartCompile -> SetRemoteSyncRequired -> poll GetSyncStatus.
# Re-runs whenever any config resource changes (replace_triggered_by).
resource "harmony_sync" "hub" {
  remote_id = "REPLACE_WITH_REMOTE_ID"

  lifecycle {
    replace_triggered_by = [
      harmony_button_map.example,
      harmony_activity.example,
    ]
  }
}
