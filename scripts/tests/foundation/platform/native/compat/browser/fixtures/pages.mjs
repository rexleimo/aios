import assert from 'node:assert/strict';
import http from 'node:http';
import { once } from 'node:events';

const page = `<!doctype html><html><head><meta charset="utf-8"><title>Browser Fixture Ω😀</title>
<style>body{margin:0;background:#fff;font:16px Arial}main{padding:20px}button,input{display:block;margin:8px}
#tile{width:120px;height:80px;background:rgb(220,20,60)}#below{margin-top:1200px}
#cover{position:fixed;inset:0;background:#fff;z-index:9}#hidden{display:none}</style></head>
<body><main><h1>Fixture heading</h1><button id="arm">Arm cover</button><button id="click">Commit</button><button id="double">Double</button>
<button class="dup">First</button><button class="dup">Second</button><button id="hidden">Later</button>
<label for="field">Fixture field</label><input id="field" value="old"><div id="edit" contenteditable>old</div>
<input id="upload" type="file" multiple><input id="single" type="file"><input id="directory" type="file" webkitdirectory>
<div id="shadow"></div><div id="tile"></div><p id="pii">test@example.invalid 4111 1111 1111 1111</p>
<iframe id="same" src="/frame"></iframe><iframe id="oop" src="__CROSS_ORIGIN__/frame"></iframe>
<p id="below">Below viewport</p><canvas width="60" height="40"></canvas></main>
<script>
const events=[];window.fixture={events};
async function record(kind,extra={}){const value={kind,...extra};events.push(value);await fetch('/event',{method:'POST',body:JSON.stringify(value)});}
document.querySelector('#click').onclick=()=>record('click');
document.querySelector('#double').ondblclick=()=>record('double');
document.querySelector('#arm').onclick=()=>{const cover=document.createElement('div');cover.id='cover';document.body.append(cover);fetch('/barrier').then(()=>cover.remove());};
for(const [i,node] of [...document.querySelectorAll('.dup')].entries())node.onclick=()=>record('duplicate',{index:i});
for(const selector of ['#field','#edit'])for(const kind of ['input','change'])document.querySelector(selector).addEventListener(kind,e=>record(kind,{value:e.target.value??e.target.textContent}));
document.querySelector('#shadow').attachShadow({mode:'open'}).innerHTML='<button id="shadow-button">Shadow action</button>';
document.querySelector('#shadow-button')?.addEventListener('click',()=>record('unreachable'));
document.querySelector('#shadow').shadowRoot.querySelector('button').onclick=()=>record('shadow');
for(const node of document.querySelectorAll('input[type=file]'))node.onchange=async()=>record('upload',{files:await Promise.all([...node.files].map(async f=>({name:f.name,type:f.type,size:f.size,lastModified:f.lastModified,text:f.size<32?await f.text():null})))});
addEventListener('message',event=>record('frame',{value:event.data}));
const query=new URLSearchParams(location.search);
if(query.has('delayed')){const cover=document.createElement('div');cover.id='cover';document.body.append(cover);fetch('/barrier').then(()=>{cover.remove();document.querySelector('#hidden').style.display='block';});}
if(query.has('network'))fetch('/barrier');
</script></body></html>`;

export async function openPages() {
  const events = [];
  const waiting = new Set();
  const eventWaiters = [];
  const barrierWaiters = [];
  const sockets = new Set();
  let peerOrigin;
  const server = http.createServer(async (request, response) => {
    const url = new URL(request.url, 'http://fixture.invalid');
    if (url.pathname === '/event') {
      const chunks = [];
      for await (const chunk of request) chunks.push(chunk);
      const event = JSON.parse(Buffer.concat(chunks));
      events.push(event);
      for (const waiter of [...eventWaiters]) if (waiter.predicate(events)) waiter.resolve(events);
      response.end('recorded');
    } else if (url.pathname === '/barrier') {
      waiting.add(response);
      for (const resolve of barrierWaiters.splice(0)) resolve();
      response.once('close', () => waiting.delete(response));
    } else if (url.pathname === '/redirect') {
      response.writeHead(302, { location: '/page' }).end();
    } else if (url.pathname === '/download') {
      response.writeHead(200, { 'content-disposition': 'attachment; filename="fixture.txt"' }).end('fixture');
    } else if (url.pathname === '/frame') {
      response.setHeader('content-type', 'text/html; charset=utf-8');
      response.end('<button id="frame-button" onclick="parent.postMessage(\'frame-click\',\'*\')">Frame action</button>');
    } else if (url.pathname === '/login') {
      response.end('<title>Sign in</title><form><input type="password"><button>Sign in</button></form>');
    } else if (url.pathname === '/captcha') {
      response.end('<title>Verify you are human</title><div class="g-recaptcha">captcha</div>');
    } else if (url.pathname === '/fail') {
      request.socket.destroy();
    } else {
      response.setHeader('content-type', 'text/html; charset=utf-8');
      response.end(page.replace('__CROSS_ORIGIN__', peerOrigin));
    }
  });
  server.on('connection', socket => { sockets.add(socket); socket.once('close', () => sockets.delete(socket)); });
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  const port = server.address().port;
  // Same owned listener, different site host; OOPIF cases additionally use site-per-process fixture launch.
  peerOrigin = `http://localhost:${port}`;
  return {
    origin: `http://127.0.0.1:${port}`, crossOrigin: peerOrigin, port, events,
    release() { for (const response of waiting) response.end('released'); },
    waitForBarrier() {
      if (waiting.size) return Promise.resolve();
      return new Promise((resolve, reject) => {
        const timer = setTimeout(() => {
          const index = barrierWaiters.indexOf(done);
          if (index >= 0) barrierWaiters.splice(index, 1);
          reject(new Error('fixture network barrier not entered'));
        }, 5000);
        const done = () => { clearTimeout(timer); resolve(); };
        barrierWaiters.push(done);
      });
    },
    until(predicate) {
      if (predicate(events)) return Promise.resolve(events);
      return new Promise((resolve, reject) => {
        const waiter = { predicate, resolve: value => { clearTimeout(timer); remove(); resolve(value); } };
        const remove = () => { const index = eventWaiters.indexOf(waiter); if (index >= 0) eventWaiters.splice(index, 1); };
        const timer = setTimeout(() => { remove(); reject(new Error('page observation barrier timed out')); }, 5000);
        eventWaiters.push(waiter);
      });
    },
    async close() {
      for (const response of waiting) response.end('fixture shutdown');
      const socketJoins = [...sockets].map(socket => once(socket, 'close'));
      server.closeIdleConnections();
      await new Promise((resolve, reject) => server.close(error => error ? reject(error) : resolve()));
      await Promise.all(socketJoins);
      assert.equal(waiting.size, 0);
      assert.equal(sockets.size, 0);
      assert.equal(eventWaiters.length, 0);
      assert.equal(barrierWaiters.length, 0);
      return { port, fixturePID: process.pid, listenersClosed: true };
    },
  };
}
