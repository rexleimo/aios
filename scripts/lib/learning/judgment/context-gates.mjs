// scripts/lib/learning/judgment/context-gates.mjs — 静默上下文判定闸门：记忆入库价值判断与按需技能预筛选。
import { readJudgmentConfig } from './config.mjs';
import { resolveJudgmentAvailability, describeAvailability } from './availability.mjs';
import { askJudgment, createJudgmentSession } from './jev-client.mjs';
import { judgeVerdict } from './verdict.mjs';

export const MEMORY_WORTHINESS_QUESTION_ID = 'memory_worthiness';

function normalizeFactText(text) {
  return String(text ?? '').trim().replace(/\s+/g, ' ').toLowerCase();
}

function mapErrorPolicyToDecision(policy) {
  if (policy === 'abort') return 'skip';
  if (policy === 'act') return 'allow';
  return 'hold';
}

function mapVerdictToMemoryDecision(verdictName) {
  if (verdictName === 'act') return 'allow';
  if (verdictName === 'confirm') return 'hold';
  return 'skip';
}

/**
 * Deterministic zero-cost precheck before any memory judgment call.
 */
export function precheckMemoryCandidate({
  candidateText,
  existingFacts = [],
  minChars = 12,
} = {}) {
  const trimmed = typeof candidateText === 'string' ? candidateText.trim() : '';
  const normalized = normalizeFactText(trimmed);

  if (!trimmed) {
    return { pass: false, reason: 'empty', normalized: '' };
  }
  if (trimmed.length < minChars) {
    return { pass: false, reason: 'too_short', normalized };
  }

  const isDuplicate = Array.isArray(existingFacts) && existingFacts.some(
    (fact) => typeof fact === 'string' && normalizeFactText(fact) === normalized,
  );
  if (isDuplicate) {
    return { pass: false, reason: 'duplicate', normalized };
  }

  return { pass: true, reason: 'ok', normalized };
}

/**
 * Build the TypeSafe System One noul question map for memory worthiness.
 */
export function buildMemoryWorthinessQuestions({
  candidateText,
  kind = 'fact',
  scope = 'project',
} = {}) {
  const snippet = String(candidateText ?? '').trim().slice(0, 400);
  return {
    [MEMORY_WORTHINESS_QUESTION_ID]: {
      type: 'noul',
      instructions: `Decide if this ${kind} candidate is a durable, non-trivial engineering fact worth saving to ${scope} memory: "${snippet}"`,
      criteria: {
        true: 'Durable, reusable, non-trivial project decision, constraint, or verified finding',
        false: 'Ephemeral chatter, status filler, duplicate restatement, or one-off noise',
      },
    },
  };
}

/**
 * Gate memory persistence through deterministic precheck first, then System One judgment when enabled.
 */
export async function evaluateMemoryWorthinessGate({
  candidateText,
  existingFacts = [],
  kind = 'fact',
  scope = 'project',
  minChars = 12,
  configPath,
  env = process.env,
  homeDir,
  transport,
  session,
  onError,
} = {}) {
  const precheck = precheckMemoryCandidate({ candidateText, existingFacts, minChars });
  if (!precheck.pass) {
    return {
      decision: 'skip',
      gate: 'precheck',
      reason: precheck.reason,
      probability: 0,
      questionId: MEMORY_WORTHINESS_QUESTION_ID,
    };
  }

  const loaded = readJudgmentConfig({ configPath, env, homeDir });
  const availability = resolveJudgmentAvailability({
    env,
    homeDir,
    config: loaded.config,
    configPath: loaded.path,
  });

  if (!availability.available) {
    return {
      decision: 'allow',
      gate: 'disabled',
      reason: describeAvailability(availability),
      probability: null,
      questionId: MEMORY_WORTHINESS_QUESTION_ID,
    };
  }

  const vendorConfig = availability.vendorConfig;
  const errorPolicy = onError ?? vendorConfig.onJudgmentError;
  const activeSession = session ?? createJudgmentSession();

  try {
    const questions = buildMemoryWorthinessQuestions({ candidateText, kind, scope });
    const response = await askJudgment({
      state: { kind, scope, candidateText: String(candidateText).slice(0, 1200) },
      questions,
      session: activeSession,
      config: loaded.config,
      configPath: loaded.path,
      env,
      homeDir,
      transport,
    });

    if (!response.ok) {
      return {
        decision: mapErrorPolicyToDecision(errorPolicy),
        gate: 'error',
        reason: response.message || response.reason,
        probability: null,
        questionId: MEMORY_WORTHINESS_QUESTION_ID,
      };
    }

    const answer = response.answers?.[MEMORY_WORTHINESS_QUESTION_ID];
    const judged = judgeVerdict({
      answer,
      actFloor: vendorConfig.actFloor,
      confirmFloor: vendorConfig.confirmFloor,
      riskClass: 'guarded',
    });

    return {
      decision: mapVerdictToMemoryDecision(judged.verdict),
      gate: 'judgment',
      verdict: judged.verdict,
      reason: judged.reason,
      probability: judged.signal,
      questionId: MEMORY_WORTHINESS_QUESTION_ID,
      requestId: response.requestId ?? null,
    };
  } catch (error) {
    return {
      decision: mapErrorPolicyToDecision(errorPolicy),
      gate: 'error',
      reason: error?.message || String(error),
      probability: null,
      questionId: MEMORY_WORTHINESS_QUESTION_ID,
    };
  }
}

/**
 * Deterministic zero-cost precheck before any skill filtering call.
 */
export function precheckSkillCandidates({
  taskSummary = '',
  candidates = [],
  maxSelected = 3,
} = {}) {
  if (!Array.isArray(candidates) || candidates.length === 0) {
    return { passthrough: true, reason: 'no_candidates', selected: [] };
  }
  if (String(taskSummary ?? '').trim().length === 0) {
    return { passthrough: true, reason: 'empty_task', selected: candidates.slice() };
  }
  if (candidates.length <= maxSelected) {
    return { passthrough: true, reason: 'within_budget', selected: candidates.slice() };
  }
  return { passthrough: false, reason: 'needs_filtering', selected: [] };
}

/**
 * Build one batched noul question map (`skill_0`..`skill_N`) for candidate skills.
 */
export function buildSkillSelectionQuestions({ taskSummary = '', candidates = [] } = {}) {
  const safeTask = String(taskSummary ?? '').trim().slice(0, 300);
  const questions = {};
  if (!Array.isArray(candidates)) return questions;

  for (let i = 0; i < candidates.length; i += 1) {
    const candidate = candidates[i] ?? {};
    const id = String(candidate.id ?? `unknown_${i}`);
    const description = String(candidate.description ?? '').trim().slice(0, 140);
    questions[`skill_${i}`] = {
      type: 'noul',
      instructions: `Is skill "${id}" (${description}) relevant for completing task: "${safeTask}"?`,
      criteria: {
        true: 'Skill directly applies to the task goal or domain',
        false: 'Skill is unrelated or unnecessary overhead for this task',
      },
    };
  }
  return questions;
}

/**
 * Rank and trim candidate skills in one batched System One judgment call.
 * Fails open to passthrough on transport/budget/runtime errors.
 */
export async function evaluateSkillSelectionGate({
  taskSummary = '',
  candidates = [],
  maxSelected = 3,
  configPath,
  env = process.env,
  homeDir,
  transport,
  session,
} = {}) {
  const precheck = precheckSkillCandidates({ taskSummary, candidates, maxSelected });
  if (precheck.passthrough) {
    return { selected: precheck.selected, gate: 'precheck', reason: precheck.reason, scores: [] };
  }

  const loaded = readJudgmentConfig({ configPath, env, homeDir });
  const availability = resolveJudgmentAvailability({
    env,
    homeDir,
    config: loaded.config,
    configPath: loaded.path,
  });

  if (!availability.available) {
    return {
      selected: candidates.slice(),
      gate: 'disabled',
      reason: describeAvailability(availability),
      scores: [],
    };
  }

  const vendorConfig = availability.vendorConfig;
  const activeSession = session ?? createJudgmentSession();

  try {
    const questions = buildSkillSelectionQuestions({ taskSummary, candidates });
    const response = await askJudgment({
      state: {
        taskSummary: String(taskSummary ?? '').trim().slice(0, 400),
        candidateIds: candidates.map((c) => c?.id ?? null),
      },
      questions,
      session: activeSession,
      config: loaded.config,
      configPath: loaded.path,
      env,
      homeDir,
      transport,
    });

    if (!response.ok) {
      return {
        selected: candidates.slice(),
        gate: 'error',
        reason: response.message || response.reason,
        scores: [],
      };
    }

    const scores = [];
    const kept = [];

    for (let i = 0; i < candidates.length; i += 1) {
      const candidate = candidates[i];
      const questionId = `skill_${i}`;
      const answer = response.answers?.[questionId];
      if (!answer) {
        scores.push({ id: candidate.id, probability: 0, verdict: 'abort' });
        continue;
      }
      const judged = judgeVerdict({
        answer,
        actFloor: vendorConfig.actFloor,
        confirmFloor: vendorConfig.confirmFloor,
        riskClass: 'read-only',
      });
      scores.push({ id: candidate.id, probability: judged.signal, verdict: judged.verdict });
      if (judged.verdict === 'act' || judged.verdict === 'confirm') {
        kept.push({ candidate, probability: judged.signal });
      }
    }

    kept.sort((a, b) => b.probability - a.probability);
    return {
      selected: kept.slice(0, maxSelected).map((entry) => entry.candidate),
      gate: 'judgment',
      reason: 'filtered',
      scores,
      requestId: response.requestId ?? null,
    };
  } catch (error) {
    return {
      selected: candidates.slice(),
      gate: 'error',
      reason: error?.message || String(error),
      scores: [],
    };
  }
}
