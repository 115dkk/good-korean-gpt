// The plugin in a real Codex, with a stand-in for the API and one for the `codex` that judges: does each hook start, and does its answer arrive?
//   node test/codex.mjs <plugin folder>
// The stand-in runs a command with Korean that the judge refuses, ends with a Korean answer that has an em-dash and then with a good one. No
// account is needed, and nothing leaves this computer.
import assert from 'node:assert/strict';
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import { once } from 'node:events';
import { chmodSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { delimiter, join, resolve } from 'node:path';

const windows = process.platform === 'win32';
const root = mkdtempSync(join(tmpdir(), 'plugin 한글-'));
const [home, work, judge] = ['home', 'work', 'judge'].map((name) => join(root, name));
for (const folder of [home, work, judge]) mkdirSync(folder);
const quote = '기회의 창';

// npm installs `codex` as codex.cmd on Windows, and so the stand-in is one.
writeFileSync(join(judge, 'judge.cjs'), `
const { appendFileSync, readFileSync, writeFileSync } = require('node:fs');
const args = process.argv.slice(2);
const given = readFileSync(0, 'utf8');
appendFileSync(${JSON.stringify(join(judge, 'asked.jsonl'))}, JSON.stringify({ args, given }) + '\\n');
const refused = given.slice(given.indexOf('=== Text to judge ===')).includes(${JSON.stringify(quote)});
const findings = refused ? [{ quote: ${JSON.stringify(quote)}, rule: '기회라는 뜻이 없다.', fix: '지금이 기회다.' }] : [];
writeFileSync(args[args.indexOf('--output-last-message') + 1], JSON.stringify({ verdict: refused ? 'deny' : 'allow', findings }));
`);
if (windows) writeFileSync(join(judge, 'codex.cmd'), `@"${process.execPath}" "%~dp0judge.cjs" %*\r\n`);
else {
  writeFileSync(join(judge, 'codex'), `#!/bin/sh\nexec "${process.execPath}" "\${0%/*}/judge.cjs" "$@"\n`);
  chmodSync(join(judge, 'codex'), 0o755);
}

const heard = [];
const server = createServer(async (request, response) => {
  let body = '';
  for await (const part of request.setEncoding('utf8')) body += part;
  if (request.method !== 'POST' || !request.url.endsWith('/responses')) return response.writeHead(404).end();
  const ask = JSON.parse(body);
  heard.push(ask);
  const say = (text) => ({ type: 'message', role: 'assistant', id: `msg_${heard.length}`, content: [{ type: 'output_text', text }] });
  // This model calls its tools from JavaScript, which it hands to the one tool `exec`.
  const script = `text(await tools.exec_command({ cmd: 'echo "지금은 ${quote}이 열렸다"' }));`;
  const steps = [
    { type: 'custom_tool_call', id: 'ctc_1', call_id: 'call_1', namespace: 'functions', name: 'exec', input: script },
    say('한국어 답변입니다 \u2014 끝.'),
    say('한국어로 다시 썼습니다.'),
  ];
  response.writeHead(200, { 'content-type': 'text/event-stream' });
  const send = (type, data) => response.write(`event: ${type}\ndata: ${JSON.stringify({ type, ...data })}\n\n`);
  const id = `resp_${heard.length}`;
  send('response.created', { response: { id } });
  send('response.output_item.done', { output_index: 0, item: steps[Math.min(heard.length, steps.length) - 1] });
  send('response.completed', { response: { id, usage: { input_tokens: 1, input_tokens_details: null, output_tokens: 1, output_tokens_details: null, total_tokens: 2 } } });
  response.end();
});
server.listen(0, '127.0.0.1');
await once(server, 'listening');

const env = Object.fromEntries(Object.entries(process.env).filter(([name]) => !/^(OPENAI|CODEX|GOOD_KOREAN|PLUGIN)/i.test(name)));
Object.assign(env, { CODEX_HOME: home, NO_PROXY: '127.0.0.1', no_proxy: '127.0.0.1' });
writeFileSync(
  join(home, 'config.toml'),
  `model = "gpt-6.3-astra"
model_provider = "stand-in"
check_for_update_on_startup = false
[model_providers.stand-in]
name = "stand-in"
base_url = "http://127.0.0.1:${server.address().port}/v1"
wire_api = "responses"
[analytics]
enabled = false
`,
);
// The real one, as npm has put it there.
const package_ = join(execFileSync('npm', ['root', '--global'], { encoding: 'utf8', shell: windows }).trim(), '@openai', 'codex', 'bin', 'codex.js');
const codex = process.env.CODEX_JS ?? package_;
const run = (...args) => execFileSync(process.execPath, [codex, ...args], { env, cwd: work, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] });
run('plugin', 'marketplace', 'add', resolve(process.argv[2]));
run('plugin', 'add', 'good-korean-gpt@korean');

// Codex hands the command line to the person's shell, as command_runner.rs does it. One line has to be right in each of them.
if (windows) {
  const { hooks } = JSON.parse(readFileSync(join(process.argv[2], 'hooks/hooks.json'), 'utf8'));
  const line = hooks.SessionStart[0].hooks[0].commandWindows.replaceAll('${PLUGIN_ROOT}', resolve(process.argv[2]));
  const script = `${line}\nif ($?) { exit 0 }\nif ($LASTEXITCODE) { exit $LASTEXITCODE }\nexit 1`;
  const shells = { 'cmd.exe': ['/C', `"${line}"`], 'powershell.exe': ['-NoProfile', '-Command', script], 'pwsh.exe': ['-NoProfile', '-Command', script] };
  for (const [shell, args] of Object.entries(shells)) {
    const { stdout, stderr, status } = spawnSync(shell, args, { input: '{}', encoding: 'utf8', windowsHide: true, windowsVerbatimArguments: shell === 'cmd.exe' });
    assert(status === 0 && stdout.includes('SessionStart'), `${shell}: exit ${status}: ${stdout}${stderr}`);
  }
}

const args = [codex, 'exec', '--skip-git-repo-check', '--dangerously-bypass-hook-trust', '--json', 'go'];
const path = Object.keys(env).find((name) => name.toUpperCase() === 'PATH');
const child = spawn(process.execPath, args, { cwd: work, env: { ...env, [path]: judge + delimiter + env[path], RUST_LOG: 'warn,codex_hooks=trace' }, stdio: ['ignore', 'pipe', 'pipe'] });
let said = '';
for (const stream of [child.stdout, child.stderr]) stream.setEncoding('utf8').on('data', (part) => (said += part));
const timer = setTimeout(() => child.kill(), 90_000);
const [code] = await once(child, 'close');
clearTimeout(timer);
server.close();
server.closeAllConnections();

const last = (ask) => JSON.stringify(ask?.input.slice(-2));
try {
  assert.equal(code, 0);
  assert.equal(heard.length, 3, 'the whole conversation took place');
  assert(JSON.stringify(heard[0].input).includes('good-korean-gpt 플러그인이 켜져 있습니다'), 'the rules are there from the start');
  assert(last(heard[1]).includes(quote) && last(heard[1]).includes('지금이 기회다.'), 'the command is refused, and the model hears why');
  assert(last(heard[2]).includes('em-dash를 사용하지 마라.'), 'the answer with an em-dash goes back');
  const asked = readFileSync(join(judge, 'asked.jsonl'), 'utf8').trim().split('\n').map((line) => JSON.parse(line));
  assert.equal(asked.length, 3, 'the judge was asked about the command and both answers');
  assert(asked.every(({ given }) => given.includes('존댓말')), 'with the rules');
  console.log('The hooks start in Codex, and their answers arrive.');
} catch (error) {
  console.error(heard.map((ask) => last(ask)?.slice(0, 1500)), said.slice(0, 9000));
  throw error;
} finally {
  rmSync(root, { recursive: true, force: true, maxRetries: 5 });
}
