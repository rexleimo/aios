import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

const ownerCss = new URL('../../../../../apps/shell/ui/node_modules/wild-ui/dist/tokens.css', import.meta.url);
const shellCss = new URL('../../../../../apps/shell/ui/src/app/globals.css', import.meta.url);

// Tailwind 4 的 @theme 挂出 `--color-rex-*` / `--font-rex-*` / `--radius-rex-*` utility；
// 它们的值由 Wild UI 2.2.0 (`recipe="product"`) 的 `--rw-*` 拥有。
const LIGHT_OWNER_MAP = {
  '--color-rex-bg': '--rw-canvas',
  '--color-rex-bg-elevated': '--rw-paper',
  '--color-rex-panel': '--rw-sidebar',
  '--color-rex-panel-soft': '--rw-recessed',
  '--color-rex-panel-strong': '--rw-selection',
  '--color-rex-border': '--rw-strong',
  '--color-rex-text': '--rw-ink',
  '--color-rex-text-body': '--rw-strong',
  '--color-rex-text-muted': '--rw-muted',
  '--color-rex-text-soft': '--rw-muted',
  '--color-rex-cyan': '--rw-info',
  '--color-rex-blue': '--rw-info',
  '--color-rex-violet': '--rw-plot-comparison-ink',
  '--color-rex-green': '--rw-success',
  '--color-rex-orange': '--rw-warning',
  '--color-rex-danger': '--rw-danger',
  '--font-rex-display': '--rw-serif',
  '--font-rex-body': '--rw-font',
  '--font-rex-mono': '--rw-mono',
  '--radius-rex-sm': '--rw-radius',
  '--radius-rex-md': '--rw-radius',
  '--radius-rex-lg': '--rw-radius',
};

const DARK_OWNER_MAP = {
  '--color-rex-bg': '--rw-canvas',
  '--color-rex-bg-elevated': '--rw-paper',
  '--color-rex-panel': '--rw-sidebar',
  '--color-rex-panel-soft': '--rw-surface',
  '--color-rex-panel-strong': '--rw-recessed',
  '--color-rex-border': '--rw-grid',
  '--color-rex-text': '--rw-ink',
  '--color-rex-text-body': '--rw-strong',
  '--color-rex-text-muted': '--rw-muted',
  '--color-rex-text-soft': '--rw-key-disabled-ink',
  '--color-rex-cyan': '--rw-info',
  '--color-rex-blue': '--rw-info',
  '--color-rex-violet': '--rw-info',
  '--color-rex-green': '--rw-success',
  '--color-rex-orange': '--rw-warning',
  '--color-rex-danger': '--rw-danger',
};

function parseDeclarations(body) {
  const map = new Map();
  for (const line of body.split('\n')) {
    const found = line.match(/^\s*(--[\w-]+)\s*:\s*(.+?);/u);
    if (found) map.set(found[1], found[2].trim());
  }
  return map;
}

function blockBody(text, selectorPattern) {
  return text.match(selectorPattern)?.[1] ?? '';
}

function normalizeValue(value, lookup) {
  let resolved = value.trim();
  for (let i = 0; i < 4; i++) {
    const ref = resolved.match(/^var\((--[\w-]+)\)$/u);
    if (!ref || !lookup.has(ref[1])) break;
    resolved = lookup.get(ref[1]).trim();
  }
  return resolved.replace(/^#([0-9a-f])([0-9a-f])([0-9a-f])$/iu, (_, r, g, b) => `#${r}${r}${g}${g}${b}${b}`).toLowerCase();
}

test('every Tailwind token the shell declares matches the wild-ui 2.2.0 product recipe value', () => {
  const owner = readFileSync(ownerCss, 'utf8');
  const shell = readFileSync(shellCss, 'utf8');
  const theme = parseDeclarations(blockBody(shell, /@theme\s*\{([\s\S]*?)\}/u));
  const ownerBase = parseDeclarations(blockBody(owner, /^\[data-rw-theme\]\s*\{([\s\S]*?)\}/mu));
  const ownerProductLight = new Map([
    ...ownerBase,
    ...parseDeclarations(blockBody(owner, /\[data-rw-theme\]\[data-rw-recipe="product"\]\s*\{([\s\S]*?)\}/u)),
  ]);

  assert.ok(theme.size > 0, 'the shell must declare the tokens it consumes');
  for (const [name, value] of theme) {
    const ownerName = LIGHT_OWNER_MAP[name];
    assert.ok(ownerName, `${name} 未映射到 wild-ui product recipe 的真 token`);
    assert.ok(ownerProductLight.has(ownerName), `${name} -> ${ownerName} 不是所有者文件里的真 token`);
    assert.equal(
      normalizeValue(value, theme),
      normalizeValue(ownerProductLight.get(ownerName), ownerProductLight),
      `${name} (${ownerName}) 与 wild-ui product recipe 值不一致`,
    );
  }
});

test('the shell dark override matches wild-ui 2.2.0 product recipe dark tokens', () => {
  const owner = readFileSync(ownerCss, 'utf8');
  const shell = readFileSync(shellCss, 'utf8');
  const dark = parseDeclarations(blockBody(shell, /:root\[data-rex-theme="dark"\]\s*\{([\s\S]*?)\}/u));
  const ownerProductLight = parseDeclarations(blockBody(owner, /\[data-rw-theme\]\[data-rw-recipe="product"\]\s*\{([\s\S]*?)\}/u));
  const ownerProductDark = new Map([
    ...ownerProductLight,
    ...parseDeclarations(blockBody(owner, /\[data-rw-theme="dark"\]\[data-rw-recipe="product"\]\s*\{([\s\S]*?)\}/u)),
  ]);

  assert.ok(dark.size > 0);
  for (const [name, value] of dark) {
    const ownerName = DARK_OWNER_MAP[name];
    assert.ok(ownerName, `${name} has no dark mapping in wild-ui product recipe`);
    assert.ok(ownerProductDark.has(ownerName), `${ownerName} has no dark value in the owner file`);
    assert.equal(
      normalizeValue(value, dark),
      normalizeValue(ownerProductDark.get(ownerName), ownerProductDark),
      `${name} (${ownerName}) dark value drifted`,
    );
  }
});

test('the shell styles with wild-ui layered CSS and Tailwind utilities, not a second handwritten CSS layer', () => {
  const css = readFileSync(shellCss, 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  assert.match(css, /@import "tailwindcss";/u);
  assert.match(css, /@import "wild-ui\/styles\.layered\.css";/u);
  // 允许的选择器只有两个：深色主题的变量覆写，和 body 的默认字体/颜色。
  // 其余一律在组件里用 utility 组合——这条把「不再长出第二个 CSS 层」变成可判定的事实。
  const selectors = [...css.matchAll(/^([^\s@{}][^{\n]*)\{/gmu)].map((m) => m[1].trim());
  assert.deepEqual(selectors, [':root[data-rex-theme="dark"]', 'body']);
});

test('the accessibility baseline survives the Wild UI 2.2.0 switch', () => {
  const css = readFileSync(shellCss, 'utf8');
  const table = readFileSync(new URL('../../../../../apps/shell/ui/src/components/console/console-workspace.tsx', import.meta.url), 'utf8');
  const page = readFileSync(new URL('../../../../../apps/shell/ui/src/components/console/console-ui.tsx', import.meta.url), 'utf8');
  // 无头库提供焦点与键盘行为，界面侧必须显式保留可见焦点环。
  assert.match(table, /focus-visible:outline/u);
  assert.match(css, /--color-rex-text-muted/u);
  assert.match(css, /--color-rex-text-body/u);
  // 动效约束：用了 transition-/animate- 就必须有 motion-reduce: 对应项（DESIGN.md 的 Accessibility Baseline）。
  for (const source of [table, page]) {
    for (const className of source.match(/className="([^"]*)"/gu) ?? []) {
      if (/\b(transition-|animate-)/u.test(className) && !/motion-reduce:/u.test(className)) {
        assert.fail(`用了动效却没有 prefers-reduced-motion 对应项：${className}`);
      }
    }
  }
});
