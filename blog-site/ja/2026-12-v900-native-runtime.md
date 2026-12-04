---
title: "v9.0.0：AIOS の主要サービスを Go に移行"
description: "AIOS のネイティブランタイムが Linux、macOS、Windows でブラウザー、ゲートウェイ、メモリ、シェル、認証、デバッグの各サービスを提供します。"
date: 2026-12-02
tags: ["AIOS", "v9.0.0", "ネイティブランタイム", "リリース"]
---

# v9.0.0：AIOS の主要サービスを Go に移行

ブラウザー、ゲートウェイ、メモリ、シェル、認証、デバッグの各サービスを、単一のネイティブバイナリが実行します。ブラウザー MCP は Chrome DevTools Protocol で接続します。ゲートウェイは OpenAI Chat、OpenAI Responses、Anthropic Messages の各 API 間でリクエストを変換し、レスポンスをストリーミングします。

対応環境は Linux x64、macOS Intel、macOS Apple Silicon、Windows x64 です。認証情報は macOS キーチェーン、Windows 資格情報マネージャー、または Linux の XDG データディレクトリにある非公開ファイルに保存します。

アップグレードにより、従来の TypeScript 製ブラウザー MCP と JavaScript 製ゲートウェイは削除されます。独自の設定から直接起動している場合は、対応する `aios-native` コマンドに切り替えてください。変更の詳細は [v9.0.0 の変更履歴](https://cli.rexai.top/ja/changelog/)をご覧ください。
