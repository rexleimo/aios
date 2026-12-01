// Caller values stay in this process. Graph frames preserve aliases; they are
// never used as the durable JSON format or as a policy implementation.
export type Graph = { kind: string; id?: string; value?: any; items?: Graph[]; properties?: [string, Graph][] };
export class Values {
  private next = 0;
  private ids = new WeakMap<object, string>();
  private symbols = new Map<symbol, string>();
  private objects = new Map<string, any>();
  reference(value: any): string {
    const object = value !== null && (typeof value === 'object' || typeof value === 'function');
    let id = object ? this.ids.get(value) : typeof value === 'symbol' ? this.symbols.get(value) : undefined;
    if (!id) {
      id = `n:${++this.next}`;
      if (object) this.ids.set(value, id);
      if (typeof value === 'symbol') this.symbols.set(value, id);
    }
    this.objects.set(id, value);
    return id;
  }
  get(id: string): any { return this.objects.get(id); }
  clear(): void { this.objects.clear(); }
  encode(value: any, seen = new Set<string>()): Graph {
    if (value === undefined) return { kind: 'undefined' };
    if (value === null) return { kind: 'null' };
    switch (typeof value) {
      case 'boolean': case 'string': return { kind: typeof value, value };
      case 'number': return { kind: 'number', value: Object.is(value, -0) ? '-0' : Number.isFinite(value) ? value : String(value) };
    }
    const id = this.reference(value);
    if (seen.has(id)) return { kind: 'ref', id };
    seen.add(id);
    if (typeof value !== 'object') return { kind: 'opaque', id };
    if (Array.isArray(value)) return { kind: 'array', id, items: value.map(item => this.encode(item, seen)) };
    return { kind: 'object', id, properties: Object.keys(value).map(key => [key, this.encode(value[key], seen)]) };
  }
  decode(graph: Graph): any {
    switch (graph.kind) {
      case 'undefined': return undefined;
      case 'null': return null;
      case 'boolean': case 'string': return graph.value;
      case 'number': return typeof graph.value === 'number' ? graph.value : Number(graph.value);
      case 'ref': return this.get(graph.id!);
    }
    const value: any = graph.kind === 'array' ? [] : {};
    this.objects.set(graph.id!, value);
    this.ids.set(value, graph.id!);
    if (graph.items) value.push(...graph.items.map(item => this.decode(item)));
    if (graph.properties) for (const [key, item] of graph.properties) {
      Object.defineProperty(value, key, { value: this.decode(item), writable: true, configurable: true, enumerable: true });
    }
    return value;
  }
  error(error: any): any {
    return { reference: this.reference(error), name: error instanceof Error ? error.name : 'Error',
      message: error instanceof Error ? error.message : String(error), code: error?.code };
  }
  failure(description: any): any {
    if (description.reference) return this.get(description.reference);
    const constructors: Record<string, ErrorConstructor> = { Error, TypeError, RangeError, SyntaxError };
    const error = new (constructors[description.name] ?? Error)(description.message);
    for (const key of ['code', 'path', 'syscall', 'errno']) if (description[key] !== undefined) (error as any)[key] = description[key];
    return error;
  }
}
