#!/bin/sh
set -eu

image=${1:-sub2api-identity-single:local}
prefix="sub2api-identity-smoke-$$"
cleanup() {
    docker rm -f "$prefix-app" "$prefix-db" "$prefix-redis" >/dev/null 2>&1 || true
    docker network rm "$prefix" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM
docker network create --internal "$prefix" >/dev/null
docker run -d --name "$prefix-db" --network "$prefix" --network-alias postgres \
    --tmpfs /var/lib/postgresql -e POSTGRES_PASSWORD=local-smoke-password \
    -e POSTGRES_USER=sub2api -e POSTGRES_DB=sub2api postgres:18-alpine >/dev/null
docker run -d --name "$prefix-redis" --network "$prefix" --network-alias redis \
    redis:8-alpine >/dev/null
for attempt in $(seq 1 60); do
    if docker exec "$prefix-db" pg_isready -U sub2api >/dev/null 2>&1; then break; fi
    sleep 1
done
docker run -d --name "$prefix-app" --network "$prefix" \
    --tmpfs /app/data:uid=1000,gid=1000 \
    --stop-timeout 60 \
    -e AUTO_SETUP=true -e IDEMPOTENCY_OBSERVE_ONLY=false \
    -e DATABASE_HOST=postgres -e DATABASE_SSLMODE=disable \
    -e DATABASE_USER=sub2api -e DATABASE_PASSWORD=local-smoke-password \
    -e DATABASE_DBNAME=sub2api -e REDIS_HOST=redis \
    -e ADMIN_EMAIL=admin@example.test -e ADMIN_PASSWORD=LocalSmokePassword123 \
    -e JWT_SECRET=local-smoke-only-secret-0123456789abcdef \
    "$image" >/dev/null
ready=false
for attempt in $(seq 1 90); do
    if docker exec "$prefix-app" wget -q -O /dev/null http://127.0.0.1:8080/health 2>/dev/null; then ready=true; break; fi
    sleep 1
done
if [ "$ready" != true ]; then
    docker logs "$prefix-app"
    exit 1
fi
docker exec -i "$prefix-app" node <<'JS'
const assert = require('node:assert/strict');
const fs = require('node:fs');
(async () => {
  const worker = await fetch('http://127.0.0.1:8081/models').then(r => r.json());
  const expectedCommit = require('/app/identity-engine/verify.cjs').verify().commit;
  assert.equal(worker.engine_commit, expectedCommit);
  assert.ok(worker.models.length > 0);
  // Embedded frontend middleware must not turn protected callbacks into HTML.
  for (const path of ['/internal/model-identity/0/remote/v1/chat/completions', '/internal/model-identity/0/probe', '/internal/model-identity/0/v1/chat/completions', '/internal/model-identity/0/v1/responses', '/internal/model-identity/0/v1/messages']) {
    const callback = await fetch(`http://127.0.0.1:8080${path}`, {
      method: 'POST', headers: {'Content-Type': 'application/json'}, body: '{}',
    });
    assert.equal(callback.status, 401, `unauthenticated callback must reach its guard: ${path}`);
    assert.ok(!(callback.headers.get('Content-Type') || '').includes('text/html'));
  }
  const login = await fetch('http://127.0.0.1:8080/api/v1/auth/login', {
    method: 'POST', headers: {'Content-Type': 'application/json'},
    body: JSON.stringify({email: 'admin@example.test', password: 'LocalSmokePassword123'}),
  }).then(r => r.json());
  assert.ok(login.data.access_token);
  const compliance = await fetch('http://127.0.0.1:8080/api/v1/admin/compliance/accept', {
    method: 'POST', headers: {'Content-Type': 'application/json', Authorization: `Bearer ${login.data.access_token}`},
    body: JSON.stringify({language: 'en', phrase: 'I have read, understood, and agree to the Sub2API Deployment and Operation Compliance Commitment'}),
  });
  if (compliance.status !== 200) throw new Error(`compliance acknowledgement returned ${compliance.status}: ${await compliance.text()}`);
  // Exercise real authenticated HTTP guards in an egress-isolated smoke
  // network. A release/source build must fail these assertions; never contact
  // GitHub/update services and never accept a missing-backup error as a guard.
  const crypto = require('node:crypto');
  const binaryHash = () => crypto.createHash('sha256').update(fs.readFileSync('/app/sub2api')).digest('hex');
  const beforeBinary = binaryHash();
  const beforeFiles = fs.readdirSync('/app').sort();
  for (const [operation, body] of [['update', {}], ['rollback', {}], ['rollback', {version: '0.0.0-smoke-denied'}]]) {
    const guarded = await fetch(`http://127.0.0.1:8080/api/v1/admin/system/${operation}`, {
      method: 'POST', signal: AbortSignal.timeout(5000),
      // Distinct keys exercise each guard rather than cached errors/backoff.
      // Each response also proves the previous operation released the global lock.
      headers: {'Content-Type': 'application/json', Authorization: `Bearer ${login.data.access_token}`, 'Idempotency-Key': crypto.randomUUID()},
      body: JSON.stringify(body),
    });
    const result = await guarded.json();
    assert.equal(guarded.status, 409, `${operation}: ${JSON.stringify(result)}`);
    assert.equal(result.reason, 'CONTAINER_UPDATE_REQUIRES_OPERATOR', `${operation} must reach the container guard`);
    assert.equal(binaryHash(), beforeBinary, 'HTTP operation must not replace the image binary');
    assert.deepEqual(fs.readdirSync('/app').sort(), beforeFiles, 'HTTP operation must not create binary/update artifacts');
  }
  assert.equal((await fetch('http://127.0.0.1:8080/health')).status, 200);
  console.log('container HTTP update/local rollback/versioned rollback guards: 409; binary unchanged');
  const response = await fetch('http://127.0.0.1:8080/api/v1/admin/model-identity/models', {
    headers: {Authorization: `Bearer ${login.data.access_token}`},
  });
  if (response.status !== 200) throw new Error(`admin model catalog returned ${response.status}: ${await response.text()}`);
  const catalog = await response.json();
  assert.equal(catalog.engine_commit, expectedCommit, 'Go backend and worker must accept the same engine version');
  assert.ok(Array.isArray(catalog.models) && catalog.models.length > 0);
  const overviewResponse = await fetch('http://127.0.0.1:8080/api/v1/admin/model-identity/plans', {
    headers: {Authorization: `Bearer ${login.data.access_token}`},
  });
  assert.equal(overviewResponse.status, 200, 'plan overview query must execute against the migrated database');
  const overview = await overviewResponse.json();
  assert.deepEqual(overview.items, []);
  assert.equal(overview.total, 0);
  for (const pid of fs.readdirSync('/proc').filter(p => /^\d+$/.test(p))) {
    try {
      const cmd = fs.readFileSync(`/proc/${pid}/cmdline`, 'utf8');
      if (cmd.includes('/app/identity-engine/server.cjs') || cmd === '/app/sub2api\0') {
        assert.match(fs.readFileSync(`/proc/${pid}/status`, 'utf8'), /Uid:\s+1000\s+1000/);
      }
    } catch (e) { if (e.code !== 'ENOENT' && e.code !== 'ESRCH') throw e; }
  }
  const processes = fs.readdirSync('/proc').filter(p => /^\d+$/.test(p)).flatMap(p => {
    try {
      const status = fs.readFileSync(`/proc/${p}/status`, 'utf8');
      const stat = fs.readFileSync(`/proc/${p}/stat`, 'utf8');
      return [{pid: Number(p), ppid: Number(status.match(/PPid:\s+(\d+)/)[1]),
        pgid: Number(stat.slice(stat.lastIndexOf(')') + 2).split(' ')[2]),
        args: fs.readFileSync(`/proc/${p}/cmdline`, 'utf8').split('\0').filter(Boolean)}];
    } catch (e) { if (['ENOENT', 'ESRCH'].includes(e.code)) return []; throw e; }
  });
  const init = processes.find(p => p.pid === 1);
  assert.ok(init.args[0].endsWith('/tini'));
  assert.ok(!init.args.includes('-g'), 'tini must forward only to Node');
  // tini's own argv also contains the wrapper path. Match the actual Node
  // executable and direct parent, never a later argument of PID 1.
  const wrappers = processes.filter(p => p.ppid === 1 && /(?:^|\/)node$/.test(p.args[0]) && p.args[1] === '/app/container-supervisor.cjs');
  assert.equal(wrappers.length, 1, 'exactly one Node wrapper must be a direct child of tini');
  const wrapper = wrappers[0];
  const master = processes.find(p => p.ppid === wrapper.pid && p.args[0] === '/app/sub2api');
  const goWorker = processes.find(p => p.ppid === master?.pid && p.args[0] === '/app/sub2api');
  const identity = processes.find(p => p.ppid === wrapper.pid && p.args.includes('/app/identity-engine/server.cjs'));
  assert.ok(master && goWorker && identity, 'actual tini/Node/Go-master/Go-worker/identity stack must run');
  assert.equal(master.pgid, master.pid);
  assert.equal(goWorker.pgid, master.pgid);
  assert.equal(identity.pgid, identity.pid);
  console.log('actual container process tree and isolated child process groups verified');
  assert.ok(fs.existsSync('/app/identity-engine/vendor/lm-detector/LICENSE'));
  assert.ok(!fs.existsSync('/app/identity-engine/vendor/bazaarlink'), 'runtime must contain only the local detector');
  console.log(`single image: admin catalog has ${catalog.models.length} models; worker and backend run as UID 1000`);
})().catch(e => { console.error(`single image API or runtime assertion failed: ${e.message}`); process.exitCode = 1; });
JS
docker exec "$prefix-app" /app/docker-entrypoint.sh --version >/dev/null
docker stop -t 60 "$prefix-app" >/dev/null
test "$(docker inspect --format '{{.State.ExitCode}}' "$prefix-app")" = 0
# Node must observe an orderly child exit, never a hidden forced success.
docker logs "$prefix-app" > /tmp/"$prefix".log 2>&1
if grep -Eq 'stop timeout|shutdown failed|still running after SIGKILL|Shutdown safety timeout reached|Second stop signal received|Server forced to shutdown' /tmp/"$prefix".log; then
    cat /tmp/"$prefix".log
    rm -f /tmp/"$prefix".log
    exit 1
fi
node - /tmp/"$prefix".log <<'JS'
const fs = require('node:fs');
const assert = require('node:assert/strict');
const logs = fs.readFileSync(process.argv[2], 'utf8');
assert.equal((logs.match(/\[container\] shutdown requested/g) || []).length, 1);
const backendExit = logs.lastIndexOf('Server exited');
const identityExit = logs.lastIndexOf('[identity] shutdown complete');
assert.ok(backendExit >= 0 && identityExit > backendExit, 'backend must finish before actual identity shutdown');
JS
rm -f /tmp/"$prefix".log
printf 'single image startup, admin catalog, container HTTP guards, CLI and graceful stop passed\n'
