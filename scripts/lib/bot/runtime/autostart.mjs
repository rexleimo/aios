import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import { spawnSync } from 'node:child_process';

const label = 'top.rexai.aios.bot';
const marker = 'AIOS Bot · ' + label;
const xml = value => value.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');

function shortcut(file, args, write) {
  const script = [
    "$ErrorActionPreference = 'Stop'",
    '$link = (New-Object -ComObject WScript.Shell).CreateShortcut($env:BOT_LINK)',
    'if ($env:BOT_SAVE -eq "yes") {',
    '$link.TargetPath = $env:BOT_NODE',
    '$link.Arguments = $env:BOT_ARGS',
    '$link.WorkingDirectory = $env:BOT_CWD',
    '$link.Description = $env:BOT_OWNER',
    '$link.WindowStyle = 7',
    '$link.Save()',
    '}',
    'if ($link.Description -ne $env:BOT_OWNER) {exit 2}',
    'if ($link.TargetPath -ne $env:BOT_NODE -or $link.Arguments -ne $env:BOT_ARGS) {exit 3}',
  ].join('\n');
  const result = spawnSync(path.join(process.env.SystemRoot, 'System32/WindowsPowerShell/v1.0/powershell.exe'),
    ['-NoProfile', '-NonInteractive', '-Command', script], {
      windowsHide: true, timeout: 10000, stdio: 'ignore',
      env: { ...process.env, BOT_LINK: file, BOT_OWNER: marker, BOT_NODE: process.execPath,
        BOT_SAVE: write ? 'yes' : 'no', BOT_CWD: path.dirname(args[0]),
        BOT_ARGS: args.map(arg => '"' + arg.replace(/(\\+)$/, '$1$1') + '"').join(' ') },
    });
  if (result.status === 2) throw new Error('autostart-file-not-owned');
  if (!write && result.status === 3) return false;
  if (result.status !== 0) throw new Error('shortcut-operation-failed');
  return true;
}

export function autostart(action, { entry, stateDir, projectDir, dryRun = false,
  platform = process.platform, home = os.homedir(), appData = process.env.APPDATA }) {
  if (!['enable', 'disable', 'status'].includes(action)) throw new Error('expected enable, disable or status');
  const windows = platform === 'win32';
  if (!windows && platform !== 'darwin') {
    if (action !== 'status') throw new Error('autostart-unsupported-platform');
    return { supported: false, enabled: false };
  }
  const file = windows
    ? path.join(appData, 'Microsoft/Windows/Start Menu/Programs/Startup/AIOS Bot.lnk')
    : path.join(home, 'Library/LaunchAgents', label + '.plist');
  const args = [entry, 'desktop-start', '--state-dir', stateDir, '--project', projectDir];
  if (args.some(s => /[\r\n\0"]/.test(s))) throw new Error('invalid-login-argument');
  const plist = '<?xml version="1.0" encoding="UTF-8"?>\n<plist version="1.0"><dict>\n' +
    '<key>Label</key><string>' + label + '</string>\n<key>ProgramArguments</key><array>' +
    [process.execPath, ...args].map(value => '<string>' + xml(value) + '</string>').join('') +
    '</array>\n<key>RunAtLoad</key><true/>\n</dict></plist>\n';
  const stat = fs.lstatSync(file, { throwIfNoEntry: false });
  let current = false;
  if (stat) {
    if (!stat.isFile() || stat.nlink !== 1) throw new Error('autostart-file-not-owned');
    if (windows) current = shortcut(file, args, false);
    else {
      const prior = fs.readFileSync(file, 'utf8');
      if (!prior.includes('<key>Label</key><string>' + label + '</string>')) throw new Error('autostart-file-not-owned');
      current = prior === plist;
    }
  }
  const change = action === 'enable' ? !current : action === 'disable' && Boolean(stat);
  if (change && !dryRun) {
    if (action === 'disable') fs.unlinkSync(file);
    else {
      fs.mkdirSync(path.dirname(file), { recursive: true });
      if (windows) shortcut(file, args, true);
      else fs.writeFileSync(file, plist, { mode: 0o600, flag: stat ? 'w' : 'wx' });
    }
  }
  return { supported: true, path: file, target: 'desktop', enabled: fs.existsSync(file), dryRun, change,
    matches: change && !dryRun ? action === 'enable' : current };
}
