// Permanent destination: tests/fixtures/no-node-business.mjs. Test loader only.
import { registerHooks } from 'node:module';

registerHooks({resolve(specifier,context,next){
 const resolved=next(specifier,context),url=resolved.url.replaceAll('\\','/');
 // Public tools/list uses this description-only outer transport formatter.
 if(url.endsWith('/scripts/lib/foundation/planning/ops/mcp-compact.mjs'))return resolved;
 if(url.includes('/scripts/lib/foundation/planning/')||url.includes('/scripts/lib/execution/workflows/adapters/')){
  throw new Error('NATIVE_COVERAGE_FAILURE: Node workflow business module loaded: '+url);
 }
 return resolved;
}});
