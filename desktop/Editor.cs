// SPDX-License-Identifier: Apache-2.0
using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Automation;
using Map = System.Collections.Generic.Dictionary<string,object>;

namespace RCFRP
{
    internal partial class Shell
    {
        static int Number(string value, int low=1)
        {
            int port;
            if(!Int32.TryParse(value.Trim(),out port)||port<low||port>65535||port==17890)
                throw new Notice("请填写 "+low+" 至 65535 的可用端口，17890 保留给客户端。");
            return port;
        }
        static string[] Parts(string text)
        {
            return text.Split(new[]{' ', '\r', '\n', '\t', ',', '，','、',';','；'},StringSplitOptions.RemoveEmptyEntries);
        }

        void RevealInvalidField(FrameworkElement control)
        {
            Dispatcher.BeginInvoke(new Action(()=>{
                if(control.IsVisible){control.Focus();control.BringIntoView();}
            }));
        }
        void NewProfile()
        {
            if(Nodes.Count==0){Navigate("network");Notify("请先加入组织网络。");return;}
            Editor(new Map{{"Mode","tcp"}},null);
        }
        void Edit(Map item)
        {
            if(Visitor(item))VisitDialog(item,null);
            else Editor(item,null);
        }
        void Editor(Map seed,Map detected,bool imported=false,bool paused=false)
        {
            bool editing=seed.S("ID")!="";
            int mode=Array.IndexOf(Modes,seed.B("AutoTLS")?"webtls":seed.S("Mode"));
            if(mode<0)throw new Notice("此协议不能作为发布隧道导入。");
            var name=Input(seed.S("Name"),"editor.name",48);
            var proto=Select("editor.mode",ModeNames,-1);
            var sharedProtocol=new ComboBoxItem{Content=ModeNames[1]};
            proto.Items[1]=sharedProtocol;
            proto.SelectedIndex=mode;
            var host=Input(seed.S("Host")==""?"127.0.0.1":seed.S("Host"),"editor.host",48);
            var port=Input(seed.S("Port"),"editor.port",5);
            var domain=Input(seed.S("Domain"),"editor.domain",253);
            var allow=Input(String.Join(", ",seed.Values("Allow")),"editor.allow",3400);
            allow.TextWrapping=TextWrapping.Wrap;
            allow.MaxHeight=106;allow.VerticalScrollBarVisibility=ScrollBarVisibility.Auto;
            var proxy=Select("editor.proxy",new[]{"关闭","PROXY v1","PROXY v2"},seed.S("Proxy")=="v2"?2:seed.S("Proxy")=="v1"?1:0);
            var hostFields=Columns("3* 2*",Right(Field("本机地址",host),14),Field("本机端口",port));

            var proxyField=Field("传递真实来源地址",proxy,"仅在目标服务支持 PROXY protocol 时打开。UDP 仅支持 v2。");
            var tip=Help("");
            var privacy=Help("");
            var preview=Help("");
            var nodes=new StackPanel();
            var chosen=new HashSet<string>(seed.Values("Edges"));
            bool multi=!SingleNodePlan&&(chosen.Count>1||seed.S("Mode")=="balanced");
            bool picking=!editing&&!imported&&detected==null&&!paused;
            Expander appPicker=null;
            var appChoices=new StackPanel();
            appPicker=new Expander{Header="选择本机程序",Content=Below(appChoices,8)};
            appPicker.Expanded+=async delegate
            {
                if(busy)return;
                await Perform(async delegate
                {
                    var listeners=Json.Array(await core.Call("services",null)).OfType<Map>().ToList();
                    appChoices.Children.Clear();
                    var choices=Select("editor.apps",new[]{"选择进程或端口"}.Concat(listeners.Select(s=>TitleOf(s)+"   ·   "+s.S("Protocol").ToUpperInvariant())),0);
                    choices.SelectionChanged+=delegate
                    {
                        if(choices.SelectedIndex<=0)return;
                        var s=listeners[choices.SelectedIndex-1];
                        host.Text=s.S("Host","127.0.0.1");
                        if(host.Text=="")host.Text="127.0.0.1";
                        port.Text=s.S("Port");
                        if(name.Text.Trim()=="")name.Text=TitleOf(s);
                        if((s.S("Protocol")=="udp")!=(Modes[proto.SelectedIndex]=="udp"))proto.SelectedIndex=s.S("Protocol")=="udp"?2:0;
                        appPicker.IsExpanded=false;
                    };
                    appChoices.Children.Add(choices);
                    choices.Focus();
                },null);
            };
            var nodeSummary=T("",16,Ink,true,true);
            var nodeDetail=Help("");
            var planText=Help("");
            Action populate=null;
            Action showForm=null;
            var single=Btn("单节点",()=>{multi=false;populate();},"Button",null,"editor.single");
            var multiple=Btn("多节点",()=>{multi=true;populate();},"Button",null,"editor.multi");
            var changeNodes=Btn("更换节点",()=>{picking=true;populate();single.Focus();},"Button",null,"editor.change-nodes");
            var confirmNodes=Btn("确认节点",()=>showForm(),"Accent",null,"editor.confirm-nodes");
            var picker=V(Columns("* a",T("选择节点",19,Ink,true),H(Right(single,5),multiple)),Below(planText,8),
                Below(nodes,12),Below(Flow(confirmNodes),10));
            var summary=Box(Columns("* a",Right(V(nodeSummary,Below(nodeDetail,5)),12),changeNodes),Paper,15,null,8);
            var publicPort=Input("","editor.public-port",5);
            var portRanges=Help("");
            var portStatus=Help("");
            var random=new Random();
            bool choosePort=false;
            int assignedPort=0;
            Func<int,bool> freePort=value=>AccountInfo.Obj("PortPool").Rows("Free").Any(range=>InRange(range,value));
            var randomPort=RunBtn("随机空闲端口",async delegate
            {
                await core.Call("organization",new{Action="refresh"});
                if(!await Refresh(false))return;
                var free=AccountInfo.Obj("PortPool").Rows("Free");
                int count=free.Sum(range=>range.N("Last")-range.N("First")+1);
                if(count==0)throw new Notice("当前没有空闲公网端口。");
                int pick=random.Next(count);
                foreach(var range in free)
                {
                    int length=range.N("Last")-range.N("First")+1;
                    if(pick<length){publicPort.Text=(range.N("First")+pick).ToString();break;}
                    pick-=length;
                }
            },"Button",null,"editor.random-port");
            var publicPortFields=V(Field("公网端口",Columns("* a",Right(publicPort),randomPort)),Below(portRanges,5),Below(portStatus,4));
            var advanced=new Expander{Header="高级设置",IsExpanded=seed.Values("Allow").Length!=0||seed.S("Proxy")!="",
                Content=V(Below(Field("允许来源  ·  IP 或 CIDR，多个用逗号分隔",allow),10),Below(privacy,6),Below(proxyField,16))};
            Identify(advanced,"editor.advanced");
            Button save=null, savePaused=null;
            var dns=Btn("填入免费测试域名",delegate
            {
                if(chosen.Count!=1)throw new Notice("每个测试域名对应一个 IPv4，请先选择单个入口。");
                var node=Node(chosen.First());
                if(node==null)throw new Notice("入口已更改，请重新选择。");
                string publicNumber=choosePort?Number(publicPort.Text,1024).ToString():node.S("port");
                domain.Text="rcfrp-"+publicNumber+"."+node.S("edge").Replace('.','-')+".sslip.io";
                if(errorText!=null)errorText.Visibility=Visibility.Collapsed;
            },"Button",null,"editor.free");
            dns.ToolTip="依赖第三方 sslip.io 和固定 IPv4，只适合临时测试。";
            var consent=Check("editor.consent","我管理此域名，同意申请和续订公开证书并接受 Let's Encrypt 订户协议。",editing&&seed.B("AutoTLS"));
            var license=V(consent,Below(Help("域名会写入公开证书日志。订户协议见 letsencrypt.org/repository/。"),4));
            var website=V(Field("网站域名",domain,"填写完整域名，解析到所选中继。"),Below(dns,8),Below(license,10));
            var configuration=V(Field("隧道名称",name),Below(hostFields,14),Below(appPicker,8),
                Below(Field("协议",proto),14),Below(tip,8),Below(publicPortFields,14),Below(website,14),Below(advanced,17));
            Func<Map> values=delegate
            {
                string type=Modes[proto.SelectedIndex];
                var item=new Map{
                    {"Name",name.Text.Trim()},{"Host",host.Text.Trim()},{"Port",port.Text.Trim()},
                    {"ID",seed.S("ID")},{"Mode",type=="webtls"?"https":type},{"AutoTLS",type=="webtls"},
                    {"Allow",Parts(allow.Text)},{"Proxy",proxy.SelectedIndex>0?"v"+proxy.SelectedIndex:""},
                    {"Domain",type=="http"||type=="https"||type=="webtls"?domain.Text.Trim().ToLowerInvariant():""}
                };
                return item;
            };
            Action describe=delegate
            {
                var p=values();
                privacy.Text=Parts(allow.Text).Length==0?"未限制来源。请确认服务已开启登录验证。":"只允许列表中的 IP 或标准 CIDR 网段访问。";
                privacy.Foreground=Parts(allow.Text).Length==0?Orange:Green;
                bool used=!choosePort&&chosen.Any(k=>Node(k)!=null&&PortOwner(Node(k),p)!=null);
                preview.Foreground=used?Orange:Text;
                preview.Text=used?"部分入口已占用。可以先保存为暂停。":p.S("Mode")=="balanced"?"访客使用 RCFRP 打开访问文件。":"";
                preview.Visibility=preview.Text==""?Visibility.Collapsed:Visibility.Visible;
                int value;
                bool filled=Int32.TryParse(publicPort.Text,out value);
                portStatus.Text=!filled?"":value==assignedPort?"当前隧道的端口":freePort(value)?"当前空闲":
                    AccountInfo.Obj("PortPool").Rows("Ranges").Any(range=>InRange(range,value))?"此端口已分配":"此端口不在范围内";
                portStatus.Foreground=filled&&(value==assignedPort||freePort(value))?Green:Orange;
                portStatus.Visibility=portStatus.Text==""?Visibility.Collapsed:Visibility.Visible;
            };
            populate=delegate
            {
                if(!multi&&proto.SelectedIndex==1)proto.SelectedIndex=0;
                var p=values();
                string type=Modes[proto.SelectedIndex];
                website.Visibility=Web(p)?Visibility.Visible:Visibility.Collapsed;
                dns.Visibility=type=="http"?Visibility.Visible:Visibility.Collapsed;
                license.Visibility=type=="webtls"?Visibility.Visible:Visibility.Collapsed;
                bool canProxy=type=="tcp"||type=="balanced"||type=="https"||type=="udp";
                proxyField.Visibility=canProxy?Visibility.Visible:Visibility.Collapsed;
                if(!canProxy||type=="udp"&&proxy.SelectedIndex==1)proxy.SelectedIndex=0;
                switch(type)
                {
                    case "balanced":tip.Text="需要至少两个入口，发布端根据会话和速率分配新连接。对方须用 RCFRP 打开访问文件。";break;
                    case "udp":tip.Text="请先放行中继的 UDP 业务端口，同一来源会使用相同线路。";break;
                    case "http":tip.Text="按 HTTP Host 分流。独立网络可在同一入口发布多个网站，组织隧道各用一个端口。";break;
                    case "https":tip.Text="按 TLS SNI 分流，证书和 HTTPS 由你的目标服务提供。";break;
                    case "webtls":tip.Text="对自管域名申请和续签公开证书，要求可达的公网 443 入口。目标服务接收 HTTP。";break;
                    case "auto":tip.Text="发一个地址即可。Java 协议 766 至 775 在登录时选择入口。需要服务端允许转移。";break;
                    case "direct":tip.Text="仅解析 Minecraft Java 握手，保持原入口。其他应用请选择通用 TCP。";break;
                    default:tip.Text="";break;
                }
                tip.Visibility=tip.Text==""?Visibility.Collapsed:Visibility.Visible;
                var available=EligibleNodes(p,true);
                var pool=AccountInfo.Obj("PortPool");
                if(pool!=null)
                    available=available.GroupBy(n=>n.B("managed")?n.S("group")+"/"+n.S("edge"):Endpoint(n))
                        .Select(g=>g.OrderByDescending(n=>editing&&n.S("assigned")==p.S("ID")).First()).ToList();
                var ordinary=Nodes.Where(n=>!ReservedNode(n)).ToList();
                var suggestion=available.OrderBy(n=>PortOwner(n,p)!=null)
                    .ThenBy(n=>NodeHealth(n)!=null&&(!NodeHealth(n).B("Online")||!NodeHealth(n).B("Accepting")))
                    .ThenBy(n=>n.N("port")!=p.N("Port")).ToList();
                bool possible=!SingleNodePlan&&available.Any(n=>available.Count(x=>SameNodeGroup(x,n))>1);
                if(!possible&&multi)
                {
                    multi=false;
                    if(proto.SelectedIndex==1){proto.SelectedIndex=0;return;}
                }
                multiple.IsEnabled=possible;
                sharedProtocol.IsEnabled=multi;
                single.Background=multi?Paper:Coal;
                single.Foreground=multi?Text:White;
                multiple.Background=multi?Coal:Paper;
                multiple.Foreground=multi?White:Text;
                AutomationProperties.SetItemStatus(single,multi?"":"已选");
                AutomationProperties.SetItemStatus(multiple,multi?"已选":"");
                planText.Text=SingleNodePlan?"当前套餐限 1 条隧道，仅支持单节点。":
                    !possible?"至少两台同组可用节点才可选择多节点。":"";
                planText.Visibility=planText.Text==""?Visibility.Collapsed:Visibility.Visible;
                chosen.IntersectWith(available.Select(Endpoint));
                var first=suggestion.FirstOrDefault(n=>chosen.Contains(Endpoint(n)))??suggestion.FirstOrDefault();
                if(!multi)
                {
                    chosen.Clear();
                    if(first!=null)chosen.Add(Endpoint(first));
                }
                else if(first!=null)
                {
                    var group=available.Where(n=>SameNodeGroup(n,first)).Select(Endpoint);
                    if(chosen.Count==0&&paused&&type=="balanced")chosen.UnionWith(group);
                    else chosen.IntersectWith(group);
                }
                choosePort=first!=null&&first.B("managed")&&pool!=null&&!p.B("AutoTLS");
                assignedPort=editing&&first.S("assigned")==p.S("ID")?first.N("port"):0;
                if(choosePort&&publicPort.Text=="")publicPort.Text=first.S("port");
                publicPortFields.Visibility=choosePort?Visibility.Visible:Visibility.Collapsed;
                randomPort.IsEnabled=choosePort&&pool.Rows("Free").Count>0;
                portRanges.Text=choosePort?"分配范围  "+String.Join("、",pool.Rows("Ranges").Select(range=>
                    range.N("First")==range.N("Last")?range.S("First"):range.S("First")+"–"+range.S("Last"))):"";
                picker.Visibility=picking?Visibility.Visible:Visibility.Collapsed;
                summary.Visibility=picking?Visibility.Collapsed:Visibility.Visible;
                configuration.Visibility=picking?Visibility.Collapsed:Visibility.Visible;
                if(save!=null){save.IsEnabled=!picking;save.Visibility=configuration.Visibility;}
                if(savePaused!=null){savePaused.IsEnabled=!picking;savePaused.Visibility=configuration.Visibility;}
                confirmNodes.IsEnabled=chosen.Count>=(multi?2:1);
                confirmNodes.Visibility=multi?Visibility.Visible:Visibility.Collapsed;
                nodeSummary.Text=chosen.Count==0?"请选择节点":
                    chosen.Count==1?NodeTitle(first,ordinary):String.Join("、",available.Where(n=>chosen.Contains(Endpoint(n))).Select(n=>NodeTitle(n,ordinary)));
                nodeDetail.Text=chosen.Count==0?"":(multi?"多节点":"单节点")+(choosePort?"":" · 公网端口 "+first.S("port"));
                nodeDetail.Visibility=chosen.Count==0?Visibility.Collapsed:Visibility.Visible;
                nodes.Children.Clear();
                if(available.Count==0)
                {
                    nodes.Children.Add(Help("暂无可选节点。请核对组织接入状态和剩余隧道名额。",Orange));
                }
                if(picking)
                {
                    foreach(var region in suggestion.GroupBy(n=>NodeHealth(n).S("Category","其他地区")))
                    {
                        nodes.Children.Add(Gap(T(region.Key,16,Text,true),0,12,0,10));
                        var cards=new List<FrameworkElement>();
                        foreach(var n in region)
                        {
                            string key=Endpoint(n),label=NodeTitle(n,ordinary);
                            bool picked=chosen.Contains(key);
                            var health=NodeHealth(n);
                            string state=health==null?"状态待确认":!health.B("Online")?"离线":!health.B("Accepting")?"暂停接入":"在线";
                            var card=Btn(label,delegate
                            {
                                if(!multi){chosen.Clear();chosen.Add(key);showForm();return;}
                                else if(!chosen.Remove(key))chosen.Add(key);
                                populate();
                                var focus=Find<Button>(nodes,"edge."+key);
                                if(focus!=null)focus.Focus();
                            },"Button",null,"edge."+key);
                            card.IsEnabled=!multi||chosen.Count==0||SameNodeGroup(n,first);
                            card.HorizontalContentAlignment=HorizontalAlignment.Stretch;
                            card.Background=picked?Wash:White;
                            card.BorderBrush=picked?Coal:Line;
                            card.Padding=new Thickness(16,13,16,13);
                            card.Content=V(Columns("* a",Right(T(label,16,Ink,true,true),8),
                                picked?Flag("已选",Green):null),Below(Flag(state,health==null?Text:!health.B("Online")?Red:!health.B("Accepting")?Orange:Green),8));
                            AutomationProperties.SetName(card,label+"，"+state+(picked?"，已选":""));
                            cards.Add(card);
                        }
                        for(int i=0;i<cards.Count;i+=2)
                            nodes.Children.Add(Gap(Columns("* *",Right(cards[i]),i+1<cards.Count?cards[i+1]:null),0,0,0,8));
                    }
                }
                describe();
            };
            showForm=delegate{picking=false;populate();name.Focus();};
            proto.SelectionChanged+=delegate{if(proto.SelectedIndex==1&&!SingleNodePlan)multi=true;populate();};
            domain.TextChanged+=delegate{consent.IsChecked=false;populate();};
            allow.TextChanged+=delegate{describe();};
            publicPort.TextChanged+=delegate{describe();};
            var nodeFields=V(picker,summary,Below(preview,8));
            var form=V(imported?Gap(Note("已载入配置副本。核对入口和目标后，保存为暂停。",true),0,0,0,16):null,
                nodeFields,Below(configuration,16));
            Func<string,Task> submit=async action=>
            {
                FrameworkElement invalid=port;
                try
                {
                    var p=values();
                    p["Port"]=Number(port.Text);
                    invalid=consent;
                    if(p.B("AutoTLS")&&consent.IsChecked!=true)throw new Notice("请确认管理该域名并同意公开证书申请。");
                    var selectedNodes=Nodes.Where(n=>chosen.Contains(Endpoint(n)));
                    if(choosePort)
                    {
                        invalid=publicPort;
                        int value=Number(publicPort.Text,1024);
                        if(value!=assignedPort&&!freePort(value))
                            throw new Notice("请选择范围内的空闲公网端口。");
                        p["Edges"]=selectedNodes.Select(n=>n.S("edge")+":"+value).ToArray();
                    }
                    else p["Edges"]=selectedNodes.Select(Endpoint).ToArray();
                    invalid=name;
                    if(p.S("Name").Length==0)throw new Notice("给隧道取一个容易识别的名称。");
                    invalid=changeNodes;
                    if(chosen.Count<(multi?2:1))throw new Notice(multi?"请选择至少两台同组节点。":"请选择一台节点。");
                    if(multi&&SingleNodePlan)throw new Notice("当前套餐仅支持单节点，请重新选择。");
                    invalid=port;
                    if(action=="create"&&detected!=null)
                    {
                        if(detected.S("Protocol")!=Protocol(p).ToLowerInvariant()||Target(detected)!=Target(p))
                            throw new Notice("已更改所选服务的地址或协议。请先保存为暂停，核对后再启用。");
                    }
                    invalid=null;
                    await SaveChange(action,p,action=="create"?detected:null);
                }
                catch(Notice problem)
                {
                    if(invalid==null&&problem.Message.StartsWith("来源",StringComparison.Ordinal))
                    {
                        advanced.IsExpanded=true;
                        invalid=allow;
                    }
                    if(invalid!=null)RevealInvalidField(invalid);
                    throw;
                }
            };
            bool activate=!editing&&!imported&&!paused;
            Dialog(editing?"编辑隧道":imported?"导入隧道配置":"新建隧道",form,
                editing?"保存修改":activate?"保存并启用":"保存为暂停",
                ()=>submit(activate?"create":"save"),"保存为暂停",activate?(Func<Task>)(()=>submit("save")):null,
                picking?(FrameworkElement)single:name);
            save=defaultButton;
            savePaused=Find<Button>(modal,"dialog.alt");
            populate();
            string nodeStamp=EditorNodesStamp();
            refreshEditor=delegate
            {
                string next=EditorNodesStamp();
                if(next==nodeStamp)
                {
                    randomPort.IsEnabled=choosePort&&AccountInfo.Obj("PortPool").Rows("Free").Count>0;
                    describe();
                    return;
                }
                nodeStamp=next;
                populate();
            };
        }

        string EditorNodesStamp()
        {
            return AccountStamp()+"/"+AccountInfo.Obj("Limits").S("Tunnels")+"/"+String.Join(",",Nodes.Select(n=>Endpoint(n)+n.S("assigned")))+
                String.Join(",",AccountInfo.Rows("Relays").Select(n=>n.S("Address")+n.B("Online")+n.B("Accepting")+n.S("Category")+n.S("Region")));
        }
        static bool InRange(Map range,int value){return value>=range.N("First")&&value<=range.N("Last");}
        string NodeTitle(Map node,List<Map> ordinary)
        {
            var health=NodeHealth(node);
            if(health.S("Region")!="")return health.S("Region");
            int number=health==null?ordinary.Select(x=>x.S("edge")).Distinct().ToList().IndexOf(node.S("edge"))+1:health.N("Number");
            return node.B("managed")&&number==1?"主节点":"中继节点 "+number;
        }

        void VisitDialog(Map p,HashSet<int> taken)
        {
            bool editing=p.S("ID")!="";
            int port=editing?p.N("Port"):21000;
            while(!editing&&port<65535&&(taken.Contains(port)||Profiles.Any(other=>other.N("Port")==port)))port++;
            var name=Input(p.S("Name"),"visit.name",48);
            var local=Input(port.ToString(),"visit.port",5);
            var text=p.S("Mode")=="access-balanced"?"由发布端分配新连接，并用文件中的公开证书核对身份。":"按可用性、连接数和本机观测到的速率选择入口。";
            var hosts=new StackPanel();
            foreach(var k in p.Values("Edges"))hosts.Children.Add(Below(Mono(k),6));
            var form=V(Field("服务名称",name),Below(Field("本机 "+Protocol(p)+" 端口",local),17),
                Below(Help("仅在 127.0.0.1 监听。启用后，把本机应用连接到这个地址。")),
                Below(T("访问入口",16,Ink,true),20),Below(Box(hosts,Paper,14),8),Below(Help(text)),
                Below(Note("只打开可信来源的访问文件。应用登录和访问权限仍由服务提供者负责。",true)));
            Func<string,Task> commit=async action=>
            {
                var v=new Map{{"Name",name.Text.Trim()},{"Mode",p.S("Mode")},{"Port",Number(local.Text,1024)},
                    {"ID",p.S("ID")},{"Edges",p.Values("Edges")},{"Certificate",p.S("Certificate")}};
                if(!editing&&taken.Contains((int)v["Port"])&&action=="create")
                    throw new Notice("该端口正在使用，请选择其他本机端口。");
                await SaveChange(action,v);
            };
            Dialog(editing?"编辑本机访问":"启用本机访问",form,editing?"保存修改":"启用访问",
                ()=>commit(editing?"save":"create"),"保存为暂停",editing?null:(Func<Task>)(()=>commit("save")),local);
        }
    }
}
