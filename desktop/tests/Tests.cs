// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Net.Sockets;
using System.Text;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;
using System.Windows.Media.Imaging;
using System.Windows.Threading;
using Map=System.Collections.Generic.Dictionary<string,object>;

namespace RCFRP
{
    internal static class Tests
    {
        [STAThread]
        public static int Main(string[] args)
        {
            try
            {
                var app=Program.Start();
                var pipe=new Pipe(app.Dispatcher);
                var shell=new Shell(new AccountFixture(pipe));
                app.MainWindow=shell;
                pipe.Run();
                app.Dispatcher.BeginInvoke(new Action(async delegate {
                    try
                    {
                        await shell.Exercise(args);
                        Console.Error.WriteLine("Desktop interaction passed.");
                        app.Shutdown(0);
                    }
                    catch(Exception e){Console.Error.WriteLine(e);app.Shutdown(1);}
                }));
                return app.Run();
            }
            catch(Exception e){Console.Error.WriteLine(e);return 2;}
        }
    }

    internal partial class Shell
    {
        string shotFolder;
        internal byte[] Saved;
        internal string Copied;
        static void Require(bool ok,string name)
        {
            if(!ok)throw new Exception("FAILED "+name);
        }
        async Task IdleUI()
        {
            for(int i=0;i<800;i++)
            {
                await Dispatcher.Yield(DispatcherPriority.ApplicationIdle);
                if(!busy&&!refreshing)return;
                await Task.Delay(25);
            }
            throw new Exception("UI busy after timeout");
        }
        async Task Snap(string file,int width=1180,int height=780)
        {
            Width=width;Height=height;
            await IdleUI();
            await Task.Delay(file=="01-welcome"?520:240);
            window.UpdateLayout();
            var bitmap=new RenderTargetBitmap((int)Math.Ceiling(window.ActualWidth),(int)Math.Ceiling(window.ActualHeight),96,96,PixelFormats.Pbgra32);
            bitmap.Render(window);
            var encoder=new PngBitmapEncoder();
            encoder.Frames.Add(BitmapFrame.Create(bitmap));
            using(var f=File.Create(System.IO.Path.Combine(shotFolder,file+".png")))encoder.Save(f);
            Console.Error.WriteLine("Rendered "+file+" "+bitmap.PixelWidth+"x"+bitmap.PixelHeight);
        }
        TControl Control<TControl>(string id) where TControl:FrameworkElement
        {
            window.UpdateLayout();
            var control=Find<TControl>(window,id);
            Require(control!=null,"missing "+id+" on "+page+" "+feedback.Text+(errorText==null?"":errorText.Text));
            return control;
        }
        async Task Click(string id)
        {
            var button=Control<Button>(id);
            Require(button.IsEnabled,"disabled "+id);
            button.RaiseEvent(new RoutedEventArgs(Button.ClickEvent));
            await IdleUI();
        }
        void Type(string id,string text){Control<TextBox>(id).Text=text;}
        async Task Registered(Map p)
        {
            int expected=p.Values("Edges").Length;
            Require(expected>0,"tunnel has selected routes");
            for(int i=0;i<165;i++)
            {
                await Task.Delay(100);
                await Refresh(false);
                if(Active(p).Count==expected)return;
            }
            throw new Exception("Relays did not register");
        }
        static async Task Echo(int port)
        {
            using(var c=new TcpClient())
            {
                await c.ConnectAsync("127.0.0.1",port);
                var stream=c.GetStream();
                var message=Encoding.UTF8.GetBytes("desktop through two relays");
                await stream.WriteAsync(message,0,message.Length);
                byte[] b=new byte[message.Length];
                int count=0;
                while(count<b.Length)
                {
                    int n=await stream.ReadAsync(b,count,b.Length-count);
                    if(n<=0)throw new Exception("early EOF");
                    count+=n;
                }
                Require(b.SequenceEqual(message),"payload");
            }
        }
        static async Task KeepEcho(TcpClient client,int port,int index)
        {
            await client.ConnectAsync("127.0.0.1",port);
            var stream=client.GetStream();
            var b=Enumerable.Repeat((byte)(index+1),65536).ToArray();
            await stream.WriteAsync(b,0,b.Length);
            byte[] echo=new byte[b.Length];
            int offset=0;
            while(offset<echo.Length)
            {
                int n=await stream.ReadAsync(echo,offset,echo.Length-offset);
                if(n<=0)throw new Exception("missing concurrent echo");
                offset+=n;
            }
            Require(b.SequenceEqual(echo),"concurrent visitor payload");
        }
        internal async Task Exercise(string[] args)
        {
            shotFolder=args[0];
            var ticket=args[1];
            string app=args[2],spare=args[3];
            string client=args[4];
            ShowInTaskbar=false;
            ShowActivated=false;
            WindowStyle=WindowStyle.None;
            ResizeMode=ResizeMode.NoResize;
            WindowStartupLocation=WindowStartupLocation.Manual;
            Left=-30000;Top=-30000;
            Show();
            Require(await Refresh(true),"initial status");
            Require(Find<Button>(window,"nav.apps")==null&&Find<Button>(window,"nav.network")==null,"one top-level tunnel section");
            await Snap("01-welcome");
            await Snap("02-compact",850,610);
            await Snap("44-wide",1600,900);
            Require(scroller.ScrollableHeight==0,"welcome fits desktop");
            await ReviewTicket(ticket);
            await Snap("03-join");
            await Click("dialog.submit");
            Require(page=="apps"&&Nodes.Count==2,"organization and service picker");
            var item=services.Single(s=>s.S("Port")==app&&s.S("Host")==""&&s.S("Protocol")=="tcp");
            Type("search",app);
            await Snap("04-service");
            await Click("rescan");
            Require(serviceFilter==app,"service filter survived refresh");
            var toggle=Control<ComboBox>("publish.mode");
            toggle.SelectedIndex=2;
            await Snap("05-balanced");
            await Click("fast."+Identity(item));
            Require(page=="tunnels"&&Profiles.Count==1&&Selected.S("Mode")=="balanced","one-click publish");
            await Registered(Selected);
            await Click("edit");
            Control<Expander>("editor.advanced").IsExpanded=true;
            Type("editor.name","协作服务");
            Type("editor.allow","not-an-ip");
            await Click("dialog.submit");
            Require(InDialog&&errorText.Text!=""&&Revision==2,"inline validation");
            await Snap("06-invalid");
            Type("editor.allow","127.0.0.0/8");
            await Click("dialog.submit");
            Require(!InDialog&&Revision==3,"saved ACL");
            var id=selected;
            await Click("toggle."+id);
            Require(!Selected.B("Enabled"),"pause");
            await Click("start");
            await Click("resume."+Identity(item));
            Require(Selected.S("Mode")=="balanced"&&Selected.Values("Allow").Single()=="127.0.0.0/8","ACL preserved on rapid resume");
            await Registered(Selected);
            await Snap("07-publisher");
            await Click("share");
            Require(Saved!=null,"visitor export");
            string raw=Encoding.UTF8.GetString(Saved);
            Require(!raw.Contains("Token")&&!raw.Contains("PRIVATE KEY"),"no private grant");
            var route=Json.Read(raw);
            Require(route.N("Schema")==2&&route.S("Certificate")!="","pinned file");
            await Review(route);
            await Snap("08-visitor");
            await Click("dialog.submit");
            Require(Bound(Selected),"visitor bound");
            await Echo(Selected.N("Port"));
            await Refresh(true);
            await Click("copy."+Target(Selected));
            Require(Copied==Target(Selected),"address copied");
            await Snap("09-visitor-running");
            await Click("start");
            Type("search",spare);
            await Click("prefill");
            await Click("dialog.submit");
            Require(!Selected.B("Enabled")&&Selected.S("Port")==spare,"pre-filled paused tunnel");
            await Click("edit");
            Type("editor.name","开发预览");
            Control<ComboBox>("editor.mode").SelectedIndex=3;
            Type("editor.domain","demo.example.org");
            await Snap("10-editor");
            await Click("dialog.submit");
            Require(Selected.S("Mode")=="http","HTTP editor");
            await Click("select."+id);
            Idle();
            var clients=Enumerable.Range(0,30).Select(x=>new TcpClient()).ToArray();
            try
            {
                int localPort=Profiles.Single(Visitor).N("Port");
                await Task.WhenAll(clients.Select((c,i)=>KeepEcho(c,localPort,i)));
                await Refresh(false);
                Require(Nodes.All(n=>n.N("sessions")==15),"30 distributed TCP sessions");
                await Snap("11-tunnels");
                Require(scroller.ScrollableHeight==0,"tunnel actions visible above fold");
                var visitId=Profiles.Single(Visitor).S("ID");
                for(int cycle=0;cycle<3;cycle++)
                {
                    Control<Button>("select."+visitId).RaiseEvent(new RoutedEventArgs(Button.ClickEvent));
                    Require(Selected.S("ID")==visitId&&Find<Button>(window,"share")==null,"visitor gets its own actions");
                    Control<Button>("select."+id).RaiseEvent(new RoutedEventArgs(Button.ClickEvent));
                    Require(selected==id&&Control<Button>("share").IsEnabled,"publisher actions restored");
                }
                Console.Error.WriteLine("Live WPF frame with 30 verified sessions, 15 per test relay.");
            }
            finally{foreach(var c in clients)c.Close();}
            await Task.Delay(240);
            await Refresh(false);
            await Snap("12-narrow",844,600);
            var edit=Control<Button>("edit");
            Require(edit.TranslatePoint(new Point(),window).Y<window.ActualHeight-90,"compact tunnel edit visible");
            await Click("archive");
            await Snap("45-confirm",844,600);
            Require(modal.HorizontalAlignment==HorizontalAlignment.Center,"short decision dialog");
            var escape=new System.Windows.Input.KeyEventArgs(System.Windows.Input.Keyboard.PrimaryDevice,
                PresentationSource.FromVisual(window),0,System.Windows.Input.Key.Escape){
                RoutedEvent=System.Windows.Input.Keyboard.PreviewKeyDownEvent};
            RaiseEvent(escape);
            await IdleUI();
            Require(escape.Handled&&Selected.B("Enabled")&&!InDialog,"escape keeps active tunnel");
            Require(Control<TextBlock>("distribution").Text=="入口会话分布","narrow live chart");
            await Click("tunnels.network");
            Require(page=="network"&&selected==id,"network tools preserve selected tunnel");
            await Snap("13-network");
            await Click("generate");
            Type("network.name","示例工作室");
            Type("network.hosts","192.0.2.10, 192.0.2.11");
            Type("network.extra","21000, 22000");
            await Snap("14-generator");
            await Click("dialog.submit");
            Require(Saved.Length>4&&Saved[0]==80&&Saved[1]==75,"generated deployment ZIP");
            await Click("tunnels.back");
            Require(page=="tunnels"&&selected==id,"back returns to the same tunnel");
            await Click("export");
            Require(Json.Read(Encoding.UTF8.GetString(Saved)).S("Name")=="协作服务","export profile");
            await Click("archive");
            await Click("dialog.submit");
            await Click("nav.archive");
            await Snap("15-history");
            await Click("restore."+id);
            Require(!Profiles.First(x=>x.S("ID")==id).B("Enabled"),"restore paused");
            Require(page=="tunnels"&&selected==id,"restored profile focused");
            await Click("nav.archive");
            await Click("preview.3");
            await Snap("16-restore");
            await Click("dialog.submit");
            Require(Profiles.Count==1&&Selected.B("Enabled"),"restore configuration");
            await Registered(Selected);
            await Click("nav.events");
            await Snap("17-events");
            Type("search","__no_match__");
            Require(Control<TextBlock>("events.count").Text=="0 条记录","empty event filter");
            Type("search","");
            var warnings=Control<CheckBox>("events.warnings");
            warnings.IsChecked=true;
            warnings.RaiseEvent(new RoutedEventArgs(CheckBox.ClickEvent));
            await Refresh(true);
            Require(Control<CheckBox>("events.warnings").IsChecked==true&&
                Control<TextBlock>("events.count").Text==data.Rows("events").Count(ev=>ev.S("Level")=="warn")+" 条记录","filtered warnings survive redraw");
            await Click("nav.settings");
            await Snap("18-settings");
            await Click("startup");
            Require(autoStart,"startup shortcut created");
            await Click("startup");
            Require(!autoStart,"startup shortcut removed");
            await Click("policy");
            await Snap("19-updates");
            await Click("dialog.submit");
            Require(!InDialog&&Update.Obj("Policy").S("Mode")=="fixed","policy");
            await Click("nav.tunnels");
            await Click("toggle."+id);
            await Task.Delay(400);
            await Click("tunnels.network");
            string group=Nodes[0].S("group");
            await Click("retire."+group);
            await Click("dialog.submit");
            Require(Nodes.Count==0,"archive network");
            await Click("nav.archive");
            await Click("recover."+group);
            await Click("dialog.submit");
            Require(Nodes.Count==2&&!Selected.B("Enabled"),"restore network");
            await Click("nav.tunnels");
            await Click("edit");
            Control<ComboBox>("editor.mode").SelectedIndex=0;
            await Click("dialog.submit");
            await Click("toggle."+id);
            await Registered(Selected);
            var address=Active(Selected).First();
            await Snap("20-direct");
            await Click("edit");
            string originalName=Control<TextBox>("editor.name").Text;
            Type("editor.name",new string('W',48));
            await Snap("46-small-editor",820,550);
            Require(Control<TextBox>("editor.name").Text.Length==48&&Control<Button>("dialog.submit").IsVisible,"compact editor keeps draft");
            await Click("dialog.cancel");
            Require(Selected.S("Name")==originalName,"cancel preserves original name");
            await Click("copy."+Endpoint(address));
            await Click("copy."+Endpoint(address));
            Require(Control<Button>("copy."+Endpoint(address)).Tag is DispatcherTimer,"one timer for repeated copy");
            Require(Copied==Endpoint(address),"direct address copy");
            string alias="rcfrp."+address.S("edge").Replace('.','-')+".sslip.io:"+address.S("port");
            await Click("copy."+alias);
            Require(Copied==alias,"temporary domain copy");
            await Click("share");
            Require(Json.Read(Encoding.UTF8.GetString(Saved)).N("Schema")==1,"legacy visitor export");
            await Click("toggle."+id);
            await Click("start");
            await Click("manual");
            Require(!Control<Button>("dialog.submit").IsEnabled,"select nodes before configuring");
            await Snap("41-node-picker");
            await Click("edge."+Endpoint(Nodes[0]));
            Require(Control<Button>("editor.change-nodes").IsVisible&&Control<TextBox>("editor.name").IsVisible,"node summary and basic form");
            Type("editor.name","开发站点");
            Type("editor.port",spare);
            Control<ComboBox>("editor.mode").SelectedIndex=3;
            await Click("editor.free");
            Require(Control<TextBox>("editor.domain").Text.EndsWith(".sslip.io"),"generated HTTP hostname");
            await Snap("21-test-domain");
            Control<ComboBox>("editor.mode").SelectedIndex=5;
            await Click("dialog.submit");
            Require(InDialog&&errorText.Text.Contains("证书"),"explicit automatic certificate consent");
            await Click("dialog.cancel");
            await Click("manual");
            await Click("edge."+Endpoint(Nodes[0]));
            Type("editor.name","语音");
            Type("editor.port",spare);
            Control<ComboBox>("editor.mode").SelectedIndex=2;
            await Click("dialog.alt");
            Require(Selected.S("Mode")=="udp"&&!Selected.B("Enabled"),"save UDP paused");
            await Click("toggle."+selected);
            await Registered(Selected);
            await Snap("22-udp-stopped-app");
            await Click("toggle."+selected);
            await Click("select."+id);
            await Click("archive");
            await Click("dialog.submit");
            await Click("start");
            Type("search",app);
            Control<ComboBox>("protocol").SelectedIndex=2;
            Control<ComboBox>("publish.mode").SelectedIndex=1;
            Require(protocolFilter=="tcp","MC selects TCP from UDP");
            await Snap("23-java-quick");
            await Click("fast."+Identity(item));
            Require(Selected.S("Mode")=="auto"&&Selected.Values("Edges").Length==2,"Java one-click single address");
            await Registered(Selected);
            var player=Active(Selected).First().S("player");
            Require(player.StartsWith("rcfrp.")&&player.Contains(".sslip.io:"),"Java server address");
            await core.Call("fixture-java-open",null);
            await Refresh(false);
            Require(Active(Selected).Count==2&&Active(Selected).All(n=>n.N("sessions")==15),"30 Java sessions on one address");
            await Snap("24-java-address");
            Console.Error.WriteLine("Live WPF frame with 30 Java logins at one address, 15 per relay.");
            await Click("copy."+player);
            Require(Copied==player&&Find<Button>(window,"share")==null,"Java address copied, no visitor grant");
            foreach(var n in Active(Selected))
                Require(Find<Button>(window,"copy."+Endpoint(n))==null,"per-edge address buttons hidden");
            await core.Call("fixture-java-close",null);
            await TestServerProperties();
            await Click("toggle."+selected);
            await TestAccount();
            await ReviewDisk(client);
            Require(InDialog,"disk preview");
            await Click("dialog.cancel");
            Close();
            Require(!IsVisible,"close to tray");
            Present("");
            await IdleUI();
            Require(IsVisible&&!InDialog,"restore from tray");
            timer.Stop();
            Console.Error.WriteLine("Passed UI, controls, private imports, application discovery, quick toggle, ACL, TCP echo, sharing, archives, settings, hide and reopen.");
        }
    }
}
