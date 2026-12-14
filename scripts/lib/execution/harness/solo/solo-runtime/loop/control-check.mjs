import { buildPauseOutcome, buildStopOutcome, persistIterationState } from '../support/state.mjs';

export async function handleLoopControlRequest({
  rootDir,
  sessionId,
  iteration,
  summary,
  control,
  checkpointWriter,
  runHook,
  lifecycleHooks,
  recordIterationEvent,
} = {}) {
  if (control?.stopRequested === true) {
    summary = await persistIterationState({
      rootDir,
      sessionId,
      summary,
      outcome: buildStopOutcome({ sessionId, iteration }),
      checkpointWriter,
    });

    await runHook({
      rootDir,
      sessionId,
      hook: 'onSessionEnd',
      phase: 'session-end',
      iteration,
      callback: lifecycleHooks?.onSessionEnd,
      payload: {
        rootDir,
        sessionId,
        objective: summary.objective,
        iteration,
        summary,
        stoppedByControl: true,
        reason: 'control-stop-request',
      },
    });

    return {
      handled: true,
      summary,
      result: {
        summary,
        stoppedByControl: true,
        pausedByControl: false,
      },
    };
  }

  if (control?.pauseRequested === true) {
    const reason = String(control.reason || '').trim();

    summary = await persistIterationState({
      rootDir,
      sessionId,
      summary,
      outcome: buildPauseOutcome({ sessionId, iteration, reason }),
      checkpointWriter,
    });

    await recordIterationEvent?.({
      iteration,
      status: 'paused',
      reason: reason || 'operator-pause',
    });

    return {
      handled: true,
      summary,
      result: {
        summary,
        stoppedByControl: false,
        pausedByControl: true,
      },
    };
  }

  return { handled: false, summary };
}
