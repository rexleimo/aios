# AIOS Desktop Console

AIOS Desktop Console is the local Next.js interface for Agent detection, project memory, client management, Skills, MCP, and runtime authorization.

The Console runs through the existing local web startup path:

~~~bash
npm run ui:setup
npm run ui:build
npm run app
~~~

The app command starts or reuses the local capability process on 127.0.0.1, then opens a one-time token URL. macOS packages show that URL in the bundled WebView, while development and other platforms use the system browser. The launcher stops only the process it started.

## Development commands

| Command | Purpose |
| --- | --- |
| npm run ui | Start the Console in development mode |
| npm run ui:build | Build the production Console |
| npm run ui:start | Serve the production Console |
| npm run ui:typecheck | Run TypeScript checks |
| npm run test:shell | Run shell and Console tests |

The UI source lives under apps/shell/ui. The local capability process owns the token gate, data collection, and structured write actions. Client, Skills, runtime, privacy guard, and MCP writes remain behind their preview and confirmation flows.

## Runtime boundaries

- The browser view talks to a loopback-only capability process.
- The process publishes a short-lived token before the Console accepts requests.
- Agent executable detection is shared by client management and MCP candidate selection.
- A stale configuration file does not create an install candidate.
- Every write is previewed, explicitly confirmed, and checked again against the current client and configuration revision.

## Packaging

Release packaging carries the built Console, the bundled Node runtime, the pure-Go native runtime, and the local capability tree. The launcher starts scripts/aios-console.mjs, which uses the bundled macOS WebView when present and keeps the launcher sidecar out of the Dock.

The package does not run a source installer, require a second checkout, or publish a source archive as the primary user download.
