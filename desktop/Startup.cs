// SPDX-License-Identifier: Apache-2.0
using System;
using System.IO;
using System.Runtime.InteropServices;
using System.Runtime.InteropServices.ComTypes;
using System.Text;
using System.Threading.Tasks;
using System.Windows;

namespace RCFRP
{
    // Use the same per-user Startup shortcut as Setup. Never claim another
    // installation's shortcut or edit a machine-wide startup location.
    internal sealed class Startup
    {
        [ComImport,Guid("00021401-0000-0000-C000-000000000046")]
        class ShellLink {}
        [ComImport,InterfaceType(ComInterfaceType.InterfaceIsIUnknown),Guid("000214F9-0000-0000-C000-000000000046")]
        interface ILink
        {
            void GetPath([Out,MarshalAs(UnmanagedType.LPWStr)] StringBuilder path,int max,IntPtr data,uint flags);
            void GetIDList(out IntPtr list);
            void SetIDList(IntPtr list);
            void GetDescription([Out,MarshalAs(UnmanagedType.LPWStr)] StringBuilder value,int max);
            void SetDescription([MarshalAs(UnmanagedType.LPWStr)] string value);
            void GetWorkingDirectory([Out,MarshalAs(UnmanagedType.LPWStr)] StringBuilder value,int max);
            void SetWorkingDirectory([MarshalAs(UnmanagedType.LPWStr)] string value);
            void GetArguments([Out,MarshalAs(UnmanagedType.LPWStr)] StringBuilder value,int max);
            void SetArguments([MarshalAs(UnmanagedType.LPWStr)] string value);
            void GetHotkey(out short value);
            void SetHotkey(short value);
            void GetShowCmd(out int value);
            void SetShowCmd(int value);
            void GetIconLocation([Out,MarshalAs(UnmanagedType.LPWStr)] StringBuilder path,int max,out int index);
            void SetIconLocation([MarshalAs(UnmanagedType.LPWStr)] string path,int index);
            void SetRelativePath([MarshalAs(UnmanagedType.LPWStr)] string path,uint reserved);
            void Resolve(IntPtr owner,uint flags);
            void SetPath([MarshalAs(UnmanagedType.LPWStr)] string path);
        }

        readonly string exe,root,shortcut;
        internal Startup(string executable,string folder)
        {
            exe=Path.GetFullPath(executable);
            root=Path.GetDirectoryName(exe);
            if(!String.Equals(root,Path.GetFullPath(Environment.CurrentDirectory),StringComparison.OrdinalIgnoreCase)||
                !String.Equals(Path.GetFileName(exe),"RCFRP.exe",StringComparison.OrdinalIgnoreCase)||
                String.IsNullOrWhiteSpace(folder)||!Directory.Exists(folder))
                throw new Notice("请在 RCFRP.exe 所在目录使用登录启动。");
            shortcut=Path.Combine(folder,"RCFRP.lnk");
        }
        internal bool IsEnabled()
        {
            if(!File.Exists(shortcut))return false;
            if((File.GetAttributes(shortcut)&FileAttributes.ReparsePoint)!=0)throw new Notice("快捷方式由其他应用管理。");
            ILink link=(ILink)new ShellLink();
            try
            {
                ((IPersistFile)link).Load(shortcut,0);
                var target=new StringBuilder(32768);
                var args=new StringBuilder(32768);
                link.GetPath(target,target.Capacity,IntPtr.Zero,4);
                link.GetArguments(args,args.Capacity);
                if(!String.Equals(target.ToString(),exe,StringComparison.OrdinalIgnoreCase)||args.ToString().Trim()!="-background")
                    throw new Notice("已存在其他启动快捷方式，已保留原文件。");
                return true;
            }
            finally{Marshal.FinalReleaseComObject(link);}
        }
        internal void Set(bool enabled)
        {
            if(enabled==IsEnabled())return;
            if(!enabled){File.Delete(shortcut);return;}
            ILink link=(ILink)new ShellLink();
            string tmp=Path.Combine(Path.GetDirectoryName(shortcut),".rcfrp-"+Guid.NewGuid().ToString("N")+".tmp");
            try
            {
                link.SetPath(exe);
                link.SetWorkingDirectory(root);
                link.SetArguments("-background");
                link.SetDescription("RCFRP");
                ((IPersistFile)link).Save(tmp,true);
                File.Move(tmp,shortcut);
            }
            finally
            {
                Marshal.FinalReleaseComObject(link);
                if(File.Exists(tmp))File.Delete(tmp);
            }
            if(!IsEnabled())throw new Notice("无法保存登录启动设置。");
        }
    }

    internal partial class Shell
    {
        Startup startup;
        bool autoStart;
        string startupHint;
        async Task ReadStartup()
        {
            try
            {
#if DESKTOP_TESTS
                string dir=Environment.CurrentDirectory;
                startup=new Startup(System.IO.Path.Combine(dir,"RCFRP.exe"),dir);
#else
                string exe=(string)await core.Call("application",null);
                startup=new Startup(exe,Environment.GetFolderPath(Environment.SpecialFolder.Startup));
#endif
                await Task.Yield();
                autoStart=startup.IsEnabled();
                startupHint=null;
            }
            catch(Exception e)
            {
                startup=null;
                startupHint=e is Notice?e.Message:"登录启动设置不可用，请检查 Windows 启动目录。";
            }
        }
        async Task SetStartup()
        {
            if(startup==null)return;
            try
            {
                startup.Set(!autoStart);
                await ReadStartup();
                Draw(true);
                Notify(autoStart?"已设为登录时在托盘启动。":"已关闭登录启动。");
            }
            catch(Exception e)
            {
                throw new Notice(e is Notice?e.Message:"修改失败，请检查 Windows 启动目录权限。");
            }
        }
        FrameworkElement StartupRow()
        {
            return startup==null?(FrameworkElement)Help(startupHint??"正在读取登录设置…",Text):
                Columns("* a",Right(Help(autoStart?"登录 Windows 时在托盘启动，继续上次启用的隧道。":"已关闭登录启动，打开客户端时继续上次启用的隧道。")),
                    RunBtn(autoStart?"关闭登录启动":"开启登录启动",SetStartup,"Button",null,"startup"));
        }
    }
}
