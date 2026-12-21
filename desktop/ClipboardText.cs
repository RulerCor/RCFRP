// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.Runtime.InteropServices;
using System.Text;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Interop;
using System.Windows.Threading;

namespace RCFRP
{
    internal partial class Shell
    {
        // Use CF_UNICODETEXT so a successful copy does not depend on an OLE
        // flush or on the lifetime of the short-lived login screen.
        [DllImport("user32.dll")] static extern bool OpenClipboard(IntPtr owner);
        [DllImport("user32.dll")] static extern bool CloseClipboard();
        [DllImport("user32.dll")] static extern bool EmptyClipboard();
        [DllImport("user32.dll")] static extern IntPtr SetClipboardData(uint format,IntPtr block);
        [DllImport("kernel32.dll")] static extern IntPtr GlobalAlloc(uint flags,UIntPtr bytes);
        [DllImport("kernel32.dll")] static extern IntPtr GlobalLock(IntPtr block);
        [DllImport("kernel32.dll")] static extern bool GlobalUnlock(IntPtr block);
        [DllImport("kernel32.dll")] static extern IntPtr GlobalFree(IntPtr block);
#if DESKTOP_TESTS
        internal bool ClipboardBusy, BrowserBlocked;
        internal int DevicePageOpens;
#endif
        bool TryCopy(string value)
        {
            if(String.IsNullOrEmpty(value)||value.IndexOf('\0')>=0)return false;
#if DESKTOP_TESTS
            if(ClipboardBusy)return false;
            Copied=value;
            return true;
#else
            try
            {
                IntPtr owner=new WindowInteropHelper(this).Handle;
                if(owner==IntPtr.Zero)return false;
                byte[] text=Encoding.Unicode.GetBytes(value+"\0");
                IntPtr block=GlobalAlloc(0x0002,(UIntPtr)text.Length);
                if(block==IntPtr.Zero)return false;
                try
                {
                    IntPtr dest=GlobalLock(block);
                    if(dest==IntPtr.Zero)return false;
                    try{Marshal.Copy(text,0,dest,text.Length);}
                    finally{GlobalUnlock(block);}
                    // Short contention is common with clipboard history and
                    // remote desktops. Bound the total UI delay to 100 ms.
                    for(int i=0;!OpenClipboard(owner);i++)
                    {
                        if(i==5)return false;
                        System.Threading.Thread.Sleep(20);
                    }
                    try
                    {
                        if(!EmptyClipboard()||SetClipboardData(13,block)==IntPtr.Zero)return false;
                        block=IntPtr.Zero;
                        return true;
                    }
                    finally{CloseClipboard();}
                }
                finally{if(block!=IntPtr.Zero)GlobalFree(block);}
            }
            catch(Exception){return false;}
#endif
        }

        TextBox SelectableText(string value,string id)
        {
            var field=Input(value,id,Math.Max(512,value.Length));
            field.IsReadOnly=true;
            field.IsUndoEnabled=false;
            field.Background=White;
            field.Foreground=Ink;
            field.GotKeyboardFocus+=delegate{field.SelectAll();};
            return field;
        }
        void CopyText(string value,Button button)
        {
            if(!TryCopy(value))
            {
                var field=SelectableText(value,"copy.manual");
                field.TextWrapping=TextWrapping.Wrap;
                Dialog("手动复制",V(Help("剪贴板正忙，可以选中下方文字按 Ctrl+C，或手动输入。"),Below(field)),null,null);
                field.Focus();field.SelectAll();
                return;
            }
            Notify("已复制");
            var pending=button.Tag as DispatcherTimer;
            if(pending!=null){pending.Stop();pending.Start();return;}
            var original=button.Content;
            if(original!=null)
            {
                button.Content=original is string?(object)"已复制域名":Glyph("check",Green,19);
                var reset=new DispatcherTimer {Interval=TimeSpan.FromMilliseconds(1600)};
                button.Tag=reset;
                reset.Tick+=delegate{button.Content=original;button.Tag=null;reset.Stop();};
                reset.Start();
            }
        }
    }
}
