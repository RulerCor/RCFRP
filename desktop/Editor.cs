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
            var proto=Select("editor.mode",ModeNames,mode);
            var host=Input(seed.S("Host")==""?"127.0.0.1":seed.S("Host"),"editor.host",48);
            var port=Input(seed.S("Port"),"editor.port",5);
            var domain=Input(seed.S("Domain"),"editor.domain",253);
            var allow=Input(String.Join(", ",seed.Values("Allow")),"editor.allow",3400);
            allow.TextWrapping=TextWrapping.Wrap;
            allow.MaxHeight=106;allow.VerticalScrollBarVisibility=ScrollBarVisibility.Auto;
            var proxy=Select("editor.proxy",new[]{"关闭","PROXY v1","PROXY v2"},seed.S("Proxy")=="v2"?2:seed.S("Proxy")=="v1"?1:0);
            var hostFields=Columns("3* 2*",Right(Field("目标地址",host),14),Field("本机或内网端口",port));

            var proxyField=Field("传递真实来源地址",proxy,"仅在目标服务支持 PROXY protocol 时打开。UDP 仅支持 v2。");
            var tip=Help("");
            var privacy=Help("");
            var preview=Help("");
            var nodes=new StackPanel();
            var chosen=new HashSet<string>(seed.Values("Edges"));
            var initialized=chosen.Count!=0;
            var dns=Btn("填入免费测试域名",delegate
            {
                if(chosen.Count!=1)throw new Notice("每个测试域名对应一个 IPv4，请先选择单个入口。");
                var node=Node(chosen.First());
                if(node==null)throw new Notice("入口已更改，请重新选择。");
                initialized=true;
                domain.Text="rcfrp-"+(port.Text.Trim()==""?node.S("port"):Number(port.Text).ToString())+"."+node.S("edge").Replace('.','-')+".sslip.io";
                if(errorText!=null)errorText.Visibility=Visibility.Collapsed;
            },"Button",null,"editor.free");
            dns.ToolTip="依赖第三方 sslip.io 和固定 IPv4，只适合临时测试。";
            var consent=Check("editor.consent","我管理此域名，同意申请和续订公开证书并接受 Let's Encrypt 订户协议。",editing&&seed.B("AutoTLS"));
            var license=V(consent,Below(Help("域名会写入公开证书日志。订户协议见 letsencrypt.org/repository/。"),4));
            var website=V(Field("网站域名",domain,"填写完整域名，解析到所选中继。"),Below(dns,8),Below(license,10));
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
                bool used=chosen.Any(k=>Node(k)!=null&&PortOwner(Node(k),p)!=null);
                preview.Foreground=used?Orange:Text;
                preview.Text="已选 "+chosen.Count+" 个入口"+(used?"，部分入口已占用。可先保存为暂停，释放入口后再启用。":p.S("Mode")=="balanced"?"，访客需要 RCFRP 和访问文件。":"。");
            };
            Action populate=delegate
            {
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
                    default:tip.Text="可直接分享单个公网地址。用访问文件时，访客会根据自己的连接状况选择入口。";break;
                }
                nodes.Children.Clear();
                if(!initialized)
                {
                    chosen=new HashSet<string>(Recommended(p));
                    int minimum=type=="balanced"?2:1;
                    if(chosen.Count<minimum&&paused)
                        chosen=new HashSet<string>(Recommended(p,choice,true));
                }
                var endpoints=Nodes;
                foreach(var n in endpoints)
                {
                    string k=Endpoint(n);
                    var owner=PortOwner(n,p);
                    bool valid=(type!="webtls"||n.N("port")==443)&&(!n.B("managed")||n.S("assigned")==""||n.S("assigned")==seed.S("ID"));
                    if(!valid)chosen.Remove(k);
                    var check=Check("edge."+k,k+"   "+n.S("org")+(owner==null?"":"   ·   "+owner.S("Name")+" 使用中"),chosen.Contains(k));
                    check.IsEnabled=valid;
                    check.Click+=delegate
                    {
                        initialized=true;
                        if(check.IsChecked==true)chosen.Add(k);else chosen.Remove(k);
                        describe();
                    };
                    nodes.Children.Add(check);
                }
                foreach(string old in chosen.Where(k=>Node(k)==null).ToList())
                {
                    chosen.Remove(old);
                    nodes.Children.Add(Help("原入口 "+old+" 不在此工作区，已取消勾选。",Orange));
                }
                describe();
            };
            var recommend=Btn("推荐入口",()=>{initialized=false;populate();},"Quiet",null,"editor.recommend");
            proto.SelectionChanged+=delegate{if(!editing&&!imported){initialized=false;}populate();};
            port.TextChanged+=delegate{if(!initialized)populate();};
            domain.TextChanged+=delegate{consent.IsChecked=false;populate();};
            allow.TextChanged+=delegate{describe();};
            populate();
            var list=Scroll(nodes);
            list.MaxHeight=175;
            var form=V(imported?Gap(Note("已载入配置副本。核对入口和目标后，保存为暂停。",true),0,0,0,16):null,
                Field("隧道名称",name),Below(Field("协议与分配方式",proto),16),Below(tip,8),Below(hostFields,16),Below(website,16),
                Below(Columns("* a",T("公网入口",16,Ink,true),recommend),12),Box(list,Paper,10),Below(preview,8),
                Below(Field("允许来源  ·  IP 或 CIDR，多个用逗号分隔",allow),17),Below(privacy,6),Below(proxyField,16));
            Func<string,Task> submit=async action=>
            {
                var p=values();
                p["Port"]=Number(port.Text);
                if(p.B("AutoTLS")&&consent.IsChecked!=true)throw new Notice("请确认管理该域名并同意公开证书申请。");
                p["Edges"]=chosen.ToArray();
                if(p.S("Name").Length==0)throw new Notice("给隧道取一个容易识别的名称。");
                if(chosen.Count==0)throw new Notice("至少选择一个公网入口。");
                if(action=="create"&&detected!=null)
                {
                    if(detected.S("Protocol")!=Protocol(p).ToLowerInvariant()||Target(detected)!=Target(p))
                        throw new Notice("已更改所选服务的地址或协议。请先保存为暂停，核对后再启用。");
                }
                await SaveChange(action,p,action=="create"?detected:null);
            };
            bool activate=!editing&&!imported&&!paused;
            Dialog(editing?"编辑隧道":imported?"导入隧道配置":"新建隧道",form,
                editing?"保存修改":activate?"保存并启用":"保存为暂停",
                ()=>submit(activate?"create":"save"),"保存为暂停",activate?(Func<Task>)(()=>submit("save")):null,name);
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
