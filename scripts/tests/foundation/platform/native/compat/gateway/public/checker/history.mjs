import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { bind,planning,root,sha } from '../../support/bindings.mjs';
const read=name=>JSON.parse(fs.readFileSync(path.join(planning,name)));

// Historical lookup admits only exact parent-recorded path rebases. Assertions stay frozen.
export function verifyRelocation(row,originalBytes,currentBytes){
  assert.equal(sha(originalBytes),row.sha256);const from="from '../mcp-client.mjs'",to="from '../../mcp-client.mjs'";
  const original=originalBytes.toString('utf8'),current=currentBytes.toString('utf8');
  assert.equal(original.split(from).length,2);assert.equal(current.split(to).length,2);
  assert.equal(sha(Buffer.from(current.replace(to,from))),row.sha256,'Import-only reverse must restore exact original bytes');
  assert.equal(current,original.replace(from,to),'Relocation may change only literal import depth');
}
export function protectedHistory(){
  const frozen=read('gateway-native-public-freeze.json');for(const item of frozen.frozen)assert.equal(bind(item.path).sha256,item.sha256,'Frozen original changed: '+item.path);
  const admission=read('gateway-native-parent-test-design-admission.json');assert.equal(admission.plannedUniqueIDs,500);assert.equal(admission.frozenDrafts.length,29);
  for(const item of admission.frozenDrafts)assert.equal(bind(item.path).sha256,item.sha256);
  const archive=read('gateway-native-test-legacy-source.json');for(const item of archive.files)assert.equal(sha(Buffer.from(item.bytesBase64,'base64')),item.sha256,'Frozen source archive damaged');
  const authority=read('gateway-native-test-authority.json');for(const item of authority.legacyTests)assert.equal(bind(item.path).sha256,item.sha256,'Frozen Node test changed: '+item.path);
  const grouping=read('contextdb-compat-grouping-before.json'),verification=read('contextdb-compat-grouping-verification.json');assert.equal(grouping.files.length,3);assert.equal(verification.status,'PASS');
  const relocations=grouping.files.map(item=>{assert.equal(fs.existsSync(path.join(root,item.source)),false);verifyRelocation(item,Buffer.from(item.base64,'base64'),fs.readFileSync(path.join(root,item.target)));const target=bind(item.target);assert(verification.inputs.files.some(row=>row.path===item.target&&row.sha256===target.sha256&&row.originalSHA256===item.sha256&&row.importOnlyReverseByteExact===true));return {source:item.source,sourceSHA256:item.sha256,target:target.path,targetSHA256:target.sha256,reverseByteExact:true};});
  const historicalNode=archive.files.map(item=>({path:item.path,historicalSHA256:item.sha256,currentSHA256:fs.existsSync(path.join(root,item.path))?bind(item.path).sha256:null}));
  return {frozenOriginals:frozen.frozen.length,frozenOriginalDrafts:admission.frozenDrafts.length,historicalPrototypeInstances:admission.prototypeOrDraftCount,historicalAdmittedInputs:admission.authenticatedInputFiles,frozenNodeTests:authority.legacyTests.length,archivedNodeSources:archive.files.length,historicalNode,sourceRebases:relocations,epochs:{historicalAdmission:bind(path.join(planning,'gateway-native-parent-test-design-admission.json')),parentDisclosedTransitions:admission.disclosedParentTransitions,currentLayoutBefore:bind(path.join(planning,'contextdb-compat-grouping-before.json')),currentLayoutVerification:bind(path.join(planning,'contextdb-compat-grouping-verification.json'))},claim:'Original test/artifact hashes remain exact. Current product sources use fresh dynamic build proof; no blanket historical source equivalence claim.'};
}
