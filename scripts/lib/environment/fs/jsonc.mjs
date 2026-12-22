// JSONC lexical helpers and lossless editor shared by config readers/hooks.
// Comments and trailing commas are accepted for parsing while edits keep original bytes.

export function skipJsoncString(text, start) {
  let i = start + 1;
  while (i < text.length) {
    const ch = text[i];
    if (ch === '\\') { i += 2; continue; }
    if (ch === '"') return i + 1;
    i += 1;
  }
  throw new Error('unterminated JSONC string');
}

export function skipJsoncTrivia(text, index) {
  let i = index;
  while (i < text.length) {
    const ch = text[i];
    if (/\s/u.test(ch)) { i += 1; continue; }
    if (ch === '/' && text[i + 1] === '/') {
      i += 2;
      while (i < text.length && text[i] !== '\n') i += 1;
      continue;
    }
    if (ch === '/' && text[i + 1] === '*') {
      const end = text.indexOf('*/', i + 2);
      if (end < 0) throw new Error('unterminated JSONC block comment');
      i = end + 2;
      continue;
    }
    break;
  }
  return i;
}

export function stripJsoncComments(text) {
  const source = String(text ?? '');
  let out = '';
  let i = 0;
  while (i < source.length) {
    const ch = source[i];
    if (ch === '"') {
      const end = skipJsoncString(source, i);
      out += source.slice(i, end);
      i = end;
      continue;
    }
    if (ch === '/' && source[i + 1] === '/') {
      while (i < source.length && source[i] !== '\n') { out += ' '; i += 1; }
      continue;
    }
    if (ch === '/' && source[i + 1] === '*') {
      const end = source.indexOf('*/', i + 2);
      if (end < 0) throw new Error('unterminated JSONC block comment');
      for (let k = i; k < end + 2; k += 1) out += source[k] === '\n' ? '\n' : ' ';
      i = end + 2;
      continue;
    }
    out += ch;
    i += 1;
  }
  return out;
}

function stripTrailingCommas(text) {
  let out = '';
  let i = 0;
  while (i < text.length) {
    const ch = text[i];
    if (ch === '"') {
      const end = skipJsoncString(text, i);
      out += text.slice(i, end);
      i = end;
      continue;
    }
    if (ch === ',') {
      let j = i + 1;
      while (j < text.length && /\s/u.test(text[j])) j += 1;
      if (text[j] === '}' || text[j] === ']') {
        out += ' ';
        i += 1;
        continue;
      }
    }
    out += ch;
    i += 1;
  }
  return out;
}

export function parseJsoncValue(text) {
  const source = String(text ?? '');
  if (!source.trim()) throw new Error('empty JSONC document');
  return JSON.parse(stripTrailingCommas(stripJsoncComments(source)));
}

// Lossless JSONC hook editor: comments, key order, and untouched bytes stay intact.
// Only the managed hook command string (or array entry) is inserted or replaced.
function parseValue(text, start, depth) {
  if (depth > 200) throw new Error('JSONC nesting too deep');
  const i = skipJsoncTrivia(text, start);
  const ch = text[i];
  if (ch === undefined) throw new Error('unexpected end of JSONC');
  if (ch === '{') {
    const members = [];
    let j = i + 1;
    while (true) {
      j = skipJsoncTrivia(text, j);
      if (text[j] === '}') {
        return { type: 'object', start: i, end: j + 1, members };
      }
      if (text[j] !== '"') throw new Error(`expected JSONC key at ${j}`);
      const keyStart = j;
      const keyEnd = skipJsoncString(text, j);
      const key = JSON.parse(text.slice(keyStart, keyEnd));
      j = skipJsoncTrivia(text, keyEnd);
      if (text[j] !== ':') throw new Error(`missing JSONC colon at ${j}`);
      const valueNode = parseValue(text, j + 1, depth + 1);
      members.push({ key, keyStart, keyEnd, valueStart: valueNode.start, valueEnd: valueNode.end, valueNode });
      j = skipJsoncTrivia(text, valueNode.end);
      if (text[j] === ',') { j += 1; continue; }
      if (text[j] === '}') return { type: 'object', start: i, end: j + 1, members };
      throw new Error(`expected JSONC comma or } at ${j}`);
    }
  }
  if (ch === '[') {
    const elements = [];
    let j = i + 1;
    while (true) {
      j = skipJsoncTrivia(text, j);
      if (text[j] === ']') {
        return { type: 'array', start: i, end: j + 1, elements };
      }
      const node = parseValue(text, j, depth + 1);
      elements.push({ start: node.start, end: node.end, node });
      j = skipJsoncTrivia(text, node.end);
      if (text[j] === ',') { j += 1; continue; }
      if (text[j] === ']') return { type: 'array', start: i, end: j + 1, elements };
      throw new Error(`expected JSONC comma or ] at ${j}`);
    }
  }
  if (ch === '"') {
    const end = skipJsoncString(text, i);
    return { type: 'string', start: i, end, value: JSON.parse(text.slice(i, end)) };
  }
  let j = i;
  while (j < text.length && !/[\s,\]}/]/.test(text[j])) j += 1;
  if (j === i) throw new Error(`invalid JSONC value at ${i}`);
  const raw = text.slice(i, j);
  if (raw === 'true') return { type: 'literal', start: i, end: j, value: true };
  if (raw === 'false') return { type: 'literal', start: i, end: j, value: false };
  if (raw === 'null') return { type: 'literal', start: i, end: j, value: null };
  const value = Number(raw);
  if (!Number.isFinite(value)) throw new Error(`invalid JSONC literal ${raw}`);
  return { type: 'literal', start: i, end: j, value };
}

export function parseJsonc(text) {
  const node = parseValue(String(text ?? ''), 0, 0);
  return node;
}

export function member(node, key) {
  if (!node || node.type !== 'object') return null;
  return node.members.find((entry) => entry.key === key) || null;
}

function lineIndentAt(text, index) {
  const lineStart = text.lastIndexOf('\n', index) + 1;
  return text.slice(lineStart, index).match(/^[ \t]*/)?.[0] || '';
}

function detectUnit(text, node) {
  if (node.type === 'object' && node.members.length > 0) {
    const firstIndent = lineIndentAt(text, node.members[0].keyStart);
    const base = lineIndentAt(text, node.start);
    if (firstIndent.length > base.length && firstIndent.startsWith(base)) return firstIndent.slice(base.length);
  }
  return '  ';
}

function hasCommaBetween(text, from, to) {
  let i = from;
  while (i < to) {
    i = skipJsoncTrivia(text, i);
    if (i >= to) return false;
    if (text[i] === ',') return true;
    i += 1;
  }
  return false;
}

function insertIntoContainer(text, container, memberText) {
  const close = container.end - 1;
  const isObject = container.type === 'object';
  const items = isObject ? container.members : container.elements;
  const baseIndent = lineIndentAt(text, container.start);
  const unit = detectUnit(text, container);
  const closeIndent = lineIndentAt(text, close);
  const inner = text.slice(container.start + 1, close);

  if (items.length === 0) {
    const childIndent = `${baseIndent}${unit}`;
    if (!inner.includes('\n')) {
      return `${text.slice(0, container.start + 1)}\n${childIndent}${memberText}\n${baseIndent}${text.slice(close)}`;
    }
    const prefix = inner.replace(/[ \t]*$/, '');
    return `${text.slice(0, container.start + 1)}${prefix}${childIndent}${memberText}\n${baseIndent}${text.slice(close)}`;
  }

  const lastItem = items[items.length - 1];
  const lastEnd = isObject ? lastItem.valueEnd : lastItem.end;
  const hasComma = hasCommaBetween(text, lastEnd, close);
  const singleLine = !text.slice(container.start, container.end).includes('\n');
  if (singleLine) {
    const insertion = hasComma ? ` ${memberText}` : `, ${memberText}`;
    return `${text.slice(0, close)}${insertion}${text.slice(close)}`;
  }

  let next = text;
  let closePos = close;
  if (!hasComma) {
    next = `${text.slice(0, lastEnd)},${text.slice(lastEnd)}`;
    closePos += 1;
  }
  const firstStart = isObject ? items[0].keyStart : items[0].start;
  const firstIndent = lineIndentAt(next, firstStart);
  const childIndent = firstIndent.length > baseIndent.length ? firstIndent : `${baseIndent}${unit}`;
  const finalCloseIndent = lineIndentAt(next, closePos);
  let head = next.slice(0, closePos);
  const tail = next.slice(closePos);
  const closingPrefix = `\n${finalCloseIndent}`;
  if (head.endsWith(closingPrefix)) head = head.slice(0, -closingPrefix.length);
  return `${head}\n${childIndent}${memberText}\n${finalCloseIndent}${tail}`;
}

function stringValueOf(node, start, end) {
  if (!node || node.type !== 'string') return null;
  return { value: node.value, start, end };
}

function nestedHookCommand(node) {
  if (!node || node.type !== 'object') return null;
  const hooks = member(node, 'hooks');
  if (!hooks || hooks.valueNode.type !== 'array') return null;
  for (const element of hooks.valueNode.elements) {
    if (element.node.type !== 'object') continue;
    const command = member(element.node, 'command');
    const commandValue = command ? stringValueOf(command.valueNode, command.valueStart, command.valueEnd) : null;
    if (commandValue) return { commandValue, element: element.node, entry: node, matcher: member(node, 'matcher') };
  }
  return null;
}

function replaceEntryNode(text, node, entry) {
  return `${text.slice(0, node.start)}${JSON.stringify(entry)}${text.slice(node.end)}`;
}

function applyOne(raw, spec) {
  const { eventName, matcher = '', command, match, claude } = spec;
  let text = raw;
  if (!text.trim()) text = '{}\n';
  let root = parseJsonc(text);
  if (root.type !== 'object') throw new Error('settings root must be an object');
  const newEntry = claude
    ? { matcher, hooks: [{ type: 'command', command }] }
    : { matcher: '', command };

  let hooksMember = member(root, 'hooks');
  if (!hooksMember) {
    const hooksText = `"hooks": ${JSON.stringify({ [eventName]: [newEntry] })}`;
    return { text: insertIntoContainer(text, root, hooksText), action: 'add' };
  }
  if (hooksMember.valueNode.type !== 'object') {
    const hooksText = JSON.stringify({ [eventName]: [newEntry] });
    return { text: `${text.slice(0, hooksMember.valueStart)}${hooksText}${text.slice(hooksMember.valueEnd)}`, action: 'add' };
  }
  let eventMember = member(hooksMember.valueNode, eventName);
  if (!eventMember) {
    const eventText = `${JSON.stringify(eventName)}: ${JSON.stringify([newEntry])}`;
    return { text: insertIntoContainer(text, hooksMember.valueNode, eventText), action: 'add' };
  }
  if (eventMember.valueNode.type !== 'array') {
    const eventText = JSON.stringify([newEntry]);
    return { text: `${text.slice(0, eventMember.valueStart)}${eventText}${text.slice(eventMember.valueEnd)}`, action: 'add' };
  }
  const arrayNode = eventMember.valueNode;
  for (const element of arrayNode.elements) {
    const node = element.node;
    if (node.type !== 'object') continue;
    if (claude) {
      const nested = nestedHookCommand(node);
      if (nested) {
        if (!match(nested.commandValue.value)) continue;
        const edits = [];
        if (nested.commandValue.value !== command) {
          edits.push({ start: nested.commandValue.start, end: nested.commandValue.end, text: JSON.stringify(command) });
        }
        if (matcher) {
          const m = member(nested.entry, 'matcher');
          if (!m || m.valueNode.type !== 'string') {
            return { text: replaceEntryNode(text, nested.entry, newEntry), action: 'update' };
          }
          if (m.valueNode.value !== matcher) {
            edits.push({ start: m.valueStart, end: m.valueEnd, text: JSON.stringify(matcher) });
          }
        }
        if (edits.length === 0) return { text, action: 'skip' };
        let next = text;
        for (const edit of edits.sort((a, b) => b.start - a.start)) {
          next = `${next.slice(0, edit.start)}${edit.text}${next.slice(edit.end)}`;
        }
        return { text: next, action: 'update' };
      }
      const top = member(node, 'command');
      const topValue = top ? stringValueOf(top.valueNode, top.valueStart, top.valueEnd) : null;
      if (topValue && match(topValue.value)) {
        return { text: replaceEntryNode(text, node, newEntry), action: 'update' };
      }
    } else {
      const top = member(node, 'command');
      const topValue = top ? stringValueOf(top.valueNode, top.valueStart, top.valueEnd) : null;
      if (!topValue || !match(topValue.value)) continue;
      if (topValue.value === command) return { text, action: 'skip' };
      return {
        text: `${text.slice(0, topValue.start)}${JSON.stringify(command)}${text.slice(topValue.end)}`,
        action: 'update',
      };
    }
  }
  return { text: insertIntoContainer(text, arrayNode, JSON.stringify(newEntry)), action: 'add' };
}

export function applyHookCommand(raw, spec) {
  // Sequential invocation allows an invalid pre-existing file to follow the
  // historical "start from an empty object" fallback in ensureHook.
  return applyOne(raw, spec);
}
