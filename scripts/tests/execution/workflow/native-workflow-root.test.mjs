import assert from 'node:assert/strict';
import fs from 'node:fs';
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

test('native workflow separates an arbitrary project root from its installation root', () => {
  const projectRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-project-root-'));
  fs.cpSync(path.join(process.cwd(), 'agent-sources'), path.join(projectRoot, 'agent-sources'), { recursive: true });
  try {
    const result = callNativeWorkflow('recipes.list', {
      rootDir: projectRoot,
      evidenceRoot: projectRoot,
      generatedAt: new Date().toISOString(),
      agentCatalogue: null,
    }, { rootDir: projectRoot });
    assert.ok(Array.isArray(result.recipes));
  } finally {
    fs.rmSync(projectRoot, { recursive: true, force: true });
  }
});

test('native workflow uses a valid environment installation before the source fallback', () => {
  const projectRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-project-root-'));
  const installationRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-install-root-'));
  fs.cpSync(path.join(process.cwd(), 'agent-sources'), path.join(projectRoot, 'agent-sources'), { recursive: true });
  const target = path.join(installationRoot, 'dist', 'native', `${process.platform}-${process.arch}`);
  const binary = path.join(target, process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
  fs.mkdirSync(target, { recursive: true });
  fs.copyFileSync(path.join(process.cwd(), 'dist', 'native', `${process.platform}-${process.arch}`, process.platform === 'win32' ? 'aios-native.exe' : 'aios-native'), binary);
  fs.copyFileSync(path.join(process.cwd(), 'dist', 'native', `${process.platform}-${process.arch}`, 'capabilities.json'), path.join(target, 'capabilities.json'));
  fs.symlinkSync(path.join(process.cwd(), 'rex-harness'), path.join(installationRoot, 'rex-harness'), process.platform === 'win32' ? 'junction' : 'dir');
  const previous = process.env.AIOS_ROOT_DIR;
  try {
    process.env.AIOS_ROOT_DIR = installationRoot;
    const result = callNativeWorkflow('recipes.list', {
      rootDir: projectRoot,
      evidenceRoot: projectRoot,
      generatedAt: new Date().toISOString(),
      agentCatalogue: null,
    }, { rootDir: projectRoot });
    assert.ok(Array.isArray(result.recipes));
  } finally {
    if (previous === undefined) delete process.env.AIOS_ROOT_DIR;
    else process.env.AIOS_ROOT_DIR = previous;
    fs.rmSync(projectRoot, { recursive: true, force: true });
    fs.rmSync(installationRoot, { recursive: true, force: true });
  }
});
