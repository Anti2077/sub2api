'use strict';
// Self-contained POSIX/Linux wrapper tests. No packaged engine, Go, Docker or
// external services: these fixtures test the Node contract, not Go blue-green.
const test = require('node:test');
const assert = require('node:assert/strict');
const { spawn } = require('node:child_process');
const { once } = require('node:events');
const http = require('node:http');
const net = require('node:net');
const fs = require('node:fs');
const path = require('node:path');
const { setTimeout: delay } = require('node:timers/promises');
const supervisor = path.resolve(__dirname, '../container-supervisor.cjs');
const commit = 'fixture-identity-pin';
const worker = `
 const http = require('node:http');
 const server = http.createServer((req,res) => {
   res.setHeader('Connection','close');
   res.end(JSON.stringify({engine_commit:${JSON.stringify(commit)},models:[]}));
 });
 for (const s of ['SIGINT','SIGUSR2','SIGHUP']) process.on(s,()=>console.log('worker-unexpected '+s));
 process.on('SIGTERM',()=>{ console.log('worker-stop'); server.close(()=>{console.log('worker-exit');process.exit(0);}); });
 server.listen(Number(process.env.PORT),'127.0.0.1',()=>console.log('worker-ready '+JSON.stringify({secret:process.env.JWT_SECRET||null,host:process.env.MODEL_IDENTITY_HOST})));
`;
const backend = `
 const http = require('node:http');
 const server = http.createServer((req,res)=>{
   res.setHeader('Connection','close');
   if(req.url==='/sse') {res.setHeader('Content-Type','text/event-stream');res.write('data: first\\n\\n');}
   console.log('inflight '+req.url);
   setTimeout(()=>res.end(req.url==='/sse'?'data: last\\n\\n':'slow-complete'),500);
 });
 for (const s of ['SIGUSR2','SIGHUP']) process.on(s,()=>console.log('backend-unexpected '+s));
 for (const s of ['SIGTERM','SIGINT']) process.on(s,()=>{
   console.log('backend-stop '+s);
   server.close(()=>{
     http.get(process.env.MODEL_IDENTITY_ENGINE_URL+'/models',{headers:{Connection:'close'}},res=>{
       res.resume();res.on('end',()=>{console.log('cleanup identity='+res.statusCode); console.log('backend-exit');process.exit(0);});
     }).on('error',e=>{console.error(e);process.exit(3);});
   });
 });
 server.listen(0,'127.0.0.1',()=>console.log('backend-ready '+server.address().port));
`;
async function port() {
 const s=net.createServer();s.listen(0,'127.0.0.1');await once(s,'listening');
 const p=s.address().port;await new Promise(resolve=>s.close(resolve));return p;
}
async function launch(t, overrides={}, prelude='') {
 const options={worker:[process.execPath,'-e',worker],backend:[process.execPath,'-e',backend],
   env:{...process.env,JWT_SECRET:'fixture-secret',MODEL_IDENTITY_ENGINE_URL:'',MODEL_IDENTITY_CALLBACK_URL:''},
   workerPort:await port(),expectedEngineCommit:commit,startupTimeout:3000,backendStopTimeout:2000,identityStopTimeout:500,...overrides};
 const child=spawn(process.execPath,['-e',`${prelude}require(${JSON.stringify(supervisor)}).supervise(${JSON.stringify(options)}).then(code=>process.exitCode=code).catch(e=>{console.error(e);process.exitCode=1;})`]);
 let output='';child.stdout.on('data',b=>output+=b);child.stderr.on('data',b=>output+=b);
 const exited=once(child,'exit');
 const closed=once(child,'close');let done=false;closed.then(()=>{done=true;});
 t.after(async()=>{
   if(!done)child.kill('SIGTERM');
   let timer;
   let result;
   try { result=await Promise.race([closed,new Promise((_,reject)=>{timer=setTimeout(()=>reject(new Error('fixture did not exit: '+output)),8000);})]); }
   finally { clearTimeout(timer); }
   t.diagnostic('wrapper exit='+JSON.stringify(result)+'\n'+output);
 });
 async function waitFor(text) {
   const deadline=Date.now()+5000;
   while(!output.includes(text)&&!done&&Date.now()<deadline)await delay(10);
   assert.ok(output.includes(text),`missing ${text}: ${output}`);
 }
 return {child,closed,exited,waitFor,output:()=>output};
}
function request(url) {
 return new Promise((resolve,reject)=>http.get(url,{agent:false},res=>{
   let text='';res.on('data',b=>text+=b);res.on('end',()=>resolve({status:res.statusCode,text}));
 }).on('error',reject));
}
function running(pid) {
 try {const s=fs.readFileSync(`/proc/${pid}/stat`,'utf8');return !['Z','X'].includes(s.slice(s.lastIndexOf(')')+2).split(' ')[0]);}
 catch(e){if(e.code==='ENOENT')return false;throw e;}
}
for(const signal of ['SIGTERM','SIGINT']) {
 test(`${signal}: one leader signal, in-flight HTTP/SSE cleanup, identity last, repeated stops idempotent`,{timeout:15000},async t=>{
   const run=await launch(t);await run.waitFor('backend-ready');
   assert.match(run.output(),/"secret":null,"host":"127\.0\.0\.1"/);
   const p=Number(run.output().match(/backend-ready (\d+)/)[1]);
   const slow=request(`http://127.0.0.1:${p}/slow`),sse=request(`http://127.0.0.1:${p}/sse`);
   await run.waitFor('inflight /slow');await run.waitFor('inflight /sse');
   run.child.kill(signal);await run.waitFor('backend-stop '+signal);
   // Spaced events prove idempotency rather than POSIX signal coalescing.
   for(const repeated of ['SIGTERM','SIGINT',signal]){run.child.kill(repeated);await delay(40);}
   assert.deepEqual(await slow,{status:200,text:'slow-complete'});
   assert.deepEqual(await sse,{status:200,text:'data: first\n\ndata: last\n\n'});
   assert.deepEqual(await run.closed,[0,null]);
   const out=run.output();assert.equal((out.match(/backend-stop /g)||[]).length,1);
   assert.equal((out.match(/worker-stop/g)||[]).length,1);
   assert.ok(out.indexOf('cleanup identity=200')<out.indexOf('backend-exit'));
   assert.ok(out.indexOf('backend-exit')<out.indexOf('worker-stop'));
 });
}
test('USR2/HUP ignored without forwarding or exiting; service still answers',{timeout:15000},async t=>{
 const run=await launch(t);await run.waitFor('backend-ready');
 for(const s of ['SIGUSR2','SIGHUP']){run.child.kill(s);await run.waitFor(s+' ignored');}
 const p=Number(run.output().match(/backend-ready (\d+)/)[1]);
 assert.equal((await request(`http://127.0.0.1:${p}/slow`)).text,'slow-complete');
 run.child.kill('SIGTERM');assert.deepEqual(await run.closed,[0,null]);
 assert.doesNotMatch(run.output(),/unexpected/);
});
for(const leaderExits of [false,true]) {
 test(`force kills inherited-group descendants, exit124 (leader exits=${leaderExits})`,{timeout:15000},async t=>{
   const stubborn=`process.on('SIGTERM',()=>console.log('descendant-unexpected-term'));process.on('SIGINT',()=>console.log('descendant-unexpected-int'));console.log('descendant-ready '+process.pid);setInterval(()=>{},1000);`;
   const script=`const {spawn}=require('node:child_process');spawn(process.execPath,['-e',${JSON.stringify(stubborn)}],{stdio:'inherit'});process.on('SIGTERM',()=>{console.log('backend-stop SIGTERM');${leaderExits?'process.exit(0);':''}});console.log('backend-ready '+process.pid);setInterval(()=>{},1000);`;
   const run=await launch(t,{backend:[process.execPath,'-e',script],backendStopTimeout:250});
   await run.waitFor('descendant-ready');await run.waitFor('backend-ready');
   const pids=[...run.output().matchAll(/(?:backend|descendant)-ready (\d+)/g)].map(m=>Number(m[1]));
   run.child.kill('SIGTERM');assert.deepEqual(await run.closed,[124,null]);
   assert.match(run.output(),/stop timeout; killing process group/);
   assert.doesNotMatch(run.output(),/descendant-unexpected/,'normal stop must not signal a Go worker directly');
   assert.ok(pids.every(p=>!running(p)),`live residual pids: ${pids.filter(running)}`);
   t.diagnostic('no running fixture remnants: '+pids.join(','));
 });
}
test('identity gets its own timeout after backend exits; force is nonzero',{timeout:15000},async t=>{
 const run=await launch(t,{worker:[process.execPath,'-e',worker.replace("server.close(()=>{console.log('worker-exit');process.exit(0);});",'void server;')],identityStopTimeout:150});
 await run.waitFor('backend-ready');run.child.kill('SIGTERM');assert.deepEqual(await run.closed,[124,null]);
 assert.ok(run.output().indexOf('backend-exit')<run.output().indexOf('identity worker stop timeout'));
});
test('backend failure code7 preserved while identity shuts down',{timeout:15000},async t=>{
 const run=await launch(t,{backend:[process.execPath,'-e','process.exit(7)']});
 assert.deepEqual(await run.closed,[7,null]);assert.match(run.output(),/worker-exit/);
});
test('worker failure code9 stops backend',{timeout:15000},async t=>{
 const run=await launch(t,{worker:[process.execPath,'-e',worker+'setTimeout(()=>process.exit(9),1200);']});
 await run.waitFor('backend-ready');assert.deepEqual(await run.closed,[9,null]);assert.match(run.output(),/backend-stop SIGTERM/);
});
test('startup mismatch fails closed without a backend',{timeout:15000},async t=>{
 const run=await launch(t,{expectedEngineCommit:'wrong-pin'});assert.deepEqual(await run.closed,[1,null]);
 assert.match(run.output(),/version mismatch/);assert.doesNotMatch(run.output(),/backend-ready/);
});
test('startup timeout stops identity without a backend',{timeout:15000},async t=>{
 const run=await launch(t,{worker:[process.execPath,'-e',"process.on('SIGTERM',()=>process.exit(0));setInterval(()=>{},1000);"],startupTimeout:200});
 assert.deepEqual(await run.closed,[1,null]);assert.match(run.output(),/startup timed out/);assert.doesNotMatch(run.output(),/backend-ready/);
});
test('invalid stop budget rejected before spawning',async()=>{
 const {supervise}=require(supervisor);
 await assert.rejects(supervise({expectedEngineCommit:commit,env:{CONTAINER_BACKEND_STOP_TIMEOUT_MS:'0'}}),/backend stop timeout/);
 await assert.rejects(supervise({expectedEngineCommit:commit,identityStopTimeout:NaN}),/identity stop timeout/);
});

test('default backend budget allows HTTP drain beyond the old ten-second cutoff',{timeout:20000},async t=>{
 const run=await launch(t,{backend:[process.execPath,'-e',backend.replace('),500);','),11000);')],backendStopTimeout:undefined});
 await run.waitFor('backend-ready');const p=Number(run.output().match(/backend-ready (\d+)/)[1]);
 const response=request(`http://127.0.0.1:${p}/slow`);await run.waitFor('inflight /slow');
 const start=Date.now();run.child.kill('SIGTERM');
 assert.equal((await response).text,'slow-complete');assert.deepEqual(await run.closed,[0,null]);
 assert.ok(Date.now()-start>=10000);assert.doesNotMatch(run.output(),/stop timeout/);
 assert.match(run.output(),/cleanup identity=200/);
});
for(const name of ['backend','worker']) {
 test(`${name} spawn error cleans remaining child`,{timeout:15000},async t=>{
   const run=await launch(t,{[name]:['/nonexistent-sub2api-lifecycle-fixture']});
   assert.deepEqual(await run.closed,[1,null]);assert.match(run.output(),/could not start/);
   if(name==='backend')assert.match(run.output(),/worker-exit/);
 });
}


test('backend hard-stop code124 is preserved and identity still stops', {timeout:15000}, async t=>{
 const run=await launch(t,{backend:[process.execPath,'-e',"process.on('SIGTERM',()=>{console.log('backend-hard-stop');process.exit(124);});console.log('backend-ready');setInterval(()=>{},1000);"]});
 await run.waitFor('backend-ready');run.child.kill('SIGTERM');
 assert.deepEqual(await run.closed,[124,null]);assert.match(run.output(),/worker-exit/);
 assert.doesNotMatch(run.output(),/stop timeout/);
});

test('SIGKILL syscall failure is logged and bounded, leaving runtime cleanup explicit', {timeout:15000}, async t=>{
 // Inject only the group-kill syscall error. The real child ignores TERM.
 const prelude="const originalKill=process.kill;process.kill=function(pid,signal){if(pid<0&&signal==='SIGKILL'){const e=new Error('injected group kill denial');e.code='EPERM';throw e;}return originalKill.call(process,pid,signal);};";
 const run=await launch(t,{backend:[process.execPath,'-e',"process.on('SIGTERM',()=>{});console.log('backend-ready '+process.pid);setInterval(()=>{},1000);"],backendStopTimeout:100},prelude);
 let pid;
 try {
  await run.waitFor('backend-ready');pid=Number(run.output().match(/backend-ready (\d+)/)[1]);
  run.child.kill('SIGTERM');
  // A surviving descendant inherits stdout: close waits for its pipe EOF.
  // Observe the wrapper PID's exit, then simulate runtime containment below.
  const result=await Promise.race([run.exited,delay(2500).then(()=> 'wrapper-still-running')]);
  t.diagnostic('injected EPERM result='+JSON.stringify(result));
  assert.deepEqual(result,[124,null]);assert.match(run.output(),/SIGKILL failed.*EPERM/);
  assert.match(run.output(),/worker-exit/);
  assert.ok(running(pid),'fault injection leaves actual child for container runtime cleanup');
 } finally {
  // This host test is not PID1/cgroup: explicitly perform the runtime's role.
  if(pid){try{process.kill(-pid,'SIGKILL');}catch(e){if(e.code!=='ESRCH')throw e;}}
  if(run.child.exitCode===null&&!run.child.signalCode)run.child.kill('SIGKILL');
  if(pid){const deadline=Date.now()+1000;while(running(pid)&&Date.now()<deadline)await delay(10);assert.ok(!running(pid),'simulated runtime must leave no running fixture');t.diagnostic('simulated runtime cleanup: no running backend '+pid);}
 }
});
