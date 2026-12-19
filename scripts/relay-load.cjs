// SPDX-License-Identifier: Apache-2.0
// Optional loopback data-plane exercise for panel.test.cjs. No remote target
// or credentials. Only the two child relay processes are used.
const net=require('node:net')
const {once}=require('node:events')
const assert=require('node:assert/strict')
const {performance}=require('node:perf_hooks')
const sleep=ms=>new Promise(resolve=>setTimeout(resolve,ms))

module.exports=async function loadTest(base,accessPort,secondary){
 const body=Buffer.alloc(64*1024,0x52), count=30
 const blocks=128
 const local=net.createServer(s=>{s.on('error',()=>{});s.pipe(s)})
 local.listen(0,'127.0.0.1')
 await once(local,'listening')
 const status=()=>fetch(base+'/status').then(r=>r.json())
 const {nonce,current}=await status()
 const publisher=current.Items.find(p=>p.Mode==='tcp'&&p.Enabled)
 const access=current.Items.find(p=>p.Mode==='access-tcp'&&p.Port===accessPort)
 const change=async(Action,Item,Version)=>{
  const r=await fetch(base+'/change',{method:'POST',headers:{'Content-Type':'application/json','X-Rcfrp':nonce,'Origin':base},body:JSON.stringify({Action,Item,Version})})
  if(!r.ok)throw Error(await r.text())
 }
 const clients=[]
 const connect=async i=>{
  const s=net.connect(accessPort,'127.0.0.1')
  s.on('error',()=>{})
  s.setTimeout(20000,()=>s.destroy(Error('idle timeout')))
  clients.push(s)
  await once(s,'connect')
  const reply=once(s,'data')
  s.write(Buffer.of(i))
  assert.deepEqual((await reply)[0],Buffer.of(i))
  return s
 }
 const pump=(s,i)=>new Promise((resolve,reject)=>{
  let received=0,sent=0
  const packet=Buffer.from(body)
  packet.fill(65+i)
  const send=()=>{
   while(sent<blocks){
    sent++
    if(!s.write(packet)){s.once('drain',send);return}
   }
  }
  const read=b=>{
   if(!packet.subarray(0,Math.min(b.length,packet.length)).equals(b.subarray(0,packet.length))||
     b.length>packet.length&&!Buffer.alloc(b.length,65+i).equals(b))return reject(Error('payload mismatch'))
   received+=b.length
   if(received>blocks*packet.length)return reject(Error('duplicate bytes'))
   if(received===blocks*packet.length){
    s.off('data',read)
    s.off('close',closed)
    resolve(received)
   }
  }
  const closed=()=>reject(Error('stream closed early'))
  s.once('close',closed)
  s.on('data',read)
  send()
 })
 try{
  assert.ok(publisher&&access)
  await change('save',{...publisher,Port:local.address().port},current.Version)
  await sleep(300)
  const open=await Promise.all(Array.from({length:count},(_,i)=>connect(i)))
  const snapshot=await status()
  const distribution=snapshot.access[access.ID].Paths.map(p=>p.Sessions)
  const hosts=snapshot.nodes.filter(n=>publisher.Edges.includes(n.edge+':'+n.port))
  assert.equal(distribution.reduce((a,b)=>a+b,0),count)
  assert.ok(distribution.every(n=>n>=12))
  assert.deepEqual(hosts.map(n=>n.sessions),distribution)
  const begin=performance.now()
  const runs=await Promise.all(open.map(pump))
  const seconds=(performance.now()-begin)/1000
  const total=runs.reduce((a,b)=>a+b,0)
  console.log(JSON.stringify({test:'TCP loopback echo through local visitor, two TLS relays and publisher',connections:count,distribution,verifiedBytesEachDirection:total,seconds:Number(seconds.toFixed(3)),payloadMbpsEachDirection:Number((8*total/seconds/1e6).toFixed(1))}))
  open.forEach(s=>s.destroy())
  const exit=once(secondary,'exit')
  secondary.kill()
  await exit
  await sleep(400)
  for(let i=0;i<4;i++)await connect(i+1)
  const after=(await status()).access[access.ID].Paths
  assert.ok(after[0].Sessions>=4)
  assert.ok(after[1].Failures>0)
  console.log('PASS: secondary relay stopped, four new connections echoed on the surviving path')
 }finally{
  clients.forEach(s=>s.destroy())
  local.close()
 }
}
