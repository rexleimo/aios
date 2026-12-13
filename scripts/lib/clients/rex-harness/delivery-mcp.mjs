import { fileURLToPath } from 'node:url';
import fs from 'node:fs';
import path from 'node:path';
import { codexProjectRoot } from './codex-run.mjs';
import { openSessionReview } from '../../../../rex-harness/src/index.mjs';

export const deliveryTool = {
  name: 'aios_delivery',
  description: 'For Git edits, review the frozen session delta, then submit the two assessments with verification evidence. Stop is reserved for the Codex lifecycle.',
  inputSchema: {
    type: 'object', additionalProperties: false, required: ['action'],
    properties: {
      action: { type: 'string', enum: ['review', 'submit', 'stop'] },
      offset: { type: 'integer', minimum: 0 },
      requestParts: { type: 'array', minItems: 1, maxItems: 128, items: { type: 'string', minLength: 1 } },
      acceptance: { type: 'array', minItems: 1, maxItems: 128, items: {
        type: 'object', additionalProperties: false, required: ['criterion', 'testFile', 'testName'],
        properties: { criterion: { type: 'string' }, testFile: { type: 'string' }, testName: { type: 'string' } },
      } },
      receiptRef: { type: 'string' },
      verificationMode: { type: 'string', enum: ['execution', 'documentation'] },
      activationId: { type: 'string' }, inputRef: { type: 'string' },
      verdict: { type: 'string', enum: ['pass', 'changes-requested'] },
      standards: { type: 'string' }, spec: { type: 'string' }, verification: { type: 'string' },
      stopHookActive: { type: 'boolean' },
    },
  },
};

const receiptCli = fileURLToPath(new URL('../../../../rex-harness/bin/rex-harness.mjs', import.meta.url));
const pageSize = 12000;
const reply = value => ({ content: [{ type: 'text', text: JSON.stringify(value) }] });

// 每个 stdio 客户端独占一个会话。只观察已初始化的 Git 根，不接受外部路径。
export function deliveryBridge(rootDir = process.cwd()) {
  let session, failure, cursor;
  const project = codexProjectRoot(rootDir);
  if (project) {
    try {
      session = openSessionReview(project, process.env.AIOS_CODEX_DELIVERY_RUN || undefined);
    } catch (error) {
      failure = error;
    }
  }

  function stop(active) {
    if (!session && !failure) return {};
    try {
      if (failure) throw failure;
      const result = session.check();
      if (['unchanged', 'completed'].includes(result.status)) return {};
      const gap = cursor?.prerequisite ?? cursor?.retry;
      const reason = gap ? JSON.stringify({ tool: 'aios_delivery', status: gap.status,
        missing: gap.independent ?? gap.missingTestFiles ?? gap.testFiles ?? gap.missing ?? gap.required, nextCall: gap.nextCall })
        : result.status === 'active'
        ? 'Continue the current Rex Command for ' + result.workflowId + '.'
        : 'Unreviewed Git changes. Use aios_delivery review and submit before claiming completion.';
      return active ? { continue: false, stopReason: reason, systemMessage: reason } : { decision: 'block', reason };
    } catch (error) {
      const reason = 'AIOS delivery unavailable: ' + error.message;
      return { continue: false, stopReason: reason, systemMessage: reason };
    }
  }

  function review(offset = 0, acceptance, receiptRef, requestParts) {
    if (!Number.isSafeInteger(offset) || offset < 0) throw new Error('Invalid snapshot offset');
    if (!offset) {
      cursor = null;
      let result;
      try {
        result = session.review(acceptance, receiptRef, requestParts);
      } catch (error) {
        if (error.code !== 'REX_TEST_OUTSIDE_DELIVERY') throw error;
        const prerequisite = { status: 'test-files-outside-delivery', testFiles: error.testFiles,
          required: ['acceptance'], nextCall: { action: 'review' } };
        cursor = { prerequisite };
        return prerequisite;
      }
      if (result.status === 'request-mapping-required' || result.status === 'missing-test-files') {
        cursor = { prerequisite: result };
        return result;
      }
      if (result.status === 'acceptance-required' && result.requirements) {
        const files = [...new Set(result.acceptance.map(item => item.testFile))];
        const command = result.command ?? [process.execPath, '--test', ...files];
        const argv = [process.execPath, receiptCli, 'receipt', '--root', project, '--', ...command];
        const missingTestFiles = files.filter(file => !fs.existsSync(path.join(project, file)));
        const prerequisite = {
          status: missingTestFiles.length ? 'missing-test-files' : 'missing-test-receipt',
          missingTestFiles, acceptance: result.acceptance, verification: { argv, output: 'ref' },
          nextCall: { action: 'review', acceptance: result.acceptance, receiptRef: 'receipt:<id>' },
          decisionRef: result.requirements.decisionRef,
        };
        cursor = { prerequisite };
        return prerequisite;
      }
      if (result.status === 'active' && result.requirements) {
        return { ...result, resume: { argv: [process.execPath, receiptCli, 'resume', '--root', project,
          '--workflow', result.workflowId] } };
      }
      if (!result.snapshot) return result;
      const { snapshot, activationId, documentationOnly } = result;
      const argvPrefix = [process.execPath, receiptCli, 'receipt', '--root', project, '--review-activation', activationId, '--'];
      const testCommand = snapshot.tests?.command || [process.execPath, '--test',
        ...(snapshot.tests?.sources || []).map(item => item.name)];
      const verification = documentationOnly
        ? { alternative: { verificationMode: 'documentation' } }
        : { required: 'receiptRef', argvPrefix, argv: [...argvPrefix, ...testCommand] };
      const header = { status: result.status, provider: result.provider, activationId, inputRef: snapshot.ref, verification,
        ...(snapshot.requirements || snapshot.request ? { submit: { required: ['activationId', 'inputRef', 'standards', 'spec',
          'verification', 'verdict', 'receiptRef'] } } : {}) };
      cursor = { ref: snapshot.ref, header, content: JSON.stringify(snapshot), next: 0 };
      if (cursor.content.length <= pageSize) {
        cursor = { ref: snapshot.ref, header, next: null };
        return { ...header, snapshot };
      }
    }
    // 同一游标只读冻结内容。当前代码与快照的匹配在回执捕获、提交和退出时再验证。
    if (cursor?.next !== offset) throw new Error('Restart review at offset 0 for the current diff');
    const { header, content, ref } = cursor;
    const next = offset + pageSize < content.length ? offset + pageSize : null;
    cursor = next ? { ...cursor, next } : { ref, header, next: null };
    return { ...header, snapshotChunk: content.slice(offset, offset + pageSize), nextOffset: next };
  }

  return args => {
    if (args.action === 'stop') return reply(stop(args.stopHookActive === true));
    if (failure) throw failure;
    if (!session) throw new Error('Delivery requires an AIOS-initialized Git project root');
    if (args.action === 'review') return reply(review(args.offset, args.acceptance, args.receiptRef, args.requestParts));
    if (args.action !== 'submit') throw new Error('Unknown delivery action');
    if (cursor?.prerequisite) throw new Error(JSON.stringify(cursor.prerequisite));
    if (!cursor || cursor.next !== null || cursor.ref !== args.inputRef) throw new Error('Read the complete snapshot before submit');
    const allowed = ['action', 'activationId', 'inputRef', 'standards', 'spec', 'verification', 'verdict', 'receiptRef', 'verificationMode'];
    if (Object.keys(args).some(key => !allowed.includes(key))) throw new Error('Unknown assessment field');
    const { header } = cursor;
    const nextCall = { action: 'submit', activationId: header.activationId, inputRef: header.inputRef };
    if (header.submit && args.activationId === header.activationId) {
      const missing = ['standards', 'spec', 'verification', 'verdict'].filter(key => !args[key]?.trim());
      if (missing.length) return reply(cursor.retry = { status: 'missing-assessment', missing, nextCall });
    }
    let done;
    try {
      done = session.submit(args);
    } catch (error) {
      if (error.code === 'REX_EXAMPLE_FAILED') {
        return reply(cursor.retry = { status: 'independent-check-failed', independent: error.independent, nextCall: { action: 'review' } });
      }
      if (error.code === 'REX_MISSING_CASE' && error.requestBound) {
        const acceptance = error.acceptance.map(item => error.passed ? item : { ...item, testFile: 'requirements.test.mjs' });
        return reply(cursor.retry = { status: 'missing-test-cases', passed: error.passed,
          missing: error.missing, runner: 'node:test', nextCall: { action: 'review', acceptance } });
      }
      if (!header.submit || error.code !== 'REX_MISSING_REVIEW_RECEIPT') throw error;
      return reply(cursor.retry = { status: 'missing-test-receipt', verification: header.verification, nextCall });
    }
    cursor = null;
    return reply(done);
  };
}
