---
title: "v9.0.0：AIOS 核心服务迁移到 Go"
description: "AIOS 的原生运行时在 Linux、macOS 和 Windows 上提供浏览器、网关、记忆、Shell、认证和调试服务。"
date: 2026-12-02
tags: ["AIOS", "v9.0.0", "原生运行时", "发布"]
---

# v9.0.0：AIOS 核心服务迁移到 Go

浏览器、网关、记忆、Shell、认证和调试服务现在由同一个原生二进制文件运行。浏览器 MCP 通过 Chrome DevTools Protocol 连接浏览器。网关在 OpenAI Chat、OpenAI Responses 和 Anthropic Messages API 之间转换请求，并转发流式响应。

此版本支持 Linux x64、macOS Intel、macOS Apple Silicon 和 Windows x64。凭据分别保存在 macOS 钥匙串、Windows 凭据管理器或 Linux XDG 数据目录下的私有文件中。

升级会移除旧版 TypeScript 浏览器 MCP 和 JavaScript 网关。如果你在自定义配置里直接启动它们，请改用相应的 `aios-native` 命令。完整变更见 [v9.0.0 更新日志](https://cli.rexai.top/zh/changelog/)。
