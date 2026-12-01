import { peer } from './native/runtime.js';
type Listener = (data: any) => void;
// Callback identities remain local. Native peer owns membership and iteration,
// including live Set mutation and nested synchronous emission.
export class EventBus {
  private callbacks = new Map<string, Listener>();
  private identities = new Map<Listener, string>();
  private sequence = 0;
  private owner: string;
  readonly nativeHandle: string;
  constructor() {
    const p = peer(); this.owner = p.own(this);
    this.nativeHandle = p.sync('bus.new', { owner: this.owner });
  }
  on(event: string, listener: Listener): () => void {
    const p = peer(); let id = this.identities.get(listener);
    if (!id) { id = `listener:${++this.sequence}`; this.identities.set(listener, id); this.callbacks.set(id, listener); }
    p.sync('bus.on', { handle: this.nativeHandle, event: p.values.encode(event), listener: id });
    return () => { p.sync('bus.off', { handle: this.nativeHandle, event: p.values.encode(event), listener: id }); };
  }
  invoke(id: string, data: any): void { const callback = this.callbacks.get(id)!; callback(data); }
  emit(event: string, data: any): void {
    const p = peer(), reference = p.values.reference(data);
    let action = p.sync('bus.emit.start', { handle: this.nativeHandle, event: p.values.encode(event), reference });
    while (!action.done) {
      let value, error;
      try { value = p.values.encode(p.action(action)); } catch (failure) { error = p.values.error(failure); }
      action = p.sync('bus.emit.next', { emission: action.emission, value, error });
    }
  }
}
