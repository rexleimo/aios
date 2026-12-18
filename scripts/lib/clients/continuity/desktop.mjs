import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

// Desktop can start a turn with a typed delegation instead of a user message.
// The rollout format is optional. Refuse unknown layouts and never search
// other sessions, infer a prompt from a tool command, or replay history.
function readAt(fd, position, limit) {
  const bytes = Buffer.alloc(limit);
  const n = fs.readSync(fd, bytes, 0, limit, position);
  return bytes.toString('utf8', 0, n);
}

function inside(parent, child) {
  const rel = path.relative(parent, child);
  return rel !== '..' && !rel.startsWith('..' + path.sep) && !path.isAbsolute(rel);
}

export function desktopTask(event, projectRoot = event?.cwd) {
  const { session_id: id, turn_id: turn, transcript_path: file } = event;
  if (!id || !turn || !file || !path.isAbsolute(file) || event.agent_id) return;
  let fd;
  try {
    const dir = fs.realpathSync(path.join(process.env.CODEX_HOME || path.join(os.homedir(), '.codex'), 'sessions'));
    const actual = fs.realpathSync(file);
    const rel = path.relative(dir, actual);
    if (rel.startsWith('..') || path.isAbsolute(rel) || !path.basename(actual).endsWith('-' + id + '.jsonl')) return;
    fd = fs.openSync(actual, 'r');
    const stat = fs.fstatSync(fd);
    if (!stat.isFile()) return;
    const head = readAt(fd, 0, Math.min(128 * 1024, stat.size));
    const first = JSON.parse(head.split('\n', 1)[0]);
    const meta = first.payload;
    if (first.type !== 'session_meta' || meta.id !== id || meta.originator !== 'Codex Desktop'
      || !path.isAbsolute(meta.cwd) || !path.isAbsolute(event.cwd || '') || !path.isAbsolute(projectRoot || '')) return;
    const realMeta = fs.realpathSync(meta.cwd);
    const realRoot = fs.realpathSync(projectRoot);
    const realEvent = fs.realpathSync(event.cwd);
    if (!inside(realRoot, realMeta) || !inside(realMeta, realEvent)) return;
    const size = Math.min(512 * 1024, stat.size);
    const tail = readAt(fd, stat.size - size, size);
    for (const line of tail.split('\n').reverse()) {
      if (!line.includes('"FunctionCallOutput"') || !line.includes('"codex_app"') || !line.includes(turn)) continue;
      let parsed;
      try { parsed = JSON.parse(line); } catch { continue; }
      const { type, payload } = parsed || {};
      const item = payload?.item;
      if (type !== 'event_msg' || payload.type !== 'item_completed' || payload.thread_id !== id || payload.turn_id !== turn
        || item?.type !== 'FunctionCallOutput' || item.namespace !== 'codex_app'
        || !['create_thread', 'send_message_to_thread'].includes(item.name)
        || typeof item.output !== 'string') continue;
      const match = /^<codex_delegation>\s*<source_thread_id>[\da-f-]+<\/source_thread_id>\s*<input>([\s\S]+)<\/input>\s*<\/codex_delegation>$/iu.exec(item.output);
      if (match) return match[1].trim();
    }
  } catch { /* Missing or incomplete transcripts leave native submission untouched. */ }
  finally { if (fd !== undefined) fs.closeSync(fd); }
}
