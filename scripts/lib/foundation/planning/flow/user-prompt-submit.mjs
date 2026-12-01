import { callNativeWorkflow as call } from '../../../tooling/cli/dispatch/workflow.mjs';

export const detectHookClient = (payload = {}, env = process.env) => call('hook.client', { payload, env });
export const runUserPromptSubmitHook = async (input = {}) => call('hook.user', input, { rootDir: input.rootDir });
