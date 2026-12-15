import path from 'node:path';

// Emit actual node:test outcomes. Exclude file-level load errors, skips and empty scripts.
export default async function* events(stream) {
  const passed = [], failed = [];
  let success = null;
  for await (const { type, data } of stream) {
    if (type === 'test:summary' && !data.file) success = data.success;
    if (data.details?.type !== 'test' || data.skip !== undefined || data.todo !== undefined) continue;
    if (!data.file || !data.line) continue;
    const file = path.relative(process.cwd(), data.file);
    if (data.line === 1 && data.column === 1 && data.name === file) continue;
    const id = { file: file.split(path.sep).join('/'), line: data.line, column: data.column, name: data.name };
    if (type === 'test:pass') passed.push(id);
    if (type === 'test:fail' && data.details.error?.failureType === 'testCodeFailure') failed.push(id);
  }
  yield JSON.stringify({ success, passed, failed });
}
