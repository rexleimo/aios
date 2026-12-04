---
title: "v9.0.0: AIOS 핵심 서비스를 Go로 이전"
description: "AIOS 네이티브 런타임이 Linux, macOS, Windows에서 브라우저, 게이트웨이, 메모리, 셸, 인증, 디버그 서비스를 실행합니다."
date: 2026-12-02
tags: ["AIOS", "v9.0.0", "네이티브 런타임", "릴리스"]
---

# v9.0.0: AIOS 핵심 서비스를 Go로 이전

하나의 네이티브 바이너리가 브라우저, 게이트웨이, 메모리, 셸, 인증, 디버그 서비스를 실행합니다. 브라우저 MCP는 Chrome DevTools Protocol로 연결합니다. 게이트웨이는 OpenAI Chat, OpenAI Responses, Anthropic Messages API 사이에서 요청을 변환하고 응답을 스트리밍합니다.

지원 환경은 Linux x64, macOS Intel, macOS Apple Silicon, Windows x64입니다. 자격 증명은 macOS 키체인, Windows 자격 증명 관리자 또는 Linux XDG 데이터 디렉터리의 비공개 파일에 저장됩니다.

업그레이드하면 기존 TypeScript 브라우저 MCP와 JavaScript 게이트웨이가 제거됩니다. 사용자 설정에서 직접 실행하고 있다면 해당 항목을 `aios-native` 명령으로 바꾸세요. 자세한 내용은 [v9.0.0 변경 내역](https://cli.rexai.top/ko/changelog/)을 참고하세요.
