import assert from 'node:assert/strict';
export const plain=value=>JSON.parse(JSON.stringify(value));
export const at=(value,key)=>key.split('.').reduce((current,part)=>current?.[part],value);
function subset(actual,expected) {
  if(expected&&typeof expected==='object') {
    for(const [key,value]of Object.entries(expected)){assert.ok(actual!=null&&Object.hasOwn(actual,key),`missing ${key}`);subset(actual[key],value);}
  } else assert.deepEqual(actual,expected);
}
export function checkObservation(actual,expect,input=value=>value) {
  const value=plain(actual),wanted=plain(input(expect));
  if(Object.hasOwn(wanted,'equals'))assert.deepEqual(value,wanted.equals);
  if(wanted.subset)subset(value,wanted.subset);
  if(wanted.throws)assert.equal(value.thrown?.message,wanted.throws);
  if(wanted.throwsContains)assert.ok(value.thrown?.message?.includes(wanted.throwsContains),JSON.stringify(value));
  for(const [key,expected]of Object.entries(wanted.paths||{}))assert.deepEqual(at(value,key),expected,key);
  for(const [key,expected]of Object.entries(wanted.keys||{}))assert.deepEqual(Object.keys(at(value,key)),expected,key);
}
export function checkHttp(result,entry,asset) {
  assert.equal(result.status,entry.expect.status);
  assert.equal(result.headers['Content-Type'],entry.asset?'text/html':'application/json');
  if(entry.asset)assert.equal(result.body,asset);
  if(entry.expect.body!==undefined)assert.equal(result.body,entry.expect.body);
  if(entry.bodyContains)assert.ok(result.body.includes(entry.bodyContains),result.body);
  if(entry.bodyPaths)for(const [key,value]of Object.entries(entry.bodyPaths))assert.deepEqual(at(JSON.parse(result.body),key),value,key);
}
