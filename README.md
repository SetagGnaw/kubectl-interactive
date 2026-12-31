# kubectl interactive

[![Checks](https://github.com/SetagGnaw/kubectl-interactive/actions/workflows/checks.yml/badge.svg)](https://github.com/SetagGnaw/kubectl-interactive/actions/workflows/checks.yml)
[![Release](https://img.shields.io/github/v/release/SetagGnaw/kubectl-interactive)](https://github.com/SetagGnaw/kubectl-interactive/releases/latest)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

**`kubectl wizard`** guides you through creating resources. **`kubectl pick`**
finds existing resources by name, namespace or label and runs an action on
your selection. Install either plugin or both.

```sh
kubectl wizard create deployment --dry-run > web.yaml
kubectl pick logs -A --tail=50
kubectl pick export deployments -A --neat -f deployments.yaml
```

Both plugins use your existing `kubectl` and kubeconfig. The fuzzy finder
runs in the terminal. You can redirect command output without capturing
the menus or prompts.

## Install with Krew

You need [kubectl](https://kubernetes.io/docs/tasks/tools/) and
[Krew](https://krew.sigs.k8s.io/docs/user-guide/setup/install/).
Release archives support macOS and Linux on amd64 and arm64.

Add this repository as a custom index once, then install the plugins.

```sh
kubectl krew index add interactive \
  https://github.com/SetagGnaw/kubectl-interactive.git
kubectl krew install interactive/wizard interactive/pick
kubectl wizard --version
kubectl pick --version
```

Only the `--neat` export option needs the separate
[kubectl-neat](https://github.com/itaysk/kubectl-neat) plugin.
Install it with `kubectl krew install neat`.

To get new releases, run `kubectl krew update` followed by
`kubectl krew upgrade`. You can also [build from source](CONTRIBUTING.md#local-setup).

## Tab completion

Press **Tab** after `kubectl wizard create ` to choose a resource type, or
after `kubectl pick logs --` to see flags. With Zsh and `fzf-tab`, press
**Tab** first, then type a fuzzy query like `dpl` to find `deployment`.
Press **Enter** to insert the match into the command line.

Enable kubectl completion in your shell if you haven't already. In Zsh,
run `source <(kubectl completion zsh)` after `compinit`. In Bash, load
`bash-completion` first and run `source <(kubectl completion bash)`.

**Source builds** include both completion helpers. Run these commands
from the checkout to try them in the current shell.

```sh
make build
export PATH="$PWD/bin:$PATH"
```

**Krew** links one binary per plugin. If the plugin's `--help` mentions
Tab completion, add a second link once for each installed plugin.
Version `v0.1.0` requires the source build above for completion.

```sh
krew_bin="${KREW_ROOT:-$HOME/.krew}/bin"
ln -s kubectl-wizard "$krew_bin/kubectl_complete-wizard"
ln -s kubectl-pick "$krew_bin/kubectl_complete-pick"
```

Commands, flags and Wizard kinds work offline. Contexts come from your
kubeconfig. Namespace, resource type and container suggestions can query
the cluster. If a lookup fails or times out, you can still type the value.

## Using the menus

Run `kubectl wizard` or `kubectl pick` to choose an action. You can also
start directly with a command below.

| Key | Action |
| --- | --- |
| Type | Filter the list |
| ↑ / ↓ | Move through matches |
| Tab | Fill the filter with the highlighted name in a single-select list |
| Tab / Shift-Tab | Mark or unmark a row in a multi-select list and move forward or back |
| Ctrl-U | Clear the filter and keep marked rows |
| Enter | Accept the marked rows, or the highlighted row if none are marked |
| Esc / Ctrl-C | Cancel the selection |

Use `-n NAME` for a namespace, or `-A` with Pick for all namespaces.
Put `--context` and `--kubeconfig` after the plugin name. Without these
flags the plugins use your current context and namespace.

## Wizard

Start with a dry run to see how your answers translate to YAML.

```sh
kubectl wizard create deployment --dry-run -n demo
```

For example, enter `web`, `nginx:alpine` and `2` to generate a Deployment
with two replicas. If Docker is running, the image picker offers local images
and an option to type another reference.

| Command | What it does |
| --- | --- |
| `kubectl wizard create` | Pick a resource type and fill in its required fields |
| `kubectl wizard create service clusterip` | Set ports and optional custom selectors |
| `kubectl wizard create quota` | Mark resource limits and set their values |
| `kubectl wizard run` | Configure an image, restart policy, labels and command for a pod |
| `kubectl wizard run -it` | Wait for the new pod to become ready and open a shell |
| `kubectl wizard expose deployment` | Pick a Deployment and expose it as a Service |

The create menu also supports ConfigMaps, Secrets, Jobs, CronJobs, namespaces
and service accounts. Run `kubectl wizard create --help` for the full list.

Wizard previews the command and asks before creating anything. Add
`--dry-run` to print YAML without writing to the cluster. Some commands
still contact the API server for discovery or to read an existing resource.

## Pick

| Command | What it does |
| --- | --- |
| `kubectl pick get` | Discover resource types, pick an object and print YAML |
| `kubectl pick describe nodes` | Inspect a cluster-scoped object |
| `kubectl pick logs -A` | Pick a pod and container, then follow logs |
| `kubectl pick exec -n demo` | Open Bash or fall back to sh |
| `kubectl pick exec -- printenv HOME` | Run a specific command in the selected container |
| `kubectl pick debug` | Choose an image for an ephemeral debug container |
| `kubectl pick can-i` | Check a permission, optionally as another identity |
| `kubectl pick configmap` | View a ConfigMap as YAML |
| `kubectl pick secret` | Confirm before printing decoded Secret values |
| `kubectl pick label pods` | Add, change or remove a label |
| `kubectl pick delete jobs` | Mark Jobs and review the deletion commands |
| `kubectl pick export deployments -A` | Combine selected Deployments into one YAML stream |

Export writes to stdout by default. `-f PATH` creates a new private file
and refuses to overwrite an existing one. `--neat` cleans each document
before combining them.

### Before running a command

- Review the target context and namespace. Create, label, debug and delete
  require an explicit yes. A batch deletion can partially succeed.
- `exec` runs immediately after selection. It can change the container.
- Treat Secret YAML, decoded values and exported manifests as sensitive.
  Use only non-sensitive values in pod environment and command prompts.
  They can appear in process arguments or output.

## Contribute

See [Contributing](CONTRIBUTING.md) for a headless development workflow,
the [code of conduct](CODE_OF_CONDUCT.md) for community expectations and
[Security](SECURITY.md) for private reporting.

Licensed under [Apache-2.0](LICENSE).
