import assert from 'node:assert/strict';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { callNativePlanningTool, callNativeWorkflow } from '../../../lib/tooling/cli/dispatch/workflow.mjs';

test('native workflow uses the caller root before a stale AIOS_ROOT_DIR', () => {
  const previous = process.env.AIOS_ROOT_DIR;
  try {
    process.env.AIOS_ROOT_DIR = path.join(os.tmpdir(), 'missing-aios-install');
    const result = callNativeWorkflow('recipes.list', {
      rootDir: process.cwd(),
      evidenceRoot: process.cwd(),
      generatedAt: new Date().toISOString(),
      agentCatalogue: null,
    }, { rootDir: process.cwd() });
    assert.ok(Array.isArray(result.recipes));
    assert.ok(result.recipes.some((recipe) => recipe.workflowId === 'adaptive-software-delivery'));
  } finally {
    if (previous === undefined) delete process.env.AIOS_ROOT_DIR;
    else process.env.AIOS_ROOT_DIR = previous;
  }
});

test('native planning transport ignores a stale AIOS_ROOT_DIR when no root is supplied', () => {
  const previous = process.env.AIOS_ROOT_DIR;
  try {
    process.env.AIOS_ROOT_DIR = path.join(os.tmpdir(), 'missing-aios-planning-install');
    const result = callNativePlanningTool('workflow.plan', { workspace: process.cwd() });
    assert.ok(Array.isArray(result?.content));
  } finally {
    if (previous === undefined) delete process.env.AIOS_ROOT_DIR;
    else process.env.AIOS_ROOT_DIR = previous;
  }
});
