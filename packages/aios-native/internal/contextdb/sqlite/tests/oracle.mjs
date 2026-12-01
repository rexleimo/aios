// Development-only oracle: native runtime never launches Node or sqlite tools.
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { DatabaseSync } from 'node:sqlite';

const input = JSON.parse(readFileSync(process.argv[2], 'utf8'));
const oracle = await import(pathToFileURL(path.join(process.env.CONTEXTDB_TS_ROOT,
  'mcp-server/src/contextdb/store/sqlite.ts')).href);
const results = [];
try {
  for (const { op, row, options = {}, id, agent, project, sql } of input.ops) {
    switch (op) {
      case 'ensure': oracle.ensureSqliteSidecar(input.path); results.push(null); break;
      case 'recreate': oracle.recreateSqliteSidecar(input.path); results.push(null); break;
      case 'session': oracle.upsertSessionRow(input.path, row); results.push(null); break;
      case 'event': oracle.upsertEventRow(input.path, row); results.push(null); break;
      case 'checkpoint': oracle.upsertCheckpointRow(input.path, row); results.push(null); break;
      case 'latest': results.push(oracle.findLatestSessionRow(input.path, { agent, project })); break;
      case 'seqs': results.push(oracle.getSessionIndexedSeqs(input.path, id)); break;
      case 'events': results.push(oracle.searchEventRows(input.path, { limit: 20, ...options })); break;
      case 'checkpoints': results.push(oracle.searchCheckpointRows(input.path, { limit: 20, ...options })); break;
      case 'get': results.push(oracle.getEventRowById(input.path, id)); break;
      case 'counts': results.push(oracle.countSqliteRows(input.path)); break;
      case 'sql': {
        oracle.closeSqliteSidecar(input.path);
        const db = new DatabaseSync(input.path);
        try { db.exec(sql); } finally { db.close(); }
        results.push(null);
        break;
      }
      case 'inspect': {
        oracle.closeSqliteSidecar(input.path);
        const db = new DatabaseSync(input.path);
        try { results.push(db.prepare(sql).all()); } finally { db.close(); }
        break;
      }
      default: throw new Error(`Unknown test operation: ${op}`);
    }
  }
  process.stdout.write(JSON.stringify(results));
} finally {
  oracle.closeSqliteSidecar(input.path);
}
