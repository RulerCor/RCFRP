// SPDX-License-Identifier: Apache-2.0
using System;
using System.Windows;
using System.Windows.Media;

namespace RCFRP
{
    // Vector artwork in device-independent coordinates. It has no interactive
    // hit targets or mock traffic labels and stays crisp on high-DPI displays.
    internal sealed class RelayArt : FrameworkElement
    {
        static readonly Brush Black=Shell.ColorOf("#181F22"), Grey=Shell.ColorOf("#586468"),
            Edge=Shell.ColorOf("#A1ADAE"), Fog=Shell.ColorOf("#D4DBD8"), Gold=Shell.ColorOf("#FFDA24"),
            Steel=Shell.ColorOf("#293437"), Plate=Shell.ColorOf("#F4F6F3"), Wire=Shell.ColorOf("#BCC5C3");
        internal RelayArt(double height)
        {
            Height=height;Width=height*1.56;
            IsHitTestVisible=false;
            SnapsToDevicePixels=false;
        }

        static void Path(DrawingContext d,Brush fill,string geometry,Brush stroke=null,double size=1)
        {
            d.DrawGeometry(fill,stroke==null?null:new Pen(stroke,size),Geometry.Parse(geometry));
        }
        static void Unit(DrawingContext d, double x, double y, double scale, bool accent)
        {
            d.PushTransform(new MatrixTransform(scale,0,0,scale,x,y));
            Path(d,Black,"M0,32 L72,0 148,31 148,61 77,94 0,62 Z");
            Path(d,Grey,"M0,32 L77,63 77,94 0,62 Z");
            Path(d,accent?Gold:Edge,"M0,32 L72,0 148,31 77,64 Z");
            Path(d,Steel,"M10,32 L72,5 137,31 77,59 Z");
            Path(d,Black,"M16,32 L72,8 131,31 77,56 Z");
            Path(d,accent?Gold:Edge,"M36,40 L91,16 105,22 51,46 Z");
            for(int i=0;i<5;i++)
            {
                d.PushTransform(new TranslateTransform(i*7.3,-i*3.2));
                Path(d,Black,"M46,38 L48,37 57,41 55,42 Z");
                d.Pop();
            }
            Path(d,Steel,"M5,40 L71,67 71,85 5,58 Z");
            Path(d,Gold,"M10,46 L30,54 30,63 10,55 Z");
            for(int i=0;i<8;i++)
                d.DrawLine(new Pen(Wire,1.4),new Point(37+4*i,57+1.63*i),new Point(37+4*i,65+1.63*i));
            Path(d,Grey,"M83,68 L142,40 142,56 83,84 Z");
            Path(d,Steel,"M86,70 L140,45 140,54 86,80 Z");
            Path(d,Gold,"M91,71 L106,64 106,68 91,75 Z");
            Path(d,null,"M0,32 L77,64 148,31 M77,64 V94",Plate,1.5);
            d.Pop();
        }

        protected override void OnRender(DrawingContext d)
        {
            base.OnRender(d);
            d.PushTransform(new ScaleTransform(ActualWidth/390,ActualHeight/250));
            for(int y=14;y<248;y+=15)
                for(int x=8;x<386;x+=15)
                    d.DrawRectangle(Fog,null,new Rect(x,y,1.8,1.8));
            Path(d,null,"M32,170 L204,95 364,160 194,238 Z M31,151 L31,186 M47,171 H16 M214,32 H256 M235,12 V52",Wire,1.2);
            Path(d,Fog,"M28,172 L122,132 220,174 131,217 Z");
            Path(d,Fog,"M231,86 L289,58 354,85 295,113 Z M234,189 L293,162 356,189 300,218 Z");
            Path(d,null,"M172,152 L223,129 V106 L295,73 M160,166 L219,193 H285",Black,8);
            Path(d,null,"M172,152 L223,129 V106 L295,73 M160,166 L219,193 H285",Gold,4);
            Path(d,Black,"M216,107 L223,100 230,107 223,114 Z M228,193 L235,186 242,193 235,200 Z");
            d.DrawEllipse(Gold,null,new Point(223,107),3,3);
            d.DrawEllipse(Gold,null,new Point(235,193),3,3);
            Unit(d,242,40,.71,false);
            Unit(d,246,139,.71,false);
            Unit(d,40,99,1.14,false);
            Unit(d,40,55,1.14,true);
            Path(d,null,"M23,85 V47 H62 M315,232 H359 V192",Grey,2);
            Path(d,Gold,"M54,67 L100,47 100,52 54,72 Z M319,45 L358,62 358,66 319,50 Z");
            d.Pop();
        }
    }
}
