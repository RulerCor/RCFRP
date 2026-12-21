// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.IO;
using System.Linq;
using System.Text;
using System.Threading.Tasks;

namespace RCFRP
{
    internal partial class Shell
    {
        async Task TestServerProperties()
        {
            string root=System.IO.Path.Combine(Environment.CurrentDirectory,"demo");
            Directory.CreateDirectory(root);
            string name=System.IO.Path.Combine(root,"server.properties");
            string before="# 测试服务\r\nonline-mode=true\r\nwhite-list=true\r\nserver-port="+Selected.N("Port")+"\r\nmotd=保留=配置\r\n  accepts-transfers : false\r\n";
            var enc=new UTF8Encoding(false);
            File.WriteAllText(name,before,enc);
            var cfg=new JavaServer(name);
            Require(!cfg.Transfers&&cfg.Online&&cfg.Whitelist&&cfg.Port==Selected.N("Port"),"settings read");
            ReviewProperties(cfg);
            var path=Control<System.Windows.Controls.TextBlock>("mc.path");
            Require(path.Text==name,"show exact target before writing");
            // Do not put the Windows user's temporary directory into the guide.
            path.Text=@"D:\Minecraft\Studio\server.properties";
            await Snap("25-java-settings");
            path.Text=name;
            await Click("dialog.submit");
            Require(InDialog&&new JavaServer(name).Transfers,"enable transfers");
            var backup=Directory.GetFiles(root,"*.bak").Single();
            Require(File.ReadAllBytes(backup).SequenceEqual(enc.GetBytes(before)),"backup bytes");
            Require(File.ReadAllText(name)==before.Replace("accepts-transfers : false","accepts-transfers=true"),"only intended Java option changed");
            Require(new JavaServer(name).Enable()=="","no changes when enabled");
            await Click("dialog.cancel");
            File.WriteAllText(name,"# comment\nserver-port=25565",enc);
            cfg=new JavaServer(name);
            File.AppendAllText(name,"\nwhite-list=true",enc);
            bool conflict=false;
            try{cfg.Enable();}catch(Notice){conflict=true;}
            Require(conflict,"reject stale preview");
            new JavaServer(name).Enable();
            Require(File.ReadAllText(name)=="# comment\nserver-port=25565\nwhite-list=true\naccepts-transfers=true\n","append with LF");
            foreach(string invalid in new[]{"online-mode=true\naccepts-transfers=true\naccepts-transfers=false","online-mode=true\nmotd=abc\\\naccepts-transfers=true","only=unrelated"})
            {
                File.WriteAllText(name,invalid,enc);
                bool rejected=false;
                try{new JavaServer(name);}catch(Notice){rejected=true;}
                Require(rejected,"reject ambiguous file");
            }
            var helper=HostTool();
            Require(helper.Content!=null,"standalone Java settings tool");
            helper.Close();
        }
    }
}
