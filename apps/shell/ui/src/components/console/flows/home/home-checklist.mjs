/**
 * @param {{ clients?: Array<{ clientId?: string, installed?: boolean }>, nonClientHosts?: ReadonlySet<string>, memoryCount?: number, issueCount?: number, resourceCount?: number, resourcesLoaded?: boolean, gatewayKind?: string }} options
 */
export function deriveHomeChecklist({
  clients,
  nonClientHosts,
  memoryCount,
  issueCount,
  resourceCount,
  resourcesLoaded = true,
  gatewayKind,
} = {}) {
  const clientList = Array.isArray(clients) ? clients : [];
  const hosts = nonClientHosts instanceof Set ? nonClientHosts : new Set();

  const clientDone = clientList.some(
    (c) => c && c.installed && !hosts.has(c.clientId)
  );

  const gatewayState =
    gatewayKind === 'ready'
      ? 'done'
      : gatewayKind === undefined ||
          gatewayKind === 'loading' ||
          gatewayKind === 'unknown'
        ? 'unknown'
        : 'todo';

  const resourceState = resourcesLoaded === false
    ? 'unknown'
    : issueCount > 0 || !(Number(resourceCount) > 0)
      ? 'todo'
      : 'done';

  const steps = [
    { key: 'client', state: clientDone ? 'done' : 'todo', view: 'tools', optional: false },
    { key: 'memory', state: memoryCount > 0 ? 'done' : 'todo', view: 'memory', optional: false },
    { key: 'resources', state: resourceState, view: 'mcp', optional: false },
    { key: 'gateway', state: gatewayState, view: 'routing', optional: true },
  ];

  const doneCount = steps.filter((step) => step.state === 'done').length;

  return { steps, doneCount, total: 4 };
}
