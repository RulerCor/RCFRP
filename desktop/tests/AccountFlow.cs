// SPDX-License-Identifier: Apache-2.0
using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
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
        internal int Revision=5;
        internal Map Last;
        internal bool Approved,Released;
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
            var owner=new{Mbps=0,Tunnels=0,MonthlyGB=0};
            var me=new{Role=Role,Plan="vip",Login="demo-host",ID=101,Approved=signed,Month=DateTime.UtcNow.ToString("yyyy-MM"),Used=156700000000L};
            var pending=new{Role="member",Plan="standard",Login="demo-studio",ID=102,Approved=Approved};
            var other=new{Role="member",Plan="vip",Login="demo-player",ID=103,Approved=true,Used=2700000000L};
            var assignment=new{ID="example-tunnel-101",Protocol="tcp",UserID=101,Port=20360};
            var status=new{User=me,Limits=Role=="owner"?owner:vip,Assigned=new[]{assignment},Revision=Revision,Next=20000};
            var relays=new[]{1,2}.Select(i=>new{Number=i,Address="192.0.2."+(9+i)+":18443",Version="0.5.1",Seen=DateTimeOffset.UtcNow.ToUnixTimeSeconds()-3,
                Active=i==1?6:9,Traffic=1000000000L*(12+i),Listeners=1,Online=true,Accepting=i==1||Accepting}).ToArray();
            var view=new{Revision=Revision,Relays=relays,Plans=new{Standard=standard,VIP=vip,Owner=owner},Users=new object[]{me,pending,other},
                Tunnels=new[]{assignment},Audit=new[]{new{Action="approve",At=DateTimeOffset.UtcNow.ToUnixTimeSeconds(),Actor=101,Target=103}}};
            var account=new{Other=Role=="member"&&!Released?new object[]{assignment}:new object[0],Admin=Role=="owner"||Role=="admin",Name="示例工作室",Site=Preview().S("Site"),Status=status,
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
                    case "release":Released=input.Obj("Release").S("ID")=="example-tunnel-101";return null;
                    case "members":return State().Obj("view");
                    case "login":Role="device";return null;
                    case "cancel":case "logout":Role="out";return null;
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
            object reply=await source.Call(name,body);
            if(name=="status"&&Role!="")((Map)reply)["account"]=State().Obj("account");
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
            fixture.Role="";
            await Refresh(true);
            Console.Error.WriteLine("Passed Java server helper and single-address copy, OAuth view fixtures, permissions, approvals and deployment ZIP.");
        }
    }
}
