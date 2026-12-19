// SPDX-License-Identifier: Apache-2.0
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
        Map Account {get{return data.Obj("account");}}
        Map AccountInfo {get{return Account.Obj("Status");}}
        Map Me {get{return AccountInfo.Obj("User");}}
        bool IsOwner {get{return Account.B("Admin")&&Me.S("Role")=="owner";}}
        string AccountStamp()
        {
            return Account.S("Site")+"/"+Account.S("Code")+"/"+Account.S("Error")+"/"+Account.B("Stored")+"/"+
                Account.B("SignedIn")+"/"+Account.B("Admin")+"/"+Me.S("ID")+"/"+Me.S("Role")+"/"+
                AccountInfo.S("Revision")+"/"+AccountInfo.S("Next");
        }
        static string Level(Map m)
        {
            return m.S("Role")=="owner"?"Owner":m.S("Plan")=="vip"?"VIP":"普通用户";
        }
        static string RoleText(Map m)
        {
            return m.S("Role")=="owner"?"Owner":m.S("Role")=="admin"?"管理员":"成员";
        }
        static string Cap(long n,string suffix){return n==0?"不限":n.ToString("N0")+suffix;}
        static string Usage(long n)
        {
            if(n>=1000000000)return (n/1e9).ToString("0.##")+" GB";
            if(n>=1000000)return (n/1e6).ToString("0.##")+" MB";
            if(n>=1000)return (n/1e3).ToString("0.##")+" KB";
            return n+" B";
        }
        void ReviewInvitation(Map preview)
        {
            var network=preview.Obj("Organization");
            var nodes=network.Rows("Nodes");
            if(nodes.Count==0)throw new Notice("未找到组织节点。");
            if(Account.B("Stored"))
            {
                if(Account.S("Site")!=preview.S("Site"))throw new Notice("请先在「账号与用量」退出当前组织。");
                page="account";Draw(false);Notify("已在当前组织中。");return;
            }
            var body=V(T(network.S("Name"),22,Ink,true,true),Below(Mono("ID  "+preview.S("Site"))),
                Below(Help("核对组织标识和 "+nodes.Count+" 台中继。登录后，组织会获得你的 GitHub 公开用户名和数字 ID。")),
                Below(Note("只在 github.com/login/device 确认自己发起的登录。请勿授权仓库、邮箱或写入权限。"),14));
            int i=0;
            foreach(var n in nodes)body.Children.Add(Below(Box(Columns("98 *",Badge(i++==0?"主节点":"中继"),Mono(n.S("Host")+":"+n.S("Port"))),Paper,14),9));
            Dialog("登录组织网络",body,"使用 GitHub 登录",()=>StartLogin(network));
        }
        async Task StartLogin(Map network)
        {
            await core.Call("organization",new{Action="login",Network=network});
            CloseDialog();page="account";
            if(await Refresh(true)&&Account.S("Code")!="")OpenGitHub();
        }
        void OpenGitHub()
        {
            if(Account.S("Code")=="")return;
            CopyText(Account.S("Code"),new Button());
#if !DESKTOP_TESTS
            try{System.Diagnostics.Process.Start(new System.Diagnostics.ProcessStartInfo("https://github.com/login/device"){UseShellExecute=true});}
            catch(Exception){throw new Notice("可手动打开 https://github.com/login/device 并输入设备码。");}
#endif
            Notify("已复制设备码。只在 GitHub 官方页面确认本次登录。");
        }
        async Task AccountAction(string action)
        {
            await core.Call("organization",new{Action=action});
            CloseDialog();
            if(action=="logout"||action=="forget"){adminData=null;page="account";services=null;choice="";selected="";}
            await Refresh(true);
            Notify(action=="refresh"?"已更新组织信息":action=="cancel"?"已取消登录":action=="forget"?"已清除本机登录":"已退出组织账号");
        }
        async Task SaveInvitation()
        {
            object output=await core.Call("organization",new{Action="invite"});
            if(SaveAs("organization.rcorg","rcorg",Encoding.UTF8.GetBytes(Json.Encode(output))))Notify("已保存组织邀请。成员用自己的 GitHub 账号登录。");
        }
        FrameworkElement AccountPage(StackPanel actions)
        {
            string name=Account.S("Name"),code=Account.S("Code"),error=Account.S("Error");
            if(code!="")
            {
                var time=T("",15,Text);
                live.Add(delegate{var span=Math.Max(0,Account.L("Expires")-DateTimeOffset.Now.ToUnixTimeSeconds());time.Text=(span/60)+" 分 "+(span%60).ToString("00")+" 秒后过期";});
                return Card(V(Columns("* a",Right(T(name,20,Ink,true,true)),Flag("等待授权",Orange)),
                    Below(Help("将设备码填到 github.com/login/device，确认后客户端会自动登录。"),16),
                    Below(Box(Columns("* a",Tech(code,35,White),CopyButton(code,"复制设备码")),Coal,22,null,4),15),
                    Below(time),Below(Flow(Btn("复制并打开 GitHub",OpenGitHub,"Accent","arrow","oauth.open"),
                    RunBtn("取消登录",()=>AccountAction("cancel"),"Button",null,"oauth.cancel")),18),
                    Below(Note("只确认你刚发起的操作。不要把设备码转发给任何人。"),20)),26);
            }
            if(!Account.B("Stored"))
            {
                var pick=Btn("打开组织邀请",Browse,name==""?"Accent":"Button","folder","account.join");
                var login=name==""?null:RunBtn("使用 GitHub 登录",()=>StartLogin(null),"Accent","arrow","oauth.login");
                actions.Children.Add(Btn("搭建组织",OrganizationSetup,"Button",null,"org.setup"));
                return V(error==""?null:Gap(Note(error,true),0,0,0,14),
                    Empty(name==""?"用 GitHub 接入组织":name,name==""?
                        "打开管理员发来的 organization.rcorg，核对组织并登录。管理员分配入口和额度，你只需选择应用。":
                        "已保存组织邀请。使用 GitHub 登录，查看可用隧道和本月流量。",Flow(login,pick)),
                    Below(Card(V(T("只想连接朋友的服务",18,Ink,true),Below(Help("普通地址可以直接填进原应用。Minecraft 玩家只需在多人游戏中添加服务器地址。")))),16));
            }
            actions.Children.Add(RunBtn("刷新用量",()=>AccountAction("refresh"),"Button","refresh","account.refresh"));
            var exit=Btn("退出登录",()=>Confirm("退出组织账号","将断开此组织的所有在线隧道。保留本机配置，重新登录后可恢复。","退出登录",()=>AccountAction("logout")),"Button",null,"account.logout");
            var forget=error==""?null:Btn("仅清除本机登录",()=>Confirm("清除本机登录","服务器上的会话可能仍在有效期内。若设备存在风险，请联系管理员撤销会话。","清除登录",()=>AccountAction("forget")));
            if(!Account.B("SignedIn"))return Card(V(T(name,22,Ink,true,true),Below(Note(error==""?"正在核实 GitHub 身份…":error,error!="")),Below(Flow(exit,forget),16)));
            var limits=AccountInfo.Obj("Limits");
            var total=limits.L("MonthlyGB");
            var used=Tech("",27,White);
            var track=new ProgressBar{Minimum=0,Maximum=100,Height=8,Foreground=Yellow,Background=DarkLine,BorderThickness=new Thickness(0)};
            live.Add(delegate{used.Text=Usage(Me.L("Used"));track.Value=total>0?Math.Min(100,Me.L("Used")/1e7/total):0;});
            var gauge=Box(V(Columns("* a",T("本月已用流量",16,White,true),Tech(Me.S("Month")+"   UTC",15,White)),
                Below(Columns("* a",used,T("月额度   "+Cap(total," GB"),16,White)),18),total==0?null:Below(track,16)),Coal,21,null,4);
            string count=AccountInfo.Rows("Assigned").Count.ToString();
            var info=Card(V(Columns("* a",Right(T("@"+Me.S("Login"),21,Ink,true,true)),Badge(RoleText(Me),Green,Mint)),
                Below(Help(name+"     /     GitHub ID   "+Me.S("ID")),6),Gap(Rule(),0,18,0,15),
                Columns("* * *",V(Help("等级"),Below(T(Level(Me),18,Ink,true),5)),V(Help("单隧道带宽"),Below(Tech(Cap(limits.N("Mbps")," Mbps"),18),5)),
                    V(Help("已分配隧道"),Below(T(count+" / "+Cap(limits.N("Tunnels"),""),18,Ink,true),5)))));
            var views=V(info,Below(gauge,14),Below(Help("上下行流量合并计算。每条隧道的所有中继共用带宽。暂停保留端口和名额，归档后释放。")));
            if(error!="")views.Children.Add(Below(Note(error,true)));
            if(!Me.B("Approved"))views.Children.Add(Below(Note("已提交加入申请，请等待管理员批准。批准后会自动显示可用入口。")));
            if(Me.B("Approved")&&AccountInfo.N("Next")==0)views.Children.Add(Below(Note("暂无新入口，可继续使用已分配的隧道。")));
            if(Account.Rows("Other").Count>0)
            {
                views.Children.Add(Subtitle("其他设备或未关联的隧道"));
                views.Children.Add(Help("已占用组织名额。设备更换或配置丢失后，可在这里收回自己的端口。"));
                foreach(var grant in Account.Rows("Other"))
                {
                    string address=grant.S("Protocol").ToUpperInvariant()+"  "+grant.S("Port");
                    string id=grant.S("ID");
                    long revision=AccountInfo.L("Revision");
                    var release=Btn("释放名额",()=>Confirm("释放自己的端口",
                        "将断开 "+address+" 的在线连接并解除分配。其他成员可能随后取得这个端口。","确认释放",async delegate{
                        await core.Call("organization",new{Action="release",Release=new{ID=id,Revision=revision}});
                        CloseDialog();
                        await Refresh(true);
                        Notify("已释放 "+address+" 的名额");
                    }),"Button",null,"release."+id);
                    views.Children.Add(Below(Card(Columns("* a",Mono(address),release),12),8));
                }
            }
            views.Children.Add(Below(Flow(Me.B("Approved")?Btn("选择本机服务",()=>Navigate("apps"),"Accent","bolt","account.apps"):null,
                Account.B("Admin")?Btn("组织管理",()=>Navigate("admin"),"Ink","admin","account.admin"):null,
                Account.B("Admin")?RunBtn("保存组织邀请",SaveInvitation,"Button","folder","account.invite"):null,exit,forget),20));
            return views;
        }
    }
}
