import path from 'node:path';

// Only send structured test-runner events. Raw stdout/stderr and assertion values
// may contain private data and are not part of the desktop protocol.
export default async function* reporter(source) {
  for await (const { type, data } of source) {
    const file = data.file && path.relative(process.cwd(), data.file).replaceAll('\\', '/');
    let event;
    if (type === 'test:summary') {
      event = { type: file ? 'counts' : 'summary', file, counts: data.counts, success: data.success };
    } else if (type === 'test:fail' && !data.todo && !data.skip) {
      const code = data.details?.error?.cause?.code || data.details?.error?.code;
      event = { type: 'failure', file, line: data.line, code: /^ERR_[A-Z_]{1,60}$/.test(code) ? code : 'TEST_FAILURE' };
    } else if ((type === 'test:dequeue' || type === 'test:complete') && file &&
      data.nesting === 0 && data.name?.replaceAll('\\', '/') === file) {
      event = { type: type === 'test:dequeue' ? 'start' : 'end', file,
        success: data.details?.passed, ms: Math.round(data.details?.duration_ms || 0) };
    }
    if (event) yield JSON.stringify(event) + '\n';
  }
}
