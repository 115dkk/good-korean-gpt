// How long a hook takes from its start to its end when no model is asked, beside an empty Python program. Nothing fails here: the figures are for
// a person to read.
import { spawnSync } from 'node:child_process';
import { join } from 'node:path';

const program = join(import.meta.dirname, '..', 'bin', process.platform === 'win32' ? 'korean-gate.exe' : 'korean-gate');
const command = JSON.stringify({ tool_name: 'Bash', tool_input: { command: 'cargo test --workspace\n'.repeat(400) } });
const rows = [
  ['session', program, ['session'], '{}'],
  ['tool, no Korean', program, ['tool'], command],
  ['an empty Python program', process.platform === 'win32' ? 'python' : 'python3', ['-c', 'pass'], ''],
  ['an empty Node program', process.execPath, ['-e', '0'], ''],
];
for (const [name, file, args, stdin] of rows) {
  const times = Array.from({ length: 40 }, () => {
    const from = performance.now();
    const { error } = spawnSync(file, args, { input: stdin });
    if (error) throw error;
    return performance.now() - from;
  }).sort((a, b) => a - b);
  console.log(`${name.padEnd(26)}${times[20].toFixed(1).padStart(7)} ms, 95% under ${times[37].toFixed(1)} ms`);
}
