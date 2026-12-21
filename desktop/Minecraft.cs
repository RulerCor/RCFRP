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

        static FrameworkElement ServerReview(JavaServer cfg)
        {
            Func<string,bool,FrameworkElement> row=(label,active)=>Columns("* a",T(label,16,Ink,true),
                Flag(active?"已开启":"未确认开启",active?Green:Orange));
            return V(Identify(Help(cfg.Location),"mc.path"),Below(Card(V(
                row("允许玩家转移",cfg.Transfers),Gap(Rule(),0,13,0,13),
                row("正版验证",cfg.Online),Gap(Rule(),0,13,0,13),
                row("白名单",cfg.Whitelist),Gap(Rule(),0,13,0,13),
                Columns("* a",T("游戏服端口",16,Ink,true),Tech(cfg.Port>0?cfg.Port.ToString():"未指定",17))
                ),18)),Below(Note(cfg.Transfers?"已配置 accepts-transfers=true。如果游戏服正在运行，确认它已加载这份配置。":
                "只将 accepts-transfers 设为 true，保留同目录的原文件备份。改完后需要重启游戏服。")),
                !cfg.Online||!cfg.Whitelist?Below(Note("建议先在游戏服开启正版验证和白名单。此工具不会修改这两项。",true)):null);
        }
        static string PickProperties(Window owner)
        {
            var file=new Microsoft.Win32.OpenFileDialog{Title="选择游戏服的 server.properties",CheckFileExists=true,
                DereferenceLinks=false,Filter="游戏服配置|server.properties",FileName="server.properties",Multiselect=false};
            return file.ShowDialog(owner)==true?file.FileName:null;
        }
        void MinecraftSettings()
        {
            string file=PickProperties(this);
            if(file!=null)ReviewProperties(new JavaServer(file));
        }
        void ReviewProperties(JavaServer cfg)
        {
            var body=V(ServerReview(cfg));
            if(cfg.Port!=0&&Selected.N("Port")!=cfg.Port)
                body.Children.Add(Below(Note("文件中的端口与当前隧道不同，请核对是否选对了游戏服。",true)));
            if(cfg.Transfers){Dialog("检查游戏服设置",body,null,null);return;}
            Dialog("检查游戏服设置",body,"备份并开启",delegate{
                string backup=cfg.Enable();
                Dialog("已开启玩家转移",V(Note("请重启游戏服以加载新配置。RCFRP 可以继续运行。"),Below(Help("原文件已备份到 "+backup))),null,null);
                return Task.CompletedTask;
            });
        }

        // Runs without the routing core, so an existing host keeps its tunnels.
        internal static Window HostTool()
        {
            var title=Box(V(Columns("* a",T("Minecraft Java 服务器",23,White,true),Brand(45)),
                Below(T("检查单地址分流设置",16,White),6)),Coal,22);
            var body=new Border();
            var status=Help("",Red);
            var select=Identify(new Button{Content="选择 server.properties",Style=(Style)Application.Current.FindResource("Button")},"mc.open");
            var enable=Identify(new Button{Content="备份并开启",Style=(Style)Application.Current.FindResource("Accent"),Visibility=Visibility.Collapsed},"mc.enable");
            var intro=Help("在开服电脑上选择游戏服配置。玩家只需在多人游戏里填写同一个服务器地址，无需安装 RCFRP。");
            var view=V(intro,Below(body,15),Below(status,8));
            var app=new Window{Title="RCFRP  ·  服主工具",Width=630,Height=Math.Min(750,SystemParameters.WorkArea.Height-10),
                MinWidth=455,MinHeight=380,FontFamily=UI,FontSize=15,Background=Paper,WindowStartupLocation=WindowStartupLocation.CenterScreen,
                Content=Dock(Scroll(Gap(view,22,18,22,8)),title,Box(Columns("a * a",select,null,enable),White,18))};
            using(var stream=Program.Resource("Icon"))app.Icon=System.Windows.Media.Imaging.BitmapFrame.Create(stream,
                System.Windows.Media.Imaging.BitmapCreateOptions.PreservePixelFormat,System.Windows.Media.Imaging.BitmapCacheOption.OnLoad);
            JavaServer picked=null;
            select.Click+=delegate{
                string path=PickProperties(app);
                if(path==null)return;
                enable.Visibility=Visibility.Collapsed;
                body.Child=null;status.Text="";
                try
                {
                    picked=new JavaServer(path);
                    body.Child=ServerReview(picked);
                    if(!picked.Transfers)enable.Visibility=Visibility.Visible;
                }
                catch(Exception ex){status.Text=ex is Notice?ex.Message:"无法读取配置。请检查文件和读取权限。";}
            };
            enable.Click+=delegate{
                enable.Visibility=Visibility.Collapsed;
                try
                {
                    var backup=picked.Enable();
                    body.Child=Card(V(Flag("已开启玩家转移",Green),Below(Help("请重启游戏服。无需退出当前穿透客户端。")),
                        Below(Help("原配置已备份到 "+backup))));
                    status.Text="";
                }
                catch(Exception ex){status.Text=ex is Notice?ex.Message:"未能保存，请检查文件占用和写入权限，再重新选择文件。";}
            };
            return app;
        }
    }
}
