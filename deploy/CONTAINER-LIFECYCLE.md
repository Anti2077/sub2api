# Single-image container lifecycle

The custom/dev image is stopped and recreated at a reviewed image digest. It
keeps the upstream Go supervisor enabled. Container SIGUSR2 and SIGHUP are
logged and ignored by the Node wrapper; they do not implement hot replacement.
Native (non-container) Go blue-green capability is unchanged. Do not use the
admin restart endpoint as a container image-upgrade mechanism.

`tini -- node` forwards the stop signal only to Node. Node gives the first TERM
or INT once to the Go master PID, not its group or workers. Repeated outer
TERM/INT is ignored. Go owns worker shutdown through its control pipes. The
identity worker remains available while the backend drains and cleans up, then
receives TERM once and gets its own budget.

Defaults (milliseconds):

- `CONTAINER_BACKEND_STOP_TIMEOUT_MS=45000`
- `CONTAINER_IDENTITY_STOP_TIMEOUT_MS=5000`
- Compose `CONTAINER_STOP_GRACE_PERIOD=60s`, `stop_signal: SIGTERM`

Values must be positive integers up to 2147483647. Set the first two in the
application container environment (or its env_file); the Compose variable is
expanded by Compose from the shell/.env file. Increasing Go shutdown settings
requires increasing both enclosing budgets. At this source revision, with
`D=max(server.shutdown_drain_seconds,0)` and
`S=max(server.shutdown_timeout_seconds,5)` (seconds), the
three layers must satisfy:

1. Go full-stop deadline `H=max(30,D+S+15)` must exceed the application's actual
   drain and cleanup work. Configure/verify application cleanup time too.
2. Node backend budget `B > H + 2 seconds Go reap window + scheduling margin`;
   identity budget `I` must exceed its measured stop time.
3. Docker/Compose timeout `C > B + I + 2 seconds forced-cleanup budget + margin`.

The defaults give H=30s (up to 32s including Go reaping), B=45s, I=5s, C=60s.
They do not cover arbitrary longer Go drain/shutdown settings. Blue-green's separate drain budget and long-lived
WebSocket behavior require their own integration acceptance.

Each child is a separate process-group leader. Only after its deadline does
Node send SIGKILL to that group, including inherited-group descendants even
when the leader has already exited. Forced cleanup returns 124, logs which
group timed out, and is never reported as a successful stop. Cleanup of the
second group still runs. A failed SIGKILL is logged with its error code and
the wrapper returns 124; the container runtime must terminate remaining tasks.
A process remaining uninterruptible after a further one-second wait is reported and left to the container runtime to terminate.
Deliberately escaped sessions/process groups are outside this cleanup boundary;
this is not a general cgroup process-tree reaper. On Linux `/proc` group scans
exclude already-dead zombies; tini must reap adopted orphans in the real image.
Do not enable `TINI_KILL_PROCESS_GROUP` or reinstate `tini -g`.

Run `node --test deploy/tests/container-lifecycle.test.cjs` for self-contained
Node fixtures: TERM/INT idempotency, real HTTP/SSE drain and cleanup ordering,
ignored reload signals, child failures and inherited-group force cleanup. These
tests do not exercise the real Go supervisor, packaged detector or tini/PID 1.
The existing packaged-worker suite remains a full-checkout integration test.
`node --test deploy/tests/identity-server-stop.test.cjs` separately exercises
the real identity HTTP server stop handlers with a stub detector and loopback
capability service; it does not verify the packaged detector.

The custom-image workflow builds its smoke image with the same container build
type and update coordinates as publish. `single-image-smoke-test.sh` uses an
internal Docker network, real database/Redis, admin login/compliance and real
HTTP update + local/versioned rollback requests, with mandatory idempotency
keys enabled and a fresh key per operation. Guard failures are retryable errors,
so reusing a key can return retry-backoff rather than re-enter the guard. The
sequential fresh-key calls also check global-lock release. Each must return
409 with
`CONTAINER_UPDATE_REQUIRES_OPERATOR`; binary bytes and /app entries must remain
unchanged. No external update endpoint is needed. It then requires an exit-0
stop without timeout/force logs. Run this smoke against the built image on
Docker; shell/Node syntax checks alone are not image acceptance. Both published
architectures, real Go hard-stop/reaping, long WS and blue-green remain separate
release gates.
