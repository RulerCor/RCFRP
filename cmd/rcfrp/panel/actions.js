// SPDX-License-Identifier: Apache-2.0
let localList=[],pending=new Set(),starting=new Map(),lastError=false
const form=$('form'),dlg=$('dialog'),field=k=>form.elements.namedItem(k)
const val=k=>String(field(k)?.value??'').trim()
const parts=t=>t.split(/[\s,，]+/).filter(Boolean)
const secretPorts=new Set([21,22,23,25,53,67,68,111,123,135,137,138,139,161,389,445,636,1433,1521,1900,2049,2375,2376,2379,2380,3306,3389,5353,5355,5432,5900,5985,5986,6379,6443,8500,9200,9222,10250,11211,27017])
const sensitive=p=>secretPorts.has(Number(p.Port))||/^(system|lsass|wininit|winlogon|spoolsv|services|svchost|winrm|sshd|rcfrps?|mysqld|mongod|redis-server|postgres|sqlservr|vncserver|dockerd)(\.exe)?$/i.test(p.Process||'')
const serviceName=s=>(s.Process?s.Process.replace(/\.exe$/i,''):s.Protocol.toUpperCase())+' · '+s.Port+(s.Host?' · IPv6':'')
function fetchPost(path,body){
 return fetch('/'+path,{method:'POST',headers:{'Content-Type':'application/json','X-Rcfrp':data.nonce},body:JSON.stringify(body),signal:AbortSignal.timeout(15000)}).then(async res=>{
  if(!res.ok)throw Error((await res.text()).trim()||'请求未完成')
  return res
 })
}
async function get(full=false){
 const res=await fetch(full?'/status?full=1':'/status',{signal:AbortSignal.timeout(4500)})
 if(!res.ok)throw Error('状态读取失败')
 return res.json()
}
async function takeTicket(){
 const Ticket=location.hash.slice(6)
 history.replaceState(null,'','/')
 try{const response=await fetchPost('open-file',{Ticket});await importFile(await response.blob())}
 catch(e){showError(e)}
}
window.addEventListener('hashchange',()=>{if(data&&!busy&&!dlg.open&&location.hash.startsWith('#open='))takeTicket()})
function transitions(){
 for(const [key,at] of starting){
  const p=data.current.Items.find(p=>p.ID===key)
  if(!p?.Enabled||Date.now()-at>120000){starting.delete(key);continue}
  if(visitor(p)){starting.delete(key);notify(data.access[key]?.Bound?'本机访问已启用　'+target(p):'本机端口无法监听，请编辑更换端口');continue}
  const n=active(p)[0]
  if(n){
   starting.delete(key)
   notify('入口已注册　'+addr(n,p)+(loopback(p)&&local(p)===false?'　等待本机服务':''))
  }else if(liveState(p)==='注册失败'){starting.delete(key);notify('注册失败，请检查中继授权和端口占用')}
 }
}
async function refresh(){
 const seq=++last
 let d
 try{d=await get()}catch{
  if(seq===last){lastError=true;$('offline').hidden=false;$('link').classList.add('off');$('link').lastElementChild.textContent='已离线'}
  return false
 }
 if(seq!==last)return false
 if(data&&data.version!==d.version){location.reload();return false}
 lastError=false;data=d
 $('offline').hidden=true;$('link').classList.remove('off');$('link').lastElementChild.textContent='客户端在线'
 render();transitions()
 if(location.hash.startsWith('#open=')&&!busy&&!dlg.open)await takeTicket()
 return true
}
function modal(title,body,action,label){
 version=data.current.Version;task=action;$('body').oninput=null
 $('notice').hidden=true
 $('heading').textContent=title;$('body').innerHTML=body;$('error').textContent=''
 $('submit').textContent=label||'';$('submit').hidden=!label
 $('paused').hidden=!(action.Action==='create')
 if(!dlg.open)dlg.showModal()
 else $('body').querySelector('[autofocus]')?.focus()
 dlg.scrollTop=0
}
function showError(e){
 const message=e.name==='TimeoutError'?'操作超时，请刷新确认当前状态':e.message||'操作未完成'
 if(dlg.open){$('error').textContent=message;$('error').scrollIntoView({block:'center'})}
 else notify(message)
}
function download(blob,name){
 const l=document.createElement('a');l.href=URL.createObjectURL(blob);l.download=name;l.click()
 setTimeout(()=>URL.revokeObjectURL(l.href),5000)
}
function owner(n,p){
 return data.current.Items.find(x=>x.Enabled&&!visitor(x)&&x.ID!==p.ID&&protocol(x)===protocol(p)&&x.Edges.includes(key(n))&&!(isWeb(p)&&x.Mode===p.Mode&&p.Domain!==x.Domain))
}
function free(p,chosen=''){
 const available=data.nodes.filter(n=>(!p.AutoTLS||n.port===443)&&!owner(n,p))
 const preferred=p.Mode==='http'?80:p.Mode==='https'?443:Number(p.Port)
 return chosen?available.find(n=>key(n)===chosen):available.find(n=>n.port===preferred)||available[0]
}
function recommended(p,chosen=''){
 const n=free(p,chosen)
 if(!n)return []
 if(chosen||isWeb(p))return [key(n)]
 return data.nodes.filter(m=>m.group===n.group&&m.port===n.port&&!owner(m,p)).slice(0,64).map(key)
}
function option(k,t,on=false){return '<option value="'+esc(k)+'" '+(on?'selected':'')+'>'+esc(t)+'</option>'}
function sameService(s){
 return data.current.Items.filter(p=>!p.Archived&&!visitor(p)&&loopback(p)&&(p.Host==='::1')===(s.Host==='::1')&&p.Port===s.Port&&protocol(p).toLowerCase()===s.Protocol)
}
const listSignature=()=>JSON.stringify(data.nodes.map(n=>[n.group,key(n)]))
const serviceKey=s=>[s.Protocol,target(s),s.Process].join('/')
function serviceRows(){
 const query=val('filter').toLowerCase(),chosen=val('entry'),mode=val('proto')
 const rows=localList.map((s,i)=>{
  const matches=sameService(s)
  if(mode&&mode!==s.Protocol||![s.Process,s.Protocol,target(s),...matches.map(p=>p.Name)].join(' ').toLowerCase().includes(query))return ''
  const candidates=recommended({Mode:s.Protocol,Port:s.Port},chosen)
  const fast=candidates.length&&!sensitive(s)&&!matches.length
  const org=data.nodes.find(n=>key(n)===candidates[0])?.org
  const title=matches.length?'已有 '+matches.length+' 条隧道':candidates.length?esc(org||'公网')+' · '+esc(candidates.join(' / ')):'没有空闲入口'
  const saved=matches.map(p=>{
   const canStart=!p.Enabled&&p.Edges.every(k=>data.nodes.some(n=>key(n)===k&&!owner(n,p)))
   return '<div class="saved"><div><strong>'+esc(p.Name)+' · '+liveState(p)+'</strong><span>'+esc(describe(p)+' · '+allowed(p))+'</span><code>'+esc(p.Edges.join(' / '))+'</code></div>'+
    (canStart?btn('resume-'+i+'-'+p.ID,'按原配置启用','primary'):btn('locate-'+p.ID,'查看隧道'))+'</div>'
  }).join('')
  const recent=task.recent.has(serviceKey(s))?'<span class="newPort">新发现</span>':''
  return '<div class="service"><div><strong>'+recent+esc(s.Process||'本机应用')+'　'+s.Protocol.toUpperCase()+' '+s.Port+(s.Host?' · IPv6':'')+'</strong><code>'+title+'</code></div><div class="line">'+
   '<button type="button" data-act="pick-'+i+'">'+(matches.length?'另建隧道':fast?'配置':'设置隧道')+'</button>'+
   (fast?'<button type="button" class="primary" data-act="fast-'+i+'">一键启用</button>':'')+'</div>'+saved+'</div>'
 }).join('')
 let empty='<p class="log">没有匹配的本机服务。请启动应用后刷新，也可以搜索端口提前保存隧道。</p>'
 const port=Number(query)
 if(!rows&&/^\d{1,5}$/.test(query)&&port>0&&port<=65535&&port!==17890){
  const prior=data.current.Items.filter(p=>!p.Archived&&!visitor(p)&&loopback(p)&&p.Port===port&&(!mode||protocol(p).toLowerCase()===mode))
  empty='<div class="log"><strong>未检测到端口 '+port+' 的监听</strong><p>启动应用后点「刷新列表」，或提前保存配置。保存时不会开放公网入口。</p><div class="line prepare">'+
   (prior.length?prior.map(p=>btn('locate-'+p.ID,'查看 '+esc(p.Name))).join(''):btn('prepare','预填端口 '+port))+'</div></div>'
 }
 put('services',rows||empty)
 $('services').scrollTop=0
}
async function discover(again=false){
 const old=again?{query:val('filter'),mode:val('proto'),entry:val('entry'),keys:new Set(localList.map(serviceKey))}:null
 const loading={Action:'loading'}
 modal('从本机选择服务','<p>正在读取本机监听端口…</p>',loading)
 let entries
 try{
  const response=await fetchPost('services',{})
  entries=await response.json()
 }catch(e){
  if(!dlg.open||task!==loading)return
  modal('从本机选择服务','<p>暂时无法读取本机监听端口。也可以手动设置隧道。</p><div class="line">'+btn('discover','重新读取')+btn('new','手动新建')+'</div>',{Action:'unavailable'})
  return
 }
 if(!dlg.open||task!==loading)return
 localList=entries.filter(s=>!data.current.Items.some(p=>visitor(p)&&p.Enabled&&data.access[p.ID]?.Bound&&protocol(p).toLowerCase()===s.Protocol&&!s.Host&&s.Port===p.Port))
 const recent=new Set(old?localList.map(serviceKey).filter(k=>!old.keys.has(k)):[])
 localList.sort((a,b)=>Number(recent.has(serviceKey(b)))-Number(recent.has(serviceKey(a)))||Number(!sameService(a).length)-Number(!sameService(b).length)||Number(sensitive(a))-Number(sensitive(b))||Number(a.Port>=49152)-Number(b.Port>=49152)||a.Port-b.Port)
 modal('从本机选择服务','<div class="dialogFields serviceFilter"><input type="search" name="filter" aria-label="搜索进程或端口" placeholder="搜索进程或端口" autofocus><select name="proto" aria-label="筛选协议"><option value="">全部</option><option value="tcp">TCP</option><option value="udp">UDP</option></select></div>'+
 '<label>公网入口<select name="entry">'+option('','自动选择同一网络的同号空闲入口')+data.nodes.map(n=>option(key(n),(n.org||'本地')+' · '+key(n))).join('')+'</select></label>'+
 '<p class="summary">「一键启用」允许所有来源访问，请先开启应用认证。可在「配置」中限制来源。「按原配置启用」保留原入口和访问限制。</p>'+
 '<div class="spread scan"><span role="status">'+(old?'新发现 '+recent.size+' 项':'')+'</span><div class="line">'+btn('new','手动新建')+btn('refresh-services','刷新列表')+'</div></div><div id="services"></div>',{Action:'discover',recent,network:listSignature()})
 if(old){
  field('filter').value=old.query;field('proto').value=old.mode
  if(old.entry){
   if(!data.nodes.some(n=>key(n)===old.entry)){
    const missing=new Option('原入口不可用，请重新选择',old.entry)
    missing.disabled=true;field('entry').add(missing)
   }
   field('entry').value=old.entry
  }
 }
 for(const k of ['filter','proto','entry'])field(k).oninput=serviceRows
 serviceRows()
}
function serviceItem(s){
 const edges=recommended({Mode:s.Protocol,Port:s.Port},val('entry'))
 return {Name:serviceName(s).slice(0,48),Mode:s.Protocol,Host:s.Host,Port:s.Port,Edges:edges}
}
function editor(p=null,kind='create'){
 const edit=kind==='edit',importing=kind==='import',prepare=kind==='prepare'
 const from=p||{Name:'',Mode:'tcp',Port:'',Edges:[]}
 modal(edit?'编辑隧道':prepare?'预先保存隧道':importing?'导入为新隧道':'新建隧道',
  '<div class="dialogFields"><label>转发方式<select name="mode">'+Object.entries(modes).map(([k,v])=>option(k,v,(from.AutoTLS?'webtls':from.Mode)===k)).join('')+'</select></label>'+
  '<label>目标端口<input name="port" type="number" inputmode="numeric" min="1" max="65535" required placeholder="例如 8080" value="'+esc(from.Port)+'" autofocus></label></div>'+
  '<label>隧道名称<input name="name" maxlength="48" placeholder="可留空，自动按服务命名" value="'+esc(from.Name)+'"></label>'+
  '<div id="web"><label>访问域名<input name="domain" maxlength="253" placeholder="app.example.org" value="'+esc(from.Domain||'')+'"></label><button type="button" id="autoDomain" data-act="free-domain">使用免费测试域名</button><p id="webTip"></p><div id="consent"><label class="check"><input name="consent" type="checkbox" '+(edit&&from.AutoTLS?'checked':'')+'>我管理此域名，同意申请并续订公开证书及接受订户协议</label><a href="https://letsencrypt.org/repository/" target="_blank" rel="noreferrer">查看 Let’s Encrypt 订户协议 ↗</a></div></div>'+
  '<fieldset><legend>公网入口</legend><div id="choices"></div></fieldset>'+
  '<details '+(from.Host||from.Allow?.length||from.Proxy?'open':'')+'><summary>局域网地址、来源限制与真实 IP</summary><label>目标地址 · 本机或私有 IPv4<input name="host" value="'+esc(from.Host||'')+'" placeholder="本机 127.0.0.1、::1 或局域网 IP"></label>'+
  '<label>允许的来源 IP 或网段<input name="allow" value="'+esc((from.Allow||[]).join(', '))+'" placeholder="留空允许所有来源，多个用逗号分隔"></label><p>例如 192.0.2.1, 198.51.100.0/24。按中继实际看到的地址匹配。</p><label id="proxyField">向后端发送真实来源地址<select name="proxy">'+option('','关闭')+option('v1','PROXY v1 · TCP',from.Proxy==='v1')+option('v2','PROXY v2',from.Proxy==='v2')+'</select></label><p id="proxyHint">仅在后端已支持 PROXY 协议时开启，否则应用将无法连接。</p></details>'+
  '<div class="summary" id="summary"></div>',{Action:edit||importing||prepare?'save':'create',Item:{ID:edit?p.ID:''}},
  edit?(p.Enabled?'保存并应用':'保存修改'):importing?'导入并暂停':prepare?'保存为暂停':'创建并启用')
 let manual=edit||importing||from.Edges.length>0
 const getValues=()=>({ID:edit?p.ID:'',Port:Number(val('port')),Domain:val('domain').toLowerCase(),Mode:val('mode')==='webtls'?'https':val('mode'),AutoTLS:val('mode')==='webtls'})
 const drawOptions=()=>{
  const item=getValues()
  let selected=manual?new FormData(form).getAll('edges'):[]
  if(!$('choices').children.length&&from.Edges.length)selected=from.Edges
  if(!manual)selected=recommended(item)
  const entries=data.nodes.map((n,i)=>{
   const other=owner(n,item)
   if(item.AutoTLS&&n.port!==443)return ''
   return '<label class="check"><input type="checkbox" name="edges" value="'+esc(key(n))+'" '+(selected.includes(key(n))?'checked':'')+'>'+esc(n.org||'入口 '+(i+1))+'　'+esc(key(n))+(other?' · '+esc(other.Name)+' 使用中':'')+'</label>'
  })
  put('choices',entries.join('')||'<p>当前网络未授权 443 端口，请先联系管理员。</p>')
 }
 const hint=()=>{
  const p=getValues(),web=isWeb(p)
  $('web').hidden=!web;field('domain').required=web
  $('autoDomain').hidden=p.Mode!=='http'
  $('consent').hidden=!p.AutoTLS;field('consent').required=p.AutoTLS
  const proxyOK=['tcp','udp','https'].includes(p.Mode)&&!p.AutoTLS
  $('proxyField').hidden=$('proxyHint').hidden=!proxyOK;field('proxy').disabled=!proxyOK
  field('proxy').options[1].disabled=p.Mode==='udp'
  if(p.Mode==='udp'&&val('proxy')==='v1')field('proxy').value=''
  $('webTip').textContent=p.AutoTLS?'将自有域名指向所选中继的 TCP 443。首次请求时申请公开证书，客户端解密后转发至 HTTP 服务。域名会写入公开证书日志。':p.Mode==='https'?'按 SNI 透传 TLS。请将域名解析到中继，并在目标服务配置匹配证书。':'请将域名解析到中继。测试域名由 sslip.io 提供，无需注册，依赖第三方解析。'
  const edges=new FormData(form).getAll('edges')
  const caution=sensitive({...p,Process:from.Process})?'管理或数据端口建议限制来源，并开启应用认证。':''
  const exposure=importing||prepare||edit&&!from.Enabled?'保存后保持暂停。':'启用后允许'+(val('allow')?'指定来源':'所有来源')+'访问。'
  $('summary').innerHTML='<b>'+esc(protocol(p)+'　'+(edges.join('、')||'请先选择入口')+' → '+hostLabel(val('host'))+':'+(val('port')||'…'))+'</b>'+exposure+'<span class="warning">'+caution+'</span>'
 }
 $('body').oninput=e=>{
  if(task.Action!=='create'&&task.Action!=='save')return
  if(e.target.name==='edges')manual=true
  if(['mode','port','domain'].includes(e.target.name))drawOptions()
  hint()
 }
 drawOptions();hint()
}
async function applyChange(cmd,v){
 await fetchPost('change',{...cmd,Version:v})
 if(dlg.open)dlg.close()
 $('search').value=''
 if(['unarchive','restore','create'].includes(cmd.Action))tab='work'
 const fresh=await refresh()
 if(!fresh){notify('配置已保存，正在刷新状态');return}
 const freshID=cmd.Item?.ID||data.current.Items.at(-1)?.ID
 if(cmd.Action==='save'||cmd.Action==='create'||cmd.Action==='start'||cmd.Action==='unarchive')id=freshID
 render()
 if(cmd.Action==='create'||cmd.Action==='start'){
  starting.set(freshID,Date.now());notify('已启用，正在注册入口');transitions()
 }else if(cmd.Action==='stop'){starting.delete(freshID);notify('已暂停，不再接收新连接')}
 else notify('已保存 · V'+(v+1))
}
async function toggle(p){
 if(!p||p.Archived||pending.has(p.ID))return
 pending.add(p.ID)
 const b=[...document.querySelectorAll('[data-toggle]')].find(b=>b.dataset.toggle===p.ID)
 b?.setAttribute('aria-busy','true')
 try{await applyChange({Action:p.Enabled?'stop':'start',Item:{ID:p.ID}},data.current.Version)}
 finally{pending.delete(p.ID);b?.removeAttribute('aria-busy')}
}

function networkDialog(){
 modal('生成组织部署包','<label>组织名称<input required name="org" maxlength="48" placeholder="组织或项目名称" autofocus></label><label>节点 IPv4 地址<input required name="hosts" placeholder="多个地址用逗号分隔"></label><label>控制端口 TCP<input name="control" type="number" min="1024" max="65535" required value="17443"></label><label>公网服务端口<input name="public" required value="20000, 20001, 20002" placeholder="可含 80、443 和高端口，逗号分隔"></label><p>可选 80、443 和 1024 至 65535。每台中继授权相同端口列表，总计不超过 128 个入口。仅在防火墙放行需要的协议与端口。</p><p>将各 server 目录与对应版本的 rcfrps 放在一起，运行 sh install.sh。部署包含私钥，只把 client.rcfrp 给指定服务主机。</p>',{Action:'generate'},'下载部署包')
}
function settings(){
 const p=data.update.Policy
 modal('更新设置','<label>安装策略<select name="policy">'+option('auto','空闲自动安装',p.Mode==='auto')+option('notify','仅提醒',p.Mode==='notify')+option('fixed','固定当前版本',p.Mode==='fixed')+'</select></label><label>版本通道<select name="channel">'+option('stable','稳定版',p.Channel==='stable')+option('preview','包含预览版',p.Channel==='preview')+'</select></label><label>组织更新源<input type="url" placeholder="留空使用官方 GitHub Releases" name="source" value="'+esc(p.Source)+'"></label><p>自动和提醒模式每 6 小时检查一次，固定版本仅手动检查。自定义 HTTPS 镜像也必须通过官方签名验证。保存后将清除延后和跳过设置。</p>',{Action:'settings'},'保存设置')
}
async function update(action,Policy){
 await fetchPost('update',{Action:action,Policy})
 if(dlg.open)dlg.close()
 await refresh()
}
async function action(a){
 if(a==='close'){dlg.close();return}
 if(!data)throw Error('正在连接本地客户端')
 const p=current()
 if(a==='discover'||a==='refresh-services'){await discover(a==='refresh-services');return}
 if(task?.Action==='discover'&&dlg.open&&a!=='new'&&!a.startsWith('locate-')&&(task.network!==listSignature()||version!==data.current.Version))throw Error('网络或隧道已变化，请刷新列表后再操作')
 if(a==='prepare'){
  const s={Port:Number(val('filter')),Protocol:val('proto')||'tcp',Host:''}
  editor(serviceItem(s),'prepare');return
 }
 if(a.startsWith('locate-')){
  id=a.slice(7);tab='work';$('search').value='';dlg.close();render();return
 }
 if(a.startsWith('resume-')){
  const [,index,match]=a.match(/^resume-(\d+)-(.+)$/)
  const s=localList[Number(index)],p=sameService(s).find(p=>p.ID===match)
  if(!p||p.Enabled||version!==data.current.Version)throw Error('隧道状态已变化，请刷新列表')
  await applyChange({Action:'start',Item:{ID:p.ID},Detected:s},version);return
 }
 if(a.startsWith('pick-')||a.startsWith('fast-')){
  const s=localList[Number(a.split('-')[1])],item=serviceItem(s)
  if(a.startsWith('pick-')){editor({...item,Process:s.Process});return}
  if(!item.Edges.length||sensitive(s)||sameService(s).length)throw Error('请先配置入口和访问范围')
  await applyChange({Action:'create',Item:item,Detected:s},version);return
 }
 if(a==='new'){editor();return}
 if(a==='edit'){if(visitor(p))visitDialog(p,true);else editor(p,'edit');return}
 if(a==='free-domain'){
  const edges=new FormData(form).getAll('edges')
  if(edges.length!==1)throw Error('免费测试域名对应一个 IPv4 地址，请选择单个入口')
  const n=data.nodes.find(n=>key(n)===edges[0])
  field('domain').value='rcfrp-'+(val('port')||n.port)+'.'+n.edge.replaceAll('.','-')+'.sslip.io'
  field('domain').dispatchEvent(new Event('input',{bubbles:true}))
  $('error').textContent=''
  return
 }
 if(a==='start'||a==='stop'){await toggle(p);return}
 if(a==='clear'){$('search').value='';render();return}
 if(a==='generate'){networkDialog();return}
 if(a.startsWith('retire-')||a.startsWith('recover-')){
  const restore=a.startsWith('recover-'),group=a.slice(a.indexOf('-')+1)
  const members=data.nodes.filter(n=>n.group===group)
  const org=restore?data.archives?.find(n=>n.Group===group)?.Name:members[0]?.org
  if(!org)throw Error('网络列表已变更，请重新选择')
  const owners=data.current.Items.filter(p=>p.Enabled&&!visitor(p)&&members.some(n=>p.Edges.includes(key(n))))
  if(owners.length)throw Error('请先暂停 '+owners.map(p=>p.Name).join('、'))
  modal(restore?'取回组织网络':'归档组织网络','<h3>'+esc(org)+'</h3><p>'+
    (restore?'将用本机保存的接入文件重新连接，隧道仍保持暂停。':'断开组织中继并在本机保留接入凭据和隧道配置。归档后可以取回。如需撤销授权，还需管理员在中继上停用对应凭据。')+
    '</p>'+members.map(n=>'<code>'+esc(key(n))+'</code>').join(''),{Action:'network',Group:group,Restore:restore},restore?'重新连接':'确认归档')
  return
 }
 if(a==='pair'){$('pair').click();return}
 if(a==='update-options'){settings();return}
 if(a.startsWith('update-')){await update(a.slice(7));return}
 if(a==='import'){$('file').click();return}
 if(a==='share'){
  const file={Schema:1,Product:'RCFRP',Protocol:protocol(p).toLowerCase(),Name:p.Name,Endpoints:p.Edges}
  download(new Blob([JSON.stringify(file,null,2)],{type:'application/json'}),'RCFRP-'+file.Protocol+'-access.rcroute')
  notify('访问文件仅含名称、协议与公网入口。请发给可信的访问者。');return
 }
 if(a==='export'){
  const {Name,Mode,Host,Port,Domain,Allow,Edges,AutoTLS,Proxy}=p
  download(new Blob([JSON.stringify({Schema:1,Name,Mode,Host,Port,Domain,Allow,Edges,AutoTLS,Proxy},null,2)],{type:'application/json'}),'RCFRP-'+p.Mode+'-'+p.Port+'.json')
  return
 }
 if(a.startsWith('copy-')||a.startsWith('domain-')){
  const n=data.nodes[Number(a.split('-')[1])-1]
  const value=visitor(p)?target(p):a.startsWith('domain-')?addr({...n,edge:'rcfrp.'+n.edge.replaceAll('.','-')+'.sslip.io'},p):addr(n,p)
  try{await navigator.clipboard.writeText(value);notify('已复制 '+value)}
  catch{modal('复制访问地址','<input aria-label="访问地址" name="copy" readonly value="'+esc(value)+'"><p>已选中地址，可按 Ctrl + C 复制。</p>',{Action:'copy'});field('copy').select()}
  return
 }
 if(a.startsWith('restore-')){
  const loading={Action:'loading'}
  modal('预览历史版本','<p>正在读取配置…</p>',loading)
  const d=await get(true),v=d.history.find(h=>h.Version===Number(a.slice(8)))
  if(!dlg.open||task!==loading)return
  if(!v||d.current.Version!==data.current.Version)throw Error('历史已更新，请重新选择')
  modal('恢复到 V'+v.Version,'<p>已启用的发布隧道会对外开放，访问隧道仅监听本机。当前配置会保留在历史中。</p>'+v.Items.map(i=>'<p><b>'+esc(i.Name)+'</b> · '+describe(i)+' · '+esc(target(i))+' · '+(i.Archived?'已归档':i.Enabled?'启用':'暂停')+'<br>'+esc(i.Edges.join(' / '))+'<br>'+esc([i.Domain,visitor(i)?'仅本机':allowed(i)].filter(Boolean).join(' · '))+'</p>').join(''),{Action:'restore',Restore:v.Version},'恢复并应用')
  return
 }
 if(a==='unarchive'){await applyChange({Action:a,Item:{ID:p.ID}},data.current.Version);return}
 if(a==='archive')modal('移入归档','<p><b>'+esc(p.Name)+'</b></p><p>停止接收新连接并保留配置。取回时隧道保持暂停。</p>',{Action:a,Item:{ID:p.ID}},'移入归档')
}
async function run(fn){
 if(busy)return
 busy=true;$('submit').disabled=$('paused').disabled=true
 try{await fn()}catch(e){showError(e)}finally{busy=false;$('submit').disabled=$('paused').disabled=false}
}
document.addEventListener('click',e=>{
 const b=e.target.closest('button')
 if(!b||b.type==='submit'&&b.form)return
 if(busy){if(b.dataset.act==='close'&&task?.Action==='loading')dlg.close();return}
 if(b.dataset.tab){tab=b.dataset.tab;$('search').value='';render();return}
 if(b.dataset.id){id=b.dataset.id;render();return}
 if(b.dataset.toggle)run(()=>toggle(data.current.Items.find(p=>p.ID===b.dataset.toggle)))
 if(b.dataset.act)run(()=>action(b.dataset.act))
})
dlg.oncancel=e=>{if(busy&&task?.Action!=='loading')e.preventDefault()}
async function importFile(f,networkOnly=false){
 if(!f)return
 try{
  if(f.size>262144)throw Error()
  const v=JSON.parse(await f.text())
  if(v.Schema!==1||typeof v.Name!=='string')throw Error()
  if(Array.isArray(v.Nodes)&&v.Nodes.length>0&&v.Nodes.length<=64){
   pairing=v
   modal('加入组织网络','<h3>'+esc(v.Name)+'</h3><p>仅导入可信管理员提供的文件。客户端将连接下列节点，启用隧道后才会监听公网端口。</p>'+v.Nodes.map(n=>'<p><code>'+esc(n.Host)+'</code> · 控制 '+esc(n.Control)+' · 公网 '+esc([n.Public,...(n.Ports||[])].join('、'))+'</p>').join(''),{Action:'join'},data.nodes.length?'确认加入':'确认加入并选择应用')
   return
  }
  if(networkOnly||f.size>65536)throw Error()
  if(v.Product==='RCFRP'&&['tcp','udp'].includes(v.Protocol)&&Array.isArray(v.Endpoints)&&v.Endpoints.length&&v.Endpoints.length<=64&&v.Endpoints.every(k=>typeof k==='string')){
   const prior=data.current.Items.find(p=>!p.Archived&&p.Mode==='access-'+v.Protocol&&p.Edges.length===v.Endpoints.length&&p.Edges.every((k,i)=>k===v.Endpoints[i]))
   if(prior){
    tab='work';id=prior.ID;$('search').value='';render()
    notify(prior.Enabled?'已导入，使用本机地址 '+target(prior):'已导入，可直接打开开关启用访问');return
   }
   let taken=[]
   try{taken=(await (await fetchPost('services',{})).json()).filter(s=>s.Protocol===v.Protocol&&!s.Host).map(s=>s.Port)}catch{}
   if(!dlg.open)visitDialog({Name:v.Name,Mode:'access-'+v.Protocol,Edges:v.Endpoints},false,new Set(taken))
   return
  }
  if(!Object.hasOwn(modes,v.Mode)||v.Mode==='webtls'||!Array.isArray(v.Edges)||!Number.isInteger(v.Port)||v.Allow&&!Array.isArray(v.Allow))throw Error()
  if(!data.nodes.length){notify('请先加入组织网络，再导入发布配置');return}
  editor(v,'import')
 }catch{notify(networkOnly?'请使用有效的 .rcfrp 接入文件':'无法识别文件。支持 .rcfrp、.rcroute 和 .json。')}
}
function visitDialog(p,edit=false,occupied=new Set()){
 let port=p.Port||21000
 while(!edit&&port<65535&&(occupied.has(port)||data.current.Items.some(v=>v.Port===port)))port++
 modal(edit?'编辑本机访问':'启用多入口访问','<label>服务名称<input name="name" maxlength="48" required value="'+esc(p.Name)+'"></label><label>本机 '+protocol(p)+' 端口<input name="port" min="1024" max="65535" required type="number" value="'+port+'"></label>'+
  '<div class="summary">应用连接本机 127.0.0.1 的所选端口。RCFRP 会从下列入口中选择线路。请只导入可信来源提供的文件。</div><fieldset><legend>可选入口</legend>'+p.Edges.map(k=>'<p><code>'+esc(k)+'</code></p>').join('')+'</fieldset>',{Action:edit?'save':'create',Kind:'visit',Item:{ID:edit?p.ID:'',Mode:p.Mode,Edges:p.Edges}},edit?'保存修改':'启用访问')
}
for(const id of ['pair','file'])$(id).onchange=async e=>{
 try{await importFile(e.target.files[0],id==='pair')}finally{e.target.value=''}
}
document.addEventListener('dragover',e=>{if(e.dataTransfer?.types.includes('Files'))e.preventDefault()})
document.addEventListener('drop',e=>{
 if(!e.dataTransfer?.files.length)return
 e.preventDefault()
 if(!busy&&data&&!dlg.open)importFile(e.dataTransfer.files[0])
})
form.onsubmit=e=>{
 e.preventDefault()
 if(!task||['discover','copy','loading','unavailable'].includes(task.Action))return
 const paused=e.submitter===$('paused')&&!$('paused').hidden
 run(async()=>{
  if(task.Action==='settings'){await update('settings',{Mode:val('policy'),Channel:val('channel'),Source:val('source')});notify('更新设置已保存');return}
  if(task.Action==='network'){
   const restore=task.Restore
   await fetchPost('network',{Action:restore?'restore':'archive',Group:task.Group,Version:version})
   dlg.close();tab='network';await refresh()
   notify(restore?'已取回网络，原隧道保持暂停':'已归档网络，可随时取回')
   return
  }
  if(task.Action==='generate'){
   const ports=parts(val('public')).map(Number)
   if(!ports.length||ports.some(p=>!Number.isInteger(p)||(p<1024&&p!==80&&p!==443)||p>65535))throw Error('可用端口为 80、443 或 1024 至 65535')
   const res=await fetchPost('generate',{Name:val('org'),Hosts:parts(val('hosts')).join(','),Control:Number(val('control')),Public:ports[0],Ports:ports.slice(1)})
   download(await res.blob(),'RCFRP-Network.zip');dlg.close();notify('部署包已生成，请保管好私钥')
   return
  }
  if(task.Action==='join'){
   const first=!data.nodes.length
   await fetchPost('join',pairing);pairing=null;tab='work';dlg.close()
   const ready=await refresh()
   if(first&&ready&&data.nodes.length)await discover()
   else notify('已加入网络，可选择本机服务')
   return
  }
  let cmd=task
  if(task.Kind==='visit'){
   await applyChange({Action:paused?'save':task.Action,Item:{...task.Item,Name:val('name'),Port:Number(val('port'))}},version)
   return
  }
  if(['save','create'].includes(task.Action)){
   const item={...task.Item,Mode:val('mode'),Host:val('host'),Port:Number(val('port')),Allow:parts(val('allow')),Edges:new FormData(form).getAll('edges')}
   item.AutoTLS=item.Mode==='webtls'&&field('consent').checked
   if(item.Mode==='webtls')item.Mode='https'
   item.Proxy=field('proxy').disabled?'':val('proxy')
   item.Domain=isWeb(item)?val('domain'):''
   item.Name=val('name')||(item.Domain||protocol(item)+' · '+item.Port).slice(0,48)
   cmd={Action:paused?'save':task.Action,Item:item}
  }
  await applyChange(cmd,version)
 })
}
$('search').oninput=render
window.addEventListener('resize',draw)
document.addEventListener('visibilitychange',()=>{if(!document.hidden&&!busy)refresh()})
async function poll(){
 try{if(!busy)await refresh()}
 finally{setTimeout(poll,document.hidden?8000:starting.size?650:2000)}
}
poll()
