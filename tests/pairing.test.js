'use strict';
// Pairing from the command line, the "port is busy" message in both directions, and the VoiceStudio pass-through
// with the secret. The program runs from a temporary folder; VoiceStudio and the other relay are fakes.
const test = require('node:test');
const assert = require('node:assert');
const http = require('http');
const fs = require('fs');
const path = require('path');
const { spawn } = require('child_process');
const { startRelay, request, wait } = require('./harness');

function cli(R, args) {
  return new Promise((resolve) => {
    const p = spawn(R.bin, args, { env: R.env });
    let out = '';
    p.stdout.on('data', (c) => (out += c)); p.stderr.on('data', (c) => (out += c));
    const t = setTimeout(() => p.kill(), 15000);
    p.on('close', (status) => { clearTimeout(t); resolve({ status, out }); });
  });
}
function fake(handler) {
  return new Promise((resolve) => { const s = http.createServer(handler); s.listen(0, '127.0.0.1', () => resolve({ s, port: s.address().port })); });
}

test('--show-secret prints the saved secret and a code; --new-secret replaces it', async () => {
  const R = await startRelay();
  try {
    const shown = await cli(R, ['--show-secret']);
    assert.match(shown.out, new RegExp('Pairing secret: ' + R.secret));
    assert.match(shown.out, /Pairing code:\s+SVOBS1-/);
    const fresh = await cli(R, ['--new-secret']);
    const m = /Pairing secret: (\w+)/.exec(fresh.out);
    assert.ok(m && m[1] !== R.secret && m[1].length === 24);
    assert.strictEqual(fs.readFileSync(path.join(R.dir, 'pairing-secret.txt'), 'utf8').trim(), m[1]);
    assert.strictEqual((await request(R.base, 'GET', '/status?id=abcdefgh1234', undefined, { Authorization: 'Bearer ' + R.secret })).status, 401);
    assert.strictEqual((await request(R.base, 'GET', '/status?id=abcdefgh1234', undefined, { Authorization: 'Bearer ' + m[1] })).status, 200);
  } finally { R.stop(); }
});

test('--show-secret: the pairing code carries the port this relay uses, not the default', async () => {
  const R = await startRelay();
  try {
    const out = await cli(R, ['--show-secret', '--port', String(R.port)]);
    const m = /Pairing code:\s+SVOBS1-([A-Za-z0-9_-]+)-[A-Z0-9]{4}/.exec(out.out);
    assert.ok(m, out.out);
    const body = JSON.parse(Buffer.from(m[1].replace(/-/g, '+').replace(/_/g, '/'), 'base64').toString());
    assert.strictEqual(body.a, 'http://127.0.0.1:' + R.port);
    assert.strictEqual(body.s, R.secret);
    assert.ok(out.out.includes(':' + R.port + '/network'), 'the page address in the text also has the port');
  } finally { R.stop(); }
});

test('the secret is made on the first start and is the same after a restart', async () => {
  const R = await startRelay();
  const first = R.secret;
  R.stop(); await wait(300);
  const out = await cli(R, ['--show-secret']);
  assert.ok(out.out.includes(first));
});

test('port busy: the message names the SimpleVoice OBS relay, this relay, or another program', { skip: process.platform === 'win32' ? 'Windows shows this in a message box' : false }, async () => {
  const sv = await fake((req, res) => { res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify({ ok: true, kind: 'simplevoice', name: 'SimpleVoice OBS Relay' })); });
  const other = await fake((req, res) => { res.end('hello'); });
  const R = await startRelay();
  try {
    const run = (port) => new Promise((resolve) => {
      const p = spawn(R.bin, ['--port', String(port)], { env: R.env });
      let out = ''; p.stdout.on('data', (c) => (out += c)); p.stderr.on('data', (c) => (out += c));
      p.on('close', (status) => resolve({ status, out }));
    });
    const a = await run(sv.port);
    assert.strictEqual(a.status, 1);
    assert.match(a.out, /SimpleVoice OBS is already running and uses port/);
    const b = await run(R.port);
    assert.match(b.out, /This relay is already running/);
    const c = await run(other.port);
    assert.match(c.out, /already in use by another program/);
    assert.doesNotMatch(c.out, /SimpleVoice/);
  } finally { R.stop(); sv.s.close(); other.s.close(); }
});

test('VoiceStudio pass-through: voices and models need the secret, the speech call (from the OBS page) needs only the ID', async () => {
  const seen = [];
  const vs = await fake((req, res) => {
    let b = ''; req.on('data', (c) => (b += c));
    req.on('end', () => {
      seen.push(req.method + ' ' + req.url);
      if (req.url === '/v1/audio/voices') { res.setHeader('Content-Type', 'application/json'); res.end('{"voices":[{"id":"a"}]}'); }
      else if (req.url === '/v1/audio/speech') { res.setHeader('Content-Type', 'audio/wav'); res.end(Buffer.from('RIFFwav')); }
      else { res.statusCode = 404; res.end(); }
    });
  });
  const R = await startRelay({ VOICESTUDIO: 'http://127.0.0.1:' + vs.port });
  try {
    const auth = { Authorization: 'Bearer ' + R.secret };
    assert.strictEqual((await request(R.base, 'GET', '/vs/v1/audio/voices')).status, 401);
    assert.strictEqual(seen.length, 0, 'VoiceStudio must not be asked without the secret');
    const ok = await request(R.base, 'GET', '/vs/v1/audio/voices', undefined, auth);
    assert.strictEqual(ok.status, 200);
    assert.deepStrictEqual(ok.json, { voices: [{ id: 'a' }] });
    const sp = await request(R.base, 'POST', '/vs/v1/audio/speech?id=obsobsobs12', { input: 'hi', voice: 'a' });
    assert.strictEqual(sp.status, 200);
    assert.strictEqual(sp.body, 'RIFFwav');
    assert.strictEqual((await request(R.base, 'POST', '/vs/v1/audio/speech', { input: 'hi' })).status, 400);
  } finally { R.stop(); vs.s.close(); }
});
