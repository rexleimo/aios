import type { Storage } from './storage.js';
import type { DebugEventKind, LogLevel } from './types.js';

const VALID_LEVELS = new Set<LogLevel>(['debug', 'info', 'warn', 'error', 'fatal']);
const VALID_KINDS = new Set<DebugEventKind>([
  'log',
  'hypothesis',
  'tool_call',
  'artifact',
  'environment',
  'verification',
  'span',
  'note',
]);

export const mcpToolDefinitions = [
  {
    name: 'debug_hub.list_traces',
    description: 'List recent debug traces',
    inputSchema: {
      type: 'object',
      properties: {
        limit: { type: 'number', description: 'Max traces to return', default: 20 },
      },
    },
  },
  {
    name: 'debug_hub.get_trace',
    description: 'Get full trace details by trace ID',
    inputSchema: {
      type: 'object',
      properties: {
        traceId: { type: 'string', description: 'The trace ID' },
      },
      required: ['traceId'],
    },
  },
  {
    name: 'debug_hub.search_logs',
    description: 'Search logs by keyword, level, time range, or module',
    inputSchema: {
      type: 'object',
      properties: {
        keyword: { type: 'string', description: 'Search keyword in message' },
        level: { type: 'string', enum: ['debug', 'info', 'warn', 'error', 'fatal'] },
        since: { type: 'number', description: 'Unix timestamp ms, only return logs after this time' },
        module: { type: 'string', description: 'Filter by source module name' },
        traceId: { type: 'string', description: 'Filter by trace ID' },
        limit: { type: 'number', default: 50 },
      },
    },
  },
  {
    name: 'debug_hub.get_stats',
    description: 'Get log statistics (counts, error summary)',
    inputSchema: { type: 'object', properties: {} },
  },
  {
    name: 'debug_hub.clear_logs',
    description: 'Clear collected logs',
    inputSchema: {
      type: 'object',
      properties: {
        olderThan: { type: 'number', description: 'Unix timestamp ms, only clear logs older than this' },
      },
    },
  },
  {
    name: 'debug_hub.start_session',
    description: 'Create or attach to an agent debugging session',
    inputSchema: {
      type: 'object',
      properties: {
        sessionId: { type: 'string', description: 'Optional stable session ID' },
        objective: { type: 'string', description: 'Debugging objective' },
        workspace: { type: 'string', description: 'Workspace path or project name' },
        agent: { type: 'string', description: 'Agent/client name' },
        tags: { type: 'object', description: 'Session tags' },
      },
      required: ['objective'],
    },
  },
  {
    name: 'debug_hub.record_event',
    description: 'Record structured debugging evidence in a session',
    inputSchema: {
      type: 'object',
      properties: {
        sessionId: { type: 'string' },
        runId: { type: 'string' },
        hypothesisId: { type: 'string' },
        kind: { type: 'string', enum: ['log', 'hypothesis', 'tool_call', 'artifact', 'environment', 'verification', 'span', 'note'] },
        level: { type: 'string', enum: ['debug', 'info', 'warn', 'error', 'fatal'] },
        message: { type: 'string' },
        payload: { type: 'object' },
        trace: { type: 'object' },
        source: { type: 'object' },
        tags: { type: 'object' },
      },
      required: ['message'],
    },
  },
  {
    name: 'debug_hub.get_session',
    description: 'Get a debugging session with recorded evidence',
    inputSchema: {
      type: 'object',
      properties: { sessionId: { type: 'string' } },
      required: ['sessionId'],
    },
  },
  {
    name: 'debug_hub.timeline',
    description: 'Get compact chronological debugging events',
    inputSchema: {
      type: 'object',
      properties: {
        sessionId: { type: 'string' },
        limit: { type: 'number', default: 100 },
      },
    },
  },
  {
    name: 'debug_hub.health',
    description: 'Get debug-hub ingest and storage health',
    inputSchema: { type: 'object', properties: {} },
  },
  {
    name: 'debug_hub.compact_context',
    description: 'Get a token-bounded debugging handoff context pack',
    inputSchema: {
      type: 'object',
      properties: {
        sessionId: { type: 'string' },
        limit: { type: 'number', default: 20 },
      },
    },
  },
  {
    name: 'debug_hub.instrument',
    description: 'Record files that were instrumented with debug logs for a session. Call after injecting DH:<sessionId> marker lines so cleanup can find them later.',
    inputSchema: {
      type: 'object',
      properties: {
        sessionId: { type: 'string', description: 'Session ID these files belong to' },
        files: {
          type: 'array',
          description: 'Files instrumented with debug logs',
          items: {
            type: 'object',
            properties: {
              path: { type: 'string', description: 'Absolute file path' },
              lineCount: { type: 'number', description: 'Approximate debug lines added' },
            },
            required: ['path'],
          },
        },
      },
      required: ['sessionId', 'files'],
    },
  },
  {
    name: 'debug_hub.list_instruments',
    description: 'List recorded instrumentations, optionally filtered by session',
    inputSchema: {
      type: 'object',
      properties: { sessionId: { type: 'string', description: 'Optional session filter' } },
    },
  },
  {
    name: 'debug_hub.cleanup_instruments',
    description: 'Remove debug log lines tagged with DH:<sessionId> marker from instrumented files. Uses recorded instruments first; falls back to workspace grep if no records found. Safe to run multiple times (idempotent).',
    inputSchema: {
      type: 'object',
      properties: {
        sessionId: { type: 'string', description: 'Session ID whose debug lines to remove' },
        dryRun: { type: 'boolean', description: 'Report without modifying files', default: false },
        workspace: { type: 'string', description: 'Workspace root for grep discovery fallback' },
      },
      required: ['sessionId'],
    },
  },
];

function nonEmptyString(value: unknown): value is string {
  return typeof value === 'string' && value.trim().length > 0;
}

function asLevel(value: unknown): LogLevel | undefined {
  return typeof value === 'string' && VALID_LEVELS.has(value as LogLevel) ? (value as LogLevel) : undefined;
}

function asKind(value: unknown): DebugEventKind | undefined {
  return typeof value === 'string' && VALID_KINDS.has(value as DebugEventKind) ? (value as DebugEventKind) : undefined;
}

export function createMcpHandler(storage: Storage) {
  return async function handleTool(name: string, args: Record<string, unknown> = {}): Promise<any> {
    switch (name) {
      case 'debug_hub.list_traces':
        return storage.listTraces(typeof args.limit === 'number' ? args.limit : 20);
      case 'debug_hub.get_trace':
        if (!nonEmptyString(args.traceId)) return { error: 'Missing required argument: traceId' };
        return storage.getTrace(args.traceId);
      case 'debug_hub.search_logs':
        return storage.searchLogs({
          keyword: typeof args.keyword === 'string' ? args.keyword : undefined,
          level: asLevel(args.level),
          since: typeof args.since === 'number' ? args.since : undefined,
          module: typeof args.module === 'string' ? args.module : undefined,
          traceId: typeof args.traceId === 'string' ? args.traceId : undefined,
          limit: typeof args.limit === 'number' ? args.limit : 50,
        });
      case 'debug_hub.get_stats':
        return storage.getStats();
      case 'debug_hub.clear_logs':
        await storage.clearLogs(typeof args.olderThan === 'number' ? args.olderThan : undefined);
        return { success: true };
      case 'debug_hub.start_session':
        if (!nonEmptyString(args.objective)) return { error: 'Missing required argument: objective' };
        return storage.createSession({
          sessionId: typeof args.sessionId === 'string' ? args.sessionId : undefined,
          objective: args.objective,
          workspace: typeof args.workspace === 'string' ? args.workspace : undefined,
          agent: typeof args.agent === 'string' ? args.agent : undefined,
          tags: args.tags as Record<string, string> | undefined,
        });
      case 'debug_hub.record_event':
        if (!nonEmptyString(args.message)) return { error: 'Missing required argument: message' };
        return storage.recordEvent({
          sessionId: typeof args.sessionId === 'string' ? args.sessionId : undefined,
          runId: typeof args.runId === 'string' ? args.runId : undefined,
          hypothesisId: typeof args.hypothesisId === 'string' ? args.hypothesisId : undefined,
          kind: asKind(args.kind) ?? 'note',
          level: asLevel(args.level) ?? 'info',
          message: args.message,
          payload: args.payload as Record<string, unknown> | undefined,
          trace: args.trace as any,
          source: args.source as any,
          tags: args.tags as Record<string, string> | undefined,
        });
      case 'debug_hub.get_session':
        if (!nonEmptyString(args.sessionId)) return { error: 'Missing required argument: sessionId' };
        return storage.getSessionDetail(args.sessionId);
      case 'debug_hub.timeline':
        return storage.getTimeline({
          sessionId: typeof args.sessionId === 'string' ? args.sessionId : undefined,
          limit: typeof args.limit === 'number' ? args.limit : undefined,
        });
      case 'debug_hub.health':
        return storage.getHealth();
      case 'debug_hub.compact_context':
        return storage.getCompactContext({
          sessionId: typeof args.sessionId === 'string' ? args.sessionId : undefined,
          limit: typeof args.limit === 'number' ? args.limit : undefined,
        });
      case 'debug_hub.instrument': {
        if (!nonEmptyString(args.sessionId)) return { error: 'Missing required argument: sessionId' };
        if (!Array.isArray(args.files) || args.files.length === 0) {
          return { error: 'Missing required argument: files (non-empty array)' };
        }
        for (const item of args.files) {
          if (!item || typeof item !== 'object' || !nonEmptyString((item as any).path)) {
            return { error: 'Each file must have a non-empty path' };
          }
        }
        return storage.recordInstrument(args.sessionId, args.files as Array<{ path: string; lineCount?: number }>);
      }
      case 'debug_hub.list_instruments':
        return storage.listInstruments(typeof args.sessionId === 'string' ? args.sessionId : undefined);
      case 'debug_hub.cleanup_instruments':
        if (!nonEmptyString(args.sessionId)) return { error: 'Missing required argument: sessionId' };
        return storage.cleanupInstruments(
          args.sessionId,
          typeof args.workspace === 'string' ? args.workspace : undefined,
          Boolean(args.dryRun),
        );
      default:
        throw new Error(`Unknown tool: ${name}`);
    }
  };
}
