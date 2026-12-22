'use strict';
// Exercise the real HTTP server and its stop handlers with only the detector
// replaced. This does not verify packaged detector data or Go/PID1 integration.
const test = require('node:test');
const assert = require('node:assert/strict');
const {spawn} = require('node:child_process');
const {once} = require('node:events');
const {setTimeout: delay} = require('node:timers/promises');
const http = require('node:http');
const net = require('node:net');
const path = require('node:path');
const serverPath = path.resolve(__dirname, '../../identity-engine/server.cjs');
async function freePort() {
 const s=net.createServer();s.listen(0,'127.0.0.1');await once(s,'listening');
 const port=s.address().port;await new Promise(resolve=>s.close(resolve));return port;
}
function get(url) {
 return new Promise((resolve,reject)=>http.get(url,{agent:false},res=>{
  res.resume();res.once('end',()=>resolve(res.statusCode));
 }).once('error',reject));
}
for(const signal of ['SIGTERM','SIGINT']) {
 test(`real identity HTTP server: ${signal} finishes active response and repeated stop is idempotent`,{timeout:10000},async t=>{
  const callback=http.createServer((req,res)=>{res.setHeader('Connection','close');res.end('{}');});
  callback.listen(0,'127.0.0.1');await once(callback,'listening');
  const port=await freePort();
  const loader=`const Module=require('node:module');const original=Module._load;Module._load=function(id,parent,...rest){if(id==='./engine.cjs'&&parent.filename===${JSON.stringify(serverPath)})return {COMMIT:'fixture-engine',SOURCE:'fixture',models:[],runFingerprint:async()=>{await new Promise(r=>setTimeout(r,400));return {finished:true};}};return original.call(this,id,parent,...rest);};require(${JSON.stringify(serverPath)});`;
  const child=spawn(process.execPath,['-e',loader],{env:{...process.env,PORT:String(port),MODEL_IDENTITY_CALLBACK_ORIGIN:`http://127.0.0.1:${callback.address().port}`}});
  let output='';child.stdout.on('data',b=>output+=b);child.stderr.on('data',b=>output+=b);
  const closed=once(child,'close');let response;
  t.after(async()=>{
   response?.destroy();if(child.exitCode===null&&!child.signalCode)child.kill('SIGKILL');
   await closed;await new Promise(resolve=>callback.close(resolve));t.diagnostic(output);
  });
  const deadline=Date.now()+4000;let ready=false;
  while(!ready&&Date.now()<deadline){try{ready=await get(`http://127.0.0.1:${port}/models`)===200;}catch{}if(!ready)await delay(20);}
  assert.ok(ready,'identity server ready');
  let stream='';let onStarted;
  const started=new Promise(resolve=>onStarted=resolve);
  const body=JSON.stringify({probe_url:`http://127.0.0.1:${callback.address().port}/internal/model-identity/1/v1`,run_id:1,token:'a'.repeat(64)});
  const complete=new Promise((resolve,reject)=>{
   response=http.request({hostname:'127.0.0.1',port,path:'/run',method:'POST',agent:false,headers:{'Content-Type':'application/json','Content-Length':Buffer.byteLength(body),Connection:'close'}},res=>{
    assert.equal(res.statusCode,200);res.on('data',b=>{stream+=b;if(stream.includes('"type":"started"'))onStarted();});
    res.once('end',resolve);res.once('error',reject);
   });response.once('error',reject);response.end(body);
  });
  await started;child.kill(signal);await delay(40);child.kill(signal==='SIGTERM'?'SIGINT':'SIGTERM');
  await complete;assert.match(stream,/"type":"complete","report":\{"finished":true\}/);
  const result=await closed;assert.deepEqual(result,[0,null]);
  assert.equal((output.match(/shutdown complete/g)||[]).length,1);assert.doesNotMatch(output,/shutdown failed/);
  t.diagnostic(`identity exit=${JSON.stringify(result)}; active HTTP response completed`);
 });
}
