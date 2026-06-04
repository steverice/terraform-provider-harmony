# Example: declaratively manage the "Dover Den" Harmony Hub config.
#
# This drives the OWNER'S OWN MyHarmony account via the same authenticated cloud
# path the official app uses (no MITM, no reverse-engineered blob). The cloud
# compiles server-side; the hub pulls the result. See the design spec:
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
  hub_ip    = "192.168.1.8"            # for local post-sync verification (read-only websocket)
}

# Read current cloud config — use for import and drift inspection.
data "harmony_config" "current" {}

# --- A button remap inside "Watch TV/Movies" (activity 50937027) ---------------
# Point the red colored-button at the Denon AVR's "Direct" command.
# button maps are pull-modify-save: unlisted buttons are carried through from
# current state, never wiped.
resource "harmony_button_map" "watch_tv" {
  activity_id = "50937027" # Watch TV/Movies
  surface_id  = data.harmony_config.current.default_surface_id

  button {
    group   = "ColoredButtons"
    name    = "Red"
    device  = "81085017" # Denon AVR-X2800H
    command = "Direct"
  }
}

# --- An activity-level edit: rename + reorder ----------------------------------
resource "harmony_activity" "aux" {
  id    = "52628470"
  name  = "Apple TV" # rename from "AUX"
  order = 3

  role {
    type   = "DisplayActivityRole"
    device = "66589656" # LG OLED
  }
  role {
    type   = "VolumeActivityRole"
    device = "81085017" # Denon AVR
  }
}

# --- Compile + push to the hub -------------------------------------------------
# The one non-CRUD step: StartCompile -> SetRemoteSyncRequired -> poll GetSyncStatus.
# Re-runs whenever any config resource changes (replace_triggered_by).
resource "harmony_sync" "hub" {
  remote_id = "REPLACE_WITH_REMOTE_ID"

  lifecycle {
    replace_triggered_by = [
      harmony_button_map.watch_tv,
      harmony_activity.aux,
    ]
  }
}
