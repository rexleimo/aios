import { Server } from '@modelcontextprotocol/sdk/server/index.js';
import { StdioServerTransport } from '@modelcontextprotocol/sdk/server/stdio.js';
import type { Transport } from '@modelcontextprotocol/sdk/shared/transport.js';
import { CallToolRequestSchema, ListToolsRequestSchema } from '@modelcontextprotocol/sdk/types.js';
import { Storage } from './storage.js';
import { EventBus } from './events.js';
import { createApiServer, apiHandle, type ApiServer } from './api.js';
import { mcpToolDefinitions } from './mcp.js';
import { peer } from './native/runtime.js';
export interface ServerOptions { port?: number; dataDir?: string; transport?: Transport; }
export async function startServer(options: ServerOptions = {}): Promise<{ http: ApiServer; mcp: Server }> {
  const p = peer();
  const config = await p.call('server.config', { options: p.values.encode(options) });
  const storage = new Storage(config.dataDir), events = new EventBus();
  const http = createApiServer(storage, events), owner = p.own(storage);
  const bound = await p.call('server.http', { handle: apiHandle(http), port: p.values.encode(config.port) });
  if (bound.warning) console.error(bound.warning);
  const mcp = new Server(config.serverInfo, { capabilities: config.capabilities });
  mcp.setRequestHandler(ListToolsRequestSchema, async () => p.call('mcp.tools', { definitions: p.values.encode(mcpToolDefinitions) }));
  mcp.setRequestHandler(CallToolRequestSchema, async request => p.call('mcp.call', {
    owner, name: request.params.name, arguments: p.values.encode(request.params.arguments),
  }));
  await mcp.connect(options.transport ?? new StdioServerTransport());
  const lines = await p.call('server.ready', { owns: bound.owns, port: bound.port });
  for (const line of lines) console.error(line);
  return { http, mcp };
}
export { Storage } from './storage.js';
export { EventBus } from './events.js';
export { createApiServer } from './api.js';
export { createMcpHandler, mcpToolDefinitions } from './mcp.js';
export type * from './types.js';
