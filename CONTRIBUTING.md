# Contributing

## Development setup

Prerequisites: [Go](https://go.dev/dl/) (version per `go.mod` / `.tool-versions`; `mise
install` pins it) and, optionally, [`golangci-lint`](https://golangci-lint.run/welcome/install/)
and [`pre-commit`](https://pre-commit.com/).

```bash
git clone https://github.com/steverice/terraform-provider-harmony.git
cd terraform-provider-harmony
make build
pre-commit install --hook-type commit-msg --hook-type pre-commit   # optional but recommended
```

To use the locally-built provider from a Terraform config, wire `~/.terraformrc`:

```hcl
provider_installation {
  dev_overrides { "steverice/harmony" = "/Users/smrice/code/terraform-provider-harmony" }
  direct {}
}
```

The real-world config that consumes this provider lives in the `home-harmony` package.

## Commit conventions

Conventional commits + gitmoji. The pre-commit hook validates the format and auto-prepends
the emoji — just write a conventional commit.

| Type        | Emoji | Description                        | Version bump |
|-------------|-------|------------------------------------|--------------|
| `feat:`     | ✨    | New feature                        | minor        |
| `fix:`      | 🐛    | Bug fix                            | patch        |
| `docs:`     | 📝    | Documentation only                 | none         |
| `style:`    | 🎨    | Formatting, no code change         | none         |
| `refactor:` | ♻️    | Code change, no new feature or fix | none         |
| `test:`     | ✅    | Adding or updating tests           | none         |
| `chore:`    | 🧹    | Maintenance, tooling, config       | none         |
| `ci:`       | 💚    | CI/CD changes                      | none         |

Include a scope when it helps: `feat(button_map): support sequences`. Use
`BREAKING CHANGE:` in the body (or `!` after the type) for breaking changes.

## Running checks

```bash
make lint     # gofmt check + go vet + golangci-lint (when installed)
make format   # auto-fix formatting (gofmt -s -w)
make test     # unit tests (no live cloud calls)
make check    # lint + test
```

`make testacc` runs acceptance tests against the **live MyHarmony cloud and a real hub** —
take a MyHarmony export / Concordance backup first; never run it in CI.

## Pull request process

1. Create a branch from `main`.
2. Make your changes with conventional commits.
3. Run `make check` to verify lint and tests pass.
4. Open a PR against `main` — CI validates commit messages, lint, build, and unit tests.

## License

By contributing you agree your contributions are licensed under the project's
[MPL-2.0](LICENSE).
