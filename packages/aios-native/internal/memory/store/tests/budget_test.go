package store_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreSourceBudgets(t *testing.T) {
	root, err := filepath.Abs("../../../../../..")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// The test supplies its untracked Go inventory. Config loading, measurement,
	// exemptions, baselines and every budget judgement remain canonical Rex code.
	source := `import fs from 'node:fs';
import path from 'node:path';
import {pathToFileURL} from 'node:url';
const root = process.argv[1];
const {runStandards} = await import(pathToFileURL(path.join(root, 'rex-harness/src/standards/check.mjs')));
const files = [];
function walk(relative) {
  for (const entry of fs.readdirSync(path.join(root, relative), {withFileTypes:true})) {
    const target = relative + '/' + entry.name;
    if (entry.isDirectory()) walk(target); else files.push(target);
  }
}
walk('packages/aios-native/internal/memory/store');
walk('packages/aios-native/internal/filelock');
const gitImpl = args => ({ok:true, stdout: args[0] === 'rev-parse' ? 'true' : Buffer.from(files.join('\0')+'\0')});
for (const rule of ['fileLines', 'directoryEntries']) {
  const result = await runStandards({rootDir:root, rule, json:true, extensions:['.go','.mjs'], gitImpl});
  if (result.exitCode !== 0) process.exitCode = result.exitCode;
}`
	command := exec.CommandContext(ctx, "node", "--input-type=module", "-e", source, root)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("canonical configured standards check: %v\n%s", err, output)
	}
	t.Logf("%s", output)
}
