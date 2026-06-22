# home-harmony task runner.
# Standard home-IT task interface, layered over the Go GNUmakefile.

# Default: list recipes
default:
    @just --list

# One-time prep on a fresh dev machine
setup:
    #!/usr/bin/env bash
    set -euo pipefail
    echo "Installing tools via mise..."
    mise install
    echo "Building provider..."
    make build
    echo "Setup complete. Point ~/.terraformrc dev_overrides at this dir (see README)."

# Idempotent health check: build + vet + unit tests (no live cloud calls)
verify:
    #!/usr/bin/env bash
    set -euo pipefail
    make build
    make vet
    make test

# Build the provider binary
build:
    make build

# Refresh tool + Go module versions
update-deps:
    #!/usr/bin/env bash
    set -euo pipefail
    mise upgrade
    make tidy
