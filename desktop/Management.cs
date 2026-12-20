// SPDX-License-Identifier: Apache-2.0
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using Map=System.Collections.Generic.Dictionary<string,object>;

namespace RCFRP
{
    internal partial class Shell
    {
        static string StampText(long ms)
        {
            if(ms<=0)return "尚未检查";
            return DateTimeOffset.FromUnixTimeMilliseconds(ms).LocalDateTime.ToString("yyyy-MM-dd HH:mm:ss");
        }
        static string When(Map v)
        {
            DateTime dt;
            if(DateTime.TryParse(v.S("At"),CultureInfo.InvariantCulture,DateTimeStyles.RoundtripKind,out dt))
                return dt.ToLocalTime().ToString("yyyy-MM-dd HH:mm:ss");
            return v.S("At");
        }
        static TextBlock Subtitle(string title)
        {
            return Gap(T(title,18,Ink,true),0,20,0,11);
        }
        void NetworkAction(string action,string group,string name)
        {
            bool archive=action=="archive";
            Confirm(archive?"归档组织网络":"取回组织网络",archive?
                "归档「"+name+"」会断开中继并在本机保留接入凭据。请先暂停相关隧道，等待会话结束。":
                "将重新连接「"+name+"」的中继。关联隧道会保持暂停，可稍后逐条启用。",archive?"归档网络":"取回网络",async delegate
                {
                    await core.Call("network",new{Action=action,Group=group,Version=editVersion});
                    CloseDialog();
                    if(!archive)page="network";
                    await Refresh(true);
                    Notify(archive?"网络已归档，凭据保存在本机。":"网络已取回，隧道保持暂停。");
                });
        }
        FrameworkElement Networks(StackPanel actions)
        {
            actions.Children.Add(Right(Btn("独立部署",GenerateDialog,"Button",null,"generate")));
            actions.Children.Add(Right(Btn("搭建组织",OrganizationSetup,"Button",null,"org.setup")));
            actions.Children.Add(Btn("打开接入文件",Browse,"Accent","import","join"));
            if(Nodes.Count==0)
                return Empty("中继提供公网入口","有组织发来的接入文件时，打开文件即可。自己有公网服务器时，可选择独立部署或搭建组织。",
                    Flow(Btn("取回已归档的网络",()=>Navigate("archive"))));
            var list=V();
            foreach(var group in Nodes.Where(n=>!ReservedNode(n)).GroupBy(n=>n.S("group")))
            {
                string id=group.Key,org=OrganizationLabel(group.First().S("org"));
                if(org=="")org="独立中继";
                var summary=T(org,20,Ink,true,true);
                var move=id.StartsWith("org-",StringComparison.Ordinal)?Btn("归档网络",()=>NetworkAction("archive",id,org),"Button",null,"retire."+id):null;
                var panel=V(Columns("* a",Right(summary),move),
                    Below(Help(group.Select(v=>v.S("edge")).Distinct().Count()+" 台中继提供 "+group.Count()+" 个入口"),4));
                foreach(var n in group)
                {
                    string key=Endpoint(n);
                    var view=V();
                    foreach(bool udp in new[]{false,true})
                    {
                        var items=Profiles.Where(p=>p.B("Enabled")&&!Visitor(p)&&UDP(p)==udp&&p.Values("Edges").Contains(key)).ToList();
                        bool on=n.B(udp?"udpReady":"ready");
                        bool error=n.S(udp?"udpPhase":"phase")=="error";
                        bool held=n.B("managed")&&n.S("assigned")!="";
                        string label=items.Count==0?(held?"已分配":"空闲"):on?"已注册":error?"注册失败":"注册中";
                        var state=Flag(label,items.Count==0?Text:on?Green:error?Red:Orange);
                        var traffic=Tech("",16,Text,false);
                        live.Add(delegate{
                            var current=Node(key);
                            traffic.Text=current.N(udp?"udpSessions":"sessions")+" 会话   "+Rate(current.D(udp?"udpMbps":"Mbps"))+" Mbps";
                        });
                        var desc=T(items.Count==0?(held?"组织端口已保留":"可用于新隧道"):String.Join("、",items.Select(p=>p.S("Name"))),15,Text);
                        desc.ToolTip=desc.Text;
                        view.Children.Add(Below(Columns("62 98 * a",Badge(udp?"UDP":"TCP"),state,Right(desc),traffic),6));
                    }
                    panel.Children.Add(Gap(Rule(),0,14,0,11));
                    panel.Children.Add(narrow?(FrameworkElement)V(Mono(key,17),view):
                        Columns("205 *",Mono(key,17),view));
                }
                list.Children.Add(Gap(Card(panel),0,0,0,16));
            }
            if(list.Children.Count==0)list.Children.Add(Note("当前网络只有保留入口。请返回隧道查看专属服务。"));
            return list;
        }
        FrameworkElement Archive(StackPanel actions)
        {
            actions.Children.Add(Btn("导入配置",Browse,"Button","import"));
            var archived=V(T("本机存档",20,Ink,true),Below(Help("取回后隧道默认暂停。"),6));
            var old=Profiles.Where(p=>p.B("Archived")).ToList();
            var networks=data.Rows("archives");
            if(old.Count==0&&networks.Count==0)
                archived.Children.Add(Below(Note("暂无归档的网络或隧道。"),16));
            foreach(var entry in networks)
                archived.Children.Add(TableRow(Columns("* a",Right(V(T(entry.S("Name"),17,Ink,true,true),
                    Below(Help("组织网络，含 "+entry.N("Nodes")+" 台中继"),6))),
                    Btn("取回网络",()=>NetworkAction("restore",entry.S("Group"),entry.S("Name")),"Button",null,"recover."+entry.S("Group")))));
            foreach(var item in old)
                archived.Children.Add(TableRow(Columns("* a",Right(V(T(item.S("Name"),17,Ink,true,true),
                    Below(Help(Mode(item)),4),Below(Mono(Target(item)),4))),
                    RunBtn("取回隧道",async ()=>{await SaveChange("unarchive",new Map{{"ID",item.S("ID")}});},"Button",null,"restore."+item.S("ID")))));
            var history=V(T("配置历史",20,Ink,true),Below(Help("保留最近 50 版。恢复时会还原该版本的启用状态。"),6));
            history.Children.Add(Below(Box(Columns("a *",Right(Badge("当前  "+Revision,Ink,Yellow),14),
                V(T(Current.S("Reason"),16,White,true,true),Below(Mono(When(Current),15,White),5))),Coal,16,null,7),16));
            foreach(var item in data.Rows("history"))
                history.Children.Add(TableRow(Columns("68 * a",Tech("V"+item.N("Version"),18),
                    V(T(item.S("Reason"),16,Ink,true,true),Below(Mono(When(item),15),4)),
                    RunBtn("预览",()=>PreviewVersion(item.N("Version")),"Button",null,"preview."+item.N("Version"))),10));
            var saved=Card(archived);
            saved.VerticalAlignment=VerticalAlignment.Top;
            return narrow?(FrameworkElement)V(saved,Below(Card(history),16)):Columns("2* 3*",Right(saved,18),Card(history));
        }
        async Task PreviewVersion(int version)
        {
            var state=await core.Call("history",null) as Map;
            var record=state.Rows("history").FirstOrDefault(v=>v.N("Version")==version);
            if(record==null||state.Obj("current").N("Version")!=Revision)throw new Notice("历史记录已变化，请刷新后再试。");
            var rows=record.Rows("Items");
            var body=V(T(record.S("Reason"),18,Ink,true,true),Below(Help(When(record)+"    共 "+rows.Count+" 条隧道"),6),
                Below(Note("恢复会重新启用当时处于开启状态的隧道。当前配置将作为新历史保留，网络凭据不会改变。",true),16));
            foreach(var p in rows)
                body.Children.Add(Below(Box(V(Columns("* a",T(p.S("Name"),16,Ink,true),Badge(p.B("Archived")?"已归档":p.B("Enabled")?"启用":"暂停")),
                    Below(Help(Mode(p)+"    "+Target(p)+"\n入口    "+String.Join("、",p.Values("Edges"))),6),
                    Visitor(p)?null:Below(Help("允许来源   "+Allow(p)),5)),Paper,14),9));
            Dialog("恢复版本 "+version,body,"确认恢复",async ()=>{await SaveChange("restore",null,null,version);});
        }
        string eventTerm="";
        bool warningsOnly;
        FrameworkElement Events(StackPanel actions)
        {
            actions.Children.Add(Btn("刷新",RefreshPage,"Button","refresh"));
            var events=data.Rows("events");
            var list=V();
            var count=Identify(T("",15,Text,true),"events.count");
            var warnings=Check("events.warnings","仅看警告",warningsOnly);
            Action fill=delegate
            {
                list.Children.Clear();
                var matches=events.AsEnumerable().Reverse().Where(ev=>
                    (!warningsOnly||ev.S("Level")=="warn")&&Contains(ev.S("Endpoint")+" "+ev.S("Message"),eventTerm)).ToList();
                count.Text=matches.Count+" 条记录";
                if(matches.Count==0)list.Children.Add(Note(events.Count==0?"暂无记录。启用隧道后可查看注册结果和连接异常。":"没有匹配的记录，请调整筛选条件。"));
                foreach(var ev in matches)
                {
                    bool warn=ev.S("Level")=="warn";
                    var message=T(ev.S("Message"),15,warn?Red:Ink,false,true);
                    string endpoint=ev.S("Endpoint");
                    var origin=T(endpoint,15,Text,true,true);
                    var time=StampText(ev.L("At"));
                    var stamp=Tech(time.Length>11?time.Substring(11):time,16,Text,false);
                    stamp.ToolTip=time;
                    var content=narrow?(FrameworkElement)V(endpoint==""?null:Gap(origin,0,0,0,5),message):
                        Columns("2* 3*",Right(origin,18),message);
                    list.Children.Add(TableRow(Columns("94 36 *",stamp,Glyph(warn?"alert":"activity",warn?Red:Text,18),content),16));
                }
            };
            warnings.Click+=delegate{warningsOnly=warnings.IsChecked==true;fill();};
            var term=Search("搜索入口或消息",eventTerm,v=>{eventTerm=v;fill();});
            fill();
            var tools=Columns("* a a",Right(WithHint(term,"搜索入口或消息"),24),Right(warnings,24),count);
            return V(tools,Below(Card(list,6),14),Below(Help("仅保留本次运行最近 64 条变化和汇总。不会记录访客 IP、请求内容、文件路径或密钥。")));
        }

        static readonly Dictionary<string,string> Phases=new Dictionary<string,string>{
            {"checking","正在检查"},{"available","发现更新"},{"downloading","正在下载并校验"},{"ready","已准备好"},
            {"waiting","等待空闲安装"},{"installing","安装中"},{"current","已是最新版本"},{"failed","更新失败"},
            {"skipped","已跳过此版本"},{"idle","尚未检查"}
        };
        static readonly string[] PolicyKeys={"auto","notify","fixed"};
        static readonly string[] PolicyLabels={"空闲时自动安装","仅提醒","固定当前版本"};
        void PolicyDialog()
        {
            var policy=Update.Obj("Policy");
            var mode=Select("policy.mode",PolicyLabels,Math.Max(0,Array.IndexOf(PolicyKeys,policy.S("Mode"))));
            var channel=Select("policy.channel",new[]{"稳定版","预览版"},policy.S("Channel")=="preview"?1:0);
            var source=Input(policy.S("Source"),"policy.source",1024);
            var form=V(Field("安装方式",mode),Below(Field("更新通道",channel),16),
                Below(Field("组织镜像  ·  可选",source,"留空使用官方源。镜像只接受不含账号和参数的 HTTPS 目录。"),16),
                Below(Note("切换设置将重新检查版本并清除跳过和延期记录。固定版本时仍可手动检查。")));
            Dialog("更新设置",form,"保存设置",async delegate
            {
                var p=new{Mode=PolicyKeys[mode.SelectedIndex],Channel=channel.SelectedIndex==1?"preview":"stable",Source=source.Text.Trim()};
                await core.Call("update",new{Action="settings",Policy=p});
                CloseDialog();
                await Refresh(true);
                Notify("已保存更新设置");
            });
        }
        async Task UpdateAction(string action)
        {
            await core.Call("update",new{Action=action});
            CloseDialog();
            await Refresh(true);
            Notify(action=="check"?"正在检查签名更新":"已处理更新请求");
        }
        FrameworkElement Settings(StackPanel actions)
        {
            var policy=Update.Obj("Policy");
            string phase=Update.S("Phase"),latest=Update.S("Latest");
            string title;
            if(!Phases.TryGetValue(phase,out title))title="正在准备";
            bool waiting=phase=="waiting",progress=phase=="checking"||phase=="downloading",installing=phase=="installing";
            bool pending=waiting||phase=="ready"||phase=="available"||phase=="skipped";
            int idx=Math.Max(0,Array.IndexOf(PolicyKeys,policy.S("Mode")));
            if(!installing&&!progress)actions.Children.Add(RunBtn(phase=="failed"?"重新检查":"检查更新",()=>UpdateAction("check"),"Accent","refresh","update.check"));
            var card=V(Columns("* a",H(Right(Brand(34,Ink),10),Tech("RCFRP   v"+Program.Version,26)),
                Badge(title,phase=="failed"?Red:phase=="current"?Green:Text,phase=="failed"?SoftRed:phase=="current"?Mint:Cool)),
                Below(Help((Update.L("Checked")>0?"上次检查   "+StampText(Update.L("Checked")):"Windows x64 桌面客户端")+(latest!=""?"    更新源版本   v"+latest:"")),9));
            if(progress)
            {
                var bar=new ProgressBar{Height=8,Minimum=0,Maximum=100,Foreground=Green,IsIndeterminate=phase=="checking"&&SystemParameters.ClientAreaAnimation};
                var label=T("",15,Text);
                live.Add(delegate{
                    bar.Value=Update.N("Progress");
                    label.Text=phase=="checking"?"正在获取发行清单…":bar.Value+"%    "+(Update.L("Received")/1048576.0).ToString("0.0")+" / "+
                        (Update.L("Size")/1048576.0).ToString("0.0")+" MiB";
                });
                card.Children.Add(Below(V(bar,Below(label,7))));
            }
            if(Update.S("Error")!="")card.Children.Add(Below(Note(Update.S("Error"),true)));
            if(Update.S("LastResult")!="")card.Children.Add(Below(Help(Update.S("LastResult"))));
            if(policy.L("DeferUntil")>DateTimeOffset.Now.ToUnixTimeMilliseconds())
                card.Children.Add(Below(Help("延期至 "+StampText(policy.L("DeferUntil")))));
            if(waiting)card.Children.Add(Below(Help("客户端会等待所有会话结束。未保存的编辑也会暂缓安装。")));
            var controls=Flow(
                progress?RunBtn("取消",()=>UpdateAction("cancel")):null,
                pending?RunBtn(waiting?"空闲时立即安装":"安装更新",()=>UpdateAction("install"),"Accent"):null,
                waiting?RunBtn("推迟 24 小时",()=>UpdateAction("later")):null,
                pending&&phase!="skipped"?RunBtn("跳过此版",()=>UpdateAction("skip")):null);
            if(controls.Children.Count!=0)card.Children.Add(Below(controls,15));
            if(pending&&Update.S("Notes")!="")
                card.Children.Add(Below(Help(Update.S("Notes"))));
            var preferences=V(Columns("* a",T("更新策略",19,Ink,true),installing?null:Btn("修改设置",PolicyDialog,"Button","edit","policy")),
                Below(SettingValue("安装方式",PolicyLabels[idx])),
                SettingValue("更新通道",policy.S("Channel")=="preview"?"预览版":"稳定版"),
                SettingValue("下载来源",policy.S("Source")==""?"官方源":"组织镜像"),
                Below(Help("仅安装通过签名和哈希校验的更新。自动模式每 6 小时检查，空闲 60 秒后升级。新版本启动检查失败时自动恢复上一版。")));
            var tray=V(T("窗口与托盘",19,Ink,true),Below(StartupRow(),18),
                Below(Help("关闭窗口后，左键点击托盘图标重新打开，右键管理隧道或退出。")),
                Gap(Rule(),0,18,0,18),T("键盘快捷键",18,Ink,true),
                Below(SettingValue("新建隧道","Ctrl + N")),SettingValue("导入文件","Ctrl + O"),
                SettingValue("搜索","Ctrl + F"),SettingValue("刷新","F5"));
            var options=V(Card(card),Below(Card(preferences),16));
            var tools=Card(tray);
            tools.VerticalAlignment=VerticalAlignment.Top;
            return narrow?(FrameworkElement)V(options,Below(tools,16)):Columns("11* 9*",Right(options,18),tools);
        }
        static FrameworkElement SettingValue(string label,string value)
        {
            return Gap(Columns("* a",Help(label),T(value,15,Ink,true)),0,6,0,6);
        }
    }
}
