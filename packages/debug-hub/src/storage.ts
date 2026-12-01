import { peer } from './native/runtime.js';
import type { CleanupReport, CompactContext, DebugEvent, DebugSession, HealthReport, InstrumentFile, InstrumentRecord, LogEntry, SearchQuery, SessionDetail, Stats, TimelineItem, Trace } from './types.js';
export class Storage {
  private handle: string;
  private owner: string;
  constructor(baseDir: string) {
    const p = peer(); this.owner = p.own(this);
    this.handle = p.sync('storage.new', { owner: this.owner, root: p.values.encode(baseDir) });
  }
  private async call(method: string, args: any[]): Promise<any> {
    const p = peer(); return p.call('storage.call', { handle: this.handle, method, arguments: args.map(arg => p.values.encode(arg)) });
  }
  async writeLog(entry: LogEntry): Promise<void> { return this.call('writeLog', [entry]); }
  async flushPendingTraces(): Promise<void> { return this.call('flushPendingTraces', []); }
  async readLogs(limit?: number): Promise<LogEntry[]> { return this.call('readLogs', [limit]); }
  async searchLogs(query: SearchQuery): Promise<LogEntry[]> { return this.call('searchLogs', [query]); }
  async writeTrace(trace: Trace): Promise<void> { return this.call('writeTrace', [trace]); }
  async getTrace(traceId: string): Promise<Trace | null> { return this.call('getTrace', [traceId]); }
  async listTraces(limit?: number): Promise<Trace[]> { return this.call('listTraces', [limit]); }
  async getStats(): Promise<Stats> { return this.call('getStats', []); }
  async clearLogs(olderThan?: number): Promise<void> { return this.call('clearLogs', [olderThan]); }
  async createSession(input: { sessionId?: string; objective: string; workspace?: string; agent?: string; tags?: Record<string, string> }): Promise<DebugSession> { return this.call('createSession', [input]); }
  async getSession(sessionId: string): Promise<DebugSession | null> { return this.call('getSession', [sessionId]); }
  async recordEvent(input: Partial<DebugEvent> & { message: string }): Promise<DebugEvent> { return this.call('recordEvent', [input]); }
  async readEvents(limit?: number): Promise<DebugEvent[]> { return this.call('readEvents', [limit]); }
  async getSessionDetail(sessionId: string): Promise<SessionDetail | null> { return this.call('getSessionDetail', [sessionId]); }
  async listSessions(): Promise<DebugSession[]> { return this.call('listSessions', []); }
  async getTimeline(query?: { sessionId?: string; limit?: number }): Promise<TimelineItem[]> { return this.call('getTimeline', [query]); }
  async getHealth(): Promise<HealthReport> { return this.call('getHealth', []); }
  async getCompactContext(query?: { sessionId?: string; limit?: number }): Promise<CompactContext> { return this.call('getCompactContext', [query]); }
  async recordInstrument(sessionId: string, files: InstrumentFile[]): Promise<InstrumentRecord> { return this.call('recordInstrument', [sessionId, files]); }
  async listInstruments(sessionId?: string): Promise<InstrumentRecord[]> { return this.call('listInstruments', [sessionId]); }
  async cleanupInstruments(sessionId: string, workspace?: string, dryRun?: boolean): Promise<CleanupReport> { return this.call('cleanupInstruments', [sessionId, workspace, dryRun]); }
}
