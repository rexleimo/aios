---
title: "v9.0.0: AIOS Moves Its Core Services to Go"
description: "The native AIOS runtime now runs the browser, gateway, memory, shell, auth, and debug services on Linux, macOS, and Windows."
date: 2026-12-02
tags: ["AIOS", "v9.0.0", "native runtime", "release"]
---

# v9.0.0: AIOS Moves Its Core Services to Go

One native binary now runs the browser, gateway, memory, shell, auth, and debug
services. The browser MCP connects over Chrome DevTools Protocol, and the gateway
translates and streams requests across the OpenAI Chat, OpenAI Responses, and
Anthropic Messages APIs.

The release targets Linux x64, macOS Intel, macOS Apple Silicon, and Windows x64.
Credentials use macOS Keychain, Windows Credential Manager, or a private file in
the Linux XDG data directory.

The upgrade removes the legacy TypeScript browser MCP and the JavaScript
gateway. If you launch either one directly in a custom configuration, update
that entry to the corresponding `aios-native` command. See the [v9.0.0
changelog](https://cli.rexai.top/changelog/) for the full list of changes.
