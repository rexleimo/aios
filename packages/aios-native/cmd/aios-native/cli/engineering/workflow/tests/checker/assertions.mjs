import assert from 'node:assert/strict';

export function assertStatus(observation,contract){
 assert.equal(observation.signal,null,'status child was signalled');
 assert.equal(observation.exitCode,contract.exitCode,'public status exit code');
 assert.equal(observation.stdout,contract.stdout,'public status exact stdout');
 assert.equal(observation.stderr,contract.stderr,'public status exact stderr');
 assert.equal(observation.stdoutBase64,Buffer.from(contract.stdout).toString('base64'),'public status raw stdout bytes');
 assert.equal(observation.stderrBase64,Buffer.from(contract.stderr).toString('base64'),'public status raw stderr bytes');
 assert.deepEqual(JSON.parse(observation.stdout),contract.json,'public status JSON');
 assert.deepEqual(observation.filesAfter,observation.filesBefore,'read-only status changed owned workspace/home/state/config/runtime inputs');
}
