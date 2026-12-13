import { REQUIREMENTS_DECISION_KIND } from '../../../../../rex-harness/src/index.mjs';

// AIOS 自己声明测试场景，Rex 的公开入口负责校验需求契约。
export function readyDecision(acceptanceCriteria, kind = 'implementation.ready') {
  const decisionRef = 'artifact:accepted-behavior';
  return {
    schemaVersion: 1, kind: REQUIREMENTS_DECISION_KIND, decisionRef, acceptanceCriteria,
    nonGoals: ['Do not change unrelated modules'],
    firstSlice: { outcome: acceptanceCriteria[0], verification: 'Run the named Node tests' },
    readiness: {
      status: 'ready',
      decisions: [{
        id: 'scope', dependsOn: [], status: 'resolved', impact: 'critical',
        rationale: 'The caller supplied the acceptance criteria', evidenceRefs: [decisionRef],
      }],
      walkthroughs: { happyPath: ['artifact:success-case'], failurePath: ['artifact:failure-case'] },
      feasibility: { status: 'supported', evidenceRefs: ['artifact:local-test-entry'] },
      alignment: { status: 'confirmed', evidenceRefs: ['intent:confirmed-scope'] },
    },
    observations: [{ kind, evidenceRefs: [decisionRef] }],
  };
}
