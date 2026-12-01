import type { Storage } from './storage.js';
import { EventBus } from './events.js';
import { peer } from './native/runtime.js';
export interface ApiServer {
  listen(port: number): Promise<void>;
  close(): Promise<void>;
  address(): { port: number };
  storage: Storage;
}
// Like the source server closure, a reachable API retains its caller extensions.
const handles = new WeakMap<ApiServer, { handle: string; storage: Storage; events: EventBus }>();
export function apiHandle(api: ApiServer): string { return handles.get(api)!.handle; }
export function createApiServer(storage: Storage, events: EventBus): ApiServer {
  const p = peer();
  const api: ApiServer = {
    storage,
    async listen(port) { await p.call('api.listen', { handle, port: p.values.encode(port) }); },
    async close() { await p.call('api.close', { handle }); },
    address() { return p.sync('api.address', { handle }); },
  };
  const own = p.own(api), storageOwner = p.own(storage), eventsOwner = p.own(events);
  const builtin = events instanceof EventBus && events.on === EventBus.prototype.on && events.emit === EventBus.prototype.emit;
  const handle = p.sync('api.new', { owner: own, storage: storageOwner, events: eventsOwner, bus: builtin ? events.nativeHandle : '' });
  handles.set(api, { handle, storage, events });
  if (!builtin) events.on('log', entry => {
    let value, error;
    try { value = p.values.encode(JSON.stringify(entry)); } catch (failure) { error = p.values.error(failure); }
    p.sync('api.broadcast', { handle, value, error });
  });
  return api;
}
