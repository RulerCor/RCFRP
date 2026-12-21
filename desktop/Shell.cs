// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Linq;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Controls.Primitives;
using System.Windows.Input;
using System.Windows.Media;
using System.Windows.Media.Animation;
using System.Windows.Media.Imaging;
using System.Windows.Threading;
using Map = System.Collections.Generic.Dictionary<string,object>;

namespace RCFRP
{
    internal partial class Shell : Window
    {
        readonly ICore core;
        readonly Grid window = new Grid(), layer = new Grid();
        readonly Border surface = new Border(), menu = new Border();
        readonly TextBlock feedback = T("",15,Text);
        readonly TextBlock footerAction = T("",15,Text,true);
        readonly Border strip = new Border();
        readonly DispatcherTimer timer = new DispatcherTimer { Interval=TimeSpan.FromSeconds(2) };
        readonly List<Action> live = new List<Action>();
        readonly Queue<Func<Task>> imports = new Queue<Func<Task>>();
        readonly Queue<ServiceRates> samples = new Queue<ServiceRates>();
        readonly Stopwatch clock = Stopwatch.StartNew();
        long feedbackEnd;
        Map data;
        string page="tunnels",selected="",stamp="",filter="",serviceFilter="",protocolFilter="",choice="";
        int routeMode;
        bool busy,refreshing,narrow,compact,shortWindow,failed;
        int serial,editVersion;
        ScrollViewer scroller;
        Button defaultButton;
        TextBlock errorText;
        TextBox search;
        IInputElement restoreFocus;
        FrameworkElement modal;
        Action refreshEditor;
        bool InDialog {get{return modal!=null;}}
        bool InTunnelSubview {get{return page=="apps"||page=="network";}}
        Map Current {get{return data.Obj("current");}}
        int Revision {get{return Current.N("Version");}}
        List<Map> Profiles {get{return Current.Rows("Items");}}
        List<Map> Nodes {get{return data.Rows("nodes");}}
        Map Update {get{return data.Obj("update");}}
        Map Selected {get{return Profiles.FirstOrDefault(p=>p.S("ID")==selected);}}
        double Pad {get{return compact?18:32;}}
        string lastPage;
        bool introduced;
        readonly Dictionary<string,double> offsets=new Dictionary<string,double>();
        readonly TextBlock coreStatus=T("",14,Text,true);
        readonly System.Windows.Shapes.Ellipse coreLamp=Dot(Green);
        static bool Motion {get{return SystemParameters.ClientAreaAnimation&&!SystemParameters.HighContrast;}}
        static void Slide(FrameworkElement element,double distance,int duration,bool horizontal=true)
        {
            if(!Motion||distance==0)return;
            var slide=new TranslateTransform(horizontal?distance:0,horizontal?0:distance);
            element.RenderTransform=slide;
            var ease=new DoubleAnimation(distance,0,TimeSpan.FromMilliseconds(duration)){
                EasingFunction=new CubicEase{EasingMode=EasingMode.EaseOut}};
            ease.Completed+=delegate{
                if(element.RenderTransform==slide)element.ClearValue(RenderTransformProperty);
            };
            slide.BeginAnimation(horizontal?TranslateTransform.XProperty:TranslateTransform.YProperty,ease);
        }
        internal Shell(ICore channel)
        {
            core=channel;
            Title="RCFRP";
            using(var stream=Program.Resource("Icon"))
                Icon=BitmapFrame.Create(stream,BitmapCreateOptions.PreservePixelFormat,BitmapCacheOption.OnLoad);
            var work=SystemParameters.WorkArea;
            Width=Math.Min(1180,work.Width-16);
            Height=Math.Min(780,work.Height-16);
            MinWidth=Math.Min(820,Math.Max(720,work.Width-16));
            MinHeight=Math.Min(550,Math.Max(450,work.Height-16));
            WindowStartupLocation=WindowStartupLocation.CenterScreen;
            surface.MaxWidth=1490;
            menu.MaxWidth=1490;
            strip.MaxWidth=1490;
            FontFamily=UI;
            FontSize=15;
            Background=Paper;
            window.Background=Paper;
            Foreground=Ink;
            UseLayoutRounding=true;
            SnapsToDevicePixels=true;
            TextOptions.SetTextFormattingMode(this,TextFormattingMode.Display);
            menu.Background=White;
            menu.BorderBrush=Line;
            menu.BorderThickness=new Thickness(0,0,0,1);
            strip.Background=White;
            strip.BorderBrush=Line;
            strip.BorderThickness=new Thickness(0,1,0,0);
            strip.Padding=new Thickness(20,8,20,8);
            strip.Child=Columns("a * a",Right(H(Right(coreLamp,8),coreStatus),22),Right(feedback,10),
                H(Right(footerAction,22),Tech("v"+Program.Version,15,Text,false)));
            AutomationProperties.SetLiveSetting(feedback,AutomationLiveSetting.Polite);
            var main=Dock(surface,null,Box(strip,White));
            layer.Children.Add(Dock(main,Box(menu,White)));
            window.Children.Add(layer);
            Content=window;
            SizeChanged+=delegate
            {
                bool a=ActualWidth<800, b=ActualWidth<1080, c=ActualHeight<710;
                if(narrow!=a || compact!=b || shortWindow!=c)
                {
                    narrow=a;compact=b;shortWindow=c;
                    if(data!=null)Draw(true);
                }
                if(modal!=null)modal.MaxWidth=Math.Max(380,ActualWidth-50);
            };
            Closing+=delegate(object sender,System.ComponentModel.CancelEventArgs e)
            {
                if(Application.Current.Dispatcher.HasShutdownStarted)return;
                e.Cancel=true;
                Hide();
                timer.Stop();
                StateChangedInShell();
            };
            PreviewKeyDown+=Keys;
            AllowDrop=true;
            PreviewDragOver+=delegate(object sender,DragEventArgs e) {
                e.Effects=e.Data.GetDataPresent(DataFormats.FileDrop)?DragDropEffects.Copy:DragDropEffects.None;
                e.Handled=true;
            };
            Drop+=delegate(object sender,DragEventArgs e) {
                string[] files=e.Data.GetData(DataFormats.FileDrop) as string[];
                if(files!=null)foreach(string path in files.Take(12))QueueImport(()=>ReviewDisk(path));
                e.Handled=true;
            };
            timer.Tick+=async delegate
            {
                if(!busy&&!refreshing&&IsVisible&&WindowState!=WindowState.Minimized)
                    await Refresh(false);
                if(clock.ElapsedMilliseconds>feedbackEnd&&!failed&&!busy)Idle();
            };
            surface.Child=Box(T("正在读取本机工作区…",19,Ink,true),Paper,30);
            Navigation();
            Idle();
        }

        void Keys(object sender,KeyEventArgs e)
        {
            if(busy)return;
            bool ctrl=(Keyboard.Modifiers&ModifierKeys.Control)!=0;
            if(InDialog)
            {
                if(e.Key==Key.Escape){
                    var open=Keyboard.FocusedElement as ComboBox;
                    if(open!=null&&open.IsDropDownOpen)open.IsDropDownOpen=false;
                    else if(dismissHelp!=null)dismissHelp();
                    else CloseDialog();
                    e.Handled=true;
                }
                else if(e.Key==Key.Enter&&ctrl&&defaultButton!=null&&defaultButton.IsEnabled)
                {defaultButton.RaiseEvent(new RoutedEventArgs(Button.ClickEvent));e.Handled=true;}
                return;
            }
            if(data==null)return;
            if(ctrl&&e.Key==Key.O){Browse();e.Handled=true;}
            if(ctrl&&e.Key==Key.N){NewProfile();e.Handled=true;}
            if(ctrl&&e.Key==Key.F&&search!=null){search.Focus();search.SelectAll();e.Handled=true;}
            int shortcut=(int)e.Key-(int)Key.D1;
            if(ctrl&&shortcut>=0&&shortcut<Sections.Length){Navigate(Sections[shortcut]);e.Handled=true;}
            var combo=Keyboard.FocusedElement as ComboBox;
            if(e.Key==Key.Escape&&InTunnelSubview&&(combo==null||!combo.IsDropDownOpen))
            {BackToTunnels();e.Handled=true;}
            if(e.Key==Key.F5){RefreshPage();e.Handled=true;}
        }

        internal async void Present(string ticket)
        {
            try
            {
                if(!IsVisible)Show();
                if(WindowState==WindowState.Minimized)WindowState=WindowState.Normal;
                Activate();
                StateChangedInShell();
                timer.Start();
                if(!String.IsNullOrEmpty(ticket))imports.Enqueue(()=>ReviewTicket(ticket));
                if(!refreshing&&!busy)await Refresh(data==null);
                ProcessImports();
            }
            catch(Exception e){Error(e);}
        }

        async void StateChangedInShell()
        {
            try{await core.Call("state",new {Visible=IsVisible,Editing=InDialog});}
            catch(Exception){ /* The parent closes both pipes during replacement. */ }
        }

        void ScheduleDiscover(){Dispatcher.BeginInvoke(new Action(async delegate{if(page=="apps"&&!busy)await Perform(Discover,null);}));}
        void ScheduleImport(){Dispatcher.BeginInvoke(new Action(ProcessImports));}
        void QueueImport(Func<Task> fn)
        {
            if(imports.Count>=16){Notify("待预览文件过多，请稍后再试。",true);return;}
            imports.Enqueue(fn);
            ProcessImports();
        }
        async void ProcessImports()
        {
            if(InDialog||data==null||busy||imports.Count==0)return;
            await Perform(imports.Dequeue(),null);
        }

        async Task Perform(Func<Task> fn,Button source)
        {
            if(busy)return;
            busy=true;
            if(source!=null){
                source.IsEnabled=false;
                source.Cursor=Cursors.Wait;
                AutomationProperties.SetItemStatus(source,"正在处理");
            }
            if(errorText!=null){errorText.Text="";errorText.Visibility=Visibility.Collapsed;}
            Mouse.OverrideCursor=Cursors.AppStarting;
            long before=feedbackEnd;
            try { await fn(); }
            catch(Exception e){Error(e);}
            finally
            {
                Mouse.OverrideCursor=null;
                if(source!=null){source.IsEnabled=true;source.ClearValue(Button.CursorProperty);source.ClearValue(AutomationProperties.ItemStatusProperty);}
                busy=false;
                if(before==feedbackEnd&&!failed&&feedbackEnd<clock.ElapsedMilliseconds)Idle();
                if(imports.Count!=0&&!InDialog&&data!=null)
                    ScheduleImport();
            }
        }
        void Error(Exception e)
        {
            string msg=e is Notice?e.Message:"操作未完成，请检查文件或本机进程后重试。";
            if(errorText!=null)
            {
                errorText.Text=msg;
                errorText.Visibility=Visibility.Visible;
            }
            else Notify(msg,true);
#if DESKTOP_TESTS
            if(!(e is Notice))Console.Error.WriteLine(e);
#endif
        }
        void Idle()
        {
            strip.Background=White;
            feedback.Foreground=Text;
            feedback.Text="";
            feedback.ToolTip="Ctrl + N 新建隧道    Ctrl + O 导入文件    Ctrl + F 搜索    F5 刷新";
            footerAction.Text=data!=null&&Revision>0?"配置版本  "+Revision:"";
        }
        void Notify(string message,bool warning=false)
        {
            feedbackEnd=clock.ElapsedMilliseconds+(warning?9000:4500);
            feedback.Foreground=warning?Red:Green;
            strip.Background=warning?SoftRed:Mint;
            feedback.Text=message;
            feedback.ToolTip=message;
            footerAction.Text=warning?"请检查":"";
        }

        static readonly string[] Sections={"tunnels","archive","events","settings","account","admin"};
        static readonly string[] SectionTitles={"隧道","存档与历史","运行记录","设置与更新","账号与用量","组织管理"};
        static readonly string[] Tabs={"隧道","存档","记录","设置","账号","组织"};
        Border navMarker;
        void Navigation()
        {
            coreStatus.Text=data==null||failed?"等待核心":"核心运行中";
            coreLamp.Fill=data==null||failed?Orange:Green;
            var word=H(Right(Brand(compact?25:32,Ink),7),Tech("RCFRP",compact?22:26,Ink));
            var nav=H();
            double previous=navMarker!=null&&navMarker.IsLoaded?navMarker.TranslatePoint(new Point(),menu).X:Double.NaN;
            navMarker=null;
            for(int i=0;i<Sections.Length;i++)
            {
                string key=Sections[i],label=SectionTitles[i];
                if(key=="admin"&&!Account.B("Admin"))continue;
                bool current=page==key||key=="tunnels"&&InTunnelSubview;
                Brush color=current?Ink:Text;
                var b=Btn(label,()=>Navigate(key),"Nav",null,"nav."+key);
                b.ToolTip=label+"    Ctrl + "+(i+1);
                AutomationProperties.SetItemStatus(b,current?"当前页":"");
                b.Padding=new Thickness(compact?8:13,6,compact?8:13,6);
                var text=T(Tabs[i],15,color,current);
                var marker=Update.S("Phase");
                bool available=key=="settings"&&(marker=="waiting"||marker=="available"||marker=="ready");
                b.Content=H(text,available?Gap(Dot(Orange),5):null);
                var tab=new Grid{Height=shortWindow?54:66};
                tab.Children.Add(b);
                if(current)
                {
                    navMarker=new Border{Height=4,Background=Yellow,VerticalAlignment=VerticalAlignment.Bottom,
                        IsHitTestVisible=false,Margin=new Thickness(compact?6:10,0,compact?6:10,0)};
                    tab.Children.Add(navMarker);
                }
                nav.Children.Add(tab);
            }
            var open=Symbol(Btn("导入文件",Browse,"Button",null,"import"),"import");
            open.ToolTip="导入组织接入、访问文件或隧道配置    Ctrl + O";
            menu.Child=Gap(Columns("a * a",Right(word,compact?14:36),nav,open),Pad,0,Pad);
            var mark=navMarker;
            if(!Double.IsNaN(previous)&&mark!=null&&Motion)
                mark.Loaded+=delegate{
                    if(mark==navMarker)Slide(mark,previous-mark.TranslatePoint(new Point(),menu).X,185);
                };
        }
        string Stamp()
        {
            var phases=Nodes.Select(n=>Endpoint(n)+n.S("phase")+n.S("udpPhase")+n.B("ready")+n.B("udpReady"));
            var routes=Profiles.Select(p=>p.S("ID")+data.Obj("access").Obj(p.S("ID")).B("Bound")+Access(p).Rows("Paths").Any(x=>x.N("Sessions")>0)+Local(p)+
                data.Obj("certificates").S(p.S("Domain"))+data.Obj("routeCertificates").S(p.S("ID")).Length);
            var ev=data.Rows("events").LastOrDefault();
            return AccountStamp()+"/"+Revision+"/"+String.Join(",",phases)+String.Join(",",routes)+data.Rows("archives").Count+
                Update.S("Phase")+Update.S("Latest")+Update.S("LastResult")+Update.S("Checked")+
                (page=="events"?ev.S("At"):"");
        }
        async Task<bool> Refresh(bool force)
        {
            int epoch=++serial;
            refreshing=true;
            try
            {
                var state=await core.Call("status",null) as Map;
                if(epoch!=serial)return false;
                if(state==null||state.S("product")!="RCFRP"||state.Obj("current")==null)
                    throw new Notice("本机工作区未就绪。");
                bool finishing=data!=null&&Account.S("Code")!=""&&state.Obj("account").S("Code")=="";
                bool justJoined=data!=null&&!Me.B("Approved")&&state.Obj("account").Obj("Status").Obj("User").B("Approved");
                data=state;
                if(refreshEditor!=null)refreshEditor();
                if(!Account.B("Admin")){adminData=null;if(page=="admin"){CloseDialog();page="account";}}
                if(justJoined)Notify("已接入 "+OrganizationLabel(Account.S("Name"))+"，身份已确认。");
                else if(finishing&&Account.S("Error")!="")Notify(Account.S("Error"),true);
                else if(finishing&&HasGitHub)Notify(Account.B("Stored")?"已保存 GitHub 登录，正在确认组织身份。":"已保存 GitHub 登录。接入组织时会自动识别账号。");
                if(justJoined&&page=="account"&&!InDialog&&Nodes.Count>0&&!busy){
                    if(Special!=null){page="tunnels";selected=Special.S("ID");filter="";}
                    else{page="apps";services=null;ScheduleDiscover();}
                }
                samples.Enqueue(Throughput());
                while(samples.Count>48)samples.Dequeue();
                if(failed){force=true;failed=false;Notify("已重新连接本机核心");}
                string now=Stamp();
                if(force||stamp!=now){stamp=now;Draw(!force);}
                else foreach(var repaint in live.ToArray())repaint();
                if(!busy&&clock.ElapsedMilliseconds>feedbackEnd)Idle();
                return true;
            }
            catch(Exception e)
            {
                if(epoch!=serial)return false;
                failed=true;
                Navigation();
                Notify(e is Notice?e.Message:"正在恢复与本机核心的连接…",true);
                if(data==null)
                    surface.Child=Box(V(T("暂时无法读取工作区",22,Red,true),Below(Help("请检查本机客户端。可以稍后重试。")),
                        Below(Btn("重试",RefreshPage,"Accent","refresh"))),Paper,28);
#if DESKTOP_TESTS
                if(!(e is Notice))Console.Error.WriteLine(e);
#endif
                return false;
            }
            finally
            {
                if(epoch==serial){refreshing=false;ProcessImports();}
            }
        }
        async void RefreshPage()
        {
            if(busy)return;
            await Perform(async delegate{
                if(page=="apps")await Discover();
                if(page=="admin")await ReadMembers();
                if(page=="account")await AccountAction("refresh");
                if(await Refresh(true))Notify("已刷新");
            },null);
        }
        async void Navigate(string to)
        {
            if(busy||InDialog||data==null||to=="admin"&&!Account.B("Admin"))return;
            page=to;
            if(to=="admin")adminData=null;
            Draw(false);
            if(to=="apps")await Perform(Discover,null);
            if(to=="admin")await Perform(ReadMembers,null);
            if(to=="settings")await Perform(async delegate {await ReadStartup();Draw(true);},null);
        }
        void BackToTunnels()
        {
            string origin=page=="apps"?"start":"tunnels.network";
            Navigate("tunnels");
            var button=Find<Button>(layer,origin)??Find<Button>(layer,"nav.tunnels");
            if(button!=null)button.Focus();
        }
        static TElement Find<TElement>(DependencyObject root,string id) where TElement:FrameworkElement
        {
            if(root==null)return null;
            if(root is TElement&&AutomationProperties.GetAutomationId(root)==id)return (TElement)root;
            for(int i=0;i<VisualTreeHelper.GetChildrenCount(root);i++)
            {
                var node=Find<TElement>(VisualTreeHelper.GetChild(root,i),id);
                if(node!=null)return node;
            }
            return null;
        }
        void Draw(bool retain)
        {
            if(data==null)return;
            bool changing=lastPage!=page;
            if(lastPage!=null&&scroller!=null)offsets[lastPage]=scroller.VerticalOffset;
            double offset;
            if(!offsets.TryGetValue(page,out offset)||(!retain&&!changing))offset=0;
            lastPage=page;
            var old=Keyboard.FocusedElement as FrameworkElement;
            string focus=old==null||InDialog||!retain?"":AutomationProperties.GetAutomationId(old);
            int caret=old is TextBox?((TextBox)old).CaretIndex:0;
            live.Clear();
            search=null;
            Navigation();
            string title=page=="apps"?"发布本机服务":page=="network"?"接入与中继":SectionTitles[Array.IndexOf(Sections,page)];
            var actions=new StackPanel{Orientation=Orientation.Horizontal};
            actions.VerticalAlignment=VerticalAlignment.Center;
            FrameworkElement body;
            switch(page)
            {
                case "apps":body=Services(actions);break;
                case "network":body=Networks(actions);break;
                case "archive":body=Archive(actions);break;
                case "events":body=Events(actions);break;
                case "settings":body=Settings(actions);break;
                case "account":body=AccountPage(actions);break;
                case "admin":body=AdminPage(actions);break;
                default:body=Tunnels(actions);break;
            }
            var back=InTunnelSubview?Btn("返回隧道",BackToTunnels,"Button",null,"tunnels.back"):null;
            if(back!=null)
            {
                back.Content=Glyph("back",Ink,20);
                back.ToolTip="返回隧道    Esc";
                back.Width=40;back.Padding=new Thickness(0);
            }
            var name=T(page=="tunnels"?"我的隧道":title,compact?24:28,Ink,true);
            var header=Columns("* a",H(back==null?null:Right(back,15),name),actions);
            strip.Padding=new Thickness(Pad,8,Pad,8);
            scroller=Scroll(Gap(Box(body),Pad,0,Pad,Pad));
            surface.Child=Dock(scroller,Gap(header,Pad,shortWindow?13:22,Pad,shortWindow?13:19));
            if(offset>0)scroller.ScrollToVerticalOffset(offset);
            if(changing&&old is Button&&(AutomationProperties.GetAutomationId(old)??"").StartsWith("nav.",StringComparison.Ordinal))
                focus="nav."+(InTunnelSubview?"tunnels":page);
            foreach(var repaint in live.ToArray())repaint();
            var currentView=scroller;
            if(!String.IsNullOrEmpty(focus))Dispatcher.BeginInvoke(DispatcherPriority.Loaded,new Action(()=>{
                if(InDialog||currentView!=scroller)return;
                var element=Find<FrameworkElement>(layer,focus);
                if(element!=null&&element.Focus()&&element is TextBox)
                    ((TextBox)element).CaretIndex=Math.Min(caret,((TextBox)element).Text.Length);
            }));
        }

        void Dialog(string title,FrameworkElement contents,string submit,Func<Task> commit,
            string alternative=null,Func<Task> secondary=null,FrameworkElement first=null,bool decision=false,bool sideHelp=false)
        {
            if(dismissHelp!=null)dismissHelp();
            editorHelp=null;
            refreshEditor=null;
            if(modal==null)
            {
                restoreFocus=Keyboard.FocusedElement;
                editVersion=Revision;
            }
            else window.Children.RemoveAt(1);
            var overlay=new Grid{Background=ColorOf("#79111926")};
            var close=Btn("关闭",CloseDialog,"Quiet",null,"dialog.close");
            close.Content=Glyph("close",Ink,22);
            close.ToolTip="关闭    Esc";
            var heading=Box(Columns("* a",T(title,24,Ink,true,true),close));
            heading.Padding=new Thickness(26,16,18,14);
            var inputs=Scroll(Gap(contents,26,18,26,18));
            errorText=Identify(Help("",Red),"dialog.error");
            errorText.Visibility=Visibility.Collapsed;
            AutomationProperties.SetLiveSetting(errorText,AutomationLiveSetting.Assertive);
            var buttons=H();
            var cancel=Btn(commit==null?"关闭":"取消",CloseDialog,"Button",null,"dialog.cancel");
            buttons.Children.Add(cancel);
            if(secondary!=null)buttons.Children.Add(Gap(RunBtn(alternative,secondary,"Button",null,"dialog.alt"),9));
            defaultButton=commit==null?null:RunBtn(submit,commit,"Accent",null,"dialog.submit");
            if(defaultButton!=null)
            {
                defaultButton.ToolTip=submit+"    Ctrl + Enter";
                buttons.Children.Add(Gap(defaultButton,9));
            }
            buttons.HorizontalAlignment=HorizontalAlignment.Right;
            var foot=V(Rule(),Gap(errorText,26,12,24,0),Gap(buttons,26,15,26,18));
            var frame=Box(Dock(inputs,V(heading,Rule()),foot),White,0,null,14);
            frame.Margin=new Thickness(shortWindow?10:18);
            frame.Width=decision?490:638;
            frame.HorizontalAlignment=decision?HorizontalAlignment.Center:HorizontalAlignment.Right;
            if(decision)frame.VerticalAlignment=VerticalAlignment.Center;
            frame.MaxWidth=Math.Max(380,ActualWidth-50);
            modal=frame;
            AutomationProperties.SetName(frame,title);
            if(commit==null||decision)overlay.MouseLeftButtonDown+=delegate(object sender,MouseButtonEventArgs e){
                if(!busy&&e.OriginalSource==overlay){CloseDialog();e.Handled=true;}
            };
            KeyboardNavigation.SetTabNavigation(frame,KeyboardNavigationMode.Cycle);
            KeyboardNavigation.SetControlTabNavigation(frame,KeyboardNavigationMode.Cycle);
            if(sideHelp)
            {
                editorHelp=Box(null,White,16,null,10);
                editorHelp.Visibility=Visibility.Collapsed;
                editorHelp.VerticalAlignment=VerticalAlignment.Center;
                editorHelp.HorizontalAlignment=HorizontalAlignment.Right;
                overlay.Children.Add(editorHelp);
                var rail=editorHelp;
                overlay.SizeChanged+=delegate{
                    frame.Width=Math.Max(444,Math.Min(638,overlay.ActualWidth-304));
                    rail.Width=Math.Max(180,Math.Min(360,overlay.ActualWidth-frame.Width-62));
                    rail.Margin=new Thickness(0,0,frame.Width+36,0);
                };
            }
            overlay.Children.Add(frame);
            layer.IsHitTestVisible=false;
            window.Children.Add(overlay);
            StateChangedInShell();
            Slide(frame,decision?9:38,decision?140:210,!decision);
            if(Motion)
            {
                overlay.Opacity=.65;
                var fade=new DoubleAnimation(.65,1,TimeSpan.FromMilliseconds(115));
                fade.Completed+=delegate{
                    overlay.Opacity=1;
                    overlay.BeginAnimation(OpacityProperty,null);
                };
                overlay.BeginAnimation(OpacityProperty,fade);
            }
            Dispatcher.BeginInvoke(DispatcherPriority.Input,new Action(()=>{
                if(modal==frame)
                {
                    if(first!=null)first.Focus();
                    else cancel.Focus();
                }
            }));
        }
        void CloseDialog()
        {
            if(modal==null)return;
            if(dismissHelp!=null)dismissHelp();
            editorHelp=null;
            window.Children.RemoveAt(1);
            modal=null;
            refreshEditor=null;
            defaultButton=null;
            errorText=null;
            layer.IsHitTestVisible=true;
            StateChangedInShell();
            var origin=restoreFocus as FrameworkElement;
            if(origin!=null&&(!origin.IsVisible||!origin.IsLoaded))
            {
                string id=AutomationProperties.GetAutomationId(origin);
                origin=String.IsNullOrEmpty(id)?null:Find<FrameworkElement>(layer,id);
                if(origin==null)origin=Find<Button>(layer,"nav."+(InTunnelSubview?"tunnels":page));
            }
            if(origin!=null)origin.Focus();
            restoreFocus=null;
            ScheduleImport();
        }
        void Confirm(string title,string detail,string action,Func<Task> next,bool destructive=false)
        {
            Dialog(title,Note(detail,true),action,next,decision:true);
            if(destructive)defaultButton.Style=(Style)FindResource("Danger");
        }
        async Task<bool> SaveChange(string action,Map item,Map detected=null,int restore=0)
        {
            int version=InDialog?editVersion:Revision;
            await core.Call("change",new{Action=action,Item=item,Version=version,Detected=detected,Restore=restore});
            CloseDialog();
            if(action!="archive")
            {
                if(page!="tunnels"||action=="save"||action=="create"||action=="restore")filter="";
                page="tunnels";
                selected=action=="restore"?"":item.S("ID");
            }
            if(!await Refresh(true))
            {
                Notify("配置已保存，等待核心刷新状态。",true);
                return false;
            }
            if(item!=null&&item.S("ID")==""&&(action=="save"||action=="create"))
            {
                selected=Profiles.LastOrDefault().S("ID");
                Draw(false);
            }
            var changed=Selected;
            if(changed!=null&&Visitor(changed)&&changed.B("Enabled")&&!Bound(changed))
                Notify("本机端口已占用，请点击编辑并选择可用端口。",true);
            else Notify(Current.S("Reason"));
            return true;
        }
    }
}
