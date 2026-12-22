const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const vm = require('node:vm');

// Exercise the exact image assertion against realistic /proc cmdline values.
// tini retains the entire child command in its argv, including the JS path.
const smoke = fs.readFileSync(path.join(__dirname, 'single-image-smoke-test.sh'), 'utf8');
const begin = smoke.indexOf('  const init = processes.find');
const end = smoke.indexOf("  console.log('actual container process tree", begin);
assert.ok(begin >= 0 && end > begin);
const assertion = smoke.slice(begin, end);
const fixture = () => [
  {pid: 1, ppid: 0, pgid: 1, args: ['/sbin/tini', '--', 'node', '/app/container-supervisor.cjs']},
  {pid: 7, ppid: 1, pgid: 1, args: ['node', '/app/container-supervisor.cjs']},
  {pid: 8, ppid: 7, pgid: 8, args: ['/usr/local/bin/node', '/app/identity-engine/server.cjs']},
  {pid: 9, ppid: 7, pgid: 9, args: ['/app/sub2api']},
  {pid: 10, ppid: 9, pgid: 9, args: ['/app/sub2api']},
];
const verify = processes => vm.runInNewContext(assertion, {processes, assert});
test('accept actual tini argv containing the wrapper path', () => verify(fixture()));
test('accept absolute Node executable path', () => {
  const p = fixture(); p[1].args[0] = '/usr/local/bin/node'; verify(p);
});
for (const [name, change] of [
  ['missing Node wrapper despite tini argv', p => p.splice(1, 1)],
  ['wrong wrapper parent', p => {p[1].ppid = 99;}],
  ['non-Node command containing wrapper path', p => {p[1].args[0] = 'sh';}],
  ['duplicate direct Node wrapper', p => p.push({...p[1], pid: 11})],
  ['tini process-group forwarding', p => p[0].args.splice(1, 0, '-g')],
  ['missing Go worker', p => p.pop()],
  ['Go worker in separate group', p => {p[4].pgid = 10;}],
  ['Go master in wrapper group', p => {p[3].pgid = 1;}],
  ['identity in backend group', p => {p[2].pgid = 9;}],
]) test(`reject ${name}`, () => {
  const p = fixture(); change(p); assert.throws(() => verify(p));
});
