import fs from 'node:fs';
import path from 'node:path';
import { digest, localFile } from './context.mjs';

function stamp(value) {
  const [h, m, s, ms] = value.split(/[:,]/u).map(Number);
  return ((h * 60 + m) * 60 + s) * 1000 + ms;
}

// A table declaration is opt-in. Only a structured, numbered timeline can
// attest an answer. Missing host output or prose never counts as a match.
export function checkTable(tables, message) {
  if (!tables.length || typeof message !== 'string') return { status: 'unobserved' };
  const expected = JSON.parse(tables[0]);
  const rows = [];
  for (const line of message.split(/\r?\n/u)) {
    const cells = line.trim().split('|').slice(1, -1).map(s => s.trim().replaceAll('**', ''));
    if (!/^\d+$/u.test(cells[0])) continue;
    const range = cells.slice(1).map(s => /^(\d+(?:\.\d{1,3})?)\s*[–—~-]\s*(\d+(?:\.\d{1,3})?)$/u.exec(s)).find(Boolean);
    if (!range) continue;
    const factor = range[0].includes('.') ? 1000 : 1;
    rows.push({ index: Number(cells[0]), start: Math.round(Number(range[1]) * factor),
      end: Math.round(Number(range[2]) * factor), cells });
  }
  if (!rows.length) return { status: 'unobserved' };
  const matched = expected.filter(([index, start, end, ...fields], i) => {
    const row = rows[i];
    return row?.index === index && row.start === start && row.end === end
      && fields.every(value => row.cells.includes(String(value)));
  }).length;
  return { status: rows.length === expected.length && matched === rows.length ? 'matched' : 'incomplete',
    expected: expected.length, observed: rows.length, matched };
}

function measure(rule, data, tables) {
  if (rule.type === 'wav') {
    if (data.toString('ascii', 0, 4) !== 'RIFF' || data.toString('ascii', 8, 12) !== 'WAVE') throw Error();
    let format;
    for (let i = 12; i + 8 <= data.length;) {
      const size = data.readUInt32LE(i + 4);
      const tag = data.toString('ascii', i, i + 4);
      if (i + 8 + size > data.length) throw Error();
      if (tag === 'fmt ' && size >= 16) {
        const codec = data.readUInt16LE(i + 8), channels = data.readUInt16LE(i + 10);
        const sampleRateHz = data.readUInt32LE(i + 12), rate = data.readUInt32LE(i + 16);
        const align = data.readUInt16LE(i + 20), bits = data.readUInt16LE(i + 22);
        if (![1, 3].includes(codec) || !channels || !sampleRateHz || !align || !bits
          || rate !== align * sampleRateHz || align !== channels * Math.ceil(bits / 8)) throw Error();
        format = { codec, channels, sampleRateHz, bits, align, rate };
      }
      if (tag === 'data' && format && size && !(size % format.align)) {
        return { ...format, durationMs: Math.round(size * 1000 / format.rate) };
      }
      i += 8 + size + (size % 2);
    }
    throw Error();
  }
  if (rule.type === 'file' && data.length) return { bytes: data.length };
  const text = data.toString('utf8').replace(/^\uFEFF/u, '');
  let rows;
  if (rule.type === 'json') {
    rows = JSON.parse(text);
    if (!Array.isArray(rows)) throw Error();
  } else if (rule.type === 'srt') {
    rows = text.trim().split(/\r?\n\s*\r?\n/u).map((block, i) => {
      const [index, time, ...lines] = block.split(/\r?\n/u);
      const parts = time.match(/^(\d\d:\d\d:\d\d,\d{3}) --> (\d\d:\d\d:\d\d,\d{3})$/u);
      if (Number(index) !== i + 1 || !parts || !lines.length) throw Error();
      return [stamp(parts[1]), stamp(parts[2]), lines.join('\n')];
    });
  } else throw Error();
  if (rows.length < (rule.minRows ?? 1)) throw Error();
  if (rule.columns) {
    const values = rows.map(row => rule.columns.map(key => row[key]));
    for (const [i, [start, end, text]] of values.entries()) {
      if (!Number.isInteger(start) || !Number.isInteger(end) || typeof text !== 'string'
        || !text.trim() || start < 0 || start >= end || (i && start < values[i - 1][1])) throw Error();
    }
    if (tables && rule.file.startsWith('.workspace/{asset}/') && Array.isArray(rule.tableColumns)
      && rule.tableColumns[0] === rule.columns[0] && rule.tableColumns[1] === rule.columns[1]
      && rule.tableColumns.includes(rule.columns[2]) && rule.tableColumns.every(Number.isInteger)
      && rows.length <= 80 && rule.tableColumns.length <= 6) {
      const preview = rows.map((row, i) => [i + 1, ...rule.tableColumns.map(k => row[k])]);
      const table = JSON.stringify(preview);
      if (table.length <= 4000) tables.push(table);
    }
    return { rows: rows.length, timeline: digest(JSON.stringify(values)), endMs: values.at(-1)[1] };
  }
  return { rows: rows.length };
}

// Project data declares checks, never commands. Context contains counts and
// hashes, not file bodies. Measure anew at Stop, including the skill itself.
export function verify(root, skill, tables) {
  if (!skill) return { status: 'unbound', checks: [] };
  const checks = [];
  try {
    if (digest(localFile(root, skill.file)) !== skill.hash) throw Error();
    const file = '.aios/skill-evidence.json';
    if (!fs.existsSync(path.join(root, file))) return { status: 'reference-only', checks };
    const config = JSON.parse(localFile(root, file));
    if (!Object.hasOwn(config, skill.name)) return { status: 'reference-only', checks };
    const rules = config[skill.name];
    if (!Array.isArray(rules) || !rules.length || rules.length > 12) throw Error();
    if (rules.some(rule => rule.file.includes('{asset}')) && !skill.asset) return { status: 'reference-only', checks };
    for (const rule of rules) {
      if (!rule.file.startsWith('.workspace/') && !/^[^./\\][^/\\]*$/u.test(rule.file)) throw Error();
      if (rule.file.split(/[\\/]/u).includes('..')) throw Error();
      const bytes = localFile(root, rule.file.replace('{asset}', () => skill.asset), 16 * 1024 * 1024);
      checks.push({ type: rule.type, file: rule.file, hash: digest(bytes), ...measure(rule, bytes, tables) });
    }
    const lines = checks.filter(x => x.timeline);
    if (lines.some(x => x.timeline !== lines[0].timeline)
      || checks.some(x => x.durationMs && x.durationMs < lines[0]?.endMs)) throw Error();
    return { status: 'verified', checks };
  } catch {
    return { status: 'incomplete', checks };
  }
}
