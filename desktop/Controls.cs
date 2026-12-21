// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.Collections.Generic;
using System.Globalization;
using System.Linq;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Automation;
using System.Windows.Controls;
using System.Windows.Media;
using System.Windows.Shapes;
using System.Windows.Input;

namespace RCFRP
{
    internal partial class Shell : Window
    {
        internal static readonly Brush Coal = ColorOf("#171C25"), Paper = ColorOf("#F2F4F6"), White = Brushes.White,
            Ink = ColorOf("#121821"), Text = ColorOf("#394655"), Yellow = ColorOf("#FFD536"),
            Line = ColorOf("#D8DEE4"), Mint = ColorOf("#DDF5EC"), Green = ColorOf("#00664B"),
            Orange = ColorOf("#834400"), Wash = ColorOf("#FFF4D3"), Red = ColorOf("#AF2924"),
            SoftRed = ColorOf("#FFEBE9"), Cool = ColorOf("#E9EDF2"), DarkLine = ColorOf("#3C4655");
        static readonly FontFamily Latin = new FontFamily("Bahnschrift, Segoe UI, Microsoft YaHei UI");
        static readonly FontFamily Code = new FontFamily("Consolas, Microsoft YaHei UI");
        static readonly FontFamily UI = new FontFamily("Microsoft YaHei UI, Microsoft YaHei, Segoe UI");

        internal static Brush ColorOf(string color)
        {
            var b = (SolidColorBrush)new BrushConverter().ConvertFromString(color);
            b.Freeze();
            return b;
        }

        internal static TextBlock T(string text, double size=15, Brush color=null, bool bold=false, bool wrap=false)
        {
            var t = new TextBlock { Text = text ?? "", FontSize = size, Foreground = color ?? Ink, FontFamily=UI,
                FontWeight = bold ? FontWeights.Bold : FontWeights.Normal, VerticalAlignment = VerticalAlignment.Center,
                TextWrapping = wrap ? TextWrapping.Wrap : TextWrapping.NoWrap,
                TextTrimming = wrap ? TextTrimming.None : TextTrimming.CharacterEllipsis };
            if (!wrap) t.ToolTipOpening += delegate(object sender, ToolTipEventArgs e) { if (t.Text == "") e.Handled=true; };
            return t;
        }

        static TextBlock Tech(string text, double size=16, Brush color=null, bool bold=true)
        {
            var t=T(text,size,color,bold);
            t.FontFamily=Latin;
            return t;
        }
        static TextBlock Mono(string text, double size=16, Brush color=null)
        {
            var t = T(text, size, color);
            t.FontFamily = Code;
            t.ToolTip = text;
            return t;
        }
        static TextBlock Help(string text, Brush color=null)
        {
            var t=T(text,15,color ?? Text,false,true);
            t.LineHeight=24;
            return t;
        }
        static TElement Identify<TElement>(TElement element, string id, string label=null) where TElement:FrameworkElement
        {
            AutomationProperties.SetAutomationId(element,id);
            if (!String.IsNullOrEmpty(label)) AutomationProperties.SetName(element,label);
            return element;
        }
        static TElement Gap<TElement>(TElement e,double left=0,double top=0,double right=0,double bottom=0) where TElement:FrameworkElement
        {
            e.Margin=new Thickness(left,top,right,bottom);
            return e;
        }
        static TElement Below<TElement>(TElement e,double space=12) where TElement:FrameworkElement {return Gap(e,0,space);}
        static TElement Right<TElement>(TElement e,double space=9) where TElement:FrameworkElement {return Gap(e,0,0,space);}
        static StackPanel V(params FrameworkElement[] children)
        {
            var v=new StackPanel();
            foreach(var child in children) if(child!=null) v.Children.Add(child);
            return v;
        }
        static StackPanel H(params FrameworkElement[] children)
        {
            var h=V(children);
            h.Orientation=Orientation.Horizontal;
            h.VerticalAlignment=VerticalAlignment.Center;
            return h;
        }
        static WrapPanel Flow(params FrameworkElement[] children)
        {
            var wrap=new WrapPanel { Margin=new Thickness(0,0,-8,-8) };
            foreach(var item in children) if(item!=null) wrap.Children.Add(Gap(item,0,0,8,8));
            return wrap;
        }
        static Grid Columns(string widths, params FrameworkElement[] children)
        {
            var grid=new Grid();
            var sizes=widths.Split(' ');
            for(int i=0;i<sizes.Length;i++)
            {
                var w=sizes[i];
                grid.ColumnDefinitions.Add(new ColumnDefinition{ Width=w=="a"?GridLength.Auto:
                    w.EndsWith("*")?new GridLength(w.Length==1?1:Double.Parse(w.TrimEnd('*'),CultureInfo.InvariantCulture),GridUnitType.Star):
                    new GridLength(Double.Parse(w,CultureInfo.InvariantCulture)) });
                if(i<children.Length&&children[i]!=null)
                {
                    Grid.SetColumn(children[i],i);
                    grid.Children.Add(children[i]);
                }
            }
            return grid;
        }
        static DockPanel Dock(FrameworkElement body,FrameworkElement head=null,FrameworkElement foot=null)
        {
            var d = new DockPanel();
            if(head!=null){DockPanel.SetDock(head,System.Windows.Controls.Dock.Top);d.Children.Add(head);}
            if(foot!=null){DockPanel.SetDock(foot,System.Windows.Controls.Dock.Bottom);d.Children.Add(foot);}
            d.Children.Add(body);
            return d;
        }
        static ScrollViewer Scroll(FrameworkElement child)
        {
            return new ScrollViewer{Content=child,VerticalScrollBarVisibility=ScrollBarVisibility.Auto,
                HorizontalScrollBarVisibility=ScrollBarVisibility.Disabled,Focusable=false, PanningMode=PanningMode.VerticalOnly};
        }
        static Border Box(FrameworkElement child,Brush bg=null,double pad=0,Brush border=null,double radius=0)
        {
            return new Border { Child=child,Background=bg,Padding=new Thickness(pad), BorderBrush=border,
                BorderThickness=new Thickness(border==null?0:1), CornerRadius=new CornerRadius(radius) };
        }
        static Border Card(FrameworkElement child,double padding=20)
        {
            return Box(child,White,padding,SystemParameters.HighContrast?Ink:null,10);
        }
        static Border TableRow(FrameworkElement child,double y=13)
        {
            var row=Box(child,White,0,Line);
            row.BorderThickness=new Thickness(0,0,0,1);
            row.Padding=new Thickness(18,y,18,y);
            return row;
        }
        static Border Rule(Brush color=null)
        {
            return new Border{Background=color??Line,Height=1};
        }
        static Border Badge(string text,Brush color=null,Brush bg=null)
        {
            var b=Box(T(text,14,color??Ink,true),bg??Cool,0,null,5);
            b.Padding=new Thickness(9,4,9,4);
            b.VerticalAlignment=VerticalAlignment.Center;
            b.HorizontalAlignment=HorizontalAlignment.Left;
            return b;
        }
        static Ellipse Dot(Brush color,double size=8)
        {
            return new Ellipse{Width=size,Height=size,Fill=color,VerticalAlignment=VerticalAlignment.Center};
        }
        static FrameworkElement Flag(string text,Brush color)
        {
            return H(Right(Dot(color),7),T(text,15,color,true));
        }
        static Border Note(string text, bool warning=false)
        {
            var color=warning?Orange:Text;
            var b=Box(Columns("a *",Right(Glyph(warning?"alert":"info",color,19),11),Help(text,color)),
                warning?Wash:Paper,14,null,7);
            return b;
        }
        static Button Symbol(Button button,string icon)
        {
            button.Content=Glyph(icon,button.Foreground,19);
            button.Width=40;
            button.Padding=new Thickness(0);
            button.ToolTip=AutomationProperties.GetName(button);
            ToolTipService.SetInitialShowDelay(button,300);
            return button;
        }

        Border editorHelp;
        Action dismissHelp;

        // The tunnel editor reserves the space beside its sheet for a single live explanation.
        FrameworkElement Explain(FrameworkElement heading,string label,TextBlock text)
        {
            var body=Identify(Below(Box(text,Paper,10,null,6),6),"help.body."+label);
            body.Visibility=Visibility.Collapsed;
            var toggle=Identify(new Button{Style=(Style)FindResource("Quiet"),
                Content=Glyph("info",Text,16),Padding=new Thickness(0),Width=28,MinHeight=28},
                "help."+label,label+"说明");
            toggle.ToolTip="查看"+label+"说明";
            AutomationProperties.SetItemStatus(toggle,"已收起");
            var line=Columns("* a",heading,Gap(toggle,4));
            if(heading is TextBlock)line.HorizontalAlignment=HorizontalAlignment.Left;
            var block=V(line,body);
            Action<bool> mark=open=>{
                body.Visibility=open?Visibility.Visible:Visibility.Collapsed;
                toggle.Background=open?Cool:Brushes.Transparent;
                toggle.ToolTip=(open?"收起":"查看")+label+"说明";
                AutomationProperties.SetItemStatus(toggle,open?"已展开":"已收起");
            };
            Action hide=null;
            hide=delegate{
                mark(false);
                if(dismissHelp!=hide)return;
                dismissHelp=null;
                ((StackPanel)body.Parent).Children.Remove(body);
                editorHelp.Child=null;
                editorHelp.Visibility=Visibility.Collapsed;
                block.Children.Add(body);
            };
            toggle.IsVisibleChanged+=delegate{if(!toggle.IsVisible&&dismissHelp==hide)hide();};
            toggle.Click+=delegate{
                if(body.Visibility==Visibility.Visible){hide();return;}
                if(editorHelp!=null)
                {
                    if(dismissHelp!=null)dismissHelp();
                    block.Children.Remove(body);
                    var close=Symbol(Btn("收起说明",hide,"Quiet",null,"help.close"),"close");
                    var caption=T(label,19,Ink,true,true);
                    editorHelp.Child=V(Columns("* a",caption,close),body);
                    editorHelp.Visibility=Visibility.Visible;
                    dismissHelp=hide;
                }
                mark(true);
            };
            return block;
        }
        FrameworkElement Heading(string label,string hint,double size=19)
        {
            return Explain(T(label,size,Ink,true),label,Help(hint));
        }
        FrameworkElement Field(string label,FrameworkElement control,string hint=null,TextBlock explanation=null)
        {
            var head=T(label,15,Ink,true);
            AutomationProperties.SetLabeledBy(control,head);
            var detail=explanation??(hint==null?null:Help(hint));
            return V(detail==null?head:Explain(head,label,detail),Below(control,detail==null?7:4));
        }
        static TextBox Input(string text,string id,int limit=512)
        {
            return Identify(new TextBox {Text=text??"",MaxLength=limit},id);
        }
        static ComboBox Select(string id,IEnumerable<string> names,int selected=0)
        {
            var c=Identify(new ComboBox(),id);
            foreach(string name in names)c.Items.Add(name);
            c.SelectedIndex=selected;
            return c;
        }
        static CheckBox Check(string id,string title,bool value=false)
        {
            return Identify(new CheckBox{Content=T(title,15,Ink,false,true), IsChecked=value},id,title);
        }

        static readonly Dictionary<string,string> Icons=new Dictionary<string,string>{
            {"back","M20,12 H4 M11,5 L4,12 11,19"},
            {"info","M2,12 A10,10 0 1 1 22,12 A10,10 0 1 1 2,12 M12,11 V17 M12,7 V7.4"},
            {"alert","M12,3 L22,21 H2 Z M12,10 V14 M12,17 V17.3"},
            {"edit","M4,15 L16,3 21,8 9,20 3,21 Z M13,6 L18,11"},
            {"export","M12,16 V2 M6,8 L12,2 18,8 M3,15 V21 H21 V15"},
            {"server","M3,3 H21 V10 H3 Z M3,14 H21 V21 H3 Z M7,6.5 H8 M7,17.5 H8"},
            {"monitor","M2,4 H22 V17 H2 Z M12,17 V21 M7,21 H17"},
            {"link","M9,8 L12,5 C18,-1 26,7 20,13 L17,16 M7,8 L4,11 C-2,17 6,25 12,19 L15,16 M8,16 L16,8"},
            {"activity","M2,13 H7 L10,4 14,20 17,13 H22"},
            {"clock","M2,12 A10,10 0 1 1 22,12 A10,10 0 1 1 2,12 M12,6 V12 L16,14"},
            {"account","M8,7 A4,4 0 1 1 16,7 A4,4 0 1 1 8,7 M3,21 C3,12 21,12 21,21 Z"},
            {"admin","M12,2 L21,6 V12 C21,17 17,20 12,22 C7,20 3,17 3,12 V6 Z M8,12 L11,15 L17,9"},
            {"tunnels","M2,6 L2,3 10,3 10,9 2,9 Z M14,15 L22,15 22,21 14,21 Z M13,6 H18 V12 M11,18 H6 V12"},
            {"apps","M3,3 H10 V10 H3 Z M14,3 H21 V10 H14 Z M3,14 H10 V21 H3 Z M14,14 H21 V21 H14 Z"},
            {"network","M9,2 H15 V8 H9 Z M2,16 H8 V22 H2 Z M16,16 H22 V22 H16 Z M12,8 V12 M5,16 V12 H19 V16"},
            {"archive","M2,3 H22 V8 H2 Z M4,8 V21 H20 V8 M9,13 H15"},
            {"events","M4,3 H20 V21 H4 Z M8,8 H16 M8,12 H16 M8,16 H13"},
            {"settings","M3,6 H13 M17,6 H21 M3,12 H6 M10,12 H21 M3,18 H13 M17,18 H21 M13,4 H17 V8 H13 Z M6,10 H10 V14 H6 Z M13,16 H17 V20 H13 Z"},
            {"import","M12,2 V15 M6,9 L12,15 18,9 M3,15 V21 H21 V15"},
            {"add","M12,3 V21 M3,12 H21"},
            {"bolt","M14,2 L4,14 H11 L10,22 20,9 H13 Z"},
            {"close","M5,5 L19,19 M19,5 L5,19"},
            {"refresh","M19,4 V10 H13 M19,10 C17,2 6,2 4,10 M5,20 V14 H11 M5,14 C7,22 18,22 20,14"},
            {"search","M16,16 L22,22 M18,10 A8,8 0 1 1 2,10 A8,8 0 1 1 18,10"},
            {"swap","M3,7 H21 L17,3 M21,17 H3 L7,21"},
            {"copy","M7,7 H21 V21 H7 Z M3,16 V3 H16"},
            {"arrow","M4,12 H20 M13,5 L20,12 13,19"},
            {"check","M3,12 L9,18 21,5"},
            {"folder","M2,6 V4 H10 L13,7 H22 V20 H2 Z M2,10 H22"}
        };
        static FrameworkElement Glyph(string name,Brush color,double size=20)
        {
            var icon = new Path {Data=Geometry.Parse(Icons[name]),Stroke=color,StrokeThickness=1.8,StrokeLineJoin=PenLineJoin.Round,
                StrokeStartLineCap=PenLineCap.Round,StrokeEndLineCap=PenLineCap.Round};
            var canvas=new Canvas{Width=24,Height=24};
            canvas.Children.Add(icon);
            return new Viewbox {Width=size,Height=size,Child=canvas,VerticalAlignment=VerticalAlignment.Center};
        }
        static FrameworkElement Brand(double size=36,Brush brush=null)
        {
            var mark=new Path { Data=Geometry.Parse("M0,68 L32,0 H106 L95,23 H48 L27,68 Z M38,68 L56,32 H85 L75,52 H66 L58,68 Z"),
                Fill=brush??Yellow, Stretch=Stretch.Uniform,Width=size, Height=size*0.72 };
            return mark;
        }

        Button Btn(string label, Action click, string kind="Button",string icon=null,string id=null)
        {
            return MakeButton(label,()=>{click();return Task.CompletedTask;},kind,icon,id,false);
        }
        Button RunBtn(string label,Func<Task> click,string kind="Button",string icon=null,string id=null)
        {
            return MakeButton(label,click,kind,icon,id,true);
        }
        Button MakeButton(string label,Func<Task> click,string kind,string icon,string id,bool async)
        {
            var button=Identify(new Button { Style=(Style)FindResource(kind),Content=label },id??label,label);
            if(icon=="edit"||(icon=="refresh"&&kind!="Accent")||icon=="swap")
                Symbol(button,icon);
            else if(icon!=null)button.Content=H(Right(Glyph(icon,button.Foreground,18),8),T(label,15,button.Foreground,true));
            button.Click+=async delegate
            {
                if(busy)return;
                if(async)await Perform(click,button);
                else
                {
                    try{await click();}catch(Exception e){Error(e);}
                }
            };
            return button;
        }
    }
}
