// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Text;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using Microsoft.Win32;
using Map=System.Collections.Generic.Dictionary<string,object>;

namespace RCFRP
{
    internal partial class Shell
    {
        void Browse()
        {
            if(InDialog||busy||data==null)return;
            var d=new OpenFileDialog{Title="选择组织、访问或隧道文件",CheckFileExists=true,Multiselect=false,RestoreDirectory=true,
                Filter="RCFRP 文件|*.rcorg;*.rcfrp;*.rcroute;*.json|组织邀请|*.rcorg|独立接入文件|*.rcfrp|访问文件|*.rcroute|隧道配置|*.json"};
            if(d.ShowDialog(this)==true)QueueImport(()=>ReviewDisk(d.FileName));
        }
        async Task ReviewTicket(string ticket)
        {
            var file=await core.Call("open-file",new{Ticket=ticket}) as Map;
            await Review(file);
        }
        async Task ReviewDisk(string path)
        {
            if(String.Equals(Path.GetExtension(path),".json",StringComparison.OrdinalIgnoreCase))
            {
                Map source=null;
                try
                {
                    using(var f=new FileStream(path,FileMode.Open,FileAccess.Read,FileShare.Read))
                    {
                        if(f.Length>262144)throw new Notice("隧道配置文件不能超过 256 KiB。");
                        using(var reader=new StreamReader(f,Encoding.UTF8,true))source=Json.Read(reader.ReadToEnd());
                    }
                }
                catch(Exception){throw new Notice("无法读取此配置，请使用 RCFRP 导出的隧道 JSON 文件。");}
                if(source.N("Schema")!=1||!Modes.Contains(source.S("Mode"))||source.S("Mode")=="webtls"||
                    source.S("Name")==""||source.N("Port")<1||source.Values("Edges").Length==0)
                    throw new Notice("无法识别此隧道配置。");
                if(Nodes.Count==0)throw new Notice("请先接入组织网络，再导入发布配置。");
                source.Remove("ID");
                Editor(source,null,true);
                return;
            }
            var file=await core.Call("review",new{Path=path}) as Map;
            await Review(file);
        }
        async Task Review(Map file)
        {
            if(file==null)throw new Notice("无法识别文件。");
            if(file.Obj("Organization")!=null){ReviewInvitation(file);return;}
            var relay=file.Rows("Nodes");
            if(relay.Count!=0&&file.N("Schema")==1)
            {
                var list=new StackPanel();
                foreach(var n in relay)
                {
                    string ports=String.Join(", ",new[]{n.S("Public")}.Concat(n.Values("Ports")));
                    list.Children.Add(Gap(Box(V(Mono(n.S("Host"),18),Below(Help("控制端口  "+n.S("Control")+"     业务端口  "+ports),6)),Paper,15),0,0,0,9));
                }
                var body=V(T(file.S("Name"),22,Ink,true,true),
                    Below(Help(relay.Count+" 台中继。加入后将连接以下节点，启用隧道时才会申请公网监听。"),9),
                    Below(list,16),Below(Note("接入文件包含组织凭据，请勿转发。若旧客户端仍在运行，请先安排迁移，避免占用同一入口。",true)));
                Dialog("加入组织网络",body,"确认加入",async delegate
                {
                    bool first=Nodes.Count==0;
                    await core.Call("join",new{Confirmation=file.S("Confirmation")});
                    CloseDialog();
                    if(first)page="apps";
                    if(!await Refresh(true))return;
                    Notify("已加入 "+file.S("Name"));
                    if(first)await Discover();
                });
                return;
            }
            if(file.S("Product")!="RCFRP"||file.Values("Endpoints").Length<1)
                throw new Notice("无法识别访问文件。");
            string mode="access-"+file.S("Protocol");
            var existing=Profiles.FirstOrDefault(p=>!p.B("Archived")&&p.S("Mode")==mode&&
                p.Values("Edges").SequenceEqual(file.Values("Endpoints"))&&p.S("Certificate")==file.S("Certificate"));
            if(existing!=null)
            {
                page="tunnels";filter="";selected=existing.S("ID");Draw(false);
                Notify(Bound(existing)?"已导入，本机地址为 "+Target(existing):"此文件已经导入，请检查本机访问开关。");
                return;
            }
            var item=new Map{{"Name",file.S("Name")},{"Mode",mode},{"Edges",file.Values("Endpoints")},{"Certificate",file.S("Certificate")}};
            object raw=null;
            try{raw=await core.Call("services",null);}catch(Notice){}
            var taken=new HashSet<int>(Json.Array(raw).OfType<Map>().Where(s=>s.S("Host")==""&&
                s.S("Protocol")==Protocol(item).ToLowerInvariant()).Select(s=>s.N("Port")));
            VisitDialog(item,taken);
        }
        bool SaveAs(string name,string extension,byte[] contents)
        {
#if DESKTOP_TESTS
            Saved=contents;
            return true;
#else
            var d=new SaveFileDialog{Title="保存到本机",FileName=name,DefaultExt=extension,Filter="RCFRP 文件|*."+extension,AddExtension=true,OverwritePrompt=true,RestoreDirectory=true};
            if(d.ShowDialog(this)!=true)return false;
            try{File.WriteAllBytes(d.FileName,contents);}
            catch(Exception){throw new Notice("保存失败，请选择可写文件夹。");}
            return true;
#endif
        }
        async Task Share(Map p)
        {
            var output=await core.Call("share",new{ID=p.S("ID"),Version=Revision});
            if(SaveAs("RCFRP-"+p.S("Mode")+"-access.rcroute","rcroute",Encoding.UTF8.GetBytes(Json.Encode(output))))
                Notify("已保存访问文件。对方使用 RCFRP 打开即可，无需组织凭据。");
        }
        void Export(Map p)
        {
            var values=new Map{{"Schema",1}};
            foreach(string k in "Name Mode Host Port Domain Allow Edges AutoTLS Proxy".Split(' '))
                if(p.ContainsKey(k))values.Add(k,p[k]);
            if(SaveAs("RCFRP-"+p.S("Mode")+"-"+p.N("Port")+".json","json",Encoding.UTF8.GetBytes(Json.Encode(values))))
                Notify("已导出配置副本，重新导入时默认暂停。");
        }
        void GenerateDialog()
        {
            var org=Input("","network.name",48);
            var servers=Input("","network.hosts",2048);
            servers.AcceptsReturn=true;servers.MinHeight=68;
            servers.TextWrapping=TextWrapping.Wrap;
            var control=Input("17443","network.control",5);
            var first=Input("20000","network.public",5);
            var others=Input("","network.extra",1024);
            var form=V(Field("组织名称",org),Below(Field("中继 IPv4 地址",servers,"多台服务器用换行或逗号分隔，最多 64 台。"),16),
                Below(Columns("* *",Right(Field("控制端口",control)),Field("首个公网端口",first)),16),
                Below(Field("额外公网端口  ·  可选",others,"用逗号分隔。同一中继的 TCP 和 UDP 可以使用相同的端口号。"),16),
                Below(Note("部署包包含服务器私钥和组织接入凭据，请妥善保管。各中继只使用自己的目录。生成文件不会修改云防火墙。",true),18));
            Dialog("生成自建网络部署包",form,"生成并保存",async delegate
            {
                if(org.Text.Trim()==""||servers.Text.Trim()=="")throw new Notice("请填写组织名称和中继地址。");
                var request=new{Name=org.Text.Trim(),Hosts=String.Join(",",Parts(servers.Text)),Control=Number(control.Text,1024),
                    Public=Number(first.Text),Ports=Parts(others.Text).Select(x=>Number(x)).ToArray()};
                string raw=await core.Call("generate",request) as string;
                if(SaveAs("RCFRP-Network.zip","zip",Convert.FromBase64String(raw)))
                {
                    CloseDialog();
                    Notify("已生成部署包。请先部署各台中继，再导入 client.rcfrp。");
                }
            },null,null,org);
        }
    }
}
