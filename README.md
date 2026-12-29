# Bitrise CLI

Bitrise CLI is the workflow runner that powers [Bitrise](https://bitrise.io/) builds: it runs inside the build machines and executes the steps defined in `bitrise.yml`. It is also a client for your Bitrise account, so you can work with projects, builds and configs from a terminal, a script or an AI agent.

On your own machine, you can:

- validate your `bitrise.yml` changes before pushing a commit (`bitrise yml validate`)
- run CI workflows (`bitrise local run workflow_name`)
- edit your configs and pipelines visually in the workflow editor on `localhost` (`bitrise :workflow-editor`)

On your Bitrise account, without opening the website, you can:

- start a build and follow it until it finishes (`bitrise build trigger --workflow primary --watch`)
- find out why a build failed (`bitrise build steps`, `bitrise build log`, `bitrise build test-results`)
- download and upload the `bitrise.yml` stored on Bitrise (`bitrise yml get`, `bitrise yml update`)
- call any [Bitrise API](https://docs.bitrise.io/en/bitrise-api/api-reference/bitrise-api) endpoint with your saved token (`bitrise api`)

The [Bitrise CLI overview](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/bitrise-cli-overview) describes the command groups.

## Install

<a href="https://repology.org/project/bitrise/versions">
    <img src="https://repology.org/badge/vertical-allrepos/bitrise.svg" alt="Packaging status" align="right">
</a>

There are multiple ways to install Bitrise CLI:

- Homebrew: `brew install bitrise`
- Nix: available as `bitrise` [in nixpkgs](https://search.nixos.org/packages?channel=unstable&show=bitrise), run `nix-shell -p bitrise` or your preferred configuration method.
- Download a pre-built binary from the [releases](https://github.com/bitrise-io/bitrise/releases) page
- There might be other [community-maintained packages](https://repology.org/project/bitrise/versions)

[Installing and updating the Bitrise CLI](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/installing-and-updating-the-bitrise-cli) covers the details, including `bitrise local setup` and `bitrise update`.

Shell completion for commands and flags: run `bitrise completion bash|zsh|fish|powershell` and follow the instructions in its `--help`. To also complete workflow IDs after `bitrise local run`, see [this blog post](https://blog.bitrise.io/workflow-id-completion).

### Building from source

Install the Go version given in `go.mod`, then run `go install .`

## Getting started

- Sign in with `bitrise auth login`, or set `BITRISE_TOKEN`: [Authenticating with the Bitrise CLI](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/authenticating-with-the-bitrise-cli)
- Set a default workspace and app, or pin them for a repository with `.bitrise-cli.yml`: [Configuring the Bitrise CLI](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/configuring-the-bitrise-cli)
- Run a workflow on your machine: [Running your first local build with the CLI](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/running-your-first-local-build-with-the-cli)

## Documentation

CLI documentation is part of the main [Bitrise docs](https://docs.bitrise.io).

Working with your Bitrise account:

- [Bitrise CLI overview](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/bitrise-cli-overview): selecting the workspace and project, output formats, pagination, errors and exit codes, `bitrise api`
- [Authenticating with the Bitrise CLI](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/authenticating-with-the-bitrise-cli)
- [Configuring the Bitrise CLI](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/configuring-the-bitrise-cli)
- [Adding a new project from a CLI](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/adding-a-new-project-from-a-cli)
- [Managing builds with the Bitrise CLI](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/managing-builds-with-the-bitrise-cli)
- [Working with bitrise.yml via the Bitrise CLI](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/working-with-bitrise-yml-via-the-bitrise-cli)
- [Bitrise RDE CLI](https://docs.bitrise.io/en/bitrise-rde/rde-options/bitrise-rde-cli)
- [Bitrise API reference](https://docs.bitrise.io/en/bitrise-api/api-reference/bitrise-api)

Running workflows locally:

- [Running your first local build with the CLI](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/running-your-first-local-build-with-the-cli)
- [Initializing a Bitrise project locally](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/initializing-a-bitrise-project-locally)
- [Managing secrets locally](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/managing-secrets-locally)
- [Installing and upgrading the offline Workflow Editor](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/installing-and-upgrading-the-offline-workflow-editor)
- [Configuring tool versions](https://docs.bitrise.io/en/bitrise-ci/configure-builds/configuring-build-settings/configuring-tool-versions)
- [Workflows](https://docs.bitrise.io/en/bitrise-ci/workflows-and-pipelines/workflows/workflows-overview)

The [command reference](docs/cli/bitrise.md) lists the commands and their flags. It is generated from the same help text that `bitrise <command> --help` prints.

## Commands

<!-- commands-overview:begin — generated by `make docs`; do not edit by hand -->

### [`app`](docs/cli/bitrise_app.md) — List, inspect, and manage apps.

| Command | Description |
|---|---|
| [`app create`](docs/cli/bitrise_app_create.md) | Register a new app on Bitrise |
| [`app list`](docs/cli/bitrise_app_list.md) | List apps the authenticated user can access |
| [`app quarantined-tests add`](docs/cli/bitrise_app_quarantined-tests_add.md) | Add a test to quarantine |
| [`app quarantined-tests list`](docs/cli/bitrise_app_quarantined-tests_list.md) | List the tests quarantined on an app |
| [`app quarantined-tests remove`](docs/cli/bitrise_app_quarantined-tests_remove.md) | Remove a test from quarantine |
| [`app quarantined-tests update`](docs/cli/bitrise_app_quarantined-tests_update.md) | Change the comment or scope of a quarantined test |
| [`app quarantined-tests view`](docs/cli/bitrise_app_quarantined-tests_view.md) | Show a quarantined test |
| [`app view`](docs/cli/bitrise_app_view.md) | Show details of a single app |

### [`auth`](docs/cli/bitrise_auth.md) — Manage the Bitrise access token

| Command | Description |
|---|---|
| [`auth login`](docs/cli/bitrise_auth_login.md) | Save a Bitrise access token |
| [`auth logout`](docs/cli/bitrise_auth_logout.md) | Remove the saved access token |
| [`auth status`](docs/cli/bitrise_auth_status.md) | Show whether an access token is configured and where it came from |

### [`build`](docs/cli/bitrise_build.md) — Trigger, list, and inspect builds.

| Command | Description |
|---|---|
| [`build abort`](docs/cli/bitrise_build_abort.md) | Abort a running or queued build |
| [`build list`](docs/cli/bitrise_build_list.md) | List builds for an app |
| [`build log`](docs/cli/bitrise_build_log.md) | Print the build log |
| [`build rebuild`](docs/cli/bitrise_build_rebuild.md) | Start a new build with the parameters of a finished build |
| [`build steps`](docs/cli/bitrise_build_steps.md) | List a build's steps with their status and failure or skip reasons |
| [`build test-results`](docs/cli/bitrise_build_test-results.md) | List a build's test suites and test cases with their results |
| [`build trigger`](docs/cli/bitrise_build_trigger.md) | Start a new build |
| [`build view`](docs/cli/bitrise_build_view.md) | Show details of a single build |
| [`build watch`](docs/cli/bitrise_build_watch.md) | Stream logs for a running build |
| [`build yml`](docs/cli/bitrise_build_yml.md) | Print the bitrise.yml a specific build ran with |

### [`config`](docs/cli/bitrise_config.md) — Manage CLI configuration (defaults persisted to a YAML file).

| Command | Description |
|---|---|
| [`config get`](docs/cli/bitrise_config_get.md) | Print the value of a single config key |
| [`config list`](docs/cli/bitrise_config_list.md) | List the values currently saved in the global config file |
| [`config path`](docs/cli/bitrise_config_path.md) | Print the absolute path of the global config file |
| [`config set`](docs/cli/bitrise_config_set.md) | Set a config key and save the global config file |
| [`config unset`](docs/cli/bitrise_config_unset.md) | Remove a config key and save the global config file |

### [`local`](docs/cli/bitrise_local.md) — Run and manage Bitrise workflows on the local host.

| Command | Description |
|---|---|
| [`local init`](docs/cli/bitrise_local_init.md) | Init bitrise config. |
| [`local run`](docs/cli/bitrise_local_run.md) | Runs a specified Workflow. |
| [`local setup`](docs/cli/bitrise_local_setup.md) | Setup the current host. Install every required tool to run Workflows. |
| [`local tools catalog`](docs/cli/bitrise_local_tools_catalog.md) | List officially supported tools |
| [`local tools info`](docs/cli/bitrise_local_tools_info.md) | Show information about installed or active tools. |
| [`local tools install`](docs/cli/bitrise_local_tools_install.md) | Install a specific tool version |
| [`local tools latest`](docs/cli/bitrise_local_tools_latest.md) | Query the latest version of a tool |
| [`local tools setup`](docs/cli/bitrise_local_tools_setup.md) | Install tools from version files or bitrise.yml |
| [`local tools versions`](docs/cli/bitrise_local_tools_versions.md) | List available versions for a supported tool |
| [`local workflows`](docs/cli/bitrise_local_workflows.md) | List of available workflows in config. |

### [`plugin`](docs/cli/bitrise_plugin.md) — Plugin handling.

| Command | Description |
|---|---|
| [`plugin delete`](docs/cli/bitrise_plugin_delete.md) | Delete bitrise plugin. |
| [`plugin info`](docs/cli/bitrise_plugin_info.md) | Installed bitrise plugin's info |
| [`plugin install`](docs/cli/bitrise_plugin_install.md) | Install bitrise plugin. |
| [`plugin list`](docs/cli/bitrise_plugin_list.md) | List installed bitrise plugins. |
| [`plugin update`](docs/cli/bitrise_plugin_update.md) | Update bitrise plugin. If <plugin_name> not specified, every plugin will be updated. |

### [`rde`](docs/cli/bitrise_rde.md) — Manage Bitrise Remote Dev Environments (sessions, templates, …)

| Command | Description |
|---|---|
| [`rde claude`](docs/cli/bitrise_rde_claude.md) | Create an RDE session and attach to Claude Code |
| [`rde machine-type list`](docs/cli/bitrise_rde_machine-type_list.md) | List machine types compatible with a given stack |
| [`rde saved-input create`](docs/cli/bitrise_rde_saved-input_create.md) | Create a new saved input |
| [`rde saved-input delete`](docs/cli/bitrise_rde_saved-input_delete.md) | Delete a saved input |
| [`rde saved-input list`](docs/cli/bitrise_rde_saved-input_list.md) | List saved inputs for the authenticated user |
| [`rde saved-input update`](docs/cli/bitrise_rde_saved-input_update.md) | Update a saved input's value and/or secret flag |
| [`rde saved-input view`](docs/cli/bitrise_rde_saved-input_view.md) | Show details of a single saved input |
| [`rde session create`](docs/cli/bitrise_rde_session_create.md) | Create a new RDE session |
| [`rde session delete`](docs/cli/bitrise_rde_session_delete.md) | Permanently delete a session in any state (running sessions are stopped and discarded) |
| [`rde session delete-terminated`](docs/cli/bitrise_rde_session_delete-terminated.md) | Permanently delete every terminated session in the workspace |
| [`rde session diff`](docs/cli/bitrise_rde_session_diff.md) | Compare a session's template snapshot with the current template |
| [`rde session download`](docs/cli/bitrise_rde_session_download.md) | Download a file or directory from a session |
| [`rde session exec`](docs/cli/bitrise_rde_session_exec.md) | Run a command on a session over SSH |
| [`rde session list`](docs/cli/bitrise_rde_session_list.md) | List RDE sessions in the workspace |
| [`rde session logs`](docs/cli/bitrise_rde_session_logs.md) | Print a session's warmup or startup logs |
| [`rde session notifications`](docs/cli/bitrise_rde_session_notifications.md) | List notifications emitted by a session |
| [`rde session open-vnc`](docs/cli/bitrise_rde_session_open-vnc.md) | Open a session's VNC endpoint in the OS-default viewer |
| [`rde session restore`](docs/cli/bitrise_rde_session_restore.md) | Restore a terminated session (re-provisions its VM from the persistent disk) |
| [`rde session terminate`](docs/cli/bitrise_rde_session_terminate.md) | Terminate a running session but keep it for a later restore |
| [`rde session update`](docs/cli/bitrise_rde_session_update.md) | Update a session's name, description, auto-terminate duration, or labels |
| [`rde session upload`](docs/cli/bitrise_rde_session_upload.md) | Upload a local file or directory into a session |
| [`rde session view`](docs/cli/bitrise_rde_session_view.md) | Show details of a single session |
| [`rde session vnc`](docs/cli/bitrise_rde_session_vnc.md) | Print VNC connection details, or forward the endpoint to a local port |
| [`rde stack list`](docs/cli/bitrise_rde_stack_list.md) | List machine stacks |
| [`rde template create`](docs/cli/bitrise_rde_template_create.md) | Create a new RDE template from a JSON spec file |
| [`rde template delete`](docs/cli/bitrise_rde_template_delete.md) | Delete an RDE template |
| [`rde template list`](docs/cli/bitrise_rde_template_list.md) | List RDE templates in the workspace |
| [`rde template update`](docs/cli/bitrise_rde_template_update.md) | Update an existing RDE template from a JSON spec file |
| [`rde template view`](docs/cli/bitrise_rde_template_view.md) | Show details of a single template |
| [`rde usage`](docs/cli/bitrise_rde_usage.md) | Show the workspace's active session and resource usage |

### [`stack`](docs/cli/bitrise_stack.md) — Manage build stacks.

| Command | Description |
|---|---|
| [`stack list`](docs/cli/bitrise_stack_list.md) | List available stacks and their machine configurations |

### [`step`](docs/cli/bitrise_step.md) — Manage steps.

| Command | Description |
|---|---|
| [`step inputs`](docs/cli/bitrise_step_inputs.md) | List inputs of a step version |
| [`step list-cached`](docs/cli/bitrise_step_list-cached.md) | List all the cached steps |
| [`step preload`](docs/cli/bitrise_step_preload.md) | Makes sure that Bitrise CLI can be used in offline mode by preloading Bitrise maintaned Steps. |
| [`step search`](docs/cli/bitrise_step_search.md) | Find steps by name, description, or tags |
| [`step share audit`](docs/cli/bitrise_step_share_audit.md) | Validates the step collection. |
| [`step share create`](docs/cli/bitrise_step_share_create.md) | Create your change - add it to your own copy of the collection. |
| [`step share finish`](docs/cli/bitrise_step_share_finish.md) | Finish up. |
| [`step share start`](docs/cli/bitrise_step_share_start.md) | Preparations for publishing. |

### [`user`](docs/cli/bitrise_user.md) — Create and manage your Bitrise account.

| Command | Description |
|---|---|
| [`user create`](docs/cli/bitrise_user_create.md) | Create a new Bitrise account |
| [`user me`](docs/cli/bitrise_user_me.md) | Show the currently authenticated user |

### [`workspace`](docs/cli/bitrise_workspace.md) — List and inspect workspaces.

| Command | Description |
|---|---|
| [`workspace list`](docs/cli/bitrise_workspace_list.md) | List workspaces the authenticated user belongs to |
| [`workspace view`](docs/cli/bitrise_workspace_view.md) | Show details of a single workspace |

### [`yml`](docs/cli/bitrise_yml.md) — Work with bitrise.yml files.

| Command | Description |
|---|---|
| [`yml get`](docs/cli/bitrise_yml_get.md) | Print the bitrise.yml stored on Bitrise |
| [`yml merge`](docs/cli/bitrise_yml_merge.md) | Resolves includes in a modular bitrise.yml and merges included config modules into a single bitrise.yml file. |
| [`yml update`](docs/cli/bitrise_yml_update.md) | Upload a new bitrise.yml to Bitrise |
| [`yml validate`](docs/cli/bitrise_yml_validate.md) | Validates a specified bitrise config. |

### Other commands

| Command | Description |
|---|---|
| [`api`](docs/cli/bitrise_api.md) | Make an authenticated request to the Bitrise API |
| [`envman`](docs/cli/bitrise_envman.md) | Runs an envman command. |
| [`update`](docs/cli/bitrise_update.md) | Updates the Bitrise CLI. |
| [`version`](docs/cli/bitrise_version.md) | Prints the version |

<!-- commands-overview:end -->

## Scripting

Commands that print data accept `--format raw|json|yml`, and most of them take their default from `BITRISE_OUTPUT` or the `output` config key. `local workflows` and `plugin list/info` ignore that default and only print JSON with an explicit `--format json`. `bitrise api` prints the response body as it is and has no `--format` flag.

```bash
bitrise build view <build-id> --app <app-id> --format json | jq -r '.status'
```

A failing command exits with a non-zero code. Most commands print the error to standard error, starting with `Error:`, and nothing to standard output. A few also report the failure on standard output: `yml validate` and `local workflows` print their errors in the requested format, and `bitrise api` prints the API's error response before exiting with code 1. The [overview](https://docs.bitrise.io/en/bitrise-ci/bitrise-cli/bitrise-cli-overview) describes output formats, pagination and exit codes in detail.

## Agents

Advice for AI coding agents and other non-interactive callers:

- Give every input explicitly, through flags, environment variables or piped standard input, because a command run in a terminal can still prompt. Pass `--ci` to signal that no one is there to answer, and `--no-color` (or set `NO_COLOR=1`) to keep ANSI escape codes out of the CLI's own output. Build logs keep the colors the steps printed, and `local run` output stays colored. Commands that ask for confirmation, such as `app quarantined-tests remove` and `rde session delete-terminated`, need `--yes` under `--ci`.
- Authenticate without a browser: set `BITRISE_TOKEN`, or pipe a token into `bitrise auth login --with-token`. Set `BITRISE_APP_ID` and `BITRISE_WORKSPACE_ID`, or commit a `.bitrise-cli.yml`, so commands don't need `--app` and `--workspace` every time.
- Set `BITRISE_OUTPUT=json` once, or pass `--format json` per command, and pick fields with `jq`. `-q` drops most non-error diagnostics, but `build trigger --wait/--watch` and `build watch` still write progress and logs to standard error.
- Build logs and test reports are large, so let the CLI filter them before they reach the context window:
  - `bitrise build steps <build-id> --status failed` shows which steps broke a build.
  - `bitrise build log <build-id> --step-status failed --tail 200` prints only the end of the failed steps' logs. `--step-id` and `--step-uuid` (the `id` field of `build steps --format json`) narrow it further.
  - `bitrise build test-results <build-id> --status failed,error --flat --limit 50` lists only the failing test cases. `--name`, `--suite` and `--flaky` filter more.
  - `bitrise build list --status failed --branch main --limit 10` finds recent failures. Page with `--cursor` and the `next_cursor` field, and use `--all` only when you need every page.
- `bitrise build trigger --wait` blocks until the build finishes and exits with code 1 if it fails. `--watch` and `bitrise build watch` stream the full log. After `--wait`, run `bitrise build log <build-id> --wait --step-status failed`: step logs are only available once the log is archived, a little after the build finishes, and `--wait` waits up to a minute for that.
- `bitrise api` reaches endpoints that have no command, and `--all` merges every page of a list.
- `bitrise <command> --help` and the [command reference](docs/cli/bitrise.md) match the installed version.

## Share your Step

Start with [Developing a new Step](https://docs.bitrise.io/en/bitrise-ci/workflows-and-pipelines/developing-your-own-bitrise-step/developing-a-new-step). To publish your Step to the Bitrise StepLib, run `bitrise step share`, which walks you through the whole flow, or read [Sharing Steps with all Bitrise users](https://docs.bitrise.io/en/bitrise-ci/workflows-and-pipelines/developing-your-own-bitrise-step/sharing-steps-with-all-bitrise-users).
