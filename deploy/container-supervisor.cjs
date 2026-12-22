'use strict';
const { spawn } = require('node:child_process');
const { setTimeout: delay } = require('node:timers/promises');
const fs = require('node:fs');
const path = require('node:path');

function positiveMilliseconds(value, name) {
  const number = Number(value);
  if (!Number.isSafeInteger(number) || number < 1 || number > 2147483647) {
    throw new Error(`${name} must be an integer between 1 and 2147483647 milliseconds`);
  }
  return number;
}

// Children have separate POSIX process groups. Normal shutdown addresses only
// their leaders; only the timeout path signals the whole group. On Linux a
// zombie is already dead and is left for tini (PID 1) to reap.
function groupIsRunning(pid) {
  if (!pid) return false;
  if (process.platform === 'linux') {
    return fs.readdirSync('/proc').some(entry => {
      if (!/^\d+$/.test(entry)) return false;
      try {
        const stat = fs.readFileSync(`/proc/${entry}/stat`, 'utf8');
        const fields = stat.slice(stat.lastIndexOf(')') + 2).split(' ');
        return Number(fields[2]) === pid && !['Z', 'X'].includes(fields[0]);
      } catch (error) {
        if (['ENOENT', 'ESRCH'].includes(error.code)) return false;
        throw error;
      }
    });
  }
  try { process.kill(-pid, 0); return true; }
  catch (error) { if (error.code === 'ESRCH') return false; throw error; }
}

async function supervise({
  backend = ['/app/sub2api'],
  worker = [process.execPath, '/app/identity-engine/server.cjs'],
  env = process.env,
  startupTimeout = 30000,
  shutdownTimeout, // Legacy test/programmatic alias for both stop budgets.
  backendStopTimeout,
  identityStopTimeout,
  workerPort = 8081,
  expectedEngineCommit,
} = {}) {
  const backendBudget = positiveMilliseconds(backendStopTimeout ?? env.CONTAINER_BACKEND_STOP_TIMEOUT_MS ?? shutdownTimeout ?? 45000, 'backend stop timeout');
  const identityBudget = positiveMilliseconds(identityStopTimeout ?? env.CONTAINER_IDENTITY_STOP_TIMEOUT_MS ?? shutdownTimeout ?? 5000, 'identity stop timeout');
  startupTimeout = positiveMilliseconds(startupTimeout, 'startup timeout');
  if (!Number.isInteger(workerPort) || workerPort < 1 || workerPort > 65535) throw new Error('invalid identity port');
  const expectedCommit = expectedEngineCommit ?? require(path.join(path.dirname(worker[1]), 'verify.cjs')).verify().commit;
  const callback = `http://127.0.0.1:${env.SERVER_PORT || 8080}`;
  const engine = `http://127.0.0.1:${workerPort}`;
  let identityChild;
  let backendChild;
  let stopping = false;
  let exitCode = 1;
  let settle;
  const finished = new Promise(resolve => { settle = resolve; });

  const stopChild = async (record, budget, signal) => {
    if (!record) return;
    if (!record.exited) record.child.kill(signal); // Exactly once, leader only.
    const deadline = Date.now() + budget;
    while (!record.exited || groupIsRunning(record.child.pid)) {
      if (Date.now() >= deadline) {
        exitCode = 124;
        console.error(`[container] ${record.name} stop timeout; killing process group ${record.child.pid}`);
        try { process.kill(-record.child.pid, 'SIGKILL'); }
        catch (error) {
          if (error.code !== 'ESRCH') {
            console.error(`[container] ${record.name} SIGKILL failed (${error.code || error.message}); container runtime cleanup required`);
            // Do not retain the ChildProcess handle indefinitely after a failed
            // syscall. Exit nonzero so PID 1/runtime can finish containment.
            record.child.unref();
            return;
          }
        }
        // Bound forced cleanup too. Uninterruptible processes cannot be reaped
        // by this wrapper; report failure and let the container runtime finish.
        const forceDeadline = Date.now() + 1000;
        while ((!record.exited || groupIsRunning(record.child.pid)) && Date.now() < forceDeadline) await delay(20);
        if (!record.exited || groupIsRunning(record.child.pid)) {
          console.error(`[container] ${record.name} process group still running after SIGKILL`);
          record.child.unref();
        }
        return;
      }
      await delay(20);
    }
    if (exitCode === 0 && (record.code !== 0 || record.signal)) exitCode = record.code || 1;
  };
  const stop = (code, reason, signal = 'SIGTERM') => {
    if (stopping) return; // Repeated TERM/INT must never force a Go reload/stop.
    stopping = true;
    exitCode = code;
    console.error(`[container] ${reason}`);
    (async () => {
      try { await stopChild(backendChild, backendBudget, signal); }
      finally { await stopChild(identityChild, identityBudget, 'SIGTERM'); }
      return exitCode;
    })().then(settle, error => {
      console.error(`[container] shutdown failed: ${error.message}`);
      settle(1);
    });
  };
  const start = (name, command, childEnv) => {
    const child = spawn(command[0], command.slice(1), { env: childEnv, stdio: 'inherit', detached: true });
    const record = { name, child, exited: false, code: null, signal: null };
    // Use exit, not close: grandchildren can inherit the original stdio.
    child.once('error', () => {
      record.exited = true;
      record.code = 1;
      stop(1, `${name} could not start`);
    });
    child.once('exit', (code, signal) => {
      record.exited = true;
      record.code = code;
      record.signal = signal;
      if (!stopping) stop(code || 1, `${name} exited (${signal || code})`);
    });
    return record;
  };
  const onTerm = () => stop(0, 'shutdown requested (SIGTERM)', 'SIGTERM');
  const onInt = () => stop(0, 'shutdown requested (SIGINT)', 'SIGINT');
  const onReload = signal => console.error(`[container] ${signal} ignored; recreate the container by image digest`);
  const onUsr2 = () => onReload('SIGUSR2');
  const onHup = () => onReload('SIGHUP');
  const handlers = { SIGTERM: onTerm, SIGINT: onInt, SIGUSR2: onUsr2, SIGHUP: onHup };
  for (const [signal, handler] of Object.entries(handlers)) process.on(signal, handler);
  try {
    identityChild = start('identity worker', worker, {
      PATH: env.PATH, TZ: env.TZ || 'UTC', PORT: String(workerPort), MODEL_IDENTITY_HOST: '127.0.0.1',
      MODEL_IDENTITY_CALLBACK_ORIGIN: env.MODEL_IDENTITY_CALLBACK_URL || callback,
    });
    const deadline = Date.now() + startupTimeout;
    let ready = false;
    while (!stopping && Date.now() < deadline) {
      try {
        const response = await fetch(`${engine}/models`, { signal: AbortSignal.timeout(Math.min(1000, Math.max(1, deadline - Date.now()))) });
        const catalog = await response.json();
        if (response.ok && catalog.engine_commit !== expectedCommit) {
          stop(1, `identity worker version mismatch (expected ${expectedCommit}, got ${catalog.engine_commit})`);
          break;
        }
        ready = response.ok && catalog.engine_commit === expectedCommit && Array.isArray(catalog.models);
        if (ready) break;
      } catch { /* The worker may still be loading its baselines. */ }
      await delay(100);
    }
    if (!stopping) {
      if (!ready) stop(1, 'identity worker startup timed out');
      else backendChild = start('Sub2API', backend, {
        ...env,
        MODEL_IDENTITY_ENGINE_URL: env.MODEL_IDENTITY_ENGINE_URL || engine,
        MODEL_IDENTITY_CALLBACK_URL: env.MODEL_IDENTITY_CALLBACK_URL || callback,
        MODEL_IDENTITY_REMOTE_API_URL: '',
      });
    }
    return await finished;
  } catch (error) {
    stop(1, `supervisor failed: ${error.message}`);
    return await finished;
  } finally {
    for (const [signal, handler] of Object.entries(handlers)) process.removeListener(signal, handler);
  }
}

if (require.main === module) {
  supervise().then(code => { process.exitCode = code; }).catch(error => {
    console.error(`[container] supervisor failed: ${error.message}`);
    process.exitCode = 1;
  });
}
module.exports = { supervise };
