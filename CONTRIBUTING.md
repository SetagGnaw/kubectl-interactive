# Contributing

You can start by improving a command example, adding a missing test or
[reporting a bug](https://github.com/SetagGnaw/kubectl-interactive/issues/new/choose).
For a new workflow, share the kubectl commands and prompts you have in mind
so others can try the idea before you implement it.

See the [code of conduct](CODE_OF_CONDUCT.md) and report vulnerabilities
[privately](SECURITY.md).

## Local setup

You need [Go](https://go.dev/dl/) 1.26 or newer, Git and Make. On macOS
or Linux, fork the repository and clone your fork.

```sh
git clone https://github.com/YOUR-USERNAME/kubectl-interactive.git
cd kubectl-interactive
git switch -c improve-picker
go mod download
make check
```

The checks use a simulated terminal and a fake kubectl runner. They need
no cluster, kubeconfig, Docker daemon, cloud account or access tokens.
The race detector requires a C compiler. You can use `make test` for a
quick check without it.

| Command | Purpose |
| --- | --- |
| `make build` | Build both plugins into `bin/` |
| `make test` | Run the unit tests |
| `make race` | Run the tests with Go's race detector |
| `make lint` | Check module files, formatting and `go vet` |
| `make check` | Run lint, race tests, builds and help checks |

Try your local binaries without replacing installed plugins. These
commands use the checkout's binaries for one invocation at a time.

```sh
PATH="$PWD/bin:$PATH" kubectl wizard --help
PATH="$PWD/bin:$PATH" kubectl pick --help
```

For a manual test, point kubectl at a disposable local cluster and start
with `--dry-run`. Some dry runs still query the API server.

## How the code fits together

- [cmd](cmd/) has the two entry points. Each binary registers its own commands.
- [command.go](internal/cli/command.go) handles the menu, shared flags,
  context selection and kubectl execution.
- [chooser.go](internal/cli/chooser.go) handles filtering and keyboard input.
  [resources.go](internal/cli/resources.go) keeps the selected name and
  namespace together.
- [wizard.go](internal/cli/wizard.go) builds creation commands.
  [pick.go](internal/cli/pick.go) registers actions on existing resources.

## Change a command

1. Add or update a Cobra subcommand. The root menu uses its name and short
   description automatically.
2. Route prompts and kubectl calls through the [UI and Runner interfaces](internal/cli/shared.go).
   Pass each argument separately. Send diagnostics to stderr and the
   requested data to stdout.
3. Show the exact target and require a positive confirmation before writing.
   Keep secret values out of previews, errors and process arguments.
4. Test success, cancellation and failure. Use [the existing Pick tests](internal/cli/pick_test.go)
   or [Wizard tests](internal/cli/wizard_test.go) as a starting point.
   Use fake names and values in examples.
5. Run `gofmt -w cmd internal` and `make check`. Update the help text
   and [README](README.md) when behavior changes.

## Submit a pull request

Push your branch to your fork and open a pull request against `main`.
Explain what changed, why it helps and how you tested it. GitHub runs
checks on macOS and Linux. Maintainers handle [releases](docs/releasing.md).

Contributions are licensed under [Apache-2.0](LICENSE).
