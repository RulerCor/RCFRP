// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.Collections.Generic;
using System.Linq;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;
using System.Windows.Shapes;
using Map=System.Collections.Generic.Dictionary<string,object>;

namespace RCFRP
{
    internal partial class Shell
    {
        // This chart uses only live session counters. Empty tracks indicate
        // that no sessions are open. They are never drawn as estimated shares.
        FrameworkElement Distribution(Map p)
        {
            var keys=p.Values("Edges");
            var view=V();
            var total=Tech("0",30,White);
            total.HorizontalAlignment=HorizontalAlignment.Center;
            var caption=T("会话",14,White,true);
            caption.HorizontalAlignment=HorizontalAlignment.Center;
            var stack=V(total,caption);
            stack.VerticalAlignment=VerticalAlignment.Center;
            var origin=Box(stack,Coal,0,null,8);
            origin.Height=78;
            origin.VerticalAlignment=VerticalAlignment.Center;
            var visible=keys.Length>4?3:keys.Length;
            var groups=keys.Take(visible).Select(key=>new[]{key}).ToList();
            if(visible<keys.Length)groups.Add(keys.Skip(visible).ToArray());
            var routes=new Canvas{Width=30,Height=groups.Count*57};
            var tracks=new StackPanel();
            var fields=new List<TextBlock>();
            var fills=new List<ColumnDefinition>();
            var remains=new List<ColumnDefinition>();
            var lamps=new List<Ellipse>();
            double middle=routes.Height/2.0;
            for(int i=0;i<groups.Count;i++)
            {
                double y=i*57+28;
                double shift=(y>middle?1:-1)*Math.Min(12,Math.Abs(y-middle));
                var wire=new Polyline{Stroke=ColorOf("#738182"),StrokeThickness=1.6,StrokeLineJoin=PenLineJoin.Round,
                    Points=new PointCollection{new Point(0,middle),new Point(5,middle),
                        new Point(16,middle+shift),new Point(16,y),new Point(27,y)}};
                routes.Children.Add(wire);
                var light=Dot(Text,7);
                Canvas.SetLeft(light,23);Canvas.SetTop(light,y-3);
                routes.Children.Add(light);lamps.Add(light);
                var group=groups[i];
                var endpoint=group.Length==1?Mono(group[0],15,Text):T("其余 "+group.Length+" 个入口",15,Text);
                var count=Tech("0",16,Ink);
                fields.Add(count);
                var track=new Grid{Height=6,Background=Cool};
                var fill=new ColumnDefinition();var empty=new ColumnDefinition();
                fills.Add(fill);remains.Add(empty);
                track.ColumnDefinitions.Add(fill);track.ColumnDefinitions.Add(empty);
                track.Children.Add(new Border{Background=Green,CornerRadius=new CornerRadius(3)});
                var row=V(Columns("* a",Right(endpoint,8),count),Below(track,6));
                row.VerticalAlignment=VerticalAlignment.Center;
                var wrap=Box(row);wrap.Height=57;
                tracks.Children.Add(wrap);
            }
            Action draw=delegate
            {
                var paths=Access(p).Rows("Paths");
                var counters=new Dictionary<string,int>();
                var states=new Dictionary<string,bool>();
                foreach(string k in keys)
                {
                    if(Visitor(p))
                    {
                        var path=paths.FirstOrDefault(x=>x.S("Address")==k);
                        counters[k]=path.N("Sessions");
                        states[k]=path.S("Phase")=="ready";
                    }
                    else
                    {
                        var node=Node(k);
                        counters[k]=node.N(UDP(p)?"udpSessions":"sessions");
                        states[k]=Ready(node,p);
                    }
                }
                int all=counters.Values.Sum();
                total.Text=all.ToString();
                for(int i=0;i<groups.Count;i++)
                {
                    int n=groups[i].Sum(k=>counters[k]);
                    fields[i].Text=n+(all>0?"   "+(100.0*n/all).ToString("0.#")+"%":"");
                    lamps[i].Fill=groups[i].Any(k=>states[k])?Green:ColorOf("#687174");
                    fills[i].Width=new GridLength(n,GridUnitType.Star);
                    remains[i].Width=new GridLength(Math.Max(1,all)-n,GridUnitType.Star);
                }
            };
            live.Add(draw);draw();
            var title=T("入口会话分布",16,Ink,true);
            System.Windows.Automation.AutomationProperties.SetAutomationId(title,"distribution");
            var right=T(Visitor(p)?"本机访问":Protocol(p)+" 发布",14,Text);
            view.Children.Add(Columns("* a",title,right));
            view.Children.Add(Below(Columns("68 32 *",origin,routes,Gap(tracks,6)),7));
            var card=Card(view,16);
            card.ToolTip=Visitor(p)?"显示当前设备通过各入口建立的连接。":"按入口和协议统计会话。共用网站入口时包含该端口的所有网站。";
            return Below(card,6);
        }
    }
}
