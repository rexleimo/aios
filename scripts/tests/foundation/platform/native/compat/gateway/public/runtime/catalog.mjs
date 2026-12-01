import { combine } from './registry.mjs';
export const modules=[
  '../../wire/features-scenarios.mjs','../../wire/fixtures/path-scenarios.mjs',
  '../../routing/selections-scenarios.mjs','../../routing/intent-scenarios.mjs',
  '../../retry/scenarios.mjs','../../boundaries/validation-scenarios.mjs','../../boundaries/features-scenarios.mjs',
  '../clients-scenarios.mjs','../passthrough-scenarios.mjs',
  '../../compatibility/direct-scenarios.mjs','../../compatibility/factory-scenarios.mjs','../../compatibility/state-scenarios.mjs'
];
export const groups=await Promise.all(modules.map(async relative=>({module:new URL(relative,import.meta.url),scenarios:(await import(relative)).scenarios})));
export const scenarios=combine(groups.map(group=>group.scenarios));
