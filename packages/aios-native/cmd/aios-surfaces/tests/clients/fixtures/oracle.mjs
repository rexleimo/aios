import fs from 'node:fs';
import { createClientManager } from './original/scripts/lib/tooling/clients/index.mjs';
const options = JSON.parse(fs.readFileSync(0, 'utf8'));
const result = await createClientManager(options).inventory();
process.stdout.write(JSON.stringify(result));
