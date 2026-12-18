export const BOT_PAGE_HTML = `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>AIOS Bot</title>
  <style>
    body { font-family: system-ui, sans-serif; margin: 0; background: #f5f7fb; color: #18202f; }
    main { max-width: 760px; margin: 0 auto; padding: 24px 16px; }
    h1 { font-size: 22px; }
    #log { background: #fff; border: 1px solid #dde3ee; border-radius: 10px; padding: 12px; min-height: 160px; white-space: pre-wrap; }
    form { display: flex; gap: 8px; margin-top: 12px; }
    textarea { flex: 1; min-height: 48px; padding: 8px; border-radius: 8px; border: 1px solid #cfd7e6; }
    button { padding: 8px 14px; border-radius: 8px; border: 0; background: #2757d8; color: white; cursor: pointer; }
  </style>
</head>
<body>
  <main>
    <h1>AIOS Bot</h1>
    <p>本地个人 bot · 受令牌保护的本地界面</p>
    <div id="log"></div>
    <form id="chat-form">
      <textarea id="message" placeholder="给小助发消息…"></textarea>
      <button type="submit">发送</button>
    </form>
  </main>
  <script>
    const token = new URL(location.href).searchParams.get('token') || '';
    const log = document.getElementById('log');
    async function api(route, options = {}) {
      const res = await fetch(route, {
        ...options,
        headers: { authorization: 'Bearer ' + token, ...(options.headers || {}) },
      });
      if (!res.ok) throw new Error(await res.text());
      return res;
    }
    async function refresh() {
      try {
        const state = await (await api('/api/state')).json();
        const lines = [];
        if (state.identity) lines.push('身份：' + state.identity.name);
        for (const msg of state.conversations.slice(-20)) lines.push((msg.role === 'user' ? '你：' : '小助：') + msg.content);
        log.textContent = lines.join('\\n');
      } catch (error) { log.textContent = String(error.message || error); }
    }
    document.getElementById('chat-form').addEventListener('submit', async (event) => {
      event.preventDefault();
      const box = document.getElementById('message');
      const message = box.value.trim();
      if (!message) return;
      box.value = '';
      try {
        const res = await api('/api/chat/stream', {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          body: JSON.stringify({ message }),
        });
        const reader = res.body.getReader();
        const decoder = new TextDecoder();
        let buffer = '';
        for (;;) {
          const { value, done } = await reader.read();
          if (done) break;
          buffer += decoder.decode(value, { stream: true });
          const chunks = buffer.split('\\n\\n');
          buffer = chunks.pop() || '';
          for (const chunk of chunks) {
            if (!chunk.startsWith('data:')) continue;
            const data = chunk.slice(5).trim();
            if (!data || data === '[DONE]') continue;
            try {
              const event = JSON.parse(data);
              if (event.type === 'delta' && event.content) log.textContent += event.content;
              else if (event.type === 'error') log.textContent += '\\n错误：' + String(event.error || 'stream-error');
            } catch {}
          }
        }
        await refresh();
      } catch (error) { log.textContent += '\\n错误：' + String(error.message || error); }
    });
    refresh();
  </script>
</body>
</html>
`;
