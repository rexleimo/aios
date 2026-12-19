const keys = ['passed', 'failed', 'skipped', 'cancelled', 'todo'];
export function trackProgress(run, files, log) {
  const included = new Set(files);
  const done = new Set();
  const counted = new Set();
  let summary = false;
  function consume({ type, file, counts, success, line, code, ms }) {
    if (summary) throw new Error('event-after-summary');
    if (type === 'summary' || type === 'counts') {
      if (type === 'counts' && (!included.has(file) || counted.has(file))) return;
      for (const key of keys) {
        if (!Number.isSafeInteger(counts[key]) || counts[key] < 0) throw new Error('invalid-count');
        run[key] = type === 'counts' ? run[key] + counts[key] : counts[key];
      }
      if (type === 'summary') {
        summary = true;
        run.success = success === true && counts.tests > 0 && !counts.failed && !counts.cancelled
          && counts.tests === keys.reduce((n, key) => n + counts[key], 0);
      } else counted.add(file);
      return;
    }
    if (!included.has(file)) return;
    if (type === 'start' && !run.active.includes(file)) {
      run.active.push(file);
      log('→ ' + file);
    } else if (type === 'end' && !done.has(file)) {
      done.add(file);
      run.completed = done.size;
      run.active = run.active.filter(name => name !== file);
      log((success ? '✓ ' : '✗ ') + file + '  ' + Number(ms) + ' ms');
      if (!success && run.failures.length < 50 && !run.failures.some(f=>f.startsWith(file+':'))) run.failures.push(file);
    } else if (type === 'failure') {
      const where = file + ':' + (Number(line) || 1) + ' ' + (/^ERR_[A-Z_]{1,60}$/.test(code) ? code : 'TEST_FAILURE');
      if (run.failures.length < 50) run.failures.push(where);
      log('✗ ' + where);
    }
  }
  return { consume, verified: () => summary && run.success && done.size === included.size && !run.failures.length };
}
