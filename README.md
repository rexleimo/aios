# AIOS

[![Release](https://img.shields.io/github/v/release/rexleimo/aios?display_name=tag&sort=semver)](https://github.com/rexleimo/aios/releases)
[![AIOS documentation and guides on cli.rexai.top](https://img.shields.io/badge/docs-cli.rexai.top-0ea5e9)](https://cli.rexai.top)
[![RexAI content hub for AI agent essays on rexai.top](https://img.shields.io/badge/articles-rexai.top-ff6b6b)](https://rexai.top)
[![AIOS local-first agent control plane architecture on cli.rexai.top](https://img.shields.io/badge/local--first-agent_control_plane-7c3aed)](https://cli.rexai.top/architecture/)
[![License](https://img.shields.io/github/license/rexleimo/aios)](https://github.com/rexleimo/aios)
[![Node](https://img.shields.io/badge/node-24%20LTS-339933)](https://nodejs.org)

> **AIOS is a desktop-first, local-first control plane for coding agents.**
> It gives the coding client you already use project memory, workflow routing, multi-agent coordination, and verification evidence.

**Official properties of this project:** the documentation site is [cli.rexai.top](https://cli.rexai.top), the per-version release blog is [cli.rexai.top/blog](https://cli.rexai.top/blog/), and the author's Chinese AI-agent essays are on [rexai.top](https://rexai.top). This GitHub repository is the source of both.

AIOS works with Codex CLI, Claude Code, Gemini CLI, OpenCode, Hermes, Grok Build, WorkBuddy, Pi, ZCode, and Qoder. It keeps the underlying client and model provider in place, then adds a local control layer around the project.

[What is AIOS?](#what-is-aios) · [Install the Desktop Console](#install-the-desktop-console) · [See the authorization flow](docs-site/installation.md) · [AIOS Docs](https://cli.rexai.top) · [中文 README](README-zh.md)

![AIOS architecture overview](docs-site/assets/visual-architecture-overview.svg)

## What is AIOS?

AIOS helps a coding agent carry a complex project across sessions and deliver a checked result.

| When you need to | AIOS provides |
| --- | --- |
| Continue work from an earlier session | ContextDB stores project decisions, constraints, and progress locally. |
| Choose a safe way to handle a request | Workflow Policy routes work through direct, guarded, or planned execution. |
| Split independent work | Agent Team and Solo Harness coordinate parallel or resumable tasks. |
| Know whether a change is ready | Verification gates collect commands, exit codes, hashes, and test evidence. |
| Keep control of configuration writes | Desktop Console shows a preview and requires confirmation before client, Skills, runtime, or MCP writes. |

AIOS keeps its project memory, local receipts, and verification evidence on the machine. Requests sent to a model provider still follow the network and privacy rules of the selected coding client.

## Install the Desktop Console

The release installer installs the AIOS Desktop runtime and detects local Agent executables. It does not inject client context, Skills, MCP configuration, Shell runtime, or privacy guard automatically.

### macOS and Linux

~~~bash
curl -fsSL https://github.com/rexleimo/aios/releases/latest/download/aios-install.sh | bash
source ~/.zshrc
aios
~~~

### Windows PowerShell

~~~powershell
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
irm https://github.com/rexleimo/aios/releases/latest/download/aios-install.ps1 | iex
. $PROFILE
aios
~~~

The aios command opens the Desktop Console. Read the [installation and authorization guide](docs-site/installation.md) for the complete flow.

## What happens after installation?

1. AIOS detects the Agent executables available on the machine.
2. The Agent page shows installed, not detected, and detection failed states.
3. Client management and MCP use the same detection result.
4. Only installed Agents with a writable configuration landing become candidates.
5. You preview the planned files and content before every write.
6. You confirm the operation in the Console.
7. The server rechecks the preview ID, client identity, and configuration revision before writing.

If no Agent is detected, the Console shows the empty state and keeps write actions unavailable. A leftover configuration file cannot turn a missing Agent into an install candidate.

## What AIOS adds to your workflow

### Project memory with ContextDB

ContextDB is a local, pull-based project memory store. The agent retrieves relevant decisions and constraints when a task needs them instead of receiving an entire conversation history every time.

~~~bash
aios memo add "Keep authentication tests strict"
aios memo search "authentication"
~~~

### Adaptive workflow routing

AIOS classifies the declared task route and applies the matching control surface.

- direct handles a simple answer or inspection.
- guarded handles a small reversible edit with focused checks.
- planned handles multi-step work with an explicit work item and evidence.
- noop records a request that requires no action.

### Teams and resumable work

~~~bash
aios work "Review the auth module and update its tests"
aios team 3:codex "Review the auth module and update its tests"
aios harness run --objective "Finish the release handoff" --worktree
~~~

Independent work can run in parallel. Coupled changes stay ordered. Interrupted objectives keep checkpoints for the next run.

### Verification before delivery

AIOS records the commands, exit codes, hashes, and test output used to verify a change. aios doctor --native --verbose reports what the local installation detected, synchronized, or blocked.

## Token intelligence

AIOS uses local community tools for output and prompt compression.

- [RTK](https://github.com/rtk-ai/rtk) filters command output in-process.
- [Caveman](https://github.com/JuliusBrussee/caveman) provides prompt compression guidance.
- Headroom provides explicit compress-and-retrieve controls for supported clients.

The tools run locally. Install or connect them only after reviewing the preview and confirming the requested scope.

## Supported clients

AIOS currently recognizes these coding clients:

codex · claude · gemini · opencode · hermes · grok · workbuddy · pi · zcode · qoder

Support depth varies by client. Run aios doctor --native --verbose to inspect the capabilities detected on the current machine.

## CLI quick reference

Use the Desktop Console for first-time setup and configuration writes.

~~~bash
# Inspect detected clients and local runtime state
aios doctor --native --verbose

# Preview project initialization before applying it
aios init --dry-run

# Initialize a project after reviewing the dry run
aios init

# Search local project memory
aios memo search "release handoff"

# Preview adaptive routing without creating a live plan
aios plan auto-gate --task "Refactor the auth module" --dry-run --json
~~~

aios init --all is an automation compatibility path. It can address every named client, including clients that are not installed, so use --dry-run first and apply it only when that scope is intentional.

## Where to go next

| If you want | Start here |
| --- | --- |
| Install Desktop and authorize writes | [Installation and Authorization Flow](docs-site/installation.md) |
| Understand the product in one page | [AIOS Docs](https://cli.rexai.top) |
| Learn why agents forget project context | [Why Agents Forget Context](https://cli.rexai.top/why-agents-forget-context/) |
| Run work overnight or resume it later | [Overnight Agent Runs](https://cli.rexai.top/overnight-agent-runs/) |
| Compare supported coding clients | [Claude Code vs Codex vs Gemini](https://cli.rexai.top/claude-code-vs-codex-vs-gemini/) |
| Diagnose a failed setup | [Troubleshooting](https://cli.rexai.top/troubleshooting/) |
| Read release notes and tutorials | [AIOS Release Blog](https://cli.rexai.top/blog/) |
| Read Chinese long-form articles | [RexAI Content Hub](https://rexai.top) |

## Proof, not promises

- Every controlled run leaves evidence under .aios/.
- aios doctor reports detected facts and blocked actions.
- Client and MCP writes use preview, confirmation, and revision checks.
- Release workflows run regression, packaging, and target-specific verification before publishing.

## How it fits together

~~~text
Your coding client
        |
        v
AIOS Desktop Console + workflow runtime
        |
        +-- ContextDB        local project memory
        +-- Rex Harness      Fact -> Capability -> Evidence
        +-- Agent Team       parallel work
        +-- Solo Harness     resumable long-running work
        +-- Doctor           diagnostics and verification
~~~

## Requirements

- Node.js 24 LTS and npm
- Git
- A supported coding client when you want client integration
- Windows PowerShell 5.x or 7 on Windows

## Development

~~~bash
git clone --recurse-submodules https://github.com/rexleimo/aios.git
cd aios
npm run test:scripts
cd mcp-server && npm run typecheck && npm test && npm run build
~~~

## Subprojects

| Path | Role |
| --- | --- |
| [apps/shell/](apps/shell/) | AIOS Desktop Console and its local capability process |
| [rex-harness/](rex-harness/) | Fact, Capability, and Evidence control plane |
| [mcp-server/](mcp-server/) | Legacy Playwright MCP compatibility path |

## License

Licensed under the [MIT License](LICENSE).

Copyright (c) 2026 Rex.
