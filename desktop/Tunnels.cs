// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Media.Animation;
using System.Windows.Shapes;
using System.Windows.Threading;
using Map = System.Collections.Generic.Dictionary<string,object>;

namespace RCFRP
{
    internal partial class Shell
    {
        static readonly string[] Modes={"tcp","balanced","udp","http","https","webtls","auto","direct"};
        static readonly string[] ModeNames={"通用 TCP","客户端均衡 TCP","通用 UDP","HTTP 网站","HTTPS 透传","自动 HTTPS","Minecraft Java 单地址","Minecraft Java 直通"};
        static string Endpoint(Map n){return n.S("edge")+":"+n.S("port");}
        static bool Visitor(Map p){return p.S("Mode").StartsWith("access-",StringComparison.Ordinal);}
        static bool Web(Map p){return p.S("Mode")=="http"||p.S("Mode")=="https";}
        static bool UDP(Map p){return p.S("Mode").EndsWith("udp",StringComparison.Ordinal);}
        static string Protocol(Map p){return UDP(p)?"UDP":"TCP";}
        static string Mode(Map p)
        {
            if(Visitor(p))return p.S("Mode")=="access-balanced"?"客户端均衡访问":"访问 "+Protocol(p);
            int i=Array.IndexOf(Modes,p.B("AutoTLS")?"webtls":p.S("Mode"));
            return i<0?"未知协议":ModeNames[i];
        }
        static string Target(Map p)
        {
            string host=p.S("Host");
            return (host=="::1"?"[::1]":host==""?"127.0.0.1":host)+":"+p.S("Port");
        }
        static string Public(Map n,Map p)
        {
            if(Web(p))
            {
                bool standard=n.N("port")==(p.S("Mode")=="https"?443:80);
                return p.S("Mode")+"://"+p.S("Domain")+(standard?"":":"+n.S("port"));
            }
            if((p.S("Mode")=="auto"||p.S("Mode")=="direct")&&n.N("port")==25565)return n.S("edge");
            return Endpoint(n);
        }
        static bool Ready(Map n,Map p){return n.B(UDP(p)?"udpReady":"ready");}
        Map Node(string key){return Nodes.FirstOrDefault(n=>Endpoint(n)==key);}
        bool? Local(Map p)
        {
            string host=p.S("Host");
            if(Visitor(p)||host!=""&&host!="::1"&&host!="127.0.0.1")return null;
            var ports=data.Obj((UDP(p)?"udpPorts":"ports")+(host=="::1"?"6":""));
            if(ports==null||ports.Value(p.S("Port"))==null)return null;
            return ports.B(p.S("Port"));
        }
        Map Access(Map p){return data.Obj("access").Obj(p.S("ID"));}
        bool Bound(Map p){return Access(p).B("Bound");}
        bool HasIdentity(Map p){return p.S("Mode")!="balanced"||data.Obj("routeCertificates").S(p.S("ID"))!="";}
        static string Allow(Map p)
        {
            var rules=p.Values("Allow");
            return rules.Length==0?"所有来源":String.Join("、",rules);
        }
        List<Map> Active(Map p)
        {
            return p.B("Enabled")?p.Values("Edges").Select(Node).Where(n=>Ready(n,p)).ToList():new List<Map>();
        }
        struct ServiceRates { public double Sent, Received; }
        ServiceRates Throughput()
        {
            return new ServiceRates {
                Sent=Nodes.Sum(n=>n.D("Mbps")+n.D("udpMbps")),
                Received=Nodes.Sum(n=>n.D("receiveMbps")+n.D("udpReceiveMbps"))
            };
        }
        static string ServiceTraffic(Map n,bool udp)
        {
            return "↑ "+Rate(n.D(udp?"udpMbps":"Mbps"))+"   ↓ "+Rate(n.D(udp?"udpReceiveMbps":"receiveMbps"))+" Mbps";
        }
        int Sessions()
        {
            return Nodes.Count!=0?Nodes.Sum(n=>n.N("sessions")+n.N("udpSessions")):
                Profiles.Where(Visitor).Sum(p=>Access(p).Rows("Paths").Sum(n=>n.N("Sessions")));
        }
        static string Rate(double speed)
        {
            if(speed>0&&speed<.01)return "<0.01";
            return speed.ToString(speed>0&&speed<1?"0.00":"0.#");
        }
        string StateText(Map p,out Brush tone)
        {
            tone=Text;
            if(!p.B("Enabled"))return "已暂停";
            if(Visitor(p))
            {
                if(!Bound(p)){tone=Red;return "端口占用";}
                if(Access(p).Rows("Paths").Any(n=>n.N("Sessions")>0)){tone=Green;return "访问中";}
                tone=Green;return "本机就绪";
            }
            if(!HasIdentity(p)){tone=Red;return "证书异常";}
            var count=Active(p).Count;
            int total=p.Values("Edges").Length;
            if(count==0)
            {
                if(p.Values("Edges").Any(k=>Node(k)==null)){tone=Red;return "缺少入口";}
                if(p.Values("Edges").Any(k=>Node(k).S(UDP(p)?"udpPhase":"phase")=="error")){tone=Red;return "注册失败";}
                tone=Orange;return "注册中";
            }
            if(Local(p)==false){tone=Orange;return "等本机启动";}
            tone=count<total?Orange:Green;
            return count<total?count+" / "+total+" 已注册":"已注册";
        }
        static bool Contains(string value,string search)
        {
            return (value??"").IndexOf(search??"",StringComparison.OrdinalIgnoreCase)>=0;
        }
        static bool Matches(Map p,string term)
        {
            return Contains(p.S("Name")+" "+Mode(p)+" "+Target(p)+" "+p.S("Domain")+" "+String.Join(" ",p.Values("Edges")),term);
        }

        TextBox Search(string hint,string value,Action<string> changed)
        {
            var input=Input(value,"search",96);
            input.ToolTip=hint+"    Ctrl + F";
            input.Padding=new Thickness(36,5,12,5);
            AutomationProperties.SetName(input,hint);
            input.TextChanged+=delegate {changed(input.Text.Trim());};
            search=input;
            return input;
        }
        static FrameworkElement WithHint(TextBox box,string hint)
        {
            var grid=new Grid();
            grid.Children.Add(box);
            var glass=Gap(Glyph("search",Text,18),11);
            glass.HorizontalAlignment=HorizontalAlignment.Left;
            glass.IsHitTestVisible=false;
            grid.Children.Add(glass);
            var ghost=Gap(T(hint,15,Text),37,0,8,0);
            ghost.IsHitTestVisible=false;
            ghost.Visibility=box.Text==""?Visibility.Visible:Visibility.Collapsed;
            box.TextChanged+=delegate{ghost.Visibility=box.Text==""?Visibility.Visible:Visibility.Collapsed;};
            grid.Children.Add(ghost);
            return grid;
        }

        FrameworkElement Empty(string title,string message,FrameworkElement choices)
        {
            var copy=Help(message,ColorOf("#E1E8F0"));
            copy.MaxWidth=435;
            copy.HorizontalAlignment=HorizontalAlignment.Left;
            var body=V(T(title,compact?28:35,White,true,true),Below(copy,16),Below(choices,25));
            body.VerticalAlignment=VerticalAlignment.Center;
            var art=new RelayArt();
            if(!introduced&&Motion)
            {
                introduced=true;
                // Clip before the first render, including the frame before Loaded.
                var reveal=new ScaleTransform(0,1);
                var mask=new RectangleGeometry{Transform=reveal};
                art.Clip=mask;
                art.Loaded+=delegate{
                    if(!art.IsVisible){art.Clip=null;return;}
                    mask.Rect=new Rect(0,0,art.ActualWidth,art.ActualHeight);
                    var sweep=new DoubleAnimation(0,1,TimeSpan.FromMilliseconds(410)){
                        EasingFunction=new CubicEase{EasingMode=EasingMode.EaseOut}};
                    sweep.Completed+=delegate{art.Clip=null;};
                    reveal.BeginAnimation(ScaleTransform.ScaleXProperty,sweep);
                };
            }
            var grid=Columns("11* 10*",Gap(body,compact?24:42,26,0,26),art);
            grid.MinHeight=shortWindow?215:compact?276:318;
            return Box(grid,Coal,0,null,14);
        }
        FrameworkElement Entry(string icon,string title,string hint,Button action)
        {
            var symbol=Box(Glyph(icon,Ink,24),Cool,12,null,10);
            symbol.VerticalAlignment=VerticalAlignment.Center;
            return TableRow(Columns("a * a",Right(symbol,18),Right(V(T(title,18,Ink,true),
                Below(Help(hint),5)),16),action),shortWindow?12:20);
        }
        FrameworkElement Tunnels(StackPanel buttons)
        {
            var saved=Profiles.Where(p=>!p.B("Archived")).ToList();
            if(Nodes.Count==0)buttons.Children.Add(NetworkSettingsButton());
            else if(saved.Count>0)
            {
                buttons.Children.Add(Right(NetworkSettingsButton(),10));
                buttons.Children.Add(PublishButton(Special==null?"Accent":"Button"));
            }
            if(saved.Count==0)
            {
                if(Nodes.Count==0)
                {
                    if(Account.B("Stored"))return Empty("查看组织分配的入口","账号尚未获得可用入口。查看加入申请、其他设备占用或本机登录状态。",
                        Flow(Btn("账号与用量",()=>Navigate("account"),"Accent","account","welcome.account")));
                    bool archived=Profiles.Any(p=>p.B("Archived"))||data.Rows("archives").Count>0;
                    string home=OrganizationLabel(Account.S("Name"));
                    var login=home==""&&!UnifiedLogin?Btn("登录 GitHub",()=>Navigate("account"),"Accent","arrow","welcome.github"):
                        RunBtn(HasGitHub?"接入组织":"登录 GitHub",()=>StartLogin(null,!HasGitHub),"Accent","arrow","welcome.github");
                    var start=Empty(HasGitHub?"已登录 @"+GitHub.S("Login"):archived?"重新接入网络":"接入你的第一个网络",
                        UnifiedLogin?(HasGitHub?"接入组织时会自动识别你已保存的 GitHub 账号。":"登录 GitHub 后，接入组织时会自动识别你的账号。"):home!=""?(HasGitHub?"接入时会自动识别你的 GitHub 账号。":"登录后可保存账号，稍后接入组织。")+"\n"+(HasGitHub?"组织   ":"登录服务   ")+home+"   "+Account.S("Site"):
                        "登录 GitHub 或打开组织邀请，获取公网入口。",
                        Flow(login,Btn("打开组织邀请",Browse,"Button","import","welcome.join")));
                    var create=archived?Entry("archive","取回网络","取回后隧道会保持暂停。",Btn("前往存档",()=>Navigate("archive"))):
                        Entry("server","使用自己的服务器","已有独立网络可直接导入 .rcfrp 文件。",Btn("自建网络",OrganizationSetup,"Button","add","welcome.create"));
                    var visit=Entry("link","访问他人的服务","普通地址直接填入应用。",
                        Btn("导入访问文件",Browse,"Button","folder","welcome.visit"));
                    return V(start,Below(Box(V(create,visit),White,8,null,10),18));
                }
                return V(TunnelNetwork(),Below(Empty("发布你的第一个服务","选择本机应用，获取公网地址。",
                    Flow(PublishButton())),14));
            }
            var list=new StackPanel();
            var detail=new Border();
            bool stacked=narrow;
            var metrics=Metrics();
            int fixedBindings=live.Count;
            Action fill=null;
            fill=delegate
            {
                list.Children.Clear();
                if(live.Count>fixedBindings)live.RemoveRange(fixedBindings,live.Count-fixedBindings);
                var shown=saved.Where(p=>Matches(p,filter)).ToList();
                if(!shown.Any(p=>p.S("ID")==selected))selected=shown.FirstOrDefault().S("ID");
                foreach(var row in shown)
                {
                    var entry=row;
                    list.Children.Add(Gap(TunnelRow(entry,delegate{
                        if(selected==entry.S("ID")){
                            if(stacked)detail.BringIntoView(new Rect(0,0,1,180));
                            return;
                        }
                        selected=entry.S("ID");fill();
                        Slide(detail,8,130);
                        var again=Find<Button>(list,"select."+selected);
                        if(again!=null)again.Focus();
                        if(stacked)detail.BringIntoView(new Rect(0,0,1,180));
                    }),0,0,0,2));
                }
                if(shown.Count==0)list.Children.Add(Card(Help("未找到匹配的隧道。")));
                bool multi=shown.Count>0&&Selected.B("Enabled")&&Selected.Values("Edges").Length>1;
                bool chartInDetails=multi&&(stacked||shown.Count>3);
                if(multi&&!chartInDetails)list.Children.Add(Distribution(Selected));
                detail.Child=shown.Count==0?null:chartInDetails?V(Details(Selected),Distribution(Selected)):Details(Selected);
            };
            var finder=WithHint(Search("搜索名称、地址或端口",filter,term=>{filter=term;fill();}),"搜索名称、地址或端口");
            fill();
            var left=V(finder,Below(list,10));
            var layout=stacked?(FrameworkElement)V(left,Below(detail,6)):Columns(compact?"46* 54*":"43* 57*",Right(left,compact?12:20),detail);
            return V(metrics,Below(layout,18));
        }

        Button PublishButton(string style="Accent")
        {
            return Btn("发布服务",()=>Navigate("apps"),style,"add","start");
        }
        Button NetworkSettingsButton()
        {
            return Symbol(Btn("接入与中继",()=>Navigate("network"),"Button",null,"tunnels.network"),"network");
        }
        string NetworkName()
        {
            if(Nodes.Count==0)return "本机访问";
            var groups=Nodes.GroupBy(n=>n.S("group")).ToList();
            var first=Nodes[0];
            string name=groups.Count>1?groups.Count+" 个网络":OrganizationLabel(first.S("org"));
            return name!=""?name:first.B("managed")?"组织网络":"独立网络";
        }
        FrameworkElement NetworkTitle()
        {
            var label=T(NetworkName(),17,White,true);
            label.ToolTip=label.Text;
            int relays=Nodes.Select(n=>n.S("edge")).Distinct().Count();
            return V(label,Below(T(relays>0?relays+" 台中继":"未接入中继",15,White),6));
        }
        FrameworkElement TunnelNetwork()
        {
            return Columns("* a",Right(T(NetworkName(),18,Ink,true)),NetworkSettingsButton());
        }

        FrameworkElement Metrics()
        {
            var active=Profiles.Where(p=>!p.B("Archived")).ToList();
            var count=Tech(active.Count(p=>p.B("Enabled")).ToString(),29,White);
            var total=Tech("/ "+active.Count,17,White,false);
            var up=Tech(Nodes.Count(n=>n.B("ready")||n.B("udpReady")).ToString(),29,White);
            var sites=Tech("/ "+Nodes.Count,17,White,false);
            var sessions=Tech("",29,White);
            var cyan=ColorOf("#65D9FF");
            var sent=Tech("",19,White);
            var received=Tech("",19,White);
            var rates=V(Columns("86 * a",T("↑ 服务发送",15,Yellow),sent,Tech("Mbps",14,White,false)),
                Below(Columns("86 * a",T("↓ 服务接收",15,cyan),received,Tech("Mbps",14,White,false)),4));
            rates.ToolTip="发送为本地服务发给访问者的数据，接收为访问者发来的数据。";
            var sendLine=new Polyline{Stroke=Yellow,StrokeThickness=2.5,StrokeLineJoin=PenLineJoin.Round};
            var receiveLine=new Polyline{Stroke=cyan,StrokeThickness=2,StrokeLineJoin=PenLineJoin.Round,StrokeDashArray=new DoubleCollection{3,2}};
            var chart=new Canvas{Width=128,Height=44,VerticalAlignment=VerticalAlignment.Center};
            for(int i=0;i<=2;i++)
                chart.Children.Add(new Line{X1=0,X2=128,Y1=i*20+2,Y2=i*20+2,Stroke=DarkLine,StrokeThickness=1});
            chart.Children.Add(sendLine);
            chart.Children.Add(receiveLine);
            live.Add(delegate{
                sessions.Text=Sessions().ToString();
                var current=Throughput();
                sent.Text=Rate(current.Sent);
                received.Text=Rate(current.Received);
                double peak=Math.Max(.01,samples.Select(v=>Math.Max(v.Sent,v.Received)).DefaultIfEmpty(0).Max());
                var tx=new PointCollection();
                var rx=new PointCollection();
                int j=48-samples.Count;
                foreach(var sample in samples){
                    double x=128.0*j++/47;
                    tx.Add(new Point(x,42-39*sample.Sent/peak));
                    rx.Add(new Point(x,42-39*sample.Received/peak));
                }
                sendLine.Points=tx;
                receiveLine.Points=rx;
            });
            var network=Box(NetworkTitle(),null,0,DarkLine);
            network.BorderThickness=new Thickness(0,0,1,0);
            network.Padding=new Thickness(0,3,10,3);
            var stats=Columns("13* 9* 10* 9* 214 a",Right(network,compact?14:28),V(T("启用隧道",15,White),Below(H(count,Gap(total,7,6)),4)),
                V(T("已注册入口",15,White),Below(H(up,Gap(sites,7,6)),4)),
                V(T(Nodes.Count>0?"发布会话":"访问会话",15,White),Below(sessions,4)),
                Right(rates,16),
                compact?null:chart);
            foreach(FrameworkElement item in stats.Children)
                item.VerticalAlignment=VerticalAlignment.Center;
            var panel=Box(stats,Coal,0,null,10);
            panel.Padding=new Thickness(compact?16:24,shortWindow?10:16,compact?16:24,shortWindow?8:13);
            return panel;
        }
        FrameworkElement TunnelRow(Map p,Action pick)
        {
            bool selectedNow=p.S("ID")==selected, on=p.B("Enabled");
            Brush color;
            string state=StateText(p,out color);
            var name=T(p.S("Name"),17,Ink,true);
            name.ToolTip=p.S("Name");
            var mode=T(Mode(p),15,Ink,true);
            var select=Btn(p.S("Name"),pick,"Quiet",null,"select."+p.S("ID"));
            select.Padding=new Thickness(14,11,5,11);
            AutomationProperties.SetItemStatus(select,(selectedNow?"当前隧道，":"")+state+"，"+Mode(p)+"，"+Target(p));
            select.HorizontalContentAlignment=HorizontalAlignment.Stretch;
            string target=Target(p);
            var dest=Mono(target.StartsWith("127.0.0.1:")?target.Substring("127.0.0.1".Length):target,15,Ink);
            dest.ToolTip=target;
            select.Content=V(Columns("* a",Right(name,5),Flag(state,color)),
                Below(Columns("a *",Right(mode,compact?6:11),dest),7));
            var toggle=RunBtn(on?"暂停":"启用",async ()=>{await SaveChange(on?"stop":"start",new Map{{"ID",p.S("ID")}});},
                "Quiet",null,"toggle."+p.S("ID"));
            toggle.ToolTip=(on?"暂停":"启用")+"「"+p.S("Name")+"」";
            AutomationProperties.SetName(toggle,toggle.ToolTip.ToString());
            var dot=Dot(White,18);
            dot.HorizontalAlignment=on?HorizontalAlignment.Right:HorizontalAlignment.Left;
            var track=Box(dot,on?Green:ColorOf("#728090"),3,null,15);
            track.Width=46;track.Height=24;
            toggle.Content=track;
            toggle.Padding=new Thickness(6,10,6,10);
            var indicator=new Border{Width=4,Margin=new Thickness(0,10,0,10),Background=selectedNow?Ink:Brushes.Transparent};
            var row=Box(Columns("a * a",indicator,select,Right(toggle,7)),selectedNow?Wash:White,
                0,null,7);
            row.ToolTip=selectedNow?null:"选择以查看入口、访问地址和更多操作";
            return row;
        }

        static TextBlock Address(string value)
        {
            var line=Mono(value);
            line.TextWrapping=TextWrapping.Wrap;
            line.TextTrimming=TextTrimming.None;
            return line;
        }
        Button CopyButton(string value,string label="复制",string style="Button")
        {
            Button b=null;
            b=Btn(label,()=>CopyText(value,b),style,null,"copy."+value);
            if(label=="复制域名"){b.Width=100;b.Padding=new Thickness(6,4,6,4);}
            else Symbol(b,"copy");
            AutomationProperties.SetName(b,label+" "+value);
            b.ToolTip=label+"  "+value;
            return b;
        }
        FrameworkElement Details(Map p)
        {
            var detail=new StackPanel();
            bool enabled=p.B("Enabled"),visitor=Visitor(p),shared=p.S("Mode")=="balanced",game=p.S("Mode")=="auto";
            bool standalone=narrow||Profiles.Count(q=>!q.B("Archived")&&q.S("Name")==p.S("Name"))>1;
            var header=T(standalone?p.S("Name"):visitor?"本机访问":game?"玩家地址":shared?"客户端均衡入口":Web(p)?"访问地址":"公网入口",22,Ink,true,true);
            bool special=IsSpecial(p);
            var primary=special?RunBtn(enabled?"暂停":"一键启用",async delegate{
                await SaveChange(enabled?"stop":"start",new Map{{"ID",p.S("ID")}});
            },enabled?"Button":"Accent","bolt","special.toggle"):Btn("编辑",()=>Edit(p),"Button","edit","edit");
            FrameworkElement detailTitle=header;
            if(narrow)detail.Children.Add(Below(Btn("返回列表",()=>{
                var row=Find<Button>(layer,"select."+selected);
                if(row!=null){row.Focus();row.BringIntoView();}
            },"Quiet","back","list.back"),5));
            var localInfo=V();
            if(!visitor)
            {
                var local=Local(p);
                var state=Flag(local==true?"本机正在监听":local==false?"本机端口未监听":"需确认目标",
                    local==true?Green:local==false?Orange:Text);
                localInfo.Children.Add(Columns("a * a",Right(Glyph("monitor",Text,18)),Right(Address(Target(p)),8),state));
                string sources=Allow(p);
                localInfo.Children.Add(Below(Help((sources=="所有来源"?"允许所有来源":"允许来源   "+sources)+
                    (p.S("Proxy")==""?"":"    PROXY protocol "+p.S("Proxy"))),6));
            }
            else detail.Children.Add(Below(Heading(Mode(p),p.S("Mode")=="access-balanced"?"发布端协调新连接，仍需登录目标应用。":
                UDP(p)?"同一来源使用同一入口，空闲后重新选路。":"按会话数、速率和连接耗时选路，已有连接保持原线路。",15),6));
            var entries=p.Values("Edges");
            if(visitor)
            {
                if(enabled&&Bound(p))
                    detail.Children.Add(Columns("* a",Mono(Target(p),18),CopyButton(Target(p),"复制地址")));
                else detail.Children.Add(Note(enabled?"端口被占用或无法监听。请编辑本机端口。":"启用后，可在本机访问这个地址。",enabled));
            }
            else
            {
                bool available=Active(p).Count>0;
                string heading=game?"玩家地址":shared?"客户端均衡入口":Web(p)?"访问地址":"公网入口";
                string hint=game?"玩家在多人游戏中添加此地址即可。域名依赖 sslip.io。多节点分流需在游戏服设置 accepts-transfers=true 并重启游戏服。":
                    shared?"对方需用 RCFRP 打开访问文件，再把应用连接到本机地址。":
                    Web(p)?"将域名解析到对应的中继地址。":"将公网地址填入应用即可连接。临时域名依赖 sslip.io。";
                if(special)hint+=" 专属入口仅在当前设备启用，暂停后仍保留。";
                if(standalone)detail.Children.Add(Heading(heading,hint,16));
                else detailTitle=Explain(header,heading,Help(hint));
                if(!enabled&&special)detail.Children.Add(Below(Help("请先退出旧客户端，再在开服电脑上启用。"),8));
                if(enabled&&!HasIdentity(p))detail.Children.Add(Below(Note("本机发布证书不可用，请从备份恢复证书目录。",true)));
                else if(enabled&&!available)detail.Children.Add(Below(Note("正在申请入口。请检查中继状态和端口占用。",true)));
                if(game)
                {
                    if(enabled&&available)
                    {
                        var first=Active(p).First();
                        string address=first.S("player");
                        var player=T(address,17,Ink,true,true);
                        var copyPlayer=CopyButton(address,"复制玩家地址","Accent");
                        detail.Children.Add(Below(Box(Columns("* a",Right(player),copyPlayer),Paper,12,null,7),10));
                        if(entries.Length>0&&Endpoint(first)!=entries[0])
                            detail.Children.Add(Below(Note("首入口离线。这里显示的是备用地址，之前发出的地址暂时无法自动切换。",true),9));
                    }
                    if(enabled&&available&&Active(p).Count<2)
                        detail.Children.Add(Below(Help("仅一个入口在线，暂不分流。",Orange),8));
                }
                if(p.B("AutoTLS"))detail.Children.Add(Below(Help(data.Obj("certificates").S(p.S("Domain"),"等待首次 HTTPS 访问以申请证书。")),6));
                if(enabled&&Web(p)&&available)
                {
                    foreach(string url in Active(p).Select(n=>Public(n,p)).Distinct())
                        detail.Children.Add(Below(Columns("* a",Right(Address(url),7),CopyButton(url)),9));
                }
            }
            var settings=game?Symbol(Btn("检查服务器设置",MinecraftSettings,"Button",null,"mc.properties"),"settings"):null;
            detail.Children.Insert(0,Gap(Columns("* a",Right(detailTitle,6),H(settings==null?null:Right(settings,8),primary)),0,0,0,8));
            if(!visitor&&enabled&&HasIdentity(p)&&entries.Length<=64&&(shared||p.S("Mode")=="tcp"||UDP(p)))
                detail.Children.Add(Below(RunBtn("生成访问文件",()=>Share(p),shared?"Accent":"Button",null,"share"),10));
            var routes=V();
            foreach(string k in entries)
            {
                string key=k;
                Map n=Node(key);
                bool ready=enabled&&Ready(n,p);
                var stats=T("",15,Text,false,true);
                Action draw=delegate
                {
                    if(visitor)
                    {
                        var path=Access(p).Rows("Paths").FirstOrDefault(s=>s.S("Address")==key);
                        var error=path.S("Phase")=="error";
                        stats.Foreground=error?Red:Text;
                        stats.Text=!enabled?"暂停":error?"连接失败，稍后重试":path.S("Phase")!="ready"?"等待首次访问":
                          path.N("Sessions")+" 会话   "+Rate(path.D("Mbps"))+" Mbps"+(path.N("RTT")>0?"   "+path.N("RTT")+" ms":"");
                    }
                    else
                    {
                        var now=Node(key);
                        string title=Nodes.Select(v=>v.S("group")).Distinct().Skip(1).Any()?OrganizationLabel(now.S("org")):"";
                        stats.Foreground=ready?Green:n==null?Red:Text;
                        stats.Text=(ready?"已注册   "+now.N(UDP(p)?"udpSessions":"sessions")+" 会话   "+ServiceTraffic(now,UDP(p)):
                            !enabled?"暂停":n==null?"入口不可用":now.S(UDP(p)?"udpPhase":"phase")=="error"?"注册失败":"注册中")+
                            (title==""?"":"   ·   "+title);
                    }
                    stats.ToolTip=stats.Text;
                };
                draw();
                live.Add(draw);
                string label=visitor||Web(p)||shared||n==null?key:Public(n,p);
                var copy=ready&&!shared&&!visitor&&!game&&!Web(p)?CopyButton(label,"复制地址"):null;
                FrameworkElement buttons=copy;
                if(copy!=null)
                {
                    string free="rcfrp."+n.S("edge").Replace('.','-')+".sslip.io"+(label==n.S("edge")?"":":"+n.S("port"));
                    var dns=CopyButton(free,"复制域名");
                    dns.ToolTip="复制域名  "+free+"  ·  sslip.io 临时解析，依赖第三方 DNS。";
                    buttons=H(Right(dns,6),copy);
                }
                var addressLine=Address(label);
                routes.Children.Add(Below(Columns("* a",Right(V(addressLine,Below(stats,4)),10),buttons),13));
            }
            if((game||shared)&&enabled&&entries.Length>1&&Active(p).Count==entries.Length)
                detail.Children.Add(Below(new Expander{Header="连接详情",Content=routes},14));
            else detail.Children.Add(routes);
            if(!visitor)
            {
                detail.Children.Add(Gap(Rule(),0,16,0,14));
                detail.Children.Add(localInfo);
            }
            if(!special)detail.Children.Add(Gap(Rule(),0,17,0,10));
            if(!special)detail.Children.Add(Flow(visitor?null:Btn("导出配置",()=>Export(p),"Quiet",null,"export"),
                Btn("归档",()=>Confirm("归档隧道","「"+p.S("Name")+"」将暂停接受新连接。配置移入存档，可随时取回。","归档",
                    async ()=>{await SaveChange("archive",new Map{{"ID",p.S("ID")}});}),"Quiet",null,"archive")));
            var frame=Card(detail,compact?14:20);
            frame.VerticalAlignment=VerticalAlignment.Top;
            return frame;
        }
    }
}
