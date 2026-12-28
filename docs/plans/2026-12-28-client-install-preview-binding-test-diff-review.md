# 客户端安装预览测试差异审查

## 审查结论

测试继续从公共入口验证用户可观察行为。路由测试通过 `POST /api/actions/<id>`、真实 `Request`、临时项目根目录和真实子进程，覆盖了预览发放、SSE preview ID、跨客户端拒绝、直接 apply 拒绝和成功 apply。纯门测试补充了过期、重复消费、参数变化和失败预览不发放授权。

没有删除断言、放宽期望、跳过执行或改用私有调用次数作为主要验收依据。MCP 原有测试仍覆盖共享预览存储的兼容性。

## 聚焦验证

`receipt:4603fe71-f070-4dd2-a089-3bfdd10bac90`

命令是 `node --test scripts/tests/tooling/shell/desktop/consent/client-install-preview.test.mjs`，退出码为 0。
