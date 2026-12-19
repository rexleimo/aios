import { desktopRequest } from './bridge.mjs';

export const runtime = 'nodejs';
export const dynamic = 'force-dynamic';

function json(status: number, body: unknown) {
  return Response.json(body, { status, headers: { 'cache-control':'no-store' } });
}

// The Console proxy has already checked the UI cookie, origin and fetch site.
// No path, service address or credentials are supplied by the browser.
export async function POST(request: Request) {
  if (!request.headers.get('content-type')?.startsWith('application/json') ||
    request.headers.get('x-aios-desk') !== '1') return json(403,{error:'invalid-request'});
  if (Number(request.headers.get('content-length'))>2*1024*1024) return json(413,{error:'too-large'});
  const input=await request.json().catch(()=>null);
  if (typeof input?.workspace!=='string'||typeof input?.action!=='string') return json(400,{error:'invalid-request'});
  try {
    const {workspace,...command}=input;
    const {status,body}=await desktopRequest(workspace,command);
    return json(status,body);
  } catch { return json(503,{error:'desk-unavailable'}); }
}
