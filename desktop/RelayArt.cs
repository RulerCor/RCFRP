// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.Windows;
using System.Windows.Media;

namespace RCFRP
{
    // A cutaway through the relay. Each plate is sheared in its own plane.
    // Draw the cable again inside each aperture to keep occlusion continuous.
    internal sealed class RelayArt : FrameworkElement
    {
        static readonly Brush Gold=Ramp("#FFF298","#FFCE17","#F6AB0A"),
            Face=Ramp("#B7C4D2","#546175","#283241"),
            Side=Ramp("#596576","#273141","#10151D"),
            YellowSide=Ramp("#FFDE57","#CB8002","#8C530A");
        static LinearGradientBrush Ramp(string a,string b,string c)
        {
            var brush=new LinearGradientBrush{StartPoint=new Point(.2,0),EndPoint=new Point(.75,1)};
            brush.GradientStops.Add(new GradientStop(((SolidColorBrush)Shell.ColorOf(a)).Color,0));
            brush.GradientStops.Add(new GradientStop(((SolidColorBrush)Shell.ColorOf(b)).Color,.55));
            brush.GradientStops.Add(new GradientStop(((SolidColorBrush)Shell.ColorOf(c)).Color,1));
            brush.Freeze();
            return brush;
        }
        internal RelayArt()
        {
            ClipToBounds=true;
            IsHitTestVisible=false;
            SnapsToDevicePixels=false;
        }
        static Geometry Ring(double size)
        {
            var outer=new RectangleGeometry(new Rect(-size,-size,2*size,2*size),32,32);
            var inner=new RectangleGeometry(new Rect(-size*.67,-size*.67,size*1.34,size*1.34),19,19);
            return new GeometryGroup{FillRule=FillRule.EvenOdd,Children={outer,inner}};
        }
        static void Plate(DrawingContext d,double x,double y,bool gold,bool wire)
        {
            var ring=Ring(106);
            var edge=Shell.ColorOf(gold?"#FFF6B0":"#CCD9EB");
            d.PushTransform(new MatrixTransform(.79,.39,0,1,x,y));
            if(wire)
            {
                d.DrawGeometry(null,new Pen(Shell.ColorOf("#516070"),1.1),ring);
                d.Pop();return;
            }
            for(int i=16;i>0;i--)
            {
                d.PushTransform(new TranslateTransform(i,-.91*i));
                d.DrawGeometry(gold?YellowSide:Side,null,ring);
                d.Pop();
            }
            d.DrawGeometry(gold?Gold:Face,new Pen(edge,1.35),ring);
            d.DrawGeometry(null,new Pen(Shell.ColorOf(gold?"#CA890F":"#263344"),1),Ring(101));
            for(int i=0;i<4;i++)
            {
                d.PushTransform(new RotateTransform(i*90));
                d.DrawEllipse(Shell.Coal,null,new Point(-84,-84),3.3,3.3);
                d.DrawLine(new Pen(edge,1),new Point(-85,-82),new Point(-82,-84));
                if(i%2==0)
                    for(int k=-6;k<=6;k++)
                        d.DrawLine(new Pen(gold?Shell.Coal:edge,2),new Point(k*5-2,-93),new Point(k*5+2,-85));
                d.Pop();
            }
            d.Pop();
        }
        static void Cable(DrawingContext d,double start,double end)
        {
            d.PushClip(new RectangleGeometry(new Rect(start,-100,end-start,600)));
            for(int i=-11;i<=11;i++)
            {
                var path=new StreamGeometry();
                using(var c=path.Open())
                {
                    c.BeginFigure(new Point(32,480+i*4),false,false);
                    c.BezierTo(new Point(53,310-i*5),new Point(90,250+i*2),new Point(207,204+i*1.38),true,true);
                    c.BezierTo(new Point(365,142+i*1.38),new Point(420,120-i*3.2),new Point(686,15+i*7),true,true);
                }
                var brush=i%5==0?Shell.White:i%3==0?Shell.Yellow:Shell.ColorOf("#A9FCD765");
                d.DrawGeometry(null,new Pen(brush,i==0?4:i%5==0?1.8:.85),path);
            }
            d.Pop();
        }
        protected override void OnRender(DrawingContext d)
        {
            double scale=Math.Min(ActualWidth/478,ActualHeight/390);
            if(scale<=0)return;
            d.PushTransform(new MatrixTransform(scale,0,0,scale,(ActualWidth-540*scale)/2,(ActualHeight-354*scale)/2));
            for(int i=-3;i<=3;i++)
            {
                double y=177+145*i;
                d.DrawLine(new Pen(Shell.DarkLine,1),new Point(10,y+104),new Point(600,y-129));
            }
            Cable(d,345,700);
            for(int i=4;i>=0;i--)
            {
                double x=144+i*68;
                Plate(d,x,229-i*27,i==1||i==3,i==0||i==4);
                Cable(d,i==0?-100:x-67,x+1);
            }
            d.Pop();
        }
    }
}
