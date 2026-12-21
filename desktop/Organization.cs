// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;
using System.Text;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;
using Map=System.Collections.Generic.Dictionary<string,object>;

namespace RCFRP
{
    internal partial class Shell
    {
        Map adminData;
        string memberFilter="";
        void OrganizationSetup()
        {
            var name=Input("","org.name",48);
            var hosts=Input("","org.hosts",2048);
            var owner=Input("","org.owner",19);
            var client=Input("","org.client",40);
            var control=Input("18443","org.control",5);
            var pool=Input("20000-20099","org.pool",1024);
            var form=V(Field("组织名称",name),Below(Field("中继 IPv4 地址",hosts,"用逗号分隔。第一台兼任 Hub，统一管理中继、账号和配额。")),
                Below(Field("Owner 的 GitHub 数字 ID",owner,"填写个人账户的公开数字 ID。")),
                Below(UnifiedLogin?(FrameworkElement)Help("成员使用同一个 GitHub 登录服务。此 Hub 按账号审批并为不同设备建立独立会话。"):
                    Field("GitHub OAuth Client ID",client,"在 GitHub 为本组织注册专用应用并开启 Device Flow。这里只使用公开 Client ID。")),
                Below(Columns("* 2*",Right(Field("控制端口",control)),Field("业务端口池",pool))),
                Below(Note("将每个 server-N 目录单独部署到对应中继，只向成员分发 organization.rcorg。部署包内含私钥，勿公开。",true)));
            Dialog("搭建 GitHub 组织网络",form,"保存部署包",async delegate {
                long id;
                if(!Int64.TryParse(owner.Text.Trim(),out id)||id<1)throw new Notice("请核对 Owner 的 GitHub 数字 ID。");
                var spec=new{Name=name.Text.Trim(),Hosts=String.Join(",",Parts(hosts.Text)),Pool=pool.Text.Trim(),Control=Number(control.Text,1024),OwnerID=id,ClientID=client.Text.Trim()};
                string output=await core.Call("organization",new{Action="bundle",Setup=spec}) as string;
                if(SaveAs("RCFRP-Organization.zip","zip",Convert.FromBase64String(output))){CloseDialog();Notify("已保存部署包。请按服务器编号安装中继。");}
            },null,null,name);
        }
        async Task ReadMembers()
        {
            if(!Account.B("Admin")){adminData=null;return;}
            try{adminData=await core.Call("organization",new{Action="members"}) as Map;}
            catch(Notice){adminData=null;Draw(true);throw;}
            if(page=="admin")Draw(true);
        }
        async Task SendChange(Map item)
        {
            if(!Account.B("Admin")||adminData==null)throw new Notice("需要组织管理权限。");
            item["Revision"]=adminData.L("Revision");
            await core.Call("organization",new{Action="manage",Change=item});
            CloseDialog();
            await Refresh(false);
            await ReadMembers();
            Notify("已更新组织设置");
        }
        static int Quantity(TextBox field,int max)
        {
            int v;
            if(!Int32.TryParse(field.Text.Trim(),out v)||v<0||v>max)throw new Notice("请填写 0 至 "+max+" 的整数。");
            return v;
        }
        void PlanEditor(string key,string label,Map limits)
        {
            if(!IsOwner)return;
            var speed=Input(limits.S("Mbps"),"plan.mbps",7);
            var num=Input(limits.S("Tunnels"),"plan.count",5);
            var month=Input(limits.S("MonthlyGB"),"plan.gb",9);
            var form=V(Field("单隧道带宽（Mbps）",speed,"同一隧道的全部连接、入口和方向共享。"),
                Below(Field("每个账号的隧道数量",num,"暂停也占用名额，归档后释放。"),16),
                Below(Field("每月总流量（GB）",month,"按 UTC 自然月统计。1 GB 为 10 亿字节。"),16),
                Below(Note("0 表示该项不限。修改会影响此等级的所有成员，可能让已连接的隧道重新注册。",true),16));
            Dialog("调整"+label+"额度",form,"保存额度",()=>SendChange(new Map{{"Action","limits"},{"Plan",key},
                {"Limits",new{Mbps=Quantity(speed,1000000),Tunnels=Quantity(num,65535),MonthlyGB=Quantity(month,100000000)}}}),null,null,speed);
        }
        FrameworkElement PlanCard(string key,string label,Map limits)
        {
            var button=IsOwner?Btn("调整",()=>PlanEditor(key,label,limits),"Quiet",null,"limits."+key):null;
            return V(Columns("* a",T(label,17,Ink,true),button),
                Below(Tech(Cap(limits.N("Mbps")," Mbps"),24),8),
                Below(Help("隧道  "+Cap(limits.N("Tunnels")," 条")+"     每月  "+Cap(limits.L("MonthlyGB")," GB")),6));
        }
        static string RoleAndPlan(Map u)
        {
            return u.S("Role")=="owner"?"Owner":RoleText(u)+"    "+Level(u);
        }
        void MemberDialog(Map u)
        {
            string role=u.S("Role");
            bool admin=role=="admin",disabled=u.B("Disabled");
            bool can=role!="owner"&&Me.L("ID")!=u.L("ID")&&(IsOwner||role=="member");
            Func<string,Map> action=a=>new Map{{"Action",a},{"Target",u.L("ID")}};
            string user="@"+u.S("Login");
            var list=V(T(user,22,Ink,true,true),Below(Help("GitHub ID   "+u.S("ID")+"    "+RoleAndPlan(u))),
                Below(Help("本月已用  "+Usage(u.L("Used"))),5));
            if(can)
            {
                var plan=action("plan");plan["Plan"]=u.S("Plan")=="vip"?"standard":"vip";
                var promote=action("role");promote["Role"]=admin?"member":"admin";
                var block=action("disable");block["Enabled"]=!disabled;
                var controls=Flow(!disabled&&!u.B("Approved")?RunBtn("批准加入",()=>SendChange(action("approve")),"Accent",null,"member.approve"):null,
                    !disabled?RunBtn(u.S("Plan")=="vip"?"调为普通用户":"设为 VIP",()=>SendChange(plan),"Button",null,"member.plan"):null,
                    IsOwner&&!disabled&&u.B("Approved")?Btn(admin?"撤销管理":"授予管理",()=>{
                        CloseDialog();
                        Confirm("变更管理权限",admin?"撤销 "+user+" 的管理权限。":"允许 "+user+" 审批成员、分配普通或 VIP 等级、停用成员及收回隧道。","确认变更",()=>SendChange(promote));
                    },"Button",null,"member.role"):null,
                    !disabled?Btn("撤销会话",()=>{CloseDialog();Confirm("撤销会话",user+" 的所有设备需要重新登录，当前连接将断开。","撤销会话",()=>SendChange(action("revoke")),true);}):null,
                    Btn(disabled?"恢复账号":"停用账号",()=>{
                        CloseDialog();Confirm(disabled?"恢复账号":"停用账号",disabled?"允许 "+user+" 重新登录。":"撤销 "+user+" 的会话并暂停所有隧道，保留端口分配。","确认",()=>SendChange(block),!disabled);
                    },"Button",null,"member.block"));
                list.Children.Add(Below(controls,19));
            }
            list.Children.Add(Subtitle("已分配隧道"));
            var grants=adminData.Rows("Tunnels").Where(t=>t.L("UserID")==u.L("ID")).ToList();
            if(grants.Count==0)list.Children.Add(Help("尚未分配入口。"));
            foreach(var t in grants)
            {
                var release=action("release");release["ID"]=t.S("ID");
                string endpoint=t.S("Protocol").ToUpperInvariant()+"   "+t.S("Port");
                list.Children.Add(Below(Box(Columns("* a",Mono(endpoint),can?Btn("收回",()=>{
                    CloseDialog();Confirm("收回端口","释放 "+user+" 的 "+endpoint+" 并断开隧道。其他成员随后可获得这个端口。","收回端口",()=>SendChange(release),true);
                }):null),Paper,12),8));
            }
            Dialog("成员信息",list,null,null);
        }
        async Task HubPanel()
        {
            await ReadMembers();
            if(adminData==null||!Account.B("Admin"))return;
            var nodes=adminData.Rows("Relays");
            var list=V(Columns("* a",T(Account.S("Name"),19,Ink,true,true),
                Badge(nodes.Count(n=>n.B("Online"))+" / "+nodes.Count+" 在线",Ink,Yellow)),
                Below(Help("第一台兼任组织 Hub。各中继独立转发流量，每 8 秒向 Hub 报告一次状态。"),10));
            foreach(var n in nodes)
            {
                int id=n.N("Number");
                bool online=n.B("Online"),accept=n.B("Accepting");
                var address=n.S("Address");
                var label=H(Right(Badge(id==1?"Hub  +  中继 01":"中继  "+id.ToString("00"),id==1?White:Ink,id==1?Coal:Cool)),Flag(online?"在线":"心跳超时",online?Green:Red));
                var button=IsOwner?Btn(accept?"暂停接入":"恢复接入",delegate {
                    CloseDialog();
                    Confirm((accept?"暂停":"恢复")+"中继 "+id+" 的新隧道",
                        address+"\n"+(accept?"当前隧道及其业务连接继续运行。新建和断线重连的隧道暂时无法在该节点注册。":"允许已授权的发布者在这台中继注册隧道。"),
                        accept?"暂停接入":"恢复接入",()=>SendChange(new Map{{"Action","relay"},{"Node",id},{"Enabled",!accept}}));
                },"Button",null,"relay."+id):null;
                var summary=V(Columns("* a",label,button),
                    Below(Mono(address,17),8),
                    Below(Help((accept?"接受新隧道":"已暂停新隧道")+"    "+(n.S("Version")==""?"等待上报":"v"+n.S("Version"))),5));
                if(n.L("Seen")>0)
                {
                    var metrics=Columns("8* 7* 13*",V(Tech(n.S("Listeners"),24),Help("已注册隧道")),
                        V(Tech(n.S("Active"),24),Help("会话")),V(Tech(Usage(n.L("Traffic")),24),Help("本次启动后转发")));
                    summary.Children.Add(Below(metrics,14));
                    summary.Children.Add(Below(Help("最近上报    "+StampText(n.L("Seen")*1000)),11));
                }
                list.Children.Add(Below(Box(summary,Paper,16,null,8),14));
            }
            list.Children.Add(Below(Note("在线表示控制连接正常。公网访问还取决于防火墙、隧道注册和目标服务。"),16));
            Dialog("Hub 与中继节点",list,null,null,"刷新状态",HubPanel);
        }

        FrameworkElement AdminPage(StackPanel actions)
        {
            if(!Account.B("Admin"))return Note("当前账号无管理权限。");
            actions.Children.Add(Right(RunBtn("导出邀请",SaveInvitation,"Button","folder","admin.invite")));
            actions.Children.Add(RunBtn("刷新成员",ReadMembers,"Button","refresh","admin.refresh"));
            if(adminData==null)return Card(Help("正在核实组织权限并读取成员…"));
            var plans=adminData.Obj("Plans");
            var members=adminData.Rows("Users").OrderBy(u=>u.B("Disabled")?2:u.B("Approved")?1:0).ToList();
            int count=members.Count(u=>!u.B("Approved")&&!u.B("Disabled"));
            bool open=adminData.B("AutoApprove");
            var join=IsOwner?Btn(open?"改为审批":"自动批准",()=>{
                Confirm("设置加入方式",open?"新成员需要由 Owner 或管理员批准后才能开通隧道。":"持有邀请的 GitHub 用户登录后可直接获得普通用户额度。请只把邀请交给可信成员。","保存设置",
                    ()=>SendChange(new Map{{"Action","onboarding"},{"Enabled",!open}}));
            },"Button",null,"admin.join"):null;
            var title=V(T(Account.S("Name"),19,Ink,true,true),Below(Help(members.Count+" 位成员，"+count+" 位待批准。共 "+
                adminData.Rows("Tunnels").Count+" 条隧道。"+(open?"新成员自动批准":"新成员需审批")),7));
            var nodes=adminData.Rows("Relays");
            var hub=RunBtn("节点  "+nodes.Count(n=>n.B("Online"))+" / "+nodes.Count,HubPanel,"Button",null,"admin.nodes");
            var tools=Flow(hub,join);
            var list=V(Card(narrow?(FrameworkElement)V(title,Below(tools,12)):Columns("* a",Right(title),tools),17));
            var basePlan=PlanCard("standard","普通用户",plans.Obj("Standard"));
            var vip=PlanCard("vip","VIP",plans.Obj("VIP"));
            var owner=PlanCard("owner","Owner",plans.Obj("Owner"));
            Func<Border> divider=()=>new Border{Background=Line,Width=1,Margin=new Thickness(16,0,16,0)};
            list.Children.Add(Below(Card(Columns("* a * a *",basePlan,divider(),vip,divider(),owner),18),12));
            var rows=new StackPanel();
            Action fill=delegate{
                rows.Children.Clear();
                foreach(var u in members.Where(x=>Contains(x.S("Login")+" "+x.S("ID")+" "+Level(x)+" "+RoleText(x),memberFilter)))
                {
                    var user=u;
                    bool pending=!u.B("Approved"),disabled=u.B("Disabled");
                    var nick=T("@"+u.S("Login"),16,Ink,true);nick.ToolTip="GitHub ID   "+u.S("ID");
                    var who=V(nick,Below(Help(RoleAndPlan(u)),4));
                    var state=Flag(disabled?"已停用":pending?"待批准":"可用",disabled?Red:pending?Orange:Green);
                    var sessions=adminData.Rows("Tunnels").Count(t=>t.L("UserID")==u.L("ID"));
                    var view=Columns("13* 8* 8* a",Right(who),state,V(Mono(Usage(u.L("Used")),15),Below(Help(sessions+" 条隧道"),4)),
                        Btn("查看",()=>MemberDialog(user),"Button",null,"member."+u.S("ID")));
                    rows.Children.Add(TableRow(view,12));
                }
                if(rows.Children.Count==0)rows.Children.Add(Below(Help("未找到符合条件的成员。")));
            };
            var term=Search("搜索 GitHub 用户、ID 或等级",memberFilter,text=>{memberFilter=text;fill();});
            fill();
            list.Children.Add(Below(WithHint(term,"搜索 GitHub 用户、ID 或等级"),17));
            list.Children.Add(Below(Box(rows,White,6,null,9),10));
            var changes=adminData.Rows("Audit");
            if(changes.Count>0)
            {
                list.Children.Add(Subtitle("管理记录"));
                foreach(var ev in changes.AsEnumerable().Reverse().Take(12))
                {
                    var actor=members.FirstOrDefault(x=>x.L("ID")==ev.L("Actor"));
                    var target=members.FirstOrDefault(x=>x.L("ID")==ev.L("Target"));
                    var text="@"+actor.S("Login",ev.S("Actor"))+"   "+AuditName(ev.S("Action"))+(target==null?"":"   @"+target.S("Login"));
                    list.Children.Add(Below(Columns("172 *",Mono(StampText(ev.L("At")*1000),14),Help(text)),7));
                }
            }
            return list;
        }
        static string AuditName(string text)
        {
            switch(text.Split(' ')[0])
            {
                case "pause":return "暂停新隧道　中继 "+text.Split(' ').Last();
                case "resume":return "恢复新隧道　中继 "+text.Split(' ').Last();
                case "role":return "修改管理权限";
                case "login":return "首次登录或变更用户名";
                case "limits":return "修改等级额度";
                case "plan":return "调整用户等级";
                case "disable":return "修改账号状态";
                case "approve":return "批准加入";
                case "release":return "收回端口";
                case "tunnels":return "调整端口分配";
                case "onboarding":return "修改加入方式";
                case "revoke":return "撤销设备会话";
                default:return "更新状态";
            }
        }
    }
}
