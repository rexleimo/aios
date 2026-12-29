---
title: "Quick Start — Install AIOS Desktop"
description: "Install the AIOS Desktop runtime, detect local coding agents, and authorize client or MCP writes from a reviewed preview."
schema_type: howto
howto_steps:
  - name: "Install AIOS Desktop"
    text: "Run the macOS/Linux shell installer or the Windows PowerShell installer."
  - name: "Open the Desktop Console"
    text: "Run aios and review the Agent executable inventory."
  - name: "Authorize optional integrations"
    text: "Preview and confirm runtime, client, Skills, or MCP writes only when you want them."
  - name: "Verify the project"
    text: "Run aios doctor --native --verbose after the Console setup."
---

# Quick Start

## Quick answer

AIOS is a desktop-first, local-first control plane for coding agents. It adds project memory, workflow routing, multi-agent coordination, and verification around the coding client you already use.

The first-install path is the Desktop Console. The installer installs the AIOS Desktop runtime and detects local Agent executables. Client integration, Skills, Shell runtime, privacy guard, and MCP configuration stay behind a preview and an explicit confirmation.

Follow the [Installation and Authorization Flow](installation.md) for every screen and blocked state.

## What you need

- Node.js 24 LTS and npm
- A project directory for the Console
- A supported coding client when you want client integration

## Install the Desktop runtime

=== "macOS / Linux"

    ~~~bash
    curl -fsSL https://github.com/rexleimo/aios/releases/latest/download/aios-install.sh | bash
    source ~/.zshrc
    aios
    ~~~

    Reload the profile that owns your PATH when you use bash, such as source ~/.bashrc.

=== "Windows PowerShell"

    ~~~powershell
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    irm https://github.com/rexleimo/aios/releases/latest/download/aios-install.ps1 | iex
    . $PROFILE
    aios
    ~~~

The aios command opens the Desktop Console. The installer also runs the local Agent executable detector.

## Complete the first-launch flow

1. Open the Agent client page.
2. Review the detected, not detected, and detection failed states.
3. Open runtime setup when you want Shell runtime or privacy guard.
4. Generate a client or MCP preview when you want an integration.
5. Read the planned files, configuration landing, and client identity.
6. Confirm the preview in the dialog.
7. Select the final install action.

Only installed Agents with a writable configuration landing appear as client or MCP candidates. A leftover configuration file does not create an install candidate.

When no Agent is detected, the Console shows the empty state and keeps write actions unavailable. When detection fails, it pauses client and MCP writes until a successful refresh.

## Optional project initialization

The Desktop Console is the recommended setup surface. Use the CLI when you need a project marker, local ContextDB initialization, or an automation preview.

From the project root, inspect the plan first:

~~~bash
aios init --dry-run
~~~

After reviewing the output, initialize the project:

~~~bash
aios init
aios doctor --native --verbose
~~~

Project initialization creates the local registry at .aios/context-db/index.json and prepares the project memory surface. It does not replace the Console preview and confirmation flow for client, Skills, runtime, privacy guard, or MCP writes.

aios init --all is an automation compatibility path. It can address named clients that are not installed, so use --dry-run first and apply it only when that scope is intentional.

## Verify the installation

Run the diagnostic command after the Console or CLI setup:

~~~bash
aios doctor --native --verbose
ls .aios/context-db/
~~~

Use the actual paths and checks reported by doctor as the source of truth. A configuration file can remain visible for diagnosis while the corresponding Agent stays blocked from writes when its executable is missing or unverified.

## Save and search a project decision

~~~bash
aios memo add "Keep authentication tests strict"
aios memo search "authentication"
aios memo storage status
~~~

Memo records are local project data. ContextDB retrieves relevant project facts when a task needs them.

## Common recovery

~~~bash
aios doctor --native --verbose
aios doctor --native --fix
aios init --dry-run
~~~

Refresh the Console and generate a new preview when the selected client changes, a configuration revision changes, or a preview expires.

## FAQ

### Does AIOS replace Codex, Claude Code, or another client?

No. You continue to launch the underlying client. AIOS adds the local control layer around it.

### Does installation write to every client?

The Desktop installer only installs the AIOS runtime and detects Agent executables. Client and MCP candidates come from the detected inventory, and each write requires a reviewed preview and explicit confirmation.

### Does AIOS upload project memory?

The project registry, memo records, and verification evidence are local files. Client providers and optional services keep their own network and provider boundaries.

### Will every client share the same memory?

Supported clients in the same project can use the same ContextDB registry. Run aios doctor --native --verbose to see which integrations are actually available.

## Where to go next

| Need | Page |
| --- | --- |
| See every installation state and confirmation step | [Installation and Authorization Flow](installation.md) |
| Understand project memory and unified search | [ContextDB](contextdb.md) |
| Choose direct, guarded, or planned work | [Workflow Policy](workflow-policy.md) |
| Run independent work in parallel | [Agent Team](team-ops.md) |
| Run a resumable long task | [Solo Harness](solo-harness.md) |
| Diagnose a failed setup | [Troubleshooting](troubleshooting.md) |
