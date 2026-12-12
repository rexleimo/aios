import { localBaseUrl, readModelIds } from '../../../../../lib/config/routing/local-models.mjs';

export const dynamic = 'force-dynamic';
const maxBytes = 1024 * 1024;

function reply(body: object, status = 200) {
  return Response.json(body, { status, headers: { 'Cache-Control': 'no-store' } });
}

// Only the local model list. No user-supplied destinations, credentials, redirects or inference.
export async function GET(): Promise<Response> {
  try {
    const response = await fetch(`${localBaseUrl}/models`, {
      method: 'GET', cache: 'no-store', credentials: 'omit', redirect: 'error', signal: AbortSignal.timeout(5000),
    });
    if (!response.ok || !response.body) {
      await response.body?.cancel();
      return reply({ error: [401, 403].includes(response.status) ? 'auth' : 'offline' }, 502);
    }
    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    let text = '';
    let size = 0;
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      size += value.length;
      if (size > maxBytes) {
        await reader.cancel();
        return reply({ error: 'invalid' }, 502);
      }
      text += decoder.decode(value, { stream: true });
    }
    const models = readModelIds(JSON.parse(text + decoder.decode())?.data);
    return models ? reply({ models }) : reply({ error: 'invalid' }, 502);
  } catch (error) {
    return reply({ error: error instanceof SyntaxError ? 'invalid' : 'offline' }, 503);
  }
}
