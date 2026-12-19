export const operationsPanel = `
<section id="ops-root" class="ops-wrap" aria-label="AIOS 任务与插件">
<style>#ops-root{--b:#2563eb;--b2:#eff6ff;--ink:#0f172a;--mut:#64748b;--ln:#e2e8f0;font:14px/1.5 system-ui,-apple-system,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;color:var(--ink);margin:16px 0}#ops-root *{box-sizing:border-box}#ops-root .hd{display:flex;align-items:baseline;gap:8px;flex-wrap:wrap;margin:0 0 10px}#ops-root .hd h2{margin:0;font-size:15px;font-weight:650}#ops-root .hd span{color:var(--mut);font-size:12px}
#ops-root .gd{display:grid;gap:12px;grid-template-columns:minmax(0,1.15fr) minmax(0,1fr)}@media(max-width:820px){#ops-root .gd{grid-template-columns:1fr}}#ops-root .cd{background:#fff;border:1px solid var(--ln);border-radius:10px;padding:12px}#ops-root .cd h3{margin:0 0 9px;font-size:13px;font-weight:650;display:flex;align-items:center;gap:6px}#ops-root .cd h3:before{content:"";width:3px;height:13px;border-radius:2px;background:var(--b)}
#ops-root label{display:block;font-size:12px;color:var(--mut);margin:8px 0 3px}#ops-root input,#ops-root textarea,#ops-root select{width:100%;font:inherit;font-size:13px;color:var(--ink);background:var(--b2);border:1px solid var(--ln);border-radius:7px;padding:7px 9px;outline:none}#ops-root input:focus,#ops-root textarea:focus,#ops-root select:focus{border-color:var(--b);background:#fff;box-shadow:0 0 0 3px rgba(37,99,235,.12)}#ops-root textarea{resize:vertical;min-height:62px}#ops-root .row{display:grid;gap:8px;grid-template-columns:1fr 1fr}
#ops-root button{font:inherit;font-size:13px;cursor:pointer;border:1px solid transparent;border-radius:7px;padding:7px 12px;background:var(--b);color:#fff;font-weight:600}#ops-root button:hover{background:#1d4ed8}#ops-root button.gh{background:#fff;color:var(--b);border-color:#bfdbfe}#ops-root button.gh:hover{background:var(--b2)}#ops-root button:disabled{opacity:.55;cursor:not-allowed}#ops-root .mini{font-size:11.5px;color:var(--mut);margin-top:6px;line-height:1.45}
#ops-root .tsk{border:1px solid var(--ln);border-radius:9px;padding:9px 10px;margin-top:8px}#ops-root .tsk:first-child{margin-top:0}#ops-root .tbar{display:flex;gap:8px;align-items:center;flex-wrap:wrap}#ops-root .ttl{font-weight:600;font-size:13px;flex:1;min-width:120px;word-break:break-word}#ops-root .st{font-size:11px;padding:1px 7px;border-radius:999px;background:var(--b2);color:#1d4ed8;border:1px solid #bfdbfe;white-space:nowrap}#ops-root .st.run{background:#ecfdf5;color:#047857;border-color:#a7f3d0}#ops-root .st.err{background:#fef2f2;color:#b91c1c;border-color:#fecaca}
#ops-root .kv{display:flex;gap:6px;align-items:flex-start;margin-top:6px;font-size:12px;color:var(--mut);flex-wrap:wrap}#ops-root code,#ops-root pre{font-family:ui-monospace,Consolas,monospace;font-size:11.5px}#ops-root pre{margin:6px 0 0;padding:7px 9px;background:#0f172a;color:#e2e8f0;border-radius:7px;overflow:auto;max-height:150px;white-space:pre-wrap;word-break:break-word}#ops-root .cp{font-size:11px;padding:2px 8px;background:#fff;color:#1d4ed8;border:1px solid #bfdbfe;border-radius:999px;font-weight:600}#ops-root .cp:hover{background:var(--b2)}#ops-root .mut{color:var(--mut);font-size:12px}#ops-root .err{color:#b91c1c;font-size:12px;margin-top:6px;word-break:break-word}#ops-root .out{min-height:42px;margin-top:8px;padding:8px 9px;background:#0f172a;color:#dbeafe;border-radius:7px;font-family:ui-monospace,Consolas,monospace;font-size:11.5px;white-space:pre-wrap;word-break:break-word;max-height:190px;overflow:auto}
</style>
<div class="hd"><h2>任务与插件</h2><span id="ops-runtime">正在读取运行时…</span></div>
<div class="gd">
<div class="cd"><h3>新建任务</h3><label for="ops-prompt">要做什么</label><textarea id="ops-prompt" placeholder="例如：为指定文件补充单元测试"></textarea>
<div class="row"><div><label for="ops-title">标题（可选）</label><input id="ops-title" placeholder="留空自动生成"></div><div><label for="ops-worker">执行者</label><select id="ops-worker"><option value="">自动选择</option></select></div></div>
<label for="ops-paths">填写项目相对路径（每行一个）</label><textarea id="ops-paths" placeholder="src/app.ts"></textarea>
<p class="mini" id="ops-files-note">文件路径会随请求发给客户端，任务在独立 Git worktree 中执行，不改动当前工作区。</p>
<div style="margin-top:10px"><button id="ops-submit">提交任务</button> <button id="ops-refresh" class="gh">刷新</button></div><div class="err" id="ops-form-err" hidden></div>
</div><div class="cd"><h3>最近任务</h3><div id="ops-tasks"><p class="mut">加载中…</p></div></div>
</div>
<div class="cd" style="margin-top:12px"><h3>插件</h3>
<div class="row"><div><label for="ops-plugin">选择插件</label><select id="ops-plugin"></select></div><div style="display:flex;align-items:flex-end"><button id="ops-plugin-run" class="gh">运行插件</button></div></div>
<label for="ops-plugin-input">输入</label><textarea id="ops-plugin-input" placeholder="传给插件的文本输入"></textarea><div class="out" id="ops-plugin-out">尚未运行。</div><div class="err" id="ops-plugin-err" hidden></div>
</div>
<script>
(function () {
  var $ = function (i) {
      return document.getElementById(i);
    },
    root = $('ops-root');
  if (!root) {
    return;
  }
  var state = { workers: [], plugins: [], projectDir: '', timer: null, tasks: [] };

  async function getJSON(p) {
    return (await api(p)).json();
  }
  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) {
      n.className = cls;
    }
    if (text != null) {
      n.textContent = String(text);
    }
    return n;
  }
  function copyBtn(v, label) {
    var b = el('button', 'cp', label || '复制');
    b.type = 'button';
    b.addEventListener('click', function () {
      var back = function () {
          b.textContent = label || '复制';
        },
        done = function (m) {
          b.textContent = m;
          setTimeout(back, 1200);
        };
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(String(v)).then(
          function () {
            done('已复制');
          },
          function () {
            done('失败');
          },
        );
      } else {
        done('不支持');
      }
    });
    return b;
  }
  async function loadRuntime() {
    var out = $('ops-runtime');
    try {
      var rt = await getJSON('/api/runtime');
      state.workers = Array.isArray(rt.workers) ? rt.workers : [];
      state.plugins = Array.isArray(rt.plugins) ? rt.plugins : [];
      state.projectDir = rt.projectDir || '';
      renderWorkers();
      renderPlugins();
      out.textContent =
        '项目 ' +
        (state.projectDir || '未提供') +
        ' · 执行者 ' +
        state.workers.filter((w) => w.admitted).length +
        ' · 插件 ' +
        state.plugins.length;
    } catch (e) {
      out.textContent = '运行时不可用：' + e.message;
    }
  }
  function renderWorkers() {
    var s = $('ops-worker');
    while (s.options.length > 1) {
      s.remove(1);
    }
    state.workers.forEach(function (w) {
      var o = document.createElement('option');
      o.value = w.id;
      if (w.admitted) {
        o.textContent = w.id;
      } else {
        o.textContent = w.id + '（不可用：' + (w.reason || '未准入') + '）';
        o.disabled = true;
      }
      s.appendChild(o);
    });
  }
  function renderPlugins() {
    var s = $('ops-plugin');
    s.textContent = '';
    state.plugins.forEach(function (p) {
      var o = document.createElement('option');
      o.value = p.id;
      var pm = Array.isArray(p.permissions) ? p.permissions.join(', ') : '';
      o.disabled = Boolean(p.disabled);
      const kind = p.runtime === 'node-v1' ? 'Node · 可联网' : p.runtime;
      o.textContent = p.disabled ? p.id + '（完整性检查失败）' : p.id + ' · ' + kind + (pm ? '（' + pm + '）' : '');
      s.appendChild(o);
    });
    if (!state.plugins.length) {
      var o = document.createElement('option');
      o.value = '';
      o.textContent = '暂无可用插件';
      o.disabled = true;
      s.appendChild(o);
    }
  }
  function busy() {
    return state.tasks.some(function (t) {
      var s = String(t.status || '').toLowerCase();
      return s === 'running' || s === 'queued' || s === 'pending' || s === 'checkpoint';
    });
  }
  function taskCard(t) {
    var c = el('div', 'tsk'),
      bar = el('div', 'tbar'),
      st = String(t.status || '未知');
    bar.appendChild(el('div', 'ttl', t.title || t.id || '未命名任务'));
    bar.appendChild(
      el(
        'span',
        'st' + (/run|work|busy/i.test(st) ? ' run' : '') + (/err|fail/i.test(st) ? ' err' : ''),
        st,
      ),
    );
    c.appendChild(bar);
    var meta = el('div', 'kv');
    if (t.workerId) {
      meta.appendChild(el('span', null, '执行者 ' + t.workerId));
    }
    if (t.workspace) {
      meta.appendChild(el('span', null, 'worktree'));
      meta.appendChild(el('code', null, t.workspace));
      meta.appendChild(copyBtn(t.workspace, '复制路径'));
    }
    if (meta.childNodes.length) {
      c.appendChild(meta);
    }
    if (t.result && t.result.summary) {
      c.appendChild(el('p', 'mut', t.result.summary));
    }
    if (t.diff) {
      c.appendChild(el('div', 'kv', '差异'));
      c.appendChild(el('pre', null, t.diff));
      var dr = el('div', 'kv');
      dr.appendChild(copyBtn(t.diff, '复制 diff'));
      c.appendChild(dr);
    }
    if (t.error) {
      c.appendChild(el('div', 'err', t.error));
    }
    renderCheck(c, t);
    return c;
  }
  function renderCheck(card, task) {
    const check = task.check;
    const group = el('div', 'kv');
    async function post(route, data) {
      try {
        await api('/api/tasks/' + encodeURIComponent(task.id) + '/' + route, {
          method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(data),
        });
        await loadTasks();
      } catch (error) {
        card.appendChild(el('p', 'err', '未执行，请核对命令和任务状态。' + error.message));
      }
    }
    function button(label, handler) {
      const b = el('button', 'gh', label);
      b.type = 'button';
      b.onclick = handler;
      group.appendChild(b);
    }
    if (check) {
      card.appendChild(el('pre', null, check.cwd + '\\n' + JSON.stringify(check.command) + '\\n' + check.status));
      if (check.outcome) {
        const result = check.outcome;
        card.appendChild(el('pre', null, '退出码 ' + result.status + '\\n' + result.stdout + result.stderr));
      }
    }
    if (check?.status === 'pending') {
      button('批准本次执行', () => post('approve', { approvalId: check.id, decision: 'approve' }));
      button('拒绝', () => post('approve', { approvalId: check.id, decision: 'deny' }));
    } else if (task.status === 'completed') {
      const choices = el('select');
      choices.setAttribute('aria-label', '工作区检查');
      for (const name of ['git status --short', 'git diff --stat', 'git diff --check', 'node --check']) {
        choices.appendChild(el('option', null, name));
      }
      const file = el('input');
      file.placeholder = '项目相对路径，例如 src/main.js';
      file.hidden = true;
      choices.onchange = () => { file.hidden = choices.value !== 'node --check'; };
      group.append(choices, file);
      button('预览命令', () => {
        const command = choices.value.split(' ');
        if (!file.hidden) command.push(file.value.trim());
        return post('check', { command });
      });
    }
    card.appendChild(group);
  }
  function renderTasks() {
    var box = $('ops-tasks');
    box.textContent = '';
    if (!state.tasks.length) {
      box.appendChild(el('p', 'mut', '暂无任务，提交后会显示在这里。'));
      return;
    }
    state.tasks
      .slice(-8)
      .reverse()
      .forEach(function (t) {
        box.appendChild(taskCard(t));
      });
  }
  async function loadTasks() {
    try {
      const hadRunning = busy();
      var d = await getJSON('/api/tasks');
      state.tasks = Array.isArray(d.tasks) ? d.tasks : [];
      renderTasks();
      if (hadRunning && !busy()) await refresh();
      schedule();
    } catch (e) {
      var box = $('ops-tasks');
      box.textContent = '';
      box.appendChild(el('p', 'err', '任务读取失败：' + e.message));
    }
  }
  function schedule() {
    if (state.timer) {
      clearTimeout(state.timer);
      state.timer = null;
    }
    if (busy()) {
      state.timer = setTimeout(loadTasks, 3000);
    }
  }
  async function submit() {
    var btn = $('ops-submit'),
      err = $('ops-form-err'),
      prompt = ($('ops-prompt').value || '').trim();
    err.hidden = true;
    if (!prompt) {
      err.textContent = '请先填写任务内容。';
      err.hidden = false;
      return;
    }
    var files = [];

    ($('ops-paths').value || '').split(/\\r?\\n/).forEach(function (p) {
      p = p.trim();
      if (p) {
        files.push(p);
      }
    });
    files = files.filter(function (p, idx) {
      return files.indexOf(p) === idx;
    });
    btn.disabled = true;
    btn.textContent = '提交中…';
    try {
      await api('/api/tasks', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({
          prompt: prompt,
          title: ($('ops-title').value || '').trim(),
          workerId: $('ops-worker').value || '',
          files: files,
        }),
      });
      $('ops-prompt').value = '';
      $('ops-title').value = '';
      $('ops-paths').value = '';
      await loadTasks();
    } catch (e) {
      err.textContent = '提交失败：' + e.message;
      err.hidden = false;
    } finally {
      btn.disabled = false;
      btn.textContent = '提交任务';
    }
  }
  async function runPlugin() {
    var id = $('ops-plugin').value,
      out = $('ops-plugin-out'),
      err = $('ops-plugin-err'),
      btn = $('ops-plugin-run');
    err.hidden = true;
    if (!id) {
      err.textContent = '请选择插件。';
      err.hidden = false;
      return;
    }
    btn.disabled = true;
    btn.textContent = '运行中…';
    out.textContent = '运行中…';
    try {
      var d = await (
        await api('/api/plugins/run', {
          method: 'POST',
          headers: { 'content-type': 'application/json' },
          body: JSON.stringify({ id: id, input: $('ops-plugin-input').value || '' }),
        })
      ).json();
      out.textContent = typeof d.output === 'string' && d.output ? d.output : '（无输出）';
    } catch (e) {
      out.textContent = '运行失败';
      err.textContent = e.message;
      err.hidden = false;
    } finally {
      btn.disabled = false;
      btn.textContent = '运行插件';
    }
  }
  function updateNote() {
    var n = 0;
    n += ($('ops-paths').value || '').split(/\\r?\\n/).filter(function (x) {
      return x.trim();
    }).length;
    $('ops-files-note').textContent =
      '将发送 ' +
      n +
      ' 个文件的 Git HEAD 内容给客户端及其模型服务；任务在独立 Git worktree 中执行，不会改动当前工作区。';
  }
  $('ops-submit').addEventListener('click', submit);
  $('ops-refresh').addEventListener('click', function () {
    loadRuntime();
    loadTasks();
  });
  $('ops-plugin-run').addEventListener('click', runPlugin);

  $('ops-paths').addEventListener('input', updateNote);
  loadRuntime();
  loadTasks();
  updateNote();
})();
</script>
`;
