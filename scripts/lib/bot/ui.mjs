import { operationsPanel } from './runtime/panel.mjs';

export const BOT_PAGE_HTML = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="referrer" content="no-referrer"><meta name="viewport" content="width=device-width, initial-scale=1"><title>AIOS Bot</title><style>
:root{--blue:#2757d8;--blue-dark:#1c3fa8;--ink:#16233d;--muted:#5b6b8c;--line:#dbe3f3;--bg:#f5f7fb}
*{box-sizing:border-box} body{margin:0;background:var(--bg);color:var(--ink);font:16px/1.6 system-ui,-apple-system,'Segoe UI','Microsoft YaHei',sans-serif}
main{max-width:760px;margin:0 auto;padding:24px 16px 40px} header{display:flex;flex-wrap:wrap;align-items:baseline;gap:8px 12px;margin-bottom:16px}
h1{font-size:22px;margin:0} h2{font-size:17px;margin:0 0 12px} .muted{overflow-wrap:anywhere;color:var(--muted);font-size:14px;margin:0}
.card{background:#fff;border:1px solid var(--line);border-radius:14px;padding:18px;box-shadow:0 8px 24px rgba(22,35,61,.06)}
label{display:block;margin-bottom:12px;font-size:14px;color:var(--muted)}
input,textarea{display:block;width:100%;margin-top:6px;padding:10px 12px;border:1px solid var(--line);border-radius:10px;font:inherit;color:var(--ink);background:#fbfcff}
input:focus,textarea:focus,button:focus-visible{outline:2px solid var(--blue);outline-offset:1px}
button{font:inherit;font-weight:600;color:#fff;background:var(--blue);border:0;border-radius:10px;padding:10px 18px;cursor:pointer} button:hover{background:var(--blue-dark)}
button.ghost{background:transparent;color:var(--blue);border:1px solid var(--line);padding:6px 12px}
.notice{color:#b3261e;font-size:14px;margin:10px 0 0}
#log{white-space:pre-wrap;word-break:break-word;background:#fbfcff;border:1px solid var(--line);border-radius:10px;padding:14px;min-height:180px;max-height:52vh;overflow:auto;margin-bottom:14px}
#chat-form{display:flex;gap:10px;align-items:flex-end} #chat-form textarea{margin-top:0;resize:vertical;min-height:52px}
.sr{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
@media (max-width:520px){main{padding:16px 12px 32px}.card{padding:14px}#chat-form{flex-direction:column;align-items:stretch}button{width:100%}}
</style></head>
<body><main>
<header><h1>AIOS Bot</h1><p id="who" class="muted">本地个人助理</p><button id="edit" type="button" class="ghost" hidden>编辑配置</button></header>
<p id="notice" class="notice" role="alert" hidden></p>
<section id="setup" class="card" hidden><h2>连接模型</h2>
<p class="muted">配置和对话保存在本机。验证和聊天会向你填写的地址发送请求。</p>
<form id="setup-form">
<label>助手名称<input name="name" autocomplete="nickname" placeholder="我的 AIOS"></label>
<label>接口地址（兼容 OpenAI）<input name="baseUrl" type="url" required placeholder="https://api.example.com/v1"></label>
<label>模型 ID<input name="model" required placeholder="填写服务商提供的模型 ID"></label>
<label>API Key（可选）<input name="apiKey" type="password" autocomplete="off" placeholder="同一地址留空可沿用原密钥"></label>
<button type="submit">保存并开始</button>
<p id="setup-msg" class="notice" role="status" aria-live="polite"></p>
</form></section>
<section id="chat" class="card" hidden>
<p id="cfg" class="muted"></p>
<div id="log" role="log" aria-live="polite" aria-label="对话记录"></div>
<form id="chat-form">
<label class="sr" for="message">输入消息</label>
<textarea id="message" rows="2" required placeholder="说点什么…"></textarea>
<button type="submit">发送</button>
</form>
<p id="status" class="notice" role="status" aria-live="polite"></p>
</section>
<script>
const el = function (id) {
  return document.getElementById(id);
};
const token = new URL(location.href).searchParams.get('token') || '';
const setup = el('setup'),
  chat = el('chat'),
  log = el('log'),
  statusEl = el('status'),
  notice = el('notice'),
  setupForm = el('setup-form'),
  setupMsg = el('setup-msg'),
  edit = el('edit'),
  input = el('message'),
  who = el('who');
let config = null,
  started = false;
function fail(element, text) {
  element.hidden = false;
  element.textContent = text;
}
async function api(route, options) {
  const init = Object.assign({}, options || {});
  init.headers = Object.assign({ authorization: 'Bearer ' + token }, init.headers || {});
  const res = await fetch(route, init);
  if (!res.ok) throw new Error((await res.text()) || '请求失败（' + res.status + '）');
  return res;
}
function render(state) {
  config = state.config || null;
  who.textContent = (state.identity && state.identity.name) || 'AIOS Bot';
  setup.hidden = Boolean(config);
  chat.hidden = !config;
  edit.hidden = !config;
  if (!config) return;
  el('cfg').textContent = '模型 ' + config.model + ' · ' + config.baseUrl;
  log.textContent = (state.conversations || [])
    .map(function (item) {
      return (item.role === 'user' ? '我' : who.textContent) + '：' + item.content;
    })
    .join('\\n\\n');
  log.scrollTop = log.scrollHeight;
}
async function refresh() {
  try {
    render(await (await api('/api/state')).json());
    notice.hidden = true;
  } catch (error) {
    fail(notice, '无法加载会话：' + error.message + '。请确认令牌后重试。');
  }
}
function onData(raw) {
  if (!raw || raw === '[DONE]') return;
  let item;
  try {
    item = JSON.parse(raw);
  } catch (error) {
    return;
  }
  if (item.type === 'error') throw new Error('回复中断');
  if (item.type !== 'delta') return;
  if (!started) {
    started = true;
    log.textContent += '\\n\\n' + who.textContent + '：';
  }
  log.textContent += item.content || '';
  log.scrollTop = log.scrollHeight;
}
setupForm.addEventListener('submit', async function (event) {
  event.preventDefault();
  const data = new FormData(setupForm),
    key = String(data.get('apiKey') || '').trim();
  const body = {
    baseUrl: String(data.get('baseUrl') || '').trim(),
    model: String(data.get('model') || '').trim(),
    name: String(data.get('name') || '').trim(),
    apiKey: key || undefined,
  };
  const submit = setupForm.querySelector('button');
  if (submit.disabled) return;
  submit.disabled = true;
  setupForm.elements.apiKey.value = '';
  setupMsg.textContent = '正在验证模型…';
  try {
    await api('/api/onboarding', {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(body),
    });
    setupMsg.textContent = '';
    await refresh();
  } catch (error) {
    setupMsg.textContent = '连接失败，请检查接口地址、模型和密钥后重试。';
  } finally {
    submit.disabled = false;
  }
});
edit.addEventListener('click', function () {
  const values = {
    name: who.textContent,
    baseUrl: config.baseUrl,
    model: config.model,
    apiKey: '',
  };
  Object.keys(values).forEach(function (key) {
    setupForm.elements[key].value = values[key] || '';
  });
  setup.hidden = false;
  setupForm.elements.baseUrl.focus();
});
el('chat-form').addEventListener('submit', async function (event) {
  event.preventDefault();
  const message = input.value.trim();
  if (!message || input.disabled) return;
  input.disabled = true;
  edit.disabled = true;
  input.value = '';
  started = false;
  statusEl.textContent = '正在回复…';
  log.textContent += (log.textContent ? '\\n\\n' : '') + '我：' + message;
  log.scrollTop = log.scrollHeight;
  try {
    const res = await api('/api/chat/stream', {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ message: message }),
    });
    const reader = res.body.getReader(),
      decoder = new TextDecoder();
    let buffer = '';
    for (;;) {
      const chunk = await reader.read();
      if (chunk.done) break;
      buffer += decoder.decode(chunk.value, { stream: true });
      const parts = buffer.split('\\n\\n');
      buffer = parts.pop();
      parts.forEach(function (part) {
        part.split('\\n').forEach(function (line) {
          if (line.indexOf('data:') === 0) onData(line.slice(5).trim());
        });
      });
    }
    statusEl.textContent = '';
    await refresh();
  } catch (error) {
    statusEl.textContent = '发送失败：' + error.message + '。请重试。';
    input.value = message;
  } finally {
    input.disabled = false;
    edit.disabled = false;
    input.focus();
  }
});
if (!token) fail(notice, '缺少访问令牌，请通过带 ?token= 的链接打开。');
else refresh();
</script>
${operationsPanel}</main></body>
</html>`;
