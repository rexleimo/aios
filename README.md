# AIOS

[![Release](https://img.shields.io/github/v/release/rexleimo/aios?display_name=tag&sort=semver)](https://github.com/rexleimo/aios/releases)
[![AIOS documentation and guides on cli.rexai.top](https://img.shields.io/badge/docs-cli.rexai.top-0ea5e9)](https://cli.rexai.top)
[![RexAI content hub for AI agent essays on rexai.top](https://img.shields.io/badge/articles-rexai.top-ff6b6b)](https://rexai.top)
[![AIOS local-first agent control plane architecture on cli.rexai.top](https://img.shields.io/badge/local--first-agent_control_plane-7c3aed)](https://cli.rexai.top/architecture/)
[![License](https://img.shields.io/github/license/rexleimo/aios)](https://github.com/rexleimo/aios)
[![Node](https://img.shields.io/badge/node-24%20LTS-339933)](https://nodejs.org)

> **The local-first control plane for long-horizon coding agents.**
> AIOS gives your AI coding agent what it's missing — cross-session project memory, multi-agent teams, resumable overnight runs, and verifiable evidence for every change. **One sentence. Any complex task. Done.**

**Official properties of this project:** the documentation site is
[cli.rexai.top](https://cli.rexai.top) (English, 中文, 日本語, 한국어), the per-version release blog is
[cli.rexai.top/blog](https://cli.rexai.top/blog/), and the author's long-form AI-agent essays in Chinese are on
[rexai.top](https://rexai.top) (RexAI content hub). This GitHub repository is the source of both.

**It runs on top of the agent you already use** — Codex CLI, Claude Code, Gemini CLI, OpenCode, Hermes, Grok, WorkBuddy, Pi, and ZCode. AIOS is not another agent framework: your agent stays exactly as it is, and AIOS adds the memory, coordination, and verification layer around it. Everything runs locally.

[Why AIOS](#why-aios) · [Install](#install-in-30-seconds) · [Proof](#proof-not-promises) · [AIOS Docs](https://cli.rexai.top) · [Release Blog](https://cli.rexai.top/blog/) · [RexAI Content Hub (中文)](https://rexai.top) · [中文 README](README-zh.md)

![AIOS architecture overview](docs-site/assets/visual-architecture-overview.svg)

## Why AIOS

Your AI coding agent is smart — but it forgets everything between sessions, can't coordinate multi-step work on its own, and has no way to verify its own output. Long-horizon work (big refactors, release handoffs, overnight runs) falls apart exactly where the single-session agent ends. AIOS fixes that:

| You say | AIOS does |
| —- | --- |
| "Refactor the auth module" | Remembers last week's decisions, picks the right approach, makes the change, and verifies it works |
| "Review this PR and update tests" | Splits the work across parallel agents, keeps coupled changes in order, collects evidence |
| "Finish the release handoff overnight" | Runs the full objective with checkpoints, resumes if interrupted, delivers verified results |
| "Fix the login bug" | Recalls relevant context, routes to the simplest fix path, checks the fix before showing you |

**Your data stays local.** Everything — memory, logs, verification evidence — runs on your machine. Nothing leaves.

**You don't change how you work.** Keep using the coding client you already have. AIOS adds the control plane it's missing.

## Install in 30 seconds

macOS / Linux:

```bash
curl -fsSL https://github.com/rexleimo/aios/releases/latest/download/aios-install.sh | bash
source ~/.zshrc   # or ~/.bashrc
aios init --all
aios doctor --native --verbose
```

Windows PowerShell:

```powershell
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
irm https://github.com/rexleimo/aios/releases/latest/download/aios-install.ps1 | iex
. $PROFILE
aios init --all
aios doctor --native --verbose
```

Run these from a **project root** when you want project-level guidance and memory.

Unattended install:

```bash
node scripts/aios.mjs init --all --yes-compression-tools --yes-headroom-mcp
```

Token intelligence comes with the same command: AIOS detects and installs **RTK** (https://github.com/rtk-ai/rtk — a Rust CLI proxy that compresses command output 60-90%) and **Caveman** (https://github.com/JuliusBrussee/caveman — a Claude Code skill that compresses agent output ~75%), then wires the **Headroom** MCP for explicit compress-and-retrieve control. All three run locally; AIOS no longer ships its own interception runtime.

**You're ready when:**

- `aios doctor --native --verbose` reports your client detected and synced
- `.aios/context-db/index.json` exists in your project root
- `aios memo search "anything"` answers without an error

### Check project continuity

Claude Code reads the top-level `hooks` in `.claude/settings.local.json`. In Codex, review the four project commands in `/hooks` before trusting them. Check that they point to your AIOS installation. A disabled or untrusted command cannot supply automatic context.

Project trust and hook approval are separate. If a command still shows as untrusted, check its project path, event, and current definition hash with Codex `hooks/list`. AIOS sync leaves user hook approvals to Codex. Review changed definitions again.

Codex Desktop may deliver a delegated task without `UserPromptSubmit`. In that case AIOS checks the first tool event for a matching Desktop delegation in the current session transcript. This requires the same project, session and turn. The receipt records `source: native`, `trigger: desktop-delegation` and the actual context event. A delegation with no tool call or no matching transcript cannot use this fallback.

For a real test, open a new session and ask a normal project question. Check the latest local receipt under `.aios/continuity/` for the client, source, memo references, skill hash, tool counts and Stop result. Each session keeps its latest turn. The client receives relevant verified shared notes and local skill excerpts. These can reach your configured model provider. Keep private material out of shared notes and skill files.

For an independent read-only Codex CLI check, pipe the task to `aios client-check codex`. AIOS supplies project references through stdin, observes Codex JSON events and returns the answer and identifiers. A managed receipt documents this runner only. It cannot attest to native desktop hook execution.

For short requests, map a leading word or phrase without spaces to a local skill in `.aios/skill-aliases.json`. For example, `{"一套多拍": "outfit"}` selects `skills/outfit/SKILL.md` for both `一套多拍` and `一套多拍，只看照片`. An exact alias takes precedence over keyword scores. If the file is missing or invalid, or the target skill is unavailable, normal ranking still applies. This supplies reference material only. Input checks and approval requirements still apply.

Projects can declare local input checks in `.aios/skill-evidence.json`. A key names a skill under `skills/`. In this example the workspace asset name is taken from the request. JSON columns hold start and end in milliseconds, speaker and text.

```json
{
  "dialogue": [
    { "type": "json", "file": ".workspace/{asset}/timing.json", "columns": [0, 1, 3], "tableColumns": [0, 1, 2, 3] },
    { "type": "srt", "file": ".workspace/{asset}/measured.srt", "columns": [0, 1, 2] },
    { "type": "wav", "file": ".workspace/{asset}/voice.wav" }
  ]
}
```

Declare `tableColumns` only for data you want sent to the model. The runtime compares JSON with subtitles, checks audio duration and repeats the checks at Stop. A numbered Markdown timeline can be checked against the selected columns when the host provides the answer. `inputs-verified` covers source files only. `delivery.matched` counts rows. Neither check establishes audio quality or production readiness.

## Open your personal Bot

In this version with desktop components installed, interactive `aios` and `aios bot` open the AIOS desktop window. From this checkout, run `npm run ui:build` followed by `npm run app`. Select a project and start a conversation. Each project has its own threads, inbox, reminders and saved notes.

### Dispatch a task

Check the Git project in the top bar. Switch the composer to task mode and use **+** to select up to eight text files of at most 64,000 bytes each. Use `aios bot workers --json` to check local Claude Code and Codex support. Each client needs its own login. Instructions, recent conversation context, selected file contents and referenced notes go to the client and its model provider. Usage charges may apply.

The host prepares a Git worktree with the current contents of the attached files. Review the proposed diff. Approve or decline any requested check in the thread or inbox. Applying changes to your project requires a separate confirmation. If the original files have changed, AIOS stops the write. It does not commit or push.

### Standalone service compatibility

Explicit `aios bot start` runs the older standalone service. The `status` and `stop` subcommands manage that service. The desktop stores sessions separately.

Use `aios bot autostart enable --dry-run` to preview registration, then `aios bot autostart enable`, `status`, or `disable` on Windows or macOS. Login runs `aios bot desktop-start` for the registered desktop workspace and resumes enabled reminders in other available projects. It reuses existing hosts without opening a window, replaying tasks or granting approvals. Re-run `enable` to update an older entry.

The Bot plugin runner supports pinned `wasm-v1` bundles in isolated child processes with scoped imports and a three-second timeout. See the [working plugin example](README-zh.md#试用隔离插件) for the manifest and commands. This boundary does not apply to arbitrary native or Node plugins.

### Node and LiteBox plugins

Check `aios bot plugin runtimes --json`. Pack trusted single-file ESM with `aios bot plugin pack --runtime node-v1 --id greet --file greet.mjs --out greet.json`. The default export receives input text and a host handle and returns text. Review the digest and permissions before installation. Node uses a separate permission-limited process and can still access the network. Native binary add-ons are disabled.

For `litebox-v1`, install a trusted Microsoft LiteBox runner under `~/.aios/litebox/v0.1.0/` or set `AIOS_LITEBOX_RUNNER` to its absolute path. Use a Linux x86-64 ELF on Linux or WSL, or a pre-rewritten USTAR image with the first entry named `plugin` on Windows. Guests use one JSON-RPC 2.0 `run` request and response over standard I/O. Missing runners do not trigger host execution. See the [plugin walkthrough](README-zh.md#node-与-litebox-插件).

Completed tasks offer one-time approval for Git status, diff statistics, whitespace checks, or Node syntax checks. The Bot displays the working directory and arguments before execution. Raw shell strings are rejected.

## Extend AIOS with plugins

Install a community plugin directly from GitHub, pinned to the commit AIOS resolved:

```bash
aios plugin install github:owner/repo#v1.2.3
# alias: aios plugin add github:owner/repo#v1.2.3
```

Plugins can add Console pages, integrations, model providers, gateway middleware, client connections, actions, and usage aggregation. AIOS stores the checkout under `.aios/plugins/<id>` and never runs repository build scripts.

See the [Plugin Guide](https://cli.rexai.top/plugins/) for lifecycle commands, the manifest contract, trust boundaries, and the Pull Request contribution path.

## Where to go next

You just installed AIOS, so this is the highest-value moment to leave the repo. Three doors, all outside GitHub:

| If you want | Go to |
| --- | --- |
| The full guide, command reference, and troubleshooting | **[AIOS Docs — cli.rexai.top](https://cli.rexai.top)** — English, 中文, 日本語, 한국어 |
| The release story behind each capability | **[AIOS Release Blog — cli.rexai.top/blog](https://cli.rexai.top/blog/)** — one post per version, with the evidence |
| Long-form essays on AI agents, Rust, and systems (中文) | **[RexAI Content Hub — rexai.top](https://rexai.top)** — 梦兽编程 |

Star the repo if it saved you an overnight run — it is how other builders find it: [github.com/rexleimo/aios](https://github.com/rexleimo/aios).

## Proof, not promises

Agent claims are cheap, so AIOS is built so you never have to trust one:

- **Every run leaves evidence.** Harness runs produce evidence envelopes — commands, exit codes, hashes, test output — written under `.aios/`, not spoken assurances. See [Solo Harness](https://cli.rexai.top/solo-harness/).
- **The project verifies itself.** Every release passes the script test suite plus strict `typecheck && test && build` gates, and the [changelog](https://cli.rexai.top/changelog/) records what changed and why.
- **Your install is inspectable.** `aios doctor --native --verbose` reports exactly what was detected, synced, or skipped. No silent side effects.
- **Memory is inspectable.** ContextDB is pull-based and local: search what the agent remembers with `aios memo search`, and nothing leaves your machine.

AIOS is maintained in the open by [Rex](https://rexai.top) — see the release history for a steady cadence of shipped, verified changes.

## How it fits together

```text
Your coding client (codex / claude / gemini / opencode / hermes / grok)
        │
        ▼
  AIOS guidance + Workflow Policy
        │
        ├── ContextDB   local project memory (pull-based)
        ├── rex-harness software control plane (Fact → Capability → Evidence)
        ├── Team / Solo long-running or parallel work
        └── Doctor / Privacy / verification evidence
```

![Workflow policy routes](docs-site/assets/visual-workflow-policy.svg)

`rex-harness` is a required planning runtime for AIOS. Release installers already bundle the pinned submodule, so a normal release install does **not** need a second npm package or MCP service. From source:

```bash
git clone --recurse-submodules https://github.com/rexleimo/aios.git
```

If the clone skipped submodules, `aios init` / `aios setup` will try `git submodule update --init --recursive -- rex-harness` and stop with a clear fix if recovery fails.

Rex is the default workflow for new installs. Superpowers is retired as an AIOS workflow component. See the [Rex Workflow Migration](https://cli.rexai.top/superpowers/) guide.

## Quick tour

```bash
# Initialize project marker + detected client guidance
aios init --all

# Inspect install, native client sync, safety checks
aios doctor --native --verbose

# Save and search a durable project decision
aios memo add "Keep authentication tests strict"
aios memo search "authentication"

# Parallel work or a resumable objective
aios work "Review the auth module and update its tests"
aios team 3:codex "Review the auth module and update its tests"
aios harness run --objective "Finish the release handoff" --worktree

# Preview adaptive routing without creating a live plan
aios plan auto-gate --task "Refactor the auth module" --dry-run --json
```

The project marker points clients at `.aios/context-db/index.json`. ContextDB is **pull-based**: agents search or recall relevant material instead of receiving the whole history on every prompt.

![ContextDB memory loop](docs-site/assets/visual-contextdb-memory-loop.svg)

## Supported clients

Native or compatibility integrations for the supported coding clients — same project memory, same workflow policy, same verification evidence everywhere:

`codex` · `claude` · `gemini` · `opencode` · `hermes` · `grok` (Grok Build) · `workbuddy` (CodeBuddy CLI) · `pi` (Pi coding agent) · `zcode` (ZCode desktop + bundled CLI) · `qoder` (Qoder IDE + CLI)

Feature depth varies by client. Run `aios doctor --native --verbose` instead of assuming every route exists everywhere.

## Documentation map

| Intent | Start here |
| --- | --- |
| Install and verify | [Quick Start](https://cli.rexai.top/getting-started/) |
| Why agents forget context | [Why Agents Forget Context](https://cli.rexai.top/why-agents-forget-context/) |
| Overnight / resumable runs | [Overnight Agent Runs](https://cli.rexai.top/overnight-agent-runs/) |
| Pick between coding agents | [Claude Code vs Codex vs Gemini](https://cli.rexai.top/claude-code-vs-codex-vs-gemini/) |
| Windows recovery | [Windows Guide](https://cli.rexai.top/windows-guide/) |
| Choose the right route | [Workflow Policy](https://cli.rexai.top/workflow-policy/) |
| Project memory | [ContextDB](https://cli.rexai.top/contextdb/) |
| Token / compression boundaries | [Token Intelligence](https://cli.rexai.top/token-compression/) |
| Parallel agents | [Agent Team](https://cli.rexai.top/team-ops/) |
| Overnight / resumable work | [Solo Harness](https://cli.rexai.top/solo-harness/) |
| Commands by intent | [Use Cases](https://cli.rexai.top/use-cases/) |
| Runtime layers | [Architecture](https://cli.rexai.top/architecture/) |
| Releases & tutorials | [Blog](https://cli.rexai.top/blog/) |

## Author & ecosystem

AIOS is built and maintained by [Rex](https://rexai.top) ([@rexleimo](https://github.com/rexleimo)), who writes about AI agents, Rust, and systems engineering on the [RexAI Content Hub](https://rexai.top) (梦兽编程, in Chinese).

| Site | What's there |
| --- | --- |
| [cli.rexai.top](https://cli.rexai.top) | AIOS documentation, guides, and blog |
| [rexai.top](https://rexai.top) | Author's blog — AI agents, Rust, and systems (中文) |
| [os.rexai.top](https://os.rexai.top) | RexOS — companion Agent OS project |
| [tool.rexai.top](https://tool.rexai.top) | Free developer tools |

Questions or feedback? [Open an issue](https://github.com/rexleimo/aios/issues). If AIOS saves you an overnight run, a ⭐ star helps other builders find it.

## Requirements

- Git
- Node.js **24 LTS** and npm
- Windows: PowerShell 5.x or 7
- At least one supported coding client

## Development

```bash
git clone --recurse-submodules https://github.com/rexleimo/aios.git
cd aios
npm run test:scripts
cd mcp-server && npm run typecheck && npm test && npm run build
```

When a canonical Skill changes, certify and verify training evidence before commit:

```bash
node scripts/aios.mjs skill certify --changed --base HEAD --json
node scripts/aios.mjs skill verify-training --changed --base HEAD --json
```

## Subprojects

| Path | Role |
| --- | --- |
| [`rex-harness/`](rex-harness/) | Standalone software-engineering control plane (Fact / Capability / Evidence) |
| [`mcp-server/`](mcp-server/) | Legacy Playwright MCP compatibility path; default browser path is browser-use CDP |

## License

Licensed under the [MIT License](LICENSE).

Copyright (c) 2026 Rex.

You may use, modify, and distribute this software, including for derivative
works, provided that the original copyright notice and permission notice are
retained in all copies or substantial portions of the Software.
