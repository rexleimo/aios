import assert from 'node:assert/strict';
import test from 'node:test';
import { resolveConsoleRoute, viewForPath } from '../src/lib/console-navigation.ts';

test('every finalized Console subroute resolves to one view and subview', () => {
  const expected = [
    ['/', 'home', 'overview'],
    ['/tools', 'tools', 'list'],
    ['/tools/claude', 'tools', 'claude'],
    ['/routing', 'routing', 'overview'],
    ['/routing/providers', 'routing', 'providers'],
    ['/routing/config', 'routingConfig', 'config'],
    ['/routing/requests', 'routing', 'requests'],
    ['/mcp', 'mcp', 'mcp'],
    ['/mcp/skills', 'mcp', 'skills'],
    ['/mcp/subagents', 'mcp', 'subagents'],
    ['/memory', 'memory', 'list'],
    ['/memory/storage', 'memory', 'storage'],
    ['/activity', 'activity', 'overview'],
    ['/settings', 'settings', 'general'],
    ['/settings/diagnostics', 'settings', 'diagnostics'],
    ['/settings/about', 'settings', 'about'],
  ];
  for (const [pathname, view, sub] of expected) assert.deepEqual(resolveConsoleRoute(pathname, '?ws=fixture'), { view, sub });
});

test('unknown subroutes do not become a parent view', () => {
  assert.equal(resolveConsoleRoute('/mcp/no-such-tab', ''), null);
  assert.equal(resolveConsoleRoute('/routing/no-such-tab', ''), null);
  assert.equal(resolveConsoleRoute('/memory/no-such-tab', ''), null);
});

test('legacy routing section queries redirect while retaining ws', () => {
  assert.deepEqual(resolveConsoleRoute('/routing', '?section=providers&ws=abc'), { redirect: '/routing/providers?ws=abc' });
  assert.deepEqual(resolveConsoleRoute('/routing', '?section=requests&ws=abc'), { redirect: '/routing/requests?ws=abc' });
  assert.deepEqual(resolveConsoleRoute('/routing', '?section=policy&ws=abc'), { redirect: '/routing/config?ws=abc' });
});

test('viewForPath remains an exact first-level lookup', () => {
  assert.equal(viewForPath('/memory'), 'memory');
  assert.equal(viewForPath('/memory/nested'), undefined);
  assert.equal(viewForPath('/routing/providers'), undefined);
});
