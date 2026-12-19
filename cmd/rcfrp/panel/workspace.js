// SPDX-License-Identifier: Apache-2.0
const liveState=p=>{
 if(!p.Enabled)return '已暂停'
 if(visitor(p))return data.access[p.ID]?.Bound?'本机已就绪':'端口不可用'
 const list=active(p)
 if(!list.length){
  const phase=p.Mode==='udp'?'udpPhase':'phase'
  return data.nodes.some(n=>p.Edges.includes(key(n))&&n[phase]==='error')?'注册失败':'连接中'
 }
 if(loopback(p)&&local(p)===false)return '等待服务'
 return list.length===p.Edges.length?'已连接':'部分连接'
}
function overview(){
 const groups=new Map()
 for(const n of data.nodes){
  if(!n.group.startsWith('org-'))continue
  if(!groups.has(n.group))groups.set(n.group,{org:n.org,keys:[]})
  groups.get(n.group).keys.push(key(n))
 }
 const managed=[...groups].map(([group,g])=>'<article class="spread log"><div><strong>'+esc(g.org)+'</strong><p>'+g.keys.length+' 个入口 · '+esc(g.keys[0])+'</p></div>'+btn('retire-'+group,'归档网络')+'</article>').join('')
 const retired=(data.archives||[]).map(v=>'<article class="spread log"><div><strong>'+esc(v.Name)+'</strong><p>已归档 · '+v.Nodes+' 个中继</p></div>'+btn('recover-'+v.Group,'取回网络')+'</article>').join('')
 put('organizations',managed||retired?'<h2 class="note">网络管理</h2>'+managed+retired:'')
 const buttons=btn('pair','加入网络','primary')+btn('import','导入访问文件')+btn('generate','生成部署包')
 if(!data.nodes.length){
  put('network','<div class="welcome"><div><h2>'+(retired?'取回网络或加入新组织':'加入你的第一个网络')+'</h2><p>'+(retired?'从下方「网络管理」取回已归档的网络，或选择管理员提供的新接入文件。':'选择管理员发来的 .rcfrp 文件。加入后，从本机应用中选一个服务，就能启用隧道。')+'</p><div class="line">'+buttons+'</div><p class="secondary">只访问他人服务？导入 .rcroute 文件即可。自建网络可先生成部署包。</p></div><div class="art">'+icon+'</div></div>')
  return
 }
 const used=data.nodes.filter(n=>n.ready||n.udpReady).length
 const view=(n,proto)=>{
  const m=proto==='UDP',on=m?n.udpReady:n.ready
  let owners=data.current.Items.filter(p=>p.Enabled&&!visitor(p)&&protocol(p)===proto&&p.Edges.includes(key(n)))
  let state=!owners.length?'空闲':on?'已注册':(m?n.udpPhase:n.phase)==='error'?'注册失败':'连接中'
  return '<span class="'+(on?'ok':owners.length?'warn':'')+'">'+proto+'　'+state+(owners.length?' · '+esc(owners.map(v=>v.Name).join('、')):'')+'</span>'
 }
 put('network','<div class="spread log"><h2>'+used+' / '+data.nodes.length+' 个入口使用中</h2><div class="line">'+buttons+'</div></div>'+data.nodes.map((n,i)=>'<article class="spread log"><div><strong>'+esc(n.org||'本地配置')+'　入口 '+(i+1)+'</strong><p><code>'+esc(key(n))+'</code></p></div><div class="states">'+view(n,'TCP')+view(n,'UDP')+'</div></article>').join('')+'<p class="note">启用隧道后才向中继申请监听。TCP 和 UDP 可共用端口号，同类网站可按不同域名共用入口。</p><h2 class="note">运行记录</h2><p>仅保留本次运行最近 64 条记录，按入口汇总连接异常。</p>'+
 (data.events?.length?[...data.events].reverse().map(ev=>'<div class="log"><div class="spread"><code>'+esc(ev.Endpoint)+'</code><time>'+new Date(ev.At).toLocaleTimeString()+'</time></div><p class="'+(ev.Level==='warn'?'warn':ev.Level==='ok'?'ok':'')+'">'+esc(ev.Message)+'</p></div>').join(''):'<p class="log">等待隧道活动</p>'))
}

function render(){
 if(!data)return
 const history=tab==='history',arch=tab==='archive',updates=tab==='updates'
 document.querySelectorAll('[data-tab]').forEach(b=>{
  const on=b.dataset.tab===tab
  b.classList.toggle('on',on);b.setAttribute('aria-pressed',on)
  if(on)document.querySelector('h1').textContent=updates?'软件更新':b.textContent
  if(b.dataset.tab==='updates')b.classList.toggle('attention',['available','ready','waiting','failed'].includes(data.update?.Phase))
 })
 const netTab=tab==='network'||(tab==='work'&&!data.nodes.length&&!data.current.Items.some(v=>visitor(v)&&!v.Archived))
 $('ver').textContent='v'+data.version
 $('workspace').hidden=history||netTab||updates
 $('history').hidden=!history;$('updates').hidden=!updates
 $('actions').hidden=tab!=='work'||netTab
 for(const a of ['new','discover'])document.querySelector('#actions [data-act='+a+']').hidden=!data.nodes.length
 $('network').hidden=!netTab
 $('organizations').hidden=!netTab
 if(updates){renderUpdate();return}
 if(netTab){overview();return}
 if(history){
  put('history',[data.current,...data.history].map((v,i)=>'<article class="spread log"><div><strong>V'+v.Version+'　'+esc(v.Reason)+'</strong><p>'+new Date(v.At).toLocaleString()+'</p></div>'+(i?btn('restore-'+v.Version,'预览并恢复'):'<b class="ok">当前版本</b>')+'</article>').join('')+'<p class="note">保留最近 50 个历史版本。恢复会创建新版本。</p>')
  return
 }
 const query=$('search').value.trim().toLowerCase()
 const items=data.current.Items.filter(p=>p.Archived===arch&&[p.Name,p.Mode,target(p),p.Domain,...p.Edges].join(' ').toLowerCase().includes(query))
 if(!items.some(p=>p.ID===id))id=items[0]?.ID||''
 put('list',items.map(p=>{
  const on=p.Enabled,label=on?'暂停':'启用'
  return '<div class="item '+(p.ID===id?'selected':'')+'"><button class="select" data-id="'+esc(p.ID)+'" aria-pressed="'+(p.ID===id)+'"><strong>'+esc(p.Name)+'</strong><span class="mono">'+(visitor(p)?'访问 '+protocol(p):isWeb(p)?p.Mode.toUpperCase():protocol(p))+' / '+p.Port+'</span><span class="state">'+(arch?'已归档':liveState(p))+'</span></button>'+
   (arch?'':'<button class="toggle" data-toggle="'+esc(p.ID)+'" role="switch" aria-checked="'+on+'" aria-label="'+label+' '+esc(p.Name)+'" title="'+label+' '+esc(target(p))+' · '+esc(visitor(p)?'仅本机':allowed(p))+'"><span></span></button>')+'</div>'
 }).join(''))
 const list=$('list'),selected=list.querySelector('.selected')
 if(selected&&list.dataset.shown!==id){
  list.dataset.shown=id
  const offset=selected.getBoundingClientRect().top-list.getBoundingClientRect().top
  if(offset<0)list.scrollTop+=offset
  else if(offset+selected.offsetHeight>list.clientHeight)list.scrollTop+=offset+selected.offsetHeight-list.clientHeight
 }
 const p=current()
 if(!p){
  put('detail','<div class="empty"><h2>'+(query?'未找到匹配的隧道':arch?'还没有归档':'选择要分享的服务')+'</h2>'+(query?btn('clear','清空搜索'):arch?'归档后的隧道可以随时取回。':'<p>直接选择本机正在运行的应用，或手动指定局域网地址。</p><div class="line">'+btn('discover','选择本机应用','primary')+btn('new','手动新建')+'</div>')+'</div>')
  return
 }
 if(visitor(p)){renderVisit(p,arch);return}
 if($('detail').dataset.identity!==p.ID+'-'+data.current.Version||!$('routes')){
  $('detail').dataset.identity=p.ID+'-'+data.current.Version
  put('detail','<article class="work"><div class="spread head"><div><h2>'+esc(p.Name)+'</h2><p>'+describe(p)+' · '+esc(allowed(p))+(p.Proxy?' · PROXY '+esc(p.Proxy):'')+'</p></div><div class="line">'+(arch?btn('unarchive','取回隧道','primary'):btn('edit','编辑')+'<span id="quickCopy" hidden></span>'+btn(p.Enabled?'stop':'start',p.Enabled?'暂停隧道':'启用隧道',p.Enabled?'':'primary'))+'</div></div>'+
   '<div class="stage" id="stage"><svg id="wires" aria-hidden="true"></svg><div class="host" id="host">'+icon+'<b id="local"></b><code>'+esc(target(p))+'</code></div><div id="routes"></div></div>'+
   '<div class="stats" id="stats"></div><div id="endpoints"></div><div class="spread foot">'+'<div class="line">'+btn('export','导出配置')+(!arch&&['tcp','udp','direct'].includes(p.Mode)?btn('share','生成访问文件'):'')+'</div>'+(arch?'':btn('archive','移入归档'))+'</div></article><p class="note" id="hint"></p>')
 }
 const lan=!loopback(p),listening=lan?undefined:local(p)
 $('local').textContent=lan?'局域网目标':listening===undefined?'本机状态未知':listening?'本机已监听':'等待本机服务'
 $('local').className=listening?'ok':listening===false?'warn':''
 if(!arch){
  const n=active(p)[0],copy=$('quickCopy')
  copy.hidden=!n
  put('quickCopy',n?'<button class="primary" data-act="copy-'+(data.nodes.indexOf(n)+1)+'" title="'+esc(addr(n,p))+'">复制地址</button>':'')
 }
 let online=0,count=0,rate=0,entries='',failed=false
 const shared=new Set()
 put('routes',p.Edges.map(k=>{
  const n=data.nodes.find(n=>key(n)===k),ok=ready(n,p)&&p.Enabled,index=data.nodes.indexOf(n)+1
  const phase=p.Mode==='udp'?n?.udpPhase:n?.phase
  const state=!n?'入口缺失':!p.Enabled?'已暂停':ok?'已注册':phase==='error'?'注册失败':'连接中'
  if(!n||phase==='error')failed=true
  if(ok)online++
  if(p.Enabled&&n){count+=sessions(n,p);rate+=speed(n,p)}
  if(n&&!shared.has(addr(n,p))){
   const label=isWeb(p)?'访问地址':'入口 '+index
   entries+='<div class="spread entry"><div><span>'+label+'</span><code>'+esc(addr(n,p))+'</code></div>'+'<div class="line">'+(!isWeb(p)?btn('domain-'+index,'复制域名'):'')+btn('copy-'+index,'复制地址')+'</div></div>'
   shared.add(addr(n,p))
  }
  return '<div class="route '+(ok?'ready'+(sessions(n,p)>0?' active':''):'')+'"><div class="spread"><b>'+(n?'入口 '+index:'不可用')+'</b><span class="flag '+(ok?'ok':p.Enabled?'warn':'')+'"><i class="dot"></i>'+state+'</span></div><span class="mono">'+esc(k)+'</span>'+(ok?'<span>'+sessions(n,p)+' 会话 · '+speed(n,p).toFixed(2)+' Mbps</span>':'')+'</div>'
 }).join(''))
 put('endpoints',entries+(!arch&&['tcp','udp','direct'].includes(p.Mode)&&p.Edges.length>1?'<p class="summary">将访问文件发给使用 RCFRP 的访客，新连接会自动选择线路。直接复制地址则固定使用对应入口。</p>':''))
 put('stats',['入口在线','入口会话','发送速率'].map((label,i)=>'<div><b>'+label+'</b><strong>'+[online+' / '+p.Edges.length,count,rate.toFixed(2)][i]+'</strong>'+(i===2?'Mbps':'')+'</div>').join(''))
 const web=p.AutoTLS?' '+(data.certificates?.[p.Domain]||''):isWeb(p)?' 请确保域名已解析到所选中继'+(p.Mode==='https'?'，后端已配置对应的 HTTPS 证书。':'。'):''
 $('hint').textContent=arch?'取回后默认为暂停状态。':!p.Enabled?'已暂停。启用后，每个所选入口都将转发到 '+target(p)+'。':failed?'部分入口不可用。检查中继是否已授权该端口，以及端口是否被占用。':!online?'正在注册。长时间未连接时，请检查中继、控制端口和接入证书。':listening===false?'入口已注册，本机没有检测到 '+target(p)+' 的监听。请先启动目标应用。':'会话和速率按入口与传输协议统计。公网连通性还取决于防火墙。'+(web||' 免费域名由 sslip.io 提供，依赖第三方 DNS。')
 draw()
}

function renderUpdate(){
 const u=data.update
 if(!u){put('updates','<p class="log">当前客户端没有启用更新模块。</p>');return}
 const label={idle:'待检查',checking:'正在检查',current:'已是最新版本',available:'发现新版本',downloading:'正在下载',ready:'更新已就绪',waiting:'等待空闲安装',installing:'正在重启客户端',failed:'更新未完成',skipped:'已跳过此版本'}
 const p=u.Policy,policy={auto:'空闲自动安装',notify:'仅提醒',fixed:'固定当前版本'}[p.Mode]
 const pending=['ready','waiting','available','skipped'].includes(u.Phase)
 let buttons=''
 if(!['checking','downloading','installing'].includes(u.Phase))buttons+=btn('update-check',u.Phase==='failed'?'重新检查':'检查更新')
 if(['checking','downloading'].includes(u.Phase))buttons+=btn('update-cancel','取消')
 if(pending){
  if(u.Phase!=='skipped')buttons+=btn('update-skip','跳过此版')
  if(u.Phase==='waiting')buttons+=btn('update-later','延后 24 小时')
  buttons+=btn('update-install',u.Phase==='waiting'?'现在安装':'空闲时安装','primary')
 }
 put('updates','<article class="work"><div class="spread head"><div><h2>RCFRP　v'+esc(data.version)+'</h2><p>'+policy+' · '+(p.Channel==='stable'?'稳定版':'含预览版')+' · '+(p.Source?'组织镜像':'GitHub Releases')+'</p></div>'+btn('update-options','更新设置')+'</div><div class="log updateMain"><h2>'+esc(label[u.Phase]||u.Phase)+'</h2>'+
  (u.Latest?'<p>签名已验证　v'+esc(u.Latest)+'</p>':'')+
  (u.Phase==='downloading'?'<progress aria-label="安装包下载进度" value="'+u.Progress+'" max="100"></progress><div class="download">'+u.Progress+'%　'+(u.Received/1048576).toFixed(1)+' / '+(u.Size/1048576).toFixed(1)+' MiB</div><p>短暂断流会自动重试。下载和校验期间，隧道保持运行。</p>':'')+
  (u.Error?'<p class="warn">'+esc(u.Error)+'</p>':'')+
  (u.Phase==='waiting'?'<p>等待会话结束并连续空闲 60 秒。现在安装也会保留活动会话。</p>':'')+
  (u.Checked?'<p>上次检查　'+new Date(u.Checked).toLocaleString()+'</p>':'')+
  (p.DeferUntil>Date.now()?'<p>已延后至 '+new Date(p.DeferUntil).toLocaleString()+'</p>':'')+
  (u.Notes?'<div class="notes">'+esc(u.Notes)+'</div>':'')+'</div><div class="foot line">'+buttons+'</div></article>'+
  (u.LastResult?'<p class="log">'+esc(u.LastResult)+'</p>':'')+
  '<p class="note">使用内置公钥验证版本清单和安装包。更新保留工作区、网络和历史配置，安装失败时尝试恢复上一个程序。</p>')
}

function renderVisit(p,arch){
 const live=data.access[p.ID],bound=live?.Bound
 const identity=p.ID+'-'+data.current.Version
 if($('detail').dataset.identity!==identity||!$('routes')){
  $('detail').dataset.identity=identity
  put('detail','<article class="work"><div class="spread head"><div><h2>'+esc(p.Name)+'</h2><p>'+describe(p)+' · 仅本机</p></div><div class="line">'+
   (arch?btn('unarchive','取回隧道','primary'):btn('edit','编辑')+btn(p.Enabled?'stop':'start',p.Enabled?'暂停访问':'启用访问','primary'))+'</div></div>'+
   '<div class="stage" id="stage"><svg id="wires" aria-hidden="true"></svg><div class="host" id="host">'+icon+'<b id="local"></b><code>'+target(p)+'</code></div><div id="routes"></div></div>'+
   '<div class="stats" id="stats"></div><div class="spread entry"><div><span>在本机应用中连接</span><code>'+target(p)+'</code></div>'+btn('copy-0','复制地址')+'</div>'+
   '<div class="spread foot">'+btn('share','导出访问文件')+(arch?'':btn('archive','移入归档'))+'</div></article><p class="note" id="hint"></p>')
 }
 $('local').textContent=liveState(p)
 $('local').className=bound?'ok':p.Enabled?'warn':''
 let count=0,rate=0
 put('routes',p.Edges.map((address,i)=>{
  const row=live?.Paths[i]
  const ok=row?.Phase==='ready'
  const state=!p.Enabled?'已暂停':!bound?'未启动':ok?(row.RTT?'已连接过 · '+row.RTT+' ms':'收到回包'):row?.Phase==='error'?'暂时降权':'待连接'
  count+=row?.Sessions||0;rate+=row?.Mbps||0
  return '<div class="route '+(ok?'ready'+(row?.Sessions?' active':''):'')+'"><div class="spread"><b>线路 '+(i+1)+'</b><span class="'+(ok?'ok':row?.Phase==='error'?'warn':'')+'">'+state+'</span></div><span class="mono">'+esc(address)+'</span><span>'+(row?.Sessions||0)+' 会话 · '+(row?.Mbps||0).toFixed(2)+' Mbps</span></div>'
 }).join(''))
 put('stats',['可选线路','当前会话','接收速率'].map((label,i)=>'<div><b>'+label+'</b><strong>'+[p.Edges.length,count,rate.toFixed(2)][i]+'</strong>'+(i===2?'Mbps':'')+'</div>').join(''))
 $('hint').textContent=!p.Enabled?'暂停后不再接受新的本机连接。':!bound?'本机端口无法监听，请编辑并更换未占用的端口。':p.Mode==='access-udp'?'同一来源的 UDP 数据使用同一条线路，空闲 60 秒后重新选路。':'按连接数、速率和建立连接的耗时选择入口。建连失败时尝试其他入口，已建立的连接保持原线路。'
 draw()
}
