import type { Storage } from './storage.js';
import { nativeSync, peer } from './native/runtime.js';
export const mcpToolDefinitions: any[] = nativeSync(['debug-hub-api', 'describe']).tools;
export function createMcpHandler(storage: Storage) {
  const p = peer();
  return async function handleTool(name: string, args: Record<string, unknown>): Promise<any> {
    const owner = p.own(storage);
    return p.call('handler.call', { owner, name, arguments: p.values.encode(args) });
  };
}
