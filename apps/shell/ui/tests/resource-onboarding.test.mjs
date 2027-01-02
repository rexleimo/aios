import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const read = (relative) => fs.readFileSync(new URL(`../${relative}`, import.meta.url), 'utf8');

test('resource onboarding exposes the client, MCP, and Skills path', () => {
  const source = read('src/components/console/resources/resource-onboarding.tsx');
  assert.match(source, /view: 'tools'/u);
  assert.match(source, /sub: 'mcp'/u);
  assert.match(source, /sub: 'skills'/u);
  assert.match(source, /resources\.setup\.title/u);
  assert.doesNotMatch(source, /resources\.setup\.subagents\.note/u);
});

test('client read failures keep raw details behind an actionable recovery panel', () => {
  const source = read('src/components/console/clients/client-management.tsx');
  assert.match(source, /部分客户端状态未读到/u);
  assert.match(source, /打开诊断/u);
  assert.match(source, /查看原始读取错误/u);
  assert.match(source, /state\.reload\(\)/u);
});
