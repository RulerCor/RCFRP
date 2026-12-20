// SPDX-License-Identifier: Apache-2.0
using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using Map = System.Collections.Generic.Dictionary<string,object>;

namespace RCFRP
{
    internal partial class Shell
    {
        List<Map> services;
        HashSet<string> recent=new HashSet<string>();
        int serviceLimit=32;
        static readonly HashSet<int> RestrictedPorts=new HashSet<int>{
            21,22,23,25,53,67,68,111,123,135,137,138,139,161,389,445,636,1433,1521,1900,2049,2375,2376,
            2379,2380,3306,3389,5353,5355,5432,5900,5985,5986,6379,6443,8500,9200,9222,10250,11211,27017
        };
        static readonly HashSet<string> RestrictedNames=new HashSet<string>(
            "system lsass wininit winlogon spoolsv services svchost winrm sshd rcfrp rcfrps mysqld mongod redis-server postgres sqlservr vncserver dockerd".Split(' '),
            StringComparer.OrdinalIgnoreCase);
        static string ProcessName(Map s)
        {
            string name=s.S("Process");
            if(name.EndsWith(".exe",StringComparison.OrdinalIgnoreCase))name=name.Substring(0,name.Length-4);
            return name;
        }
        static bool Sensitive(Map s)
        {
            return RestrictedPorts.Contains(s.N("Port"))||RestrictedNames.Contains(ProcessName(s));
        }
        static string Identity(Map s){return s.S("Protocol")+Target(s)+"/"+s.S("Process");}
        static string TitleOf(Map s)
        {
            string name=ProcessName(s);
            if(name=="")name=s.S("Protocol").ToUpperInvariant();
            if(name.Length>31)name=name.Substring(0,31);
            return name+" · "+s.N("Port")+(s.S("Host")=="::1"?" · IPv6":"");
        }
        static bool SameService(Map p,Map s)
        {
            return !Visitor(p)&&!p.B("Archived")&&Target(p)==Target(s)&&Protocol(p).ToLowerInvariant()==s.S("Protocol");
        }
        Map PortOwner(Map n,Map p)
        {
            return Profiles.FirstOrDefault(x=>x.B("Enabled")&&!Visitor(x)&&x.S("ID")!=p.S("ID")&&
                Protocol(x)==Protocol(p)&&x.Values("Edges").Contains(Endpoint(n))&&
                !(Web(p)&&x.S("Mode")==p.S("Mode")&&x.S("Domain")!=p.S("Domain")));
        }
        bool ReservedNode(Map n)
        {
            return n.B("reserved")||n.S("assigned").StartsWith("java.",StringComparison.Ordinal)||
                Special!=null&&Special.Values("Edges").Contains(Endpoint(n));
        }
        bool SingleNodePlan {get{return AccountInfo.Obj("Limits").N("Tunnels")==1;}}
        bool SameNodeGroup(Map a,Map b)
        {
            return a.S("group")==b.S("group")&&a.N("port")==b.N("port")&&a.B("managed")==b.B("managed");
        }
        Map NodeHealth(Map n)
        {
            return n.B("managed")?AccountInfo.Rows("Relays").FirstOrDefault(x=>
                x.S("Address").StartsWith(n.S("edge")+":",StringComparison.Ordinal)):null;
        }
        List<Map> EligibleNodes(Map p,bool includeUsed=false)
        {
            var list=Nodes.Where(n=>!ReservedNode(n)&&(!n.B("managed")||n.S("assigned")==""||n.S("assigned")==p.S("ID"))&&
                (!p.B("AutoTLS")||n.N("port")==443)&&(includeUsed||PortOwner(n,p)==null)).ToList();
            if(p.S("ID")==""&&Account.B("Stored")&&Me.B("Approved"))
                list=list.Where(n=>n.B("managed")).ToList();
            return list;
        }
        string[] Recommended(Map p,string chosen="",bool includeUsed=false)
        {
            var list=EligibleNodes(p,includeUsed);
            int port=Web(p)?(p.S("Mode")=="https"?443:80):p.N("Port");
            var first=chosen!=""?list.FirstOrDefault(n=>Endpoint(n)==chosen):
                list.OrderBy(n=>NodeHealth(n)!=null&&(!NodeHealth(n).B("Online")||!NodeHealth(n).B("Accepting")))
                    .ThenBy(n=>n.N("port")!=port).FirstOrDefault();
            if(first==null)return new string[0];
            if(Web(p)||first.B("managed")&&SingleNodePlan||chosen!=""&&p.S("Mode")!="balanced"&&p.S("Mode")!="auto")return new[]{Endpoint(first)};
            return list.Where(n=>SameNodeGroup(first,n)).Take(64).Select(Endpoint).ToArray();
        }
        Map Draft(Map s)
        {
            string mode=s.S("Protocol");
            if(mode=="tcp")
            {
                bool game=routeMode==1||routeMode==0&&s.N("Port")==25565&&new[]{"java","javaw"}.Contains(ProcessName(s).ToLowerInvariant());
                if(game)mode="auto";
                else if(routeMode==2)mode="balanced";
            }
            var p=new Map{{"Name",mode=="auto"?"Minecraft Java · "+s.N("Port"):TitleOf(s)},{"Port",s.N("Port")},{"Mode",mode},{"Host",s.S("Host")}};
            p["Edges"]=Recommended(p,choice);
            return p;
        }
        async Task Discover()
        {
            if(Nodes.Count==0)return;
            var next=Json.Array(await core.Call("services",null)).OfType<Map>().ToList();
            var known=services==null?null:new HashSet<string>(services.Select(Identity));
            recent=new HashSet<string>(next.Where(s=>known!=null&&!known.Contains(Identity(s))).Select(Identity));
            services=next.OrderByDescending(s=>recent.Contains(Identity(s))).ThenByDescending(s=>Profiles.Any(p=>SameService(p,s)))
                .ThenBy(s=>Sensitive(s)||s.S("Process")=="").ThenBy(s=>s.N("Port")>=49152).ThenBy(s=>s.N("Port")).ToList();
            if(page=="apps")Draw(true);
            if(known!=null)Notify(recent.Count==0?"已刷新本机监听列表":"发现 "+recent.Count+" 个新服务");
        }

        FrameworkElement Services(StackPanel buttons)
        {
            if(Nodes.Count==0)return Empty("先接入中继","打开组织发来的接入文件。接入后再选择要开放的本机程序。",
                Flow(Btn("打开接入文件",Browse,"Accent","import"),NetworkSettingsButton()));
            buttons.Children.Add(Right(Btn("手动填写",NewProfile,"Button","add","manual")));
            buttons.Children.Add(RunBtn("刷新服务",Discover,"Button","refresh","rescan"));
            var list=new StackPanel();
            var count=T("",15,Text,true);
            string[] filters={"","tcp","udp"};
            var proto=Select("protocol",new[]{"全部协议","TCP","UDP"},Array.IndexOf(filters,protocolFilter));
            var endpoints=Nodes.Where(n=>!ReservedNode(n)&&n.S("assigned")=="").ToList();
            int idx=endpoints.FindIndex(n=>Endpoint(n)==choice);
            if(idx<0)choice="";
            var edge=Select("endpoint",new[]{"自动选择入口"}.Concat(endpoints.Select(n=>NodeTitle(n,endpoints)+"   "+n.S("edge"))),idx+1);
            var modeNames=new[]{"自动识别应用","Minecraft Java 单地址","客户端均衡 TCP","普通直连"};
            if(SingleNodePlan&&routeMode==2)routeMode=0;
            var team=Select("publish.mode",modeNames,routeMode);
            if(SingleNodePlan)team.Items[2]=new ComboBoxItem{Content=modeNames[2]+"（套餐未开放）",IsEnabled=false};
            team.MinWidth=202;
            team.ToolTip="Java 服务器默认端口会自动识别。其他服务可以明确选择发布方式。";
            var note=Help("");
            Action fill=null;
            fill=delegate
            {
                list.Children.Clear();
                note.Text=routeMode==1?"只发一个地址，玩家无需安装 RCFRP。请先在服务器允许转移。":
                    routeMode==2?"专用 TCP 选路需要访客安装 RCFRP。Minecraft 请选择单地址。":
                    "启用后将对外开放。默认识别 Java 的 25565 端口。限制来源请先点配置。";
                if(services==null){list.Children.Add(Card(Help("正在读取本机监听表…")));return;}
                var matches=services.Where(s=>(protocolFilter==""||s.S("Protocol")==protocolFilter)&&(routeMode!=1&&routeMode!=2||s.S("Protocol")=="tcp")&&
                    Contains(TitleOf(s)+" "+s.S("Process")+" "+Target(s)+" "+s.S("Protocol"),serviceFilter)).ToList();
                count.Text="找到 "+matches.Count+" 个服务";
                foreach(var s in matches.Take(serviceLimit))list.Children.Add(ServiceRow(s));
                if(matches.Count>serviceLimit)list.Children.Add(Btn("继续显示",()=>{serviceLimit+=32;fill();}));
                int port;
                if(matches.Count==0&&Int32.TryParse(serviceFilter,out port)&&port>=1&&port<=65535&&port!=17890)
                {
                    var entry=new Map{{"Protocol",routeMode==1||protocolFilter==""?"tcp":protocolFilter},{"Port",port}};
                    list.Children.Add(Card(V(T("端口 "+port+" 尚未监听",19,Ink,true),
                        Below(Help("可以预先填好配置，保留为暂停。等应用启动后再打开开关。")),
                        Below(Btn("预填端口 "+port,()=>Editor(Draft(entry),null,false,true),"Accent","add","prefill")))));
                }
                else if(matches.Count==0)list.Children.Add(Card(Help("没有找到匹配的服务。启动应用后点刷新，也可以直接搜索端口号。")));
            };
            proto.SelectionChanged+=delegate{
                protocolFilter=filters[proto.SelectedIndex];
                if(protocolFilter=="udp"&&(routeMode==1||routeMode==2))team.SelectedIndex=0;
                serviceLimit=32;fill();
            };
            edge.SelectionChanged+=delegate{choice=edge.SelectedIndex<=0?"":Endpoint(endpoints[edge.SelectedIndex-1]);fill();};
            team.SelectionChanged+=delegate{
                routeMode=team.SelectedIndex;
                if((routeMode==1||routeMode==2)&&protocolFilter=="udp")proto.SelectedIndex=1;
                serviceLimit=32;fill();
            };
            var input=Search("搜索进程或端口",serviceFilter,v=>{serviceFilter=v;serviceLimit=32;fill();});
            var searchLine=Columns("* 142",Right(WithHint(input,"搜索进程或端口")),proto);
            fill();
            var controls=Card(V(Columns("* *",Right(Field("发布方式",team),16),Field("公网入口",edge)),
                Below(Columns("a *",Right(Glyph("info",Text,18),10),note),14)),18);
            var summary=Gap(Columns("* a",count,T("仅列出本机回环或通配监听",15,Text)),1,17,1,11);
            return V(controls,Below(searchLine,20),summary,Box(list,White,6,null,9));
        }

        FrameworkElement ServiceRow(Map s)
        {
            var p=Draft(s);
            var same=Profiles.Where(q=>SameService(q,s)).OrderByDescending(q=>q.B("Enabled")).ToList();
            var existing=same.FirstOrDefault();
            bool protect=Sensitive(s)||s.S("Process")=="";
            bool enough=p.Values("Edges").Length>=(p.S("Mode")=="balanced"?2:1);
            var main=T(s.S("Process")==""?"未知进程":s.S("Process"),16,Ink,true);
            main.ToolTip=main.Text;
            var port=Mono(Target(s),16);
            var fresh=recent.Contains(Identity(s));
            var body=V(Columns("a * a",Right(Badge(s.S("Protocol").ToUpperInvariant())),main,fresh?Badge("新增",Green,Mint):null),Below(port,7));
            string detail;
            Button go=null;
            if(existing!=null)
            {
                detail=(existing.B("Enabled")?"已启用  ":"已保存  ")+existing.S("Name")+"    "+Mode(existing)+"\n允许来源    "+Allow(existing);
                if(existing.B("Enabled")||protect||same.Count>1)
                    go=Btn("查看隧道",()=>{selected=existing.S("ID");filter="";Navigate("tunnels");},"Ink");
                else go=RunBtn("按原配置启用",async ()=>{await SaveChange("start",new Map{{"ID",existing.S("ID")}},s);},"Accent",null,"resume."+Identity(s));
            }
            else if(protect)detail="管理、数据或未知服务，请先设置来源限制";
            else if(!enough)detail=p.S("Mode")=="balanced"?"需要两个空闲的同组 TCP 入口":"当前没有空闲入口，可先保存为暂停";
            else
            {
                string[] keys=p.Values("Edges");
                detail=p.S("Mode")=="auto"?"Java 单地址，使用 "+keys.Length+" 个入口，玩家免安装":
                    (p.S("Mode")=="balanced"?"客户端均衡   ":"公网   ")+keys[0]+(keys.Length>1?"  等 "+keys.Length+" 个入口":"");
                go=RunBtn(p.S("Mode")=="auto"?"启用单地址":"一键启用",async ()=>{await SaveChange("create",p,s);},"Accent","bolt","fast."+Identity(s));
            }
            var hint=Help(detail,protect?Orange:Text);
            hint.ToolTip=detail;
            var edit=Btn(existing!=null?"另建隧道":"配置",()=>Editor(p,s),"Button",null,"configure."+Identity(s));
            var acts=H(go==null?edit:Right(edit,8),go);
            var view=narrow?Columns("* a",Right(V(body,Below(hint,9)),8),acts):
                Columns("10* 12* a",Right(body,16),Right(hint,15),acts);
            return TableRow(view,13);
        }
    }
}
