const $=id=>document.getElementById(id), esc=s=>String(s).replace(/[&<>"']/g,c=>'&#'+c.charCodeAt(0)+';')
const modes={tcp:'通用 TCP',udp:'通用 UDP',http:'HTTP 网站',https:'HTTPS 透传',webtls:'自动 HTTPS',auto:'Minecraft Java 自动分流',direct:'Minecraft Java 直通'}
const icon='<svg viewBox="0 0 180 148" aria-hidden="true"><defs><g id="unit"><path fill="#20252a" d="M14 36 86 6l80 29v26L93 94 14 65Z"/><path fill="#485055" d="M14 36 94 65v29L14 65Z"/><path fill="#a1aaa9" d="m14 36 72-30 80 29-72 30Z"/><path fill="#636e70" d="m27 36 59-24 65 23-57 24Z"/><path fill="#ffda24" d="m22 45 34 12v10L22 55Z"/><path stroke="#dbe2dd" stroke-width="2" d="M62 59v10m5-8v10m5-8v10m5-8v10m5-8v10"/><path fill="#090f14" d="m101 70 57-25v12l-57 25Z"/><path fill="#ffdc29" d="m106 71 12-5v5l-12 5Z"/></g></defs><path fill="#0002" d="m1 108 79-34 98 34-81 36Z"/><use href="#unit" y="43"/><use href="#unit" y="9"/><path fill="#ffc916" d="m44 43 58-26 19 7-58 26Z"/><path stroke="#21252a" stroke-width="3" d="m59 38 14 5m-6-9 14 5m-6-9 14 5m-5-8 14 5"/></svg>'
let pairing,data,tab='work',id='',version=0,task,toastTimer,busy=false,last=0
const key=n=>n.edge+':'+n.port
const isWeb=p=>['http','https'].includes(p.Mode)
const visitor=p=>p.Mode==='access-tcp'||p.Mode==='access-udp'
const describe=p=>visitor(p)?'多入口访问 · '+protocol(p):modes[p.AutoTLS?'webtls':p.Mode]
const protocol=p=>p.Mode.endsWith('udp')?'UDP':'TCP'
const hostLabel=h=>h==='::1'?'[::1]':h||'127.0.0.1'
const target=p=>hostLabel(p.Host)+':'+p.Port
const loopback=p=>!p.Host||p.Host==='127.0.0.1'||p.Host==='::1'
const addr=(n,p)=>isWeb(p)?p.Mode+'://'+p.Domain+((p.Mode==='http'&&n.port===80)||(p.Mode==='https'&&n.port===443)?'':':'+n.port):((p.Mode==='auto'||p.Mode==='direct')&&n.port===25565?n.edge:key(n))
const ready=(n,p)=>!!n&&(p.Mode==='udp'?n.udpReady:n.ready)
const sessions=(n,p)=>p.Mode==='udp'?n.udpSessions:n.sessions
const speed=(n,p)=>p.Mode==='udp'?n.udpMbps:n.Mbps
const active=p=>p.Enabled?p.Edges.map(k=>data.nodes.find(n=>key(n)===k)).filter(n=>ready(n,p)):[]
const allowed=p=>p.Allow?.length?'仅限 '+p.Allow.join('、'):'所有来源'
const local=p=>data[(p.Mode==='udp'?'udpPorts':'ports')+(p.Host==='::1'?'6':'')]?.[p.Port]
const current=()=>data.current.Items.find(p=>p.ID===id)
const btn=(a,t,c='')=>'<button type="button" class="'+c+'" data-act="'+esc(a)+'">'+t+'</button>'
function notify(t){$('notice').textContent=t;$('notice').hidden=false;clearTimeout(toastTimer);toastTimer=setTimeout(()=>$('notice').hidden=true,3600)}
function put(id,html){
 const e=$(id);if(e._last===html)return
 const f=e.contains(document.activeElement)?document.activeElement:null
 const old=f&&['id','act','toggle'].find(k=>f.dataset[k])
 e.innerHTML=html;e._last=html
 if(old)[...e.querySelectorAll('button')].find(b=>b.dataset[old]===f.dataset[old])?.focus({preventScroll:true})
}
function draw(){
 const stage=$('stage');if(!stage||!stage.offsetWidth)return
 const box=stage.getBoundingClientRect(),host=$('host').getBoundingClientRect(),x=host.right-box.left-32,y=host.top-box.top+host.height/2
 put('wires',[...document.querySelectorAll('.route')].map(e=>{let b=e.getBoundingClientRect(),end=b.left-box.left,dy=b.top-box.top+b.height/2-y,turn=Math.min(Math.abs(dy),(end-x)*.55)
 const d='M'+x+' '+y+' H'+(x+16)+' l'+turn+' '+(Math.sign(dy)*turn)+' L'+(end-20)+' '+(y+dy)+' H'+end
 const ok=e.classList.contains('ready')
 return '<path d="'+d+'" fill="none" stroke="'+(ok?'#00664d':'#313a3e')+'" stroke-width="3" '+(ok?'':'stroke-dasharray="7 6"')+'/>'+(ok&&e.classList.contains('active')?'<path d="'+d+'" class="flow"/>':'')}).join(''))
}
