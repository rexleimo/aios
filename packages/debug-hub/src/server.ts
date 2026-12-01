import { homedir } from 'node:os';
import { join } from 'node:path';
import { Server } from '@modelcontextprotocol/sdk/server/index.js';
import { StdioServerTransport } from '@modelcontextprotocol/sdk/server/stdio.js';
import type { Transport } from '@modelcontextprotocol/sdk/shared/transport.js';
import { CallToolRequestSchema, ListToolsRequestSchema } from '@modelcontextprotocol/sdk/types.js';
import { createApiServer, type ApiServer } from './api.js';
import { EventBus } from './events.js';
import { createMcpHandler, mcpToolDefinitions } from './mcp.js';
import { Storage } from './storage.js';

export interface ServerOptions {
  port?: number;
  dataDir?: string;
  transport?: Transport;
}

export async function startServer(options: ServerOptions = {}): Promise<{ http: ApiServer; mcp: Server }> {
  const port = options.port ?? 39200;
  const dataDir = options.dataDir ?? join(homedir(), '.debug-hub');
  const storage = new Storage(dataDir);
  const events = new EventBus();
  const http = createApiServer(storage, events);
  const handleTool = createMcpHandler(storage);

  let ownsHttp = true;
  let actualPort = port;
  try {
    await http.listen(port);
    actualPort = http.address().port;
  } catch (err) {
    if ((err as NodeJS.ErrnoException)?.code !== 'EADDRINUSE') throw err;
    ownsHttp = false;
    console.error(`⚠ debug-hub HTTP API port ${port} is already in use; continuing MCP on stdio`);
  }

  const mcp = new Server(
    { name: 'debug-hub', version: '0.3.0' },
    { capabilities: { tools: {} } },
  );

  mcp.setRequestHandler(ListToolsRequestSchema, async () => ({ tools: mcpToolDefinitions }));
  mcp.setRequestHandler(CallToolRequestSchema, async (request) => {
    try {
      const result = await handleTool(request.params.name, (request.params.arguments ?? {}) as Record<string, unknown>);
      return { content: [{ type: 'text', text: JSON.stringify(result) }] };
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      return { content: [{ type: 'text', text: JSON.stringify({ error: message }) }], isError: true };
    }
  });

  await mcp.connect(options.transport ?? new StdioServerTransport());

  const suffix = ownsHttp ? '' : ' (existing listener)';
  console.error('✓ debug-hub server started');
  console.error(`  HTTP API:  http://127.0.0.1:${actualPort}/api${suffix}`);
  console.error(`  Web UI:    http://127.0.0.1:${actualPort}${suffix}`);
  console.error('  MCP:       stdio mode');

  return { http, mcp };
}

export { Storage } from './storage.js';
export { EventBus } from './events.js';
export { createApiServer } from './api.js';
export { createMcpHandler, mcpToolDefinitions } from './mcp.js';
export type * from './types.js';
