// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.IO;
using System.Linq;
using System.Text;
using System.Text.RegularExpressions;

namespace RCFRP
{
    // Only ASCII keys and values are examined. A byte-to-codepoint mapping
    // preserves comments, non-ASCII values and mixed line endings verbatim.
    internal sealed class JavaServer
    {
        static readonly Encoding Bytes=Encoding.GetEncoding(28591);
        static readonly Regex Line=new Regex(@"[^\r\n]*(?:\r\n|\r|\n|$)");
        static readonly Regex Property=new Regex(@"^([ \t\f]*)([^ \t\f=:]+)([ \t\f]*(?:[=:][ \t\f]*)?)(.*)$");
        readonly byte[] before,after;
        internal readonly string Location;
        internal readonly bool Transfers,Online,Whitelist;
        internal readonly int Port;

        static byte[] Read(string path)
        {
            if(path.StartsWith(@"\\",StringComparison.Ordinal)||path.Length<4||path.Substring(2).Contains(":")||
                !String.Equals(Path.GetFileName(path),"server.properties",StringComparison.OrdinalIgnoreCase))
                throw new Notice("请选择本机游戏服目录中的 server.properties 文件。");
            for(string p=path;!String.IsNullOrEmpty(p);p=Path.GetDirectoryName(p))
                if((File.GetAttributes(p)&FileAttributes.ReparsePoint)!=0)
                    throw new Notice("请选择实际的本机文件，不能使用符号链接或联接目录。");
            using(var stream=new FileStream(path,FileMode.Open,FileAccess.Read,FileShare.Read))
            {
                if(stream.Length<1||stream.Length>1024*1024)throw new Notice("配置文件为空或过大。");
                var raw=new byte[(int)stream.Length];
                int offset=0;
                while(offset<raw.Length)
                {
                    int n=stream.Read(raw,offset,raw.Length-offset);
                    if(n==0)throw new Notice("配置文件正在变化，请重新读取。");
                    offset+=n;
                }
                if(raw.Contains((byte)0))throw new Notice("请选择游戏服生成的文本配置文件。");
                return raw;
            }
        }
        internal JavaServer(string file)
        {
            Location=Path.GetFullPath(file);
            before=Read(Location);
            string raw=Bytes.GetString(before);
            int bom=raw.StartsWith("\u00ef\u00bb\u00bf",StringComparison.Ordinal)?3:0;
            bool seen=false,recognized=false;
            string eol=null;
            var output=new StringBuilder(raw.Substring(0,bom));
            foreach(Match line in Line.Matches(raw,bom))
            {
                if(line.Length==0)continue;
                var text=line.Value.TrimEnd('\r','\n');
                var ending=line.Value.Substring(text.Length);
                if(eol==null&&ending.Length>0)eol=ending;
                var keyLine=text.TrimStart(' ','\t','\f');
                if(keyLine!=""&&!keyLine.StartsWith("#")&&!keyLine.StartsWith("!"))
                {
                    var match=Property.Match(text);
                    var key=match.Groups[2].Value;
                    if(!match.Success||key.Contains("\\")||(text.Length-text.TrimEnd('\\').Length)%2!=0)
                        throw new Notice("发现转义键或跨行设置，请在文本编辑器中检查 accepts-transfers。");
                    string value=match.Groups[4].Value;
                    bool on=String.Equals(value,"true",StringComparison.OrdinalIgnoreCase);
                    switch(key)
                    {
                        case "server-port":
                            int port;
                            if(Int32.TryParse(value,out port)&&port>=1&&port<=65535)Port=port;
                            recognized=true;break;
                        case "online-mode": Online=on;recognized=true;break;
                        case "white-list": Whitelist=on;recognized=true;break;
                        case "accepts-transfers":
                            if(seen)throw new Notice("存在多行 accepts-transfers，请在游戏服配置中只保留一行。");
                            Transfers=on;seen=true;recognized=true;
                            text=match.Groups[1].Value+"accepts-transfers=true";
                            break;
                    }
                }
                output.Append(text).Append(ending);
            }
            if(!recognized)throw new Notice("未找到 Java 版游戏服的配置项。请确认选择的文件。");
            if(!seen)
            {
                if(!raw.EndsWith("\n")&&!raw.EndsWith("\r"))output.Append(eol??Environment.NewLine);
                output.Append("accepts-transfers=true").Append(eol??Environment.NewLine);
            }
            after=Bytes.GetBytes(output.ToString());
        }

        internal string Enable()
        {
            if(Transfers)return "";
            string suffix=".rcfrp-"+DateTime.Now.ToString("yyyyMMdd-HHmmss")+"-"+Guid.NewGuid().ToString("N").Substring(0,10);
            string backup=Location+suffix+".bak",temp=Location+suffix+".tmp";
            bool owned=false;
            try
            {
                using(var stream=new FileStream(temp,FileMode.CreateNew,FileAccess.Write,FileShare.None))
                {
                    owned=true;
                    stream.Write(after,0,after.Length);
                    stream.Flush(true);
                }
                if(!Read(Location).SequenceEqual(before))throw new Notice("预览后文件有变化。请重新选择文件并检查。");
                File.Replace(temp,Location,backup);
                owned=false;
                return backup;
            }
            finally{if(owned&&File.Exists(temp))File.Delete(temp);}
        }
    }
}
