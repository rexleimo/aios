---
title: "AIOS Installation and Authorization Flow"
description: "Install the AIOS Desktop runtime, review detected coding agents, and explicitly authorize client and MCP writes."
---

# AIOS Installation and Authorization Flow

The release installer installs the AIOS Desktop runtime and checks for coding-agent executables on the local machine. It does not inject client context, Skills, MCP configuration, Shell runtime, or privacy guard automatically.

## Before you start

- Node.js 24 LTS and npm
- A supported coding client when you want to connect one
- A project directory for the AIOS Console

## 1. Install the Desktop runtime

### macOS and Linux

```bash
curl -fsSL https://github.com/rexleimo/aios/releases/latest/download/aios-install.sh | bash
source ~/.zshrc  # or the profile that owns your PATH
```

### Windows PowerShell

```powershell
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
irm https://github.com/rexleimo/aios/releases/latest/download/aios-install.ps1 | iex
. $PROFILE
```

The installer builds the Desktop GUI and runs the local Agent executable detector. It leaves Shell runtime and privacy guard uninstalled until you approve their preview in the Console.

After installation, open the Desktop Console with `aios` or `aios bot`.

## 2. Read the detected Agent list

Open the **Agent client** section. AIOS uses one executable inventory for client management and MCP candidate selection.

| State in the Console | Meaning | Available actions |
| --- | --- | --- |
| **Installed** | The Agent executable was found and its installation evidence was read successfully. | The Agent can be selected for client integration and MCP installation. |
| **Program not detected** | No executable was found in the allowed absolute `PATH` entries. | The row can be inspected, but it cannot be selected for a write. |
| **Detection failed** | The executable or its evidence could not be verified. | The row is blocked until the next successful detection. |

Rows without an installed executable can be shown from **Show the rest** for diagnosis. A stale configuration file does not turn a missing Agent into an install candidate.

When no Agent is detected, the Console shows **No usable Agent detected on this machine**. When inventory cannot be read, it shows **Agent detection failed, client write entry paused**. Both states disable write entry points.

## 3. Authorize AIOS runtime components

The **AIOS runtime setup** panel contains the Shell runtime and privacy guard controls.

1. Select **Preview runtime setup**.
2. Review the read-only preview and the user directories it will touch.
3. Confirm the preview in the dialog.
4. Select **Confirm and install**.

The write is limited to the Shell runtime and privacy guard files described in the preview. This step does not inject client context, Skills, or MCP configuration.

If the preview expires or the runtime state changes, the apply button is disabled and a fresh preview is required.

## 4. Authorize a client integration

For a detected Agent row, open its details and choose the integration action. The Console shows the detected executable, source, version, and configuration landing points.

Client integration follows this sequence:

1. Select **Preview AIOS integration**.
2. Review the planned context, Skills, and client enhancement entries.
3. Confirm the preview in the dialog.
4. Select **Confirm and install**.

Client integration is available only for an Agent in the **Installed** state. The server checks the selected client again before writing and rejects a changed or stale installation.

For a client update, use **Preview client update**, review the executable fingerprint and supported update command, then select **Confirm client update**. A changed executable, installer source, version probe, or preview revision requires a new preview.

## 5. Authorize an MCP installation

Open **MCP** under Resources and select **Add MCP service**.

The wizard has three screens.

### Select target

Only detected Agents with a writable configuration landing are listed. Choose the exact client and scope. A client with a stale configuration landing is not added to this list.

### Service configuration

Enter the service name, command, arguments, and any non-secret environment values. Preset services show their description and cost notice. Do not enter credentials into the form.

### Preview (real dry-run)

Select **Run a real dry-run preview** and inspect the target file, ownership state, planned entry, and backup or recovery information.

The preview does not write a file. To continue, select **I confirm that AIOS may write this MCP service to the selected client config file**, then select **Confirm installation**.

The server rechecks all of the following before the write.

- The selected client is still detected as installed
- The preview ID is still fresh
- The request matches the previewed client, scope, name, and entry
- The MCP configuration and ownership revision are unchanged
- The operation is not an adopt, force, or restore bypass

If any check fails, the old approval is consumed and the wizard asks for a fresh preview and confirmation.

## 6. Understand blocked states

| Message or condition | What it means | What to do |
| --- | --- | --- |
| **No usable Agent detected on this machine** | No supported Agent executable was found. | Install a supported client, refresh the Console, and check its executable is on `PATH`. |
| **Agent detection failed** | Detection returned an unknown result. | Fix the executable or permission problem, then refresh. Do not rely on a configuration file as proof of installation. |
| **The selected client executable was not detected** | MCP add was requested for a missing client. | Select a detected Agent and run a new preview. |
| **Client detection failed, MCP config write is temporarily disabled** | The server could not verify the client during the request. | Refresh the Console and create a new preview. |
| **Preview expired** | The approval window ended or the request changed. | Return to the preview step and generate a new dry-run. |
| **Configuration changed** | The target configuration or ownership ledger changed after preview. | Inspect the current configuration and generate a new preview. |

Failed or uncertain writes refresh the inventory and do not reuse the old confirmation.

## 7. Verify the result

After an approved write:

1. Refresh the relevant Console section.
2. Check the client configuration landing or MCP service row.
3. Reload the coding client when it requires a configuration reload.
4. Run `aios doctor --native --verbose` if the runtime or client state needs a CLI-level report.

The Console reports configuration evidence separately from executable detection. A configuration file can remain visible for diagnosis while the client stays blocked from write actions.

## Permission summary

| Operation | Automatic during release install | Requires preview | Requires explicit confirmation |
| --- | ---: | ---: | ---: |
| Install AIOS Desktop runtime | Yes | No | No |
| Detect local Agent executables | Yes | No | No |
| Install Shell runtime | No | Yes | Yes |
| Install privacy guard | No | Yes | Yes |
| Inject client context or Skills | No | Yes | Yes |
| Write MCP configuration | No | Yes | Yes |
| Update a detected client | No | Yes | Yes |
