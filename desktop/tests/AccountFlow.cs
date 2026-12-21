// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using System.Windows.Automation;
using System.Windows.Controls;
using Map=System.Collections.Generic.Dictionary<string,object>;

namespace RCFRP
{
    // Only built into Desktop.Tests. The organization bundle is still produced
    // by the real core and all other workspace calls use its anonymous pipes.
    internal sealed class AccountFixture : ICore
    {
        readonly ICore source;
        internal string Role="";
        internal bool Accepting=true;
        internal int Revision=5, OwnerTunnels=0;
        internal Map Last;
        internal bool Approved,Released,Remembered,Reserved,Running;
        internal int Challenges;
        const string SpecialId="java.00112233445566778899aabbccddeeff";
        internal AccountFixture(ICore real){source=real;}
        internal Map Preview()
        {
            return Json.Read(Json.Encode(new{Site="5f4918abc2da857cc8ef2aed",Organization=new{Name="示例工作室",Schema=1,
                Nodes=new[]{new{Host="192.0.2.10",Port=18443},new{Host="192.0.2.11",Port=18443}}}}));
        }
        Map State()
        {
            bool signed=Role=="owner"||Role=="member"||Role=="admin";
            var standard=new{Mbps=10,Tunnels=1,MonthlyGB=100};
            var vip=new{Mbps=25,Tunnels=2,MonthlyGB=500};
            var owner=new{Mbps=0,Tunnels=OwnerTunnels,MonthlyGB=0};
            var me=new{Role=Role,Plan="vip",Login="demo-host",ID=101,Approved=signed,Month=DateTime.UtcNow.ToString("yyyy-MM"),Used=156700000000L};
            var pending=new{Role="member",Plan="standard",Login="demo-studio",ID=102,Approved=Approved};
            var other=new{Role="member",Plan="vip",Login="demo-player",ID=103,Approved=true,Used=2700000000L};
            var assignment=new{ID="example-tunnel-101",Protocol="tcp",UserID=101,Port=20360};
            var relays=new[]{1,2,3}.Select(i=>new{Number=i,Address="192.0.2."+(9+i)+":18443",Version=Program.Version,Seen=DateTimeOffset.UtcNow.ToUnixTimeSeconds()-3,
                Category=i==3?"中国香港":"中国大陆",Region=i==3?"香港":"上海 "+i,
                Active=i==1?6:9,Traffic=1000000000L*(12+i),Listeners=1,Online=true,Accepting=i==1||Accepting}).ToArray();
            var pool=new{Ranges=new[]{new{First=20000,Last=20004}},Free=new[]{new{First=20000,Last=20001},new{First=20003,Last=20004}}};
            var status=new{OwnerJava=Reserved&&Role=="owner"?new{ID=SpecialId,Port=25565}:null,User=me,Limits=Role=="owner"?owner:vip,Assigned=new[]{assignment},Revision=Revision,Next=20000,Relays=relays,PortPool=pool};
            var view=new{Revision=Revision,Relays=relays,Plans=new{Standard=standard,VIP=vip,Owner=owner},Users=new object[]{me,pending,other},
                Tunnels=new[]{assignment},Audit=new[]{new{Action="approve",At=DateTimeOffset.UtcNow.ToUnixTimeSeconds(),Actor=101,Target=103}}};
            var account=new{GitHub=Remembered?new{Login="demo-host",ID=101,Site=Preview().S("Site"),Provider="示例工作室",Expires=DateTimeOffset.Now.AddDays(30).ToUnixTimeSeconds()}:null,Other=Role=="member"&&!Released?new object[]{assignment}:new object[0],Admin=Role=="owner"||Role=="admin",Name="示例工作室",Site=Preview().S("Site"),Status=status,
                SignedIn=signed,Stored=signed,Code=Role=="device"?"DEMO-CODE":"",Expires=DateTimeOffset.UtcNow.ToUnixTimeSeconds()+800};
            return Json.Read(Json.Encode(new{view,account}));
        }
        public async Task<object> Call(string name,object body)
        {
            if(name=="organization")
            {
                var input=Json.Read(Json.Encode(body));
                switch(input.S("Action"))
                {
                    case "refresh":return null;
                    case "release":Released=input.Obj("Release").S("ID")=="example-tunnel-101";return null;
                    case "members":return State().Obj("view");
                    case "github":Challenges++;Role="device";return null;
                    case "login":if(Remembered){Role="owner";return null;}Challenges++;Role="device";return null;
                    case "logout":Remembered=false;goto case "cancel";
                    case "leave":case "cancel":Role="out";return null;
                    case "manage":
                        Last=input.Obj("Change");
                        if(Last.N("Revision")!=Revision)throw new Exception("stale admin form");
                        Revision++;
                        if(Last.S("Action")=="approve")Approved=true;
                        if(Last.S("Action")=="relay")Accepting=Last.B("Enabled");
                        return null;
                    case "bundle":break;
                    default:throw new Exception("unexpected action");
                }
            }
            if(name=="change"&&Reserved&&Role=="owner")
            {
                var change=Json.Read(Json.Encode(body));
                if(change.Obj("Item").S("ID")!=SpecialId)throw new Exception("owner profile");
                Running=change.S("Action")=="start";
                Revision++;
                return null;
            }
            object reply=await source.Call(name,body);
            if(name=="status"&&Role!="")
            {
                var state=(Map)reply;
                state["account"]=State().Obj("account");
                if(Role=="owner"&&Reserved)
                {
                    var edges=new[]{"192.0.2.10:25565","192.0.2.11:25565"};
                    var p=new{ID=SpecialId,Scope="github-fixture-101",Mode="auto",Name="Minecraft Java · 专属",Port=25565,Enabled=Running,Edges=edges};
                    var view=Json.Read(Json.Encode(new{current=new{Version=Revision,Items=new[]{p}},
                        nodes=new[]{25565,20000}.SelectMany(port=>(port==25565?new[]{10,11}:new[]{10,11,12}).Select(i=>
                            new{managed=true,org="示例工作室",group="github-fixture-101",edge="192.0.2."+i,port,assigned=port==25565?SpecialId:"",
                                reserved=port==25565,player="rcfrp.192-0-2-"+i+".sslip.io",phase=Running&&port==25565?"running":"idle",
                                ready=Running&&port==25565,sessions=Running&&port==25565?15:0})).ToArray()}));
                    state["current"]=view.Obj("current");state["nodes"]=view.Value("nodes");
                    state["ports"]=new Map{{"25565",true}};
                }
            }
            return reply;
        }
    }
    internal partial class Shell
    {
        async Task TestAccount()
        {
            var fixture=(AccountFixture)core;
            await Click("nav.account");
            await Snap("26-account-start");
            await Click("org.setup");
            Type("org.name","示例工作室");Type("org.hosts","192.0.2.10,192.0.2.11");
            Type("org.owner","101");Type("org.client","OAuthFixtureApplication");
            Type("org.pool","20000-24999,26000-30999");
            await Snap("27-org-setup");
            Saved=null;
            await Click("dialog.submit");
            Require(!InDialog&&Saved!=null&&Saved[0]==80&&Saved[1]==75,"real organization archive");
            await Review(fixture.Preview());
            await Snap("28-org-login");
            await Click("dialog.submit");
            Require(Account.S("Code")=="DEMO-CODE"&&Copied=="DEMO-CODE","device UI");
            await Snap("29-device");
            var code=Find<TextBox>(window,"oauth.code");
            Require(code!=null&&code.IsReadOnly&&code.Text=="DEMO-CODE","selectable code");
            ClipboardBusy=true;Copied=null;
            int opens=DevicePageOpens;
            await Click("oauth.open");
            Require(DevicePageOpens==opens+1&&Copied==null&&!InDialog,"browser still launched if clipboard locked");
            await Click("oauth.copy");
            Require(Find<TextBox>(window,"oauth.code").SelectedText=="DEMO-CODE","manual code fallback");
            await Snap("39-clipboard-busy",846,616);
            BrowserBlocked=true;
            await Click("oauth.open");
            Require(Account.S("Code")=="DEMO-CODE"&&!InDialog,"manual entry survives both failures");
            BrowserBlocked=false;ClipboardBusy=false;
            await Click("oauth.copy");
            Require(Copied=="DEMO-CODE","copy recovered");
            await Click("oauth.cancel");
            fixture.Role="member";
            await Refresh(true);
            await IdleUI();
            if(page!="account")await Click("nav.account");
            Require(Find<Button>(window,"nav.admin")==null,"no member admin navigation");
            Navigate("admin");Require(page!="admin","reject direct member navigation");
            Idle();
            await Snap("30-account-vip");
            await Click("release.example-tunnel-101");await Click("dialog.submit");
            Require(fixture.Released,"release own port after losing a device");
            fixture.Role="owner";
            await Refresh(true);
            await Click("nav.admin");
            Idle();
            await Snap("31-admin");
            await Click("admin.nodes");
            await Snap("35-hub");
            await Click("dialog.alt");
            await Click("relay.2");
            await Click("dialog.submit");
            Require(fixture.Last.N("Node")==2&&!fixture.Accepting,"pause one relay");
            await Click("admin.nodes");
            await Click("relay.2");
            await Click("dialog.submit");
            Require(fixture.Accepting,"resume relay");
            Type("search","102");
            Require(Find<Button>(window,"member.103")==null,"filter member list");
            await Click("member.102");
            await Snap("32-member");
            await Click("member.approve");
            Require(fixture.Approved&&fixture.Last.N("Target")==102,"approval");
            await Click("member.102");
            await Click("member.role");
            await Click("dialog.cancel");
            Type("search","");
            await Click("limits.owner");
            await Snap("33-owner");
            Type("plan.gb","-1");
            await Click("dialog.submit");
            Require(InDialog&&errorText.Text!="","invalid plan value");
            Type("plan.gb","950");
            await Click("dialog.submit");
            Require(fixture.Last.Obj("Limits").N("MonthlyGB")==950&&fixture.Last.S("Plan")=="owner","save custom Owner cap");
            fixture.Role="admin";
            await Refresh(true);
            await Click("admin.refresh");
            Require(Find<Button>(window,"limits.owner")==null&&Find<Button>(window,"admin.join")==null,"admin is not Owner");
            await Click("member.102");
            Require(Find<Button>(window,"member.role")==null,"admin cannot promote");
            await Click("member.plan");
            Require(fixture.Last.S("Plan")=="vip","grant VIP");
            await Snap("34-admin-compact",845,615);
            await Click("admin.nodes");
            Require(Find<Button>(window,"relay.2")==null,"view-only relay access for admin");
            await Click("dialog.cancel");
            fixture.Role="member";
            await Refresh(true);
            Require(page=="account"&&adminData==null,"rights revoked");
            await Click("account.logout");await Click("dialog.submit");
            Require(!Account.B("Stored")&&Find<Button>(window,"nav.admin")==null,"sign out");
            await Snap("40-account-provider");
            int previous=fixture.Challenges;
            await Click("oauth.login");
            Require(fixture.Challenges==previous+1&&Account.S("Code")!="","sign in before enrollment");
            fixture.Remembered=true;fixture.Role="out";
            await Refresh(true);
            Require(HasGitHub&&!Account.B("Stored")&&Find<Button>(window,"nav.admin")==null,"remember identity without authority");
            Require(feedback.Text.Contains("已保存 GitHub 登录")&&!feedback.Text.Contains("设备码"),"login replaces stale device prompt");
            await Snap("36-github-saved");
            fixture.Reserved=true;
            await Click("account.connect");
            Require(fixture.Challenges==previous+1&&page=="tunnels"&&Special!=null&&!Special.B("Enabled"),"one-click enrollment with no second challenge");
            Require(Find<Button>(window,"edit")==null&&Find<Button>(window,"archive")==null,"locked profile");
            Require(Find<Button>(window,"start")!=null&&Find<Button>(window,"special.toggle")!=null,"special and ordinary publishing controls");
            await Snap("37-special");
            NewProfile();
            Require(Find<Button>(window,"edge.192.0.2.10:25565")==null&&Find<Button>(window,"edge.192.0.2.11:25565")==null,"reserved ports hidden");
            var hongKong=Control<Button>("edge.192.0.2.12:20000");
            Require(AutomationProperties.GetName(hongKong).StartsWith("香港，")&&!AutomationProperties.GetName(hongKong).Contains("192.0.2."),"location rather than IP on the node card");
            await Snap("43-node-regions");
            await Click("editor.multi");
            Require(!Control<Button>("editor.confirm-nodes").IsEnabled,"multi-node choice requires two nodes");
            await Click("edge.192.0.2.11:20000");
            await Click("editor.confirm-nodes");
            Type("editor.name","开发服务");
            Type("editor.port","8080");
            Type("editor.public-port","20002");
            await Click("dialog.submit");
            Require(InDialog&&errorText.Text.Contains("空闲公网端口"),"occupied port stays in the editor");
            await Click("editor.random-port");
            Require(new[]{"20000","20001","20003","20004"}.Contains(Control<TextBox>("editor.public-port").Text),"random port skips assignments");
            Type("editor.public-port","20004");
            var explanation=Control<Border>("help.body.协议");
            Require(!explanation.IsVisible,"protocol help starts collapsed");
            var mode=Control<ComboBox>("editor.mode");
            var anchor=mode.TranslatePoint(new System.Windows.Point(),window);
            await Click("help.协议");
            Require(mode.TranslatePoint(new System.Windows.Point(),window)==anchor,"help keeps dropdown in place");
            int previousMode=mode.SelectedIndex;
            mode.SelectedIndex=6;
            Require(explanation.IsVisible&&Control<TextBlock>("editor.mode.hint").Text.Contains("accepts-transfers"),"Java transfer help");
            await Snap("47-protocol-help");
            Require(mode.TranslatePoint(new System.Windows.Point(),window)==anchor,"Java requirements keep dropdown in place");
            mode.SelectedIndex=7;
            await Snap("48-direct-help",845,615);
            Require(Control<TextBlock>("editor.mode.hint").Text.Contains("无需开启转移"),"direct mode updates open help");
            mode.SelectedIndex=previousMode;
            await Click("help.公网端口");
            Require(!explanation.IsVisible&&Control<Border>("help.body.公网端口").IsVisible,"one explanation at a time");
            await Click("help.协议");
            await Click("help.close");
            Require(!explanation.IsVisible&&Control<TextBox>("editor.public-port").Text=="20004","closing help keeps port");
            await Snap("42-node-summary",845,615);
            await Click("editor.change-nodes");
            fixture.OwnerTunnels=1;fixture.Accepting=false;
            await Refresh(true);
            Require(!Control<Button>("editor.multi").IsEnabled&&!Control<Button>("editor.confirm-nodes").IsVisible,"plan downgrade refreshes open editor");
            await Click("edge.192.0.2.10:20000");
            Require(Control<TextBox>("editor.name").Text=="开发服务"&&Control<TextBox>("editor.public-port").Text=="20004","editing fields survive node changes");
            await Click("dialog.cancel");
            fixture.OwnerTunnels=0;fixture.Accepting=true;
            await Refresh(true);
            await Click("special.toggle");
            Require(Special.B("Enabled")&&Active(Special).Count==2,"activate two routes");
            await Click("copy.rcfrp.192-0-2-10.sslip.io");
            Require(Copied=="rcfrp.192-0-2-10.sslip.io","single address");
            await Snap("38-special-enabled");
            await Click("special.toggle");await Click("nav.account");
            await Click("account.leave");await Click("dialog.submit");
            Require(HasGitHub&&!Account.B("Stored")&&Special==null,"disconnect without logout");
            await Review(fixture.Preview());
            await Click("dialog.submit");
            Require(fixture.Challenges==previous+1&&Special!=null,"join by invitation using saved identity");
            await Click("nav.account");await Click("account.logout");await Click("dialog.submit");
            Require(!HasGitHub&&!Account.B("Stored")&&Special==null,"logout clears both");
            fixture.Reserved=false;fixture.Role="";
            await Refresh(true);
            Console.Error.WriteLine("Passed blocked clipboard, GitHub before joining, automatic recognition, owner-only activation, leave and full logout.");
            Console.Error.WriteLine("Passed Java server helper and single-address copy, OAuth view fixtures, permissions, approvals and deployment ZIP.");
        }
    }
}
