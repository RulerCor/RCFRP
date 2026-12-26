// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;
using System.Text;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Media;
using Map=System.Collections.Generic.Dictionary<string,object>;

namespace RCFRP
{
    internal partial class Shell
    {
        Map Account {get{return data.Obj("account");}}
        Map AccountInfo {get{return Account.Obj("Status");}}
        Map GitHub {get{return Account.Obj("GitHub");}}
        bool HasGitHub {get{return GitHub.S("Login")!="";}}
        bool UnifiedLogin {get{return Account.B("UnifiedLogin");}}
        static string OrganizationLabel(string name)
        {
            return String.Equals(name,"RCFRP OFFICIAL",StringComparison.OrdinalIgnoreCase)?"默认网络":name;
        }
        Map Special {get{return Profiles.FirstOrDefault(IsSpecial);}}
        bool IsSpecial(Map p)
        {
            return IsOwner&&p.S("ID")!=""&&p.S("ID")==AccountInfo.Obj("OwnerJava").S("ID");
        }
        Map Me {get{return AccountInfo.Obj("User");}}
        bool IsOwner {get{return Account.B("Admin")&&Me.S("Role")=="owner";}}
        string AccountStamp()
        {
            return Account.S("Site")+"/"+Account.S("Code")+"/"+Account.S("Error")+"/"+Account.B("Stored")+"/"+
                Account.B("SignedIn")+"/"+Account.B("Admin")+"/"+Me.S("ID")+"/"+Me.S("Role")+"/"+
                AccountInfo.S("Revision")+"/"+AccountInfo.S("Next")+"/"+GitHub.S("ID")+"/"+GitHub.S("Site")+"/"+AccountInfo.Obj("OwnerJava").S("ID");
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
        string LoginExpiry()
        {
            long expiry=GitHub.L("Expires");
            if(expiry<=0||expiry>253402300799L)return "";
            return "，有效期至 "+DateTimeOffset.FromUnixTimeSeconds(expiry).LocalDateTime.ToString("yyyy-MM-dd HH:mm",CultureInfo.InvariantCulture);
        }
        void PickLoginService()
        {
            var d=new Microsoft.Win32.OpenFileDialog{Title="选择登录服务的 .rcorg 文件",CheckFileExists=true,Multiselect=false,RestoreDirectory=true,
                Filter="登录服务或组织邀请|*.rcorg"};
            if(d.ShowDialog(this)==true)QueueImport(async delegate{
                var file=await core.Call("review",new{Path=d.FileName}) as Map;
                ReviewInvitation(file,true);
            });
        }
        void ReviewInvitation(Map preview,bool identityOnly=false)
        {
            var network=preview.Obj("Organization");
            var nodes=network.Rows("Nodes");
            if(nodes.Count==0)throw new Notice("未找到组织节点。");
            if(Account.B("Stored"))
            {
                if(Account.S("Site")!=preview.S("Site"))throw new Notice("请先在「账号与用量」断开当前组织。");
                page="account";Draw(false);Notify("已在当前组织中。");return;
            }
            var body=V(T(OrganizationLabel(network.S("Name")),22,Ink,true,true),Below(Mono("ID  "+preview.S("Site"))),
                Below(Help("核对组织标识和 "+nodes.Count+" 台中继。登录后，组织会获得你的 GitHub 公开用户名和数字 ID。")),
                Below(Note(HasGitHub?"接入时使用 @"+GitHub.S("Login")+" 的一次性凭证。组织自行审批成员和权限。":
                    "只在 GitHub 官方页面授权公开身份。登录凭证将在这台电脑上加密保存。"),14));
            int i=0;
            foreach(var n in nodes)body.Children.Add(Below(Box(Columns("98 *",Badge(i++==0?"主节点":"中继"),Mono(n.S("Host")+":"+n.S("Port"))),Paper,14),9));
            if(identityOnly)
            {
                Dialog("选择 GitHub 登录服务",body,"登录 GitHub",()=>StartLogin(network,true));
                return;
            }
            if(!HasGitHub)body.Children.Add(Below(RunBtn("仅登录 GitHub，稍后接入",()=>StartLogin(network,true),"Quiet",null,"oauth.only"),12));
            Dialog("接入组织网络",body,HasGitHub?"确认接入":"登录并接入",()=>StartLogin(network));
        }
        void JoinWithCode()
        {
            var code=Input("","organization.code",1024);
            AutomationProperties.SetName(code,"RCU 组织码");
            Dialog("输入组织码",V(T("RCU 组织码",16,Ink,true),Below(code,8),
                Below(Help("粘贴管理员发给你的组织码。下一步核对组织和中继。"))),
                "核对组织",async delegate{
                    var preview=await core.Call("organization",new{Action="resolve-code",Code=code.Text.Trim()}) as Map;
                    ReviewInvitation(preview);
                },first:code);
        }
        async Task StartLogin(Map network,bool identityOnly=false)
        {
            Exception problem=null;
            try{await core.Call("organization",new{Action=identityOnly?"github":"login",Network=network});}
            catch(Notice e){problem=e;}
            if(problem!=null)
            {
                bool saved=HasGitHub;
                await Refresh(true);
                if(saved&&!HasGitHub){CloseDialog();page="account";Draw(false);}
                throw problem;
            }
            CloseDialog();page="account";
            if(!await Refresh(true))return;
            if(Account.S("Code")!="")OpenGitHub();
            else if(Special!=null)ShowSpecial();
            else if(Account.B("SignedIn")&&Me.B("Approved")&&Nodes.Count>0)
            {
                page="apps";services=null;Draw(false);ScheduleDiscover();
            }
        }
        void ShowSpecial()
        {
            selected=Special.S("ID");filter="";page="tunnels";Draw(false);
        }
        void OpenGitHub()
        {
            if(Account.S("Code")=="")return;
            bool copied=TryCopy(Account.S("Code")),opened=false;
#if DESKTOP_TESTS
            DevicePageOpens++;
            opened=!BrowserBlocked;
#else
            try
            {
                using(System.Diagnostics.Process.Start(new System.Diagnostics.ProcessStartInfo("https://github.com/login/device"){UseShellExecute=true})){}
                opened=true;
            }
            catch(Exception){/* Keep the selectable code and official address on screen. */}
#endif
            Notify(opened?(copied?"已复制设备码，请在 GitHub 页面粘贴。":"已打开 GitHub。剪贴板正忙，请手动输入上方设备码。"):
                (copied?"已复制设备码。请手动打开 github.com/login/device。":"请打开 github.com/login/device，手动输入上方设备码。"),!opened);
        }
        async Task AccountAction(string action)
        {
            await core.Call("organization",new{Action=action});
            CloseDialog();
            if(action=="logout"||action=="forget"||action=="leave"){adminData=null;page="account";services=null;choice="";selected="";}
            await Refresh(true);
            Notify(action=="refresh"?"已更新组织信息":action=="cancel"?"已取消登录":action=="forget"?"已清除本机登录":
                action=="leave"?"已断开组织，保留 GitHub 登录。":"已退出登录");
        }
        async Task SaveInvitation()
        {
            object output=await core.Call("organization",new{Action="invite"});
            if(SaveAs("organization.rcorg","rcorg",Encoding.UTF8.GetBytes(Json.Encode(output))))Notify("已保存组织邀请。成员用自己的 GitHub 账号登录。");
        }
        FrameworkElement AccountPage(StackPanel actions)
        {
            string name=OrganizationLabel(Account.S("Name")),code=Account.S("Code"),error=Account.S("Error");
            if(code!="")
            {
                var time=T("",15,Text);
                var field=SelectableText(code,"oauth.code");
                field.FontSize=compact?23:29;
                field.FontWeight=FontWeights.Bold;
                field.FontFamily=Code;
                AutomationProperties.SetName(field,"GitHub 设备码");
                field.HorizontalContentAlignment=HorizontalAlignment.Center;
                field.Height=56;
                field.VerticalContentAlignment=VerticalAlignment.Center;
                live.Add(delegate{var span=Math.Max(0,Account.L("Expires")-DateTimeOffset.Now.ToUnixTimeSeconds());time.Text=(span/60)+" 分 "+(span%60).ToString("00")+" 秒后过期";});
                var signIn=Card(V(Columns("* a",Right(T(UnifiedLogin?"GitHub 登录":name,20,Ink,true,true)),Flag("等待授权",Orange)),
                    Below(Help("将设备码填到 github.com/login/device，确认后客户端会自动登录。"),16),
                    Below(Box(Columns("* a",Right(field,14),Btn("复制设备码",delegate{
                        if(TryCopy(code))Notify("已复制设备码，请在 GitHub 页面粘贴。");
                        else{field.Focus();field.SelectAll();Notify("已选中设备码，可以直接输入到 GitHub 授权页。");}
                    },"Button",null,"oauth.copy")),Coal,18,null,4),15),
                    Below(time),Below(Flow(Btn("打开 GitHub 授权页",OpenGitHub,"Accent","arrow","oauth.open"),
                    RunBtn("取消登录",()=>AccountAction("cancel"),"Button",null,"oauth.cancel")),18),
                    Below(Note("只确认你刚发起的操作。不要把设备码转发给任何人。"),20)),26);
                signIn.MaxWidth=720;
                signIn.VerticalAlignment=VerticalAlignment.Top;
                return Below(signIn,shortWindow?0:32);
            }
            var exit=Btn(HasGitHub?"退出 GitHub":"退出登录",()=>Confirm("退出登录",
                "断开本机的组织隧道并注销登录凭证。隧道设置仍会保留。","退出登录",()=>AccountAction("logout"),true),"Button",null,"account.logout");
            var forget=error==""?null:Btn("仅清除本机登录",()=>Confirm("清除本机登录","服务器上的会话可能仍在有效期内。若设备存在风险，请联系管理员撤销会话。","清除登录",()=>AccountAction("forget"),true));
            if(!Account.B("Stored"))
            {
                var enter=Btn("输入组织码",JoinWithCode,"Accent",null,"account.join-code");
                var pick=Btn("打开组织邀请",Browse,"Button","folder","account.join");
                actions.Children.Add(Btn("搭建组织",OrganizationSetup,"Button",null,"org.setup"));
                var warning=error==""?null:Gap(Note(error,true),0,0,0,14);
                if(HasGitHub)
                {
                    var connect=name==""?null:RunBtn("接入组织",()=>StartLogin(null),"Accent","arrow","account.connect");
                    return V(warning,Card(V(Columns("* a",Right(T("@"+GitHub.S("Login"),23,Ink,true,true)),Badge("GitHub 已登录",Green,Mint)),
                        Below(Help("GitHub ID   "+GitHub.S("ID")+(UnifiedLogin?"":"\n登录服务   "+GitHub.S("Provider"))),8),
                        Below(Help("登录凭证已在此设备加密保存"+LoginExpiry()+"。接入受信任的组织时会自动识别身份。"),8))),
                        Below(Card(V(T(name==""?"选择组织":name,20,Ink,true,true),Below(Help("组织会确认你的等级和管理权限。之前已启用的隧道会尝试重新连接。")),
                            Below(Flow(enter,connect,pick),15))),14),Below(Flow(exit,forget),15));
                }
                var login=name==""&&!UnifiedLogin?Btn("登录 GitHub",PickLoginService,"Accent","arrow","oauth.login"):
                    RunBtn("登录 GitHub",()=>StartLogin(null,true),"Accent","arrow","oauth.login");
                var join=name==""?null:RunBtn("登录并接入",()=>StartLogin(null),"Button",null,"account.connect");
                return V(warning,Empty("登录 GitHub",UnifiedLogin?"登录凭证仅在本机加密保存。":name==""?
                    "首次使用请选取管理员提供的 .rcorg 作为登录服务。可以先保存身份，稍后再接入组织。":
                    "登录服务   "+name+"    "+Account.S("Site")+"\n仅授权公开身份，登录凭证会加密保存在当前 Windows 账号下。",Flow(enter,login,join,pick)),
                    Below(Heading("如何访问朋友的服务？","普通地址直接填入原应用。Minecraft 玩家在多人游戏中添加服务器地址即可。",16),16));
            }
            actions.Children.Add(RunBtn("刷新用量",()=>AccountAction("refresh"),"Button","refresh","account.refresh"));
            if(!Account.B("SignedIn"))return Card(V(T(name,22,Ink,true,true),Below(Note(error==""?"正在核实 GitHub 身份…":error,error!="")),Below(Flow(exit,forget),16)));
            var limits=AccountInfo.Obj("Limits");
            var total=limits.L("MonthlyGB");
            var used=Tech("",32,White);
            var track=new ProgressBar{Minimum=0,Maximum=100,Height=8,Foreground=Yellow,Background=DarkLine,BorderThickness=new Thickness(0)};
            live.Add(delegate{used.Text=Usage(Me.L("Used"));track.Value=total>0?Math.Min(100,Me.L("Used")/1e7/total):0;});
            var gauge=Box(V(Columns("* a",T("本月已用流量",16,White,true),Tech(Me.S("Month")+"   UTC",15,White)),
                Below(Columns("* a",used,T("月额度   "+Cap(total," GB"),16,White)),18),total==0?null:Below(track,16)),Coal,21,null,10);
            string count=(AccountInfo.Rows("Assigned").Count+(Special==null?0:1)).ToString();
            var info=Card(V(Columns("* a",Right(T("@"+Me.S("Login"),21,Ink,true,true)),Badge(RoleText(Me),Green,Mint)),
                Below(Help(name+"    GitHub ID   "+Me.S("ID")),6),Gap(Rule(),0,18,0,15),
                Columns("* * *",V(Help("等级"),Below(T(Level(Me),18,Ink,true),5)),V(Heading("单隧道带宽","所有中继共享带宽，上下行流量合并计算。",15),Below(Tech(Cap(limits.N("Mbps")," Mbps"),18),5)),
                    V(Heading("已分配隧道","暂停保留端口和名额，归档后释放。",15),Below(T(count+" / "+Cap(limits.N("Tunnels"),""),18,Ink,true),5)))));
            var views=V(compact?(FrameworkElement)V(info,Below(gauge,14)):Columns("11* 10*",Right(info,16),gauge));
            if(Special!=null)views.Children.Add(Below(Card(Columns("* a",Right(Heading("Minecraft Java · 专属","暂停时保留入口和名额。",17),12),
                Btn("查看",ShowSpecial,"Accent",null,"account.special")),16),14));
            if(error!="")views.Children.Add(Below(Note(error,true)));
            if(!Me.B("Approved"))views.Children.Add(Below(Note("已提交加入申请，请等待管理员批准。批准后会自动显示可用入口。")));
            if(Me.B("Approved")&&AccountInfo.N("Next")==0)views.Children.Add(Below(Note("暂无新入口，可继续使用已分配的隧道。")));
            if(Account.Rows("Other").Count>0)
            {
                views.Children.Add(Below(Heading("其他设备或未关联的隧道","这些隧道仍占用名额。更换设备或丢失配置后，可在这里收回端口。",17),18));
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
                    },true),"Button",null,"release."+id);
                    views.Children.Add(Below(TableRow(Columns("* a",Mono(address),release),12),2));
                }
            }
            views.Children.Add(Below(Flow(Me.B("Approved")?Btn("发布本机服务",()=>Navigate("apps"),"Accent","bolt","account.apps"):null,
                Account.B("Admin")?Btn("组织管理",()=>Navigate("admin"),"Ink","admin","account.admin"):null,
                Account.B("Admin")?RunBtn("保存组织邀请",SaveInvitation,"Button","folder","account.invite"):null,
                HasGitHub?Btn("断开组织",()=>Confirm("断开组织","断开这台电脑上的组织连接并保留 GitHub 登录。重新接入时会尝试恢复已启用的隧道。","断开组织",()=>AccountAction("leave"),true),"Button",null,"account.leave"):null,
                exit,forget),20));
            return views;
        }
    }
}
