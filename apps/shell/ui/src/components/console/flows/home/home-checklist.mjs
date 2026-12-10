export function deriveHomeChecklist({
  clients,
  nonClientHosts,
  memoryCount,
  issueCount,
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

  const steps = [
    { key: 'client', state: clientDone ? 'done' : 'todo', view: 'tools', optional: false },
    { key: 'memory', state: memoryCount > 0 ? 'done' : 'todo', view: 'memory', optional: false },
    { key: 'resources', state: issueCount === 0 ? 'done' : 'todo', view: 'mcp', optional: false },
    { key: 'gateway', state: gatewayState, view: 'routing', optional: true },
  ];

  const doneCount = steps.filter((step) => step.state === 'done').length;

  return { steps, doneCount, total: 4 };
}
