import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';

const STATE_FILE = 'state.json';
const SECRETS_FILE = 'secrets.json';
const TOKEN_FILE = 'auth-token';

export function defaultState() {
  return {
    schemaVersion: 1,
    identity: null,
    config: null,
    conversations: [],
    memories: [],
    tasks: [],
    inbox: [],
    triggers: [],
    plugins: [],
    audit: [],
    accelerationPolicy: {
      enabled: false,
      profileId: '',
      workerId: '',
      mode: 'work',
      scope: 'project',
    },
  };
}

export function newId(prefix) {
  return `${prefix}_${crypto.randomUUID()}`;
}

export function nowIso() {
  return new Date().toISOString();
}

export function redactText(value, secrets = []) {
  let text = String(value ?? '');
  for (const secret of secrets) {
    if (typeof secret === 'string' && secret.length >= 4) {
      text = text.split(secret).join('[REDACTED]');
    }
  }
  return text;
}

function redactValue(value, secrets) {
  if (typeof value === 'string') return redactText(value, secrets);
  if (Array.isArray(value)) return value.map((item) => redactValue(item, secrets));
  if (value && typeof value === 'object') {
    return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, redactValue(item, secrets)]));
  }
  return value;
}

function readJson(file, fallback) {
  try {
    return JSON.parse(fs.readFileSync(file, 'utf8'));
  } catch {
    return fallback;
  }
}

function atomicWrite(file, content, mode = 0o644) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const temp = `${file}.${process.pid}.tmp`;
  fs.writeFileSync(temp, content, { encoding: 'utf8', mode });
  fs.renameSync(temp, file);
  try { fs.chmodSync(file, mode); } catch {}
}

export function createStore({ stateDir }) {
  const root = path.resolve(stateDir);
  const statePath = path.join(root, STATE_FILE);
  const secretsPath = path.join(root, SECRETS_FILE);
  const tokenPath = path.join(root, TOKEN_FILE);
  fs.mkdirSync(root, { recursive: true });

  const loaded = readJson(statePath, null);
  const state = { ...defaultState(), ...(loaded && typeof loaded === 'object' ? loaded : {}) };
  state.schemaVersion = 1;
  if (!state.accelerationPolicy || typeof state.accelerationPolicy !== 'object') {
    state.accelerationPolicy = defaultState().accelerationPolicy;
  }
  for (const key of ['conversations', 'memories', 'tasks', 'inbox', 'triggers', 'plugins', 'audit']) {
    if (!Array.isArray(state[key])) state[key] = [];
  }
  const secrets = readJson(secretsPath, {});
  let authToken = '';
  try { authToken = fs.readFileSync(tokenPath, 'utf8').trim(); } catch {}
  if (!authToken) {
    authToken = crypto.randomBytes(24).toString('hex');
    atomicWrite(tokenPath, `${authToken}\n`, 0o600);
  }

  function secretValues() {
    const values = Object.values(secrets).filter((value) => typeof value === 'string' && value.length >= 4);
    if (authToken && authToken.length >= 4) values.push(authToken);
    return values;
  }

  function save() {
    const safe = redactValue(state, secretValues());
    atomicWrite(statePath, `${JSON.stringify(safe, null, 2)}\n`);
    return state;
  }

  function setSecrets(next = {}) {
    for (const [key, value] of Object.entries(next)) {
      if (value === undefined || value === null || value === '') delete secrets[key];
      else secrets[key] = String(value);
    }
    atomicWrite(secretsPath, `${JSON.stringify(secrets, null, 2)}\n`, 0o600);
  }

  function getSecret(key) {
    return secrets[key] || '';
  }

  function audit(type, detail = {}) {
    state.audit.push({ id: newId('audit'), type, detail: redactValue(detail, secretValues()), at: nowIso() });
    if (state.audit.length > 500) state.audit = state.audit.slice(-500);
  }

  function cleanView() {
    return JSON.parse(JSON.stringify({
      identity: state.identity,
      config: state.config,
      conversations: state.conversations,
      memories: state.memories,
      tasks: state.tasks,
      inbox: state.inbox,
      triggers: state.triggers,
      plugins: state.plugins,
    }));
  }

  return {
    root,
    statePath,
    token: authToken,
    state,
    save,
    setSecrets,
    getSecret,
    secretValues,
    audit,
    cleanView,
    redact: (value) => redactValue(value, secretValues()),
  };
}

export function appendConversation(store, entry) {
  const message = {
    id: newId('msg'),
    role: entry.role,
    content: store.redact(entry.content),
    at: nowIso(),
    ...(entry.taskId ? { taskId: entry.taskId } : {}),
  };
  store.state.conversations.push(message);
  store.save();
  return message;
}
