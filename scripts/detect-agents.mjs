#!/usr/bin/env node

// Read-only installer probe. It deliberately reports executable presence only and
// leaves all client configuration untouched for the explicit setup flow.
import { AGENT_CONFIG, detectAgents } from './lib/environment/aios-init/agent-config.mjs';

const detected = detectAgents();
const detectedSet = new Set(detected);
const supported = Object.keys(AGENT_CONFIG);

process.stdout.write(`${JSON.stringify({
  schema: 'aios.agent-detection.v1',
  detected,
  notDetected: supported.filter((client) => !detectedSet.has(client)),
  supported,
}, null, 2)}\n`);
