// scripts/lib/clients/mcp/formats/json-editor.mjs — JSON 落点的**文本级**增删。
//
// 为什么不复用 codemap 的 `writeJsonConfig`：它整份 `JSON.stringify(parsed, null, 2)` 重排
// （`codemap/targets/mcp-targets/json.mjs:38`），对**我们自己**的文件没问题，但本控制台的门是
// 「卸掉一个条目后，文件的其余字节不变」（ADR 0008 验收 2）。重排会让别人手写的条目换行、
// 缩进、键序全变——那是「管理」名义下的格式化破坏。所以这里只做定点手术：
//   · 插入 = 在目标桶的成员末尾追加一段文本；
//   · 删除 = 精确抹掉那一段（含它自己那一个逗号与其后空白），其余字节原样保留；
//   · 任何一次改动之后都必须 `JSON.parse` 通过，不过就**不写**（回退由调用方的备份负责）。
//
// 归属判定不在这一层：谁的名字能删是 w3 账本的事，这里只提供机械能力。
import { isDeepStrictEqual } from 'node:util';

import { skipJsoncString, skipJsoncTrivia } from '../../../environment/fs/jsonc.mjs';

function rootObjectStart(text) {
  let i = 0;
  while (i < text.length) {
    i = skipJsoncTrivia(text, i);
    if (text[i] === '{') return i;
    if (i >= text.length) break;
    i += 1;
  }
  return -1;
}

/** 返回从 `start` 开始的 JSON/JSONC 值的结束下标（不含）。 */
export function scanValueEnd(text, start) {
  const i = skipJsoncTrivia(text, start);
  const ch = text[i];
  if (ch === undefined) throw new Error('empty JSON value');
  if (ch === '"') return skipJsoncString(text, i);
  if (ch === '{' || ch === '[') {
    const closer = ch === '{' ? '}' : ']';
    let cursor = i;
    let depth = 0;
    while (cursor < text.length) {
      const c = text[cursor];
      if (c === '"') { cursor = skipJsoncString(text, cursor); continue; }
      if (c === '/' && (text[cursor + 1] === '/' || text[cursor + 1] === '*')) {
        cursor = skipJsoncTrivia(text, cursor);
        continue;
      }
      if (c === '{' || c === '[') depth += 1;
      else if (c === '}' || c === ']') {
        depth -= 1;
        if (depth === 0) {
          if (c !== closer) throw new Error(`JSON bracket mismatch at ${cursor}`);
          return cursor + 1;
        }
      }
      cursor += 1;
    }
    throw new Error('unbalanced JSON brackets');
  }
  let cursor = i;
  while (cursor < text.length) {
    const c = text[cursor];
    if (c === ',' || c === ']' || c === '}' || /\s/u.test(c)) break;
    if (c === '/' && (text[cursor + 1] === '/' || text[cursor + 1] === '*')) break;
    cursor += 1;
  }
  if (cursor === i) throw new Error(`invalid JSON value at ${i}`);
  return cursor;
}

/**
 * 列出某个对象（`objStart` 指向 `{`）的直属成员位置。
 * 返回 `[{ key, keyStart, valueStart, valueEnd }]`，`keyStart` 指向键的起始引号。
 */
export function scanObjectMembers(text, objStart) {
  const members = [];
  if (text[objStart] !== '{') throw new Error('expected object start');
  let i = skipJsoncTrivia(text, objStart + 1);
  while (i < text.length) {
    if (text[i] === ',') { i = skipJsoncTrivia(text, i + 1); continue; }
    if (text[i] === '}') return members;
    if (text[i] !== '"') throw new Error(`expected JSON key at ${i}`);
    const keyStart = i;
    const afterKey = skipJsoncString(text, i);
    const colon = skipJsoncTrivia(text, afterKey);
    if (text[colon] !== ':') throw new Error('missing JSON colon');
    const valueStart = skipJsoncTrivia(text, colon + 1);
    const valueEnd = scanValueEnd(text, valueStart);
    members.push({ key: JSON.parse(text.slice(keyStart, afterKey)), keyStart, valueStart, valueEnd });
    i = skipJsoncTrivia(text, valueEnd);
  }
  throw new Error('unterminated JSON object');
}

/** 按点路径找到桶对象的 `{` 下标；`create` 时缺段可被调用方自行补，这里只负责定位。 */
export function findBucketStart(text, path) {
  let cursor = rootObjectStart(text);
  if (cursor < 0) return -1;
  for (const segment of path) {
    let members;
    try {
      members = scanObjectMembers(text, cursor);
    } catch {
      return -1;
    }
    const hit = members.find((member) => member.key === segment);
    if (!hit) return -1;
    if (text[hit.valueStart] !== '{') return -1;
    cursor = hit.valueStart;
  }
  return cursor;
}

/** 读取桶里的条目名 → 原文切片（用于比对与指纹）。 */
export function readBucketEntries(text, path) {
  const bucketStart = findBucketStart(text, path);
  if (bucketStart < 0) return Object.freeze({ found: false, entries: {} });
  const entries = {};
  for (const member of scanObjectMembers(text, bucketStart)) {
    entries[member.key] = { raw: text.slice(member.valueStart, member.valueEnd), keyStart: member.keyStart, valueStart: member.valueStart, valueEnd: member.valueEnd };
  }
  return Object.freeze({ found: true, entries });
}

/** 从文件风格猜缩进：取桶第一个成员的键列与其值内部第一列的差，猜不到用两空格。 */
function detectIndentation(text, bucketStart) {
  const members = scanObjectMembers(text, bucketStart);
  const anchor = members.length ? members[0].keyStart : bucketStart;
  const lineStart = text.lastIndexOf('\n', anchor) + 1;
  const lineIndent = text.slice(lineStart, anchor).match(/^\s*/)[0];
  if (members.length) {
    const first = members[0];
    const valueText = text.slice(first.valueStart, first.valueEnd);
    const nested = valueText.match(/\n(\s+)"/);
    if (nested && nested[1].length > lineIndent.length) return { memberIndent: lineIndent, unit: nested[1].slice(lineIndent.length) };
    return { memberIndent: lineIndent, unit: lineIndent.length % 4 === 0 && lineIndent.includes('\t') ? '\t' : '  ' };
  }
  // 空桶：成员行必须落在「桶所在行的缩进 + 一个 unit」上，闭合括号回到行缩进。
  return { memberIndent: `${lineIndent}  `, unit: '  ' };
}

function serializeValue(value, memberIndent, unit) {
  const text = JSON.stringify(value, null, unit);
  // 除首行外整体再垫一层成员缩进，让插入的条目与文件既有风格同列。
  return text.split('\n').map((line, index) => (index === 0 ? line : memberIndent + line)).join('\n');
}

/**
 * 在桶里插入（或整体替换）一个条目。返回 `{ text, replaced }`。
 * `existing` 传入该名的既有原文切片以便判断是否需要替换。
 */
export function insertEntry(text, path, name, value) {
  let bucketStart = findBucketStart(text, path);
  let base = text;
  if (bucketStart < 0) {
    // 桶不存在：在根对象末尾补一个空桶（键序追加在最后，不动既有字节）。
    const rootStart = rootObjectStart(text);
    if (rootStart < 0) throw new Error('not a JSON object');
    const rootEnd = scanValueEnd(base, rootStart) - 1;
    const members = scanObjectMembers(base, rootStart);
    const { memberIndent } = detectIndentation(base, rootStart);
    // 嵌套路径（zcode 的 `mcp.servers`）必须逐层包花括号：`reduceRight` 的累加值本身要成为**值**，
    // 否则拼出来的是 `{"mcp": "servers": {}}`——非法 JSON，紧接着的 findBucketStart 必然失败
    // （报 `failed to create bucket`）。w2/w5a 的 zcode fixture 都自带 `mcp.servers`，这条“从零建桶”的路径
    // 一直没被走过；2026-11-05 由 browser 的 JSON 迁移（项目级 zcode 文件不存在）实测出来。
    const bucketText = path.reduceRight((inner, segment) => `${JSON.stringify(segment)}: {${inner}}`, '');
    const insertText = `${members.length ? ',' : ''}\n${memberIndent}${bucketText.split('\n').map((line, index) => (index === 0 ? line : memberIndent + line)).join('\n')}`;
    const anchor = members.length ? members[members.length - 1].valueEnd : rootEnd;
    base = `${base.slice(0, anchor)}${insertText}${base.slice(anchor)}`;
    bucketStart = findBucketStart(base, path);
    if (bucketStart < 0) throw new Error('failed to create bucket');
    // `createdBucket` 是给上层与 w3 账本的线索：桶是我们这次新建的，卸载最后一条时才有资格连桶一起收掉。
    const inner = insertEntry(base, path, name, value);
    return { ...inner, createdBucket: true };
  }

  const members = scanObjectMembers(base, bucketStart);
  const { memberIndent, unit } = detectIndentation(base, bucketStart);
  const valueText = serializeValue(value, memberIndent, unit);
  const hit = members.find((member) => member.key === name);
  if (hit) {
    const replaced = `${base.slice(0, hit.valueStart)}${valueText}${base.slice(hit.valueEnd)}`;
    return { text: replaced, replaced: true, createdBucket: false };
  }
  if (members.length === 0) {
    const open = bucketStart;
    const close = scanValueEnd(base, open) - 1;
    const closeIndent = memberIndent.slice(0, Math.max(0, memberIndent.length - unit.length));
    const inner = base.slice(open + 1, close);
    if (inner.trim() === '') {
      return { text: `${base.slice(0, open + 1)}\n${memberIndent}${JSON.stringify(name)}: ${valueText}\n${closeIndent}}${base.slice(close + 1)}`, replaced: false, createdBucket: false };
    }
    const head = base.slice(0, close).replace(/[ \t]+$/u, '');
    const separator = head.endsWith('\n') ? '' : '\n';
    return { text: `${head}${separator}${memberIndent}${JSON.stringify(name)}: ${valueText}\n${closeIndent}}${base.slice(close + 1)}`, replaced: false, createdBucket: false };
  }
  const last = members[members.length - 1];
  const insertAt = last.valueEnd;
  return { text: `${base.slice(0, insertAt)},\n${memberIndent}${JSON.stringify(name)}: ${valueText}${base.slice(insertAt)}`, replaced: false, createdBucket: false };
}

/**
 * 桶外根键：`path` 是点路径（如 `experimental.mcp_timeout`）。
 * 存在且值等于 `createWith` 之外也算「已有」，**不覆盖别人写的值**——本控制台的门是「非托管字节不变」，
 * 把一个已存在的超时改成我们的默认值就是越权。缺了才补，补在根对象末尾（不动既有字节）。
 * `filled` 回报本次真的写了哪个键，卸载时按 provenance 决定能不能连它一起收掉（同 `createdBucket`）。
 */
export function ensureRootKeys(text, keys) {
  let base = text || '{}\n';
  const filled = [];
  for (const key of keys) {
    const segments = key.path.split('.');
    const rootStart = base.indexOf('{');
    if (rootStart < 0) throw new Error('not a JSON object');
    // 先判再写：已存在即跳过（值一概不碰）；缺失又没默认值也跳过——「猜一个值写进别人的配置」
    // 正是这层拒绝的事，那种要求交给调用方判成 `root-keys-missing`。
    // 以前的写法会先建出中间层的空壳才发现叶子没法建，留下一个 `"a": {}` 的半截改动——比拒绝更糟。
    if (findRootLeaf(base, key.path) || key.createWith === undefined) continue;
    let cursor = rootStart;
    for (let depth = 0; depth < segments.length; depth += 1) {
      const members = scanObjectMembers(base, cursor);
      const hit = members.find((member) => member.key === segments[depth]);
      const isLeaf = depth === segments.length - 1;
      if (hit) {
        if (!isLeaf && base[hit.valueStart] !== '{') throw new Error(`root-key-not-an-object: ${segments.slice(0, depth + 1).join('.')}`);
        cursor = hit.valueStart;
        continue;
      }
      base = setMemberAt(base, cursor, segments[depth], isLeaf ? key.createWith : {});
      if (!isLeaf) {
        cursor = findBucketStart(base, segments.slice(0, depth + 1));
        if (cursor < 0) throw new Error(`root-key-create-failed: ${segments.slice(0, depth + 1).join('.')}`);
      }
    }
    filled.push(key.path); // 只记叶子：父壳是本次建的，叶子的回收会顺带把它带走（`removeMemberAt`）
  }
  return { text: base, filled };
}

/** 根键是否已存在（只读，不建）。 */
export function hasRootKey(text, dottedPath) {
  const leaf = findRootLeaf(text, dottedPath);
  return leaf !== null;
}

/** 从根对象走到点路径的最后一个成员；不存在返回 null。 */
function findRootLeaf(text, dottedPath) {
  let cursor = rootObjectStart(text || '');
  if (cursor < 0) return null;
  const segments = dottedPath.split('.');
  let members = null;
  for (let depth = 0; depth < segments.length; depth += 1) {
    try {
      members = scanObjectMembers(text, cursor);
    } catch {
      return null;
    }
    const hit = members.find((member) => member.key === segments[depth]);
    if (!hit) return null;
    if (depth === segments.length - 1) return hit;
    if (text[hit.valueStart] !== '{') return null;
    cursor = hit.valueStart;
  }
  return null;
}

/**
 * 抹掉本次写入自己补的根键（`createdRootKeys` 的逆操作）：只删调用方证明由 AIOS 建的那几个，
 * 且**值仍是当初那个默认值**才删——被人改过就说明它已被采纳，删它等于改别人的配置。
 * 空父对象（例如我们建的 `experimental`）随最后一个子键一起收，与 `createdBucket` 同理。
 */
export function dropRootKeys(text, dottedPaths, expectedValues) {
  let base = text;
  const dropped = [];
  for (const dotted of dottedPaths) {
    const segments = dotted.split('.');
    const expected = expectedValues?.[dotted];
    const leaf = findRootLeaf(base, dotted);
    if (!leaf) continue;
    let current;
    try {
      current = JSON.parse(base.slice(leaf.valueStart, leaf.valueEnd));
    } catch {
      continue; // 读不回即不猜：留着别人的字节
    }
    if (!isDeepStrictEqual(current, expected)) continue;
    base = removeMemberAt(base, dotted);
    dropped.push(dotted);
  }
  return { text: base, dropped };
}

/** 删掉点路径最后那个成员（含它自己的逗号与缩进），父对象空了就把父对象也带走。 */
function removeMemberAt(text, dottedPath) {
  const segments = dottedPath.split('.');
  // 自内向外汇聚成「一次删一个空壳」：先删叶子，父级若因此变空再删父级。
  const leafParentPath = segments.slice(0, -1).join('.');
  const bucketStart = segments.length === 1 ? rootObjectStart(text) : findBucketStart(text, segments.slice(0, -1));
  if (bucketStart < 0) return text;
  const members = scanObjectMembers(text, bucketStart);
  const name = segments[segments.length - 1];
  const index = members.findIndex((member) => member.key === name);
  if (index < 0) return text;
  const target = members[index];
  let next;
  if (members.length === 1 && bucketStart !== rootObjectStart(text)) {
    // 父对象被掏空：连父键一起删（父键由本次写入创建才会有这种空壳）。
    return removeMemberAt(text, leafParentPath);
  }
  if (members.length === 1) {
    const close = scanValueEnd(text, bucketStart) - 1;
    next = `${text.slice(0, bucketStart + 1)}${text.slice(close)}`;
  } else if (index < members.length - 1) {
    next = `${text.slice(0, target.keyStart)}${text.slice(members[index + 1].keyStart)}`;
  } else {
    next = `${text.slice(0, members[index - 1].valueEnd)}${text.slice(target.valueEnd)}`;
  }
  // 根对象本身不因为空了就消失——文件整体必须是合法 JSON 对象。
  return next;
}

/** 在 `objectStart` 指向的对象里补一个成员（追加在末尾，键序变化但不碰既有字节）。 */
function setMemberAt(text, objectStart, name, value) {
  const members = scanObjectMembers(text, objectStart);
  const { memberIndent, unit } = detectIndentation(text, objectStart);
  const close = scanValueEnd(text, objectStart) - 1;
  const valueText = serializeValue(value, memberIndent, unit);
  if (members.length === 0) {
    const closeIndent = memberIndent.slice(0, Math.max(0, memberIndent.length - unit.length));
    const inner = text.slice(objectStart + 1, close);
    if (inner.trim() === '') {
      return `${text.slice(0, objectStart + 1)}\n${memberIndent}${JSON.stringify(name)}: ${valueText}\n${closeIndent}}${text.slice(close + 1)}`;
    }
    const head = text.slice(0, close).replace(/[ \t]+$/u, '');
    const separator = head.endsWith('\n') ? '' : '\n';
    return `${head}${separator}${memberIndent}${JSON.stringify(name)}: ${valueText}\n${closeIndent}}${text.slice(close + 1)}`;
  }
  const last = members[members.length - 1];
  return `${text.slice(0, last.valueEnd)},\n${memberIndent}${JSON.stringify(name)}: ${valueText}${text.slice(last.valueEnd)}`;
}
function extractJsoncComments(text) {
  const comments = [];
  let i = 0;
  while (i < text.length) {
    const ch = text[i];
    if (ch === '"') {
      i = skipJsoncString(text, i);
      continue;
    }
    if (ch === '/' && text[i + 1] === '/') {
      let end = text.indexOf('\n', i + 2);
      if (end < 0) end = text.length;
      comments.push(text.slice(i, end).replace(/\r$/u, ''));
      i = end;
      continue;
    }
    if (ch === '/' && text[i + 1] === '*') {
      const end = text.indexOf('*/', i + 2);
      if (end < 0) break;
      comments.push(text.slice(i, end + 2));
      i = end + 2;
      continue;
    }
    i += 1;
  }
  return comments;
}

/**
 * 抹掉一个条目：删掉它的 `key: value` 连同**属于它的那一个逗号**与其后空白。
 * 条目不存在时返回 `{ changed: false }`，绝不猜测删除。
 */
export function removeEntry(text, path, name) {
  const bucketStart = findBucketStart(text, path);
  if (bucketStart < 0) return { text, changed: false, reason: 'bucket-not-found' };
  const members = scanObjectMembers(text, bucketStart);
  const index = members.findIndex((member) => member.key === name);
  if (index < 0) return { text, changed: false, reason: 'entry-not-found' };
  const target = members[index];
  let next;
  if (members.length === 1) {
    // 最后一个条目：桶收回成内联 `{}`。桶内若有人类注释则保留注释字节。
    const close = scanValueEnd(text, bucketStart) - 1;
    const inner = text.slice(bucketStart + 1, close);
    const commentMatches = extractJsoncComments(inner);
    if (commentMatches.length > 0) {
      const lineIndent = text.slice(text.lastIndexOf('\n', bucketStart) + 1, bucketStart).match(/^[ \t]*/u)?.[0] || '';
      next = `${text.slice(0, bucketStart + 1)}\n${lineIndent}  ${commentMatches.join(`\n${lineIndent}  `)}\n${lineIndent}}${text.slice(close + 1)}`;
    } else {
      next = `${text.slice(0, bucketStart + 1)}${text.slice(close)}`;
    }
  } else if (index < members.length - 1) {
    next = `${text.slice(0, target.keyStart)}${text.slice(members[index + 1].keyStart)}`;
  } else {
    next = `${text.slice(0, members[index - 1].valueEnd)}${text.slice(target.valueEnd)}`;
  }
  // 桶被清空是我们自己插入留下的痕迹（`{}` 空桶对每家客户端都与「没有这个键」等价），
  // 但删键属于别人的排版，所以上层要不要连桶一起收掉由调用方按账本 provenance 决定。
  const remainingStart = findBucketStart(next, path);
  const residue = remainingStart >= 0 && scanObjectMembers(next, remainingStart).length === 0 ? 'empty-bucket' : '';
  return { text: next, changed: true, removedName: name, residue };
}
