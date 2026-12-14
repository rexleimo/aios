import fs from 'node:fs';
import path from 'node:path';

export function sliceTextChunks({ idPrefix = 'chunk', source = '', text = '', maxChars = 1400 } = {}) {
  const safeMax = Math.max(1, Number(maxChars) || 1400);
  const lines = String(text ?? '').split(/\r?\n/);
  const totalLines = lines.length;
  const chunks = [];
  let buf = [];
  let bufLen = 0;
  let startLine = 1;

  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i];
    const lineNum = i + 1;
    const cost = line.length + (buf.length > 0 ? 1 : 0);

    if (line.length > safeMax) {
      if (buf.length > 0) {
        chunks.push({
          id: `${idPrefix}#${chunks.length}`,
          source,
          startLine,
          endLine: lineNum - 1,
          totalLines,
          content: buf.join('\n'),
        });
        buf = [];
        bufLen = 0;
      }
      chunks.push({
        id: `${idPrefix}#${chunks.length}`,
        source,
        startLine: lineNum,
        endLine: lineNum,
        totalLines,
        content: line.slice(0, safeMax),
      });
      startLine = lineNum + 1;
      continue;
    }

    if (bufLen + cost > safeMax && buf.length > 0) {
      chunks.push({
        id: `${idPrefix}#${chunks.length}`,
        source,
        startLine,
        endLine: lineNum - 1,
        totalLines,
        content: buf.join('\n'),
      });
      buf = [];
      bufLen = 0;
      startLine = lineNum;
    }

    buf.push(line);
    bufLen += cost;
  }

  if (buf.length > 0) {
    chunks.push({
      id: `${idPrefix}#${chunks.length}`,
      source,
      startLine,
      endLine: totalLines,
      totalLines,
      content: buf.join('\n'),
    });
  }

  const isPartial = chunks.length > 1;
  for (const chunk of chunks) {
    chunk.isPartial = isPartial;
  }
  return chunks;
}

export function sliceFileLines({ rootDir = process.cwd(), filePath, maxChars = 1400, idPrefix } = {}) {
  const absPath = path.isAbsolute(filePath) ? filePath : path.resolve(rootDir, filePath);
  const text = fs.readFileSync(absPath, 'utf8');
  const relPath = (path.relative(rootDir, absPath) || String(filePath)).replace(/\\/g, '/');
  return sliceTextChunks({
    idPrefix: idPrefix || relPath,
    source: relPath,
    text,
    maxChars,
  });
}
