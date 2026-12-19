import { newId, nowIso } from './store.mjs';

export function createTriggerService({ store, notify }) {
  function createTrigger(input = {}) {
    const kind = String(input.kind || 'reminder');
    const title = String(input.title || '').trim();
    if (!title) return { ok: false, status: 400, error: 'title-required' };
    if (kind !== 'reminder') return { ok: false, status: 400, error: 'unsupported-trigger-kind' };
    const dueMs = Date.parse(String(input.dueAt || ''));
    if (!Number.isFinite(dueMs)) return { ok: false, status: 400, error: 'invalid-dueAt' };
    const trigger = {
      id: newId('trigger'),
      kind,
      title: store.redact(title.slice(0, 160)),
      prompt: store.redact(String(input.prompt || title)),
      dueAt: new Date(dueMs).toISOString(),
      repeat: input.repeat === 'daily' ? 'daily' : 'once',
      enabled: true,
      createdBy: 'user',
      firedAt: null,
      createdAt: nowIso(),
    };
    store.state.triggers.push(trigger);
    store.audit('trigger-created', { triggerId: trigger.id, kind });
    store.save();
    return { ok: true, status: 201, trigger };
  }

  function patchTrigger(triggerId, patch = {}) {
    const trigger = store.state.triggers.find((item) => item.id === triggerId);
    if (!trigger) return { ok: false, status: 404, error: 'trigger-not-found' };
    let nextDueAt;
    if (patch.dueAt !== undefined) {
      const dueMs = Date.parse(String(patch.dueAt));
      if (!Number.isFinite(dueMs)) return { ok: false, status: 400, error: 'invalid-dueAt' };
      nextDueAt = new Date(dueMs).toISOString();
    }
    if (nextDueAt !== undefined) {
      trigger.dueAt = nextDueAt;
      trigger.firedAt = null;
    }
    if (typeof patch.enabled === 'boolean') {
      trigger.enabled = patch.enabled;
      if (patch.enabled) trigger.firedAt = null;
    }
    if (typeof patch.title === 'string' && patch.title.trim()) trigger.title = store.redact(patch.title.trim().slice(0, 160));
    if (typeof patch.prompt === 'string') trigger.prompt = store.redact(patch.prompt);
    trigger.updatedAt = nowIso();
    store.save();
    return { ok: true, status: 200, trigger };
  }

  function fireTrigger(trigger, nowMs) {
    if (!trigger.enabled || trigger.firedAt) return null;
    const dueMs = Date.parse(trigger.dueAt);
    if (!Number.isFinite(dueMs) || dueMs > nowMs) return null;
    trigger.firedAt = nowIso();
    trigger.lastFiredAt = trigger.firedAt;
    if (trigger.repeat === 'daily') {
      const next = new Date(dueMs);
      do { next.setDate(next.getDate()+1); } while (next.getTime() <= nowMs);
      trigger.dueAt = next.toISOString();
      trigger.firedAt = null;
    } else {
      trigger.enabled = false;
    }
    trigger.updatedAt = nowIso();
    const item = {
      id: newId('inbox'),
      kind: 'proactive',
      title: `提醒：${trigger.title}`,
      body: trigger.prompt,
      triggerId: trigger.id,
      status: 'open',
      read: false,
      createdAt: nowIso(),
    };
    store.state.inbox.push(item);
    store.audit('trigger-fired', { triggerId: trigger.id, inboxId: item.id });
    store.save();
    notify?.('AIOS Bot 提醒', item.title);
    return item;
  }

  function tick(nowMs = Date.now()) {
    const fired = [];
    for (const trigger of store.state.triggers) {
      const item = fireTrigger(trigger, nowMs);
      if (item) fired.push(item);
    }
    return fired;
  }

  let timer = null;
  function start() {
    if (timer) return;
    timer = setInterval(() => {
      try { tick(); } catch {}
    }, 120);
    timer.unref?.();
    tick();
  }

  function stop() {
    if (timer) clearInterval(timer);
    timer = null;
  }

  return { createTrigger, patchTrigger, tick, start, stop };
}
