# AIOS install consent test review

## Reviewed test changes

- `scripts/tests/foundation/release/consent/installer-consent.test.mjs` verifies both release installers detect clients and contain no workflow reconciler, all-client projection, or Rex projection call.
- `scripts/tests/execution/aios-runtime/aios-lifecycle-plan.test.mjs` verifies setup dry-run returns before workflow or component dependencies are invoked and reports the selected client, scope, components, and no-write result.
- `scripts/tests/tooling/shell/desktop/shell-actions.test.mjs` verifies client preview and apply actions use the explicit `skills,native,agents` component set, skip post-install doctor work, and keep the confirmation flag only on apply.
- `scripts/tests/tooling/clients/mcp/action-service.test.mjs` remains the approval-chain coverage for per-client MCP preview, exact preview consumption, revision forwarding, and explicit confirmation. The MCP wizard now labels the selected client landing as the authorization target.

## Review result

The tests assert observable behavior through source contracts, fixed argv, dependency call counts, and the existing MCP action service. No assertion was weakened to make the implementation pass. The focused receipt command passed with exit code 0.
