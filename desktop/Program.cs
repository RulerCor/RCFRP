// SPDX-License-Identifier: LicenseRef-MITNC-1.0
using System;
using System.Collections;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Linq;
using System.Reflection;
using System.Text;
using System.Threading.Tasks;
using System.Web.Script.Serialization;
using System.Windows;
using System.Windows.Markup;
using System.Windows.Media;
using System.Windows.Threading;
using Map = System.Collections.Generic.Dictionary<string,object>;

[assembly:AssemblyTitle("RCFRP Desktop")]
[assembly:AssemblyCompany("RulerCor")]
[assembly:AssemblyProduct("RCFRP")]

namespace RCFRP
{
    internal static class Program
    {
        internal static Stream Resource(string name)
        {
            return Assembly.GetExecutingAssembly().GetManifestResourceStream(name);
        }

        internal static string Version
        {
            get { using(var s = new StreamReader(Resource("Version"))) return s.ReadToEnd().Trim(); }
        }

        internal static Application Start()
        {
            var app = new Application { ShutdownMode = ShutdownMode.OnExplicitShutdown };
            using(var s = Resource("Theme"))
                app.Resources = (ResourceDictionary)XamlReader.Load(s);
            return app;
        }

        [STAThread]
        static void Main(string[] args)
        {
            bool minecraft=args.Length==1&&args[0]=="-minecraft"||args.Length==0&&
                String.Equals(Path.GetFileName(Assembly.GetExecutingAssembly().Location),"RCFRP.Minecraft.exe",StringComparison.OrdinalIgnoreCase);
            if (!minecraft&&(args.Length != 1 || args[0] != "-pipe")) return;
            try
            {
                var app = Start();
                if(minecraft)
                {
                    app.ShutdownMode=ShutdownMode.OnMainWindowClose;
                    app.Run(Shell.HostTool());
                    return;
                }
                var channel = new Pipe(app.Dispatcher);
                var shell = new Shell(channel);
                app.MainWindow = shell;
                channel.Open = shell.Present;
                channel.Run();
                app.Run();
            }
            catch(Exception)
            {
                MessageBox.Show("桌面窗口启动失败。请检查 .NET Framework 4.8，再从托盘重新打开。", "RCFRP",
                    MessageBoxButton.OK, MessageBoxImage.Error);
            }
        }
    }

    internal class Notice : Exception
    {
        internal Notice(string text) : base(text) {}
    }

    internal static class Json
    {
        internal static JavaScriptSerializer Serializer()
        {
            return new JavaScriptSerializer { MaxJsonLength = 128 * 1024 * 1024, RecursionLimit = 64 };
        }
        internal static string Encode(object value) { return Serializer().Serialize(value); }
        internal static Map Read(string text) { return Serializer().DeserializeObject(text) as Map; }
        internal static object Value(this Map map, string key)
        {
            object value;
            return map != null && map.TryGetValue(key, out value) ? value : null;
        }
        internal static string S(this Map map, string key, string fallback = "")
        {
            var value = map.Value(key);
            return value == null ? fallback : Convert.ToString(value, CultureInfo.InvariantCulture);
        }
        internal static bool B(this Map map, string key) { return true.Equals(map.Value(key)); }
        internal static int N(this Map map, string key)
        {
            int n;
            return Int32.TryParse(map.S(key), out n) ? n : 0;
        }
        internal static long L(this Map map, string key)
        {
            long n;
            return Int64.TryParse(map.S(key), out n) ? n : 0;
        }
        internal static double D(this Map map, string key)
        {
            double n;
            return Double.TryParse(map.S(key), NumberStyles.Float, CultureInfo.InvariantCulture, out n) ? n : 0;
        }
        internal static Map Obj(this Map map, string key) { return map.Value(key) as Map; }
        internal static IEnumerable<object> Array(object value)
        {
            var list = value as IList;
            return list == null ? Enumerable.Empty<object>() : list.Cast<object>();
        }
        internal static List<Map> Rows(this Map map, string key) { return Array(map.Value(key)).OfType<Map>().ToList(); }
        internal static string[] Values(this Map map, string key)
        {
            return Array(map.Value(key)).Select(o => Convert.ToString(o,CultureInfo.InvariantCulture)).ToArray();
        }
    }

    internal interface ICore
    {
        Task<object> Call(string action, object body);
    }

    // The parent owns the two anonymous pipe handles. There is no embedded
    // browser. Only the explicit login action opens GitHub in the system browser.
    internal sealed class Pipe : ICore
    {
        readonly StreamReader reader = new StreamReader(Console.OpenStandardInput(), new UTF8Encoding(false), false, 32768);
        readonly StreamWriter writer = new StreamWriter(Console.OpenStandardOutput(), new UTF8Encoding(false), 32768) { AutoFlush = true };
        readonly Dispatcher dispatcher;
        readonly Dictionary<int,TaskCompletionSource<object>> pending = new Dictionary<int,TaskCompletionSource<object>>();
        readonly System.Threading.SemaphoreSlim send = new System.Threading.SemaphoreSlim(1);
        int serial;
        internal Action<string> Open;

        public Pipe(Dispatcher ui) { dispatcher = ui; }
        public async Task<object> Call(string action, object body)
        {
            int id = ++serial;
            var ready = new TaskCompletionSource<object>(TaskCreationOptions.RunContinuationsAsynchronously);
            pending[id] = ready;
            try
            {
                var line = Json.Encode(new { ID = id, Action = action, Body = body ?? new {} });
                await send.WaitAsync();
                try { await writer.WriteLineAsync(line); }
                finally { send.Release(); }
                if (await Task.WhenAny(ready.Task, Task.Delay(action == "generate" ? 90000 : 20000)) != ready.Task)
                    throw new Notice("核心响应超时，请刷新状态后再试。");
                return await ready.Task;
            }
            finally { pending.Remove(id); }
        }

        void Dispatch(Map message)
        {
            if (message.S("Action") == "show")
            {
                Open(message.S("Ticket"));
                return;
            }
            TaskCompletionSource<object> result;
            if (!pending.TryGetValue(message.N("ID"), out result)) return;
            if (message.S("Error") != "") result.TrySetException(new Notice(message.S("Error")));
            else result.TrySetResult(message.Value("Data"));
        }

        internal void Run()
        {
            Task.Run(() =>
            {
                try
                {
                    string line;
                    while ((line = reader.ReadLine()) != null)
                    {
                        var message = Json.Read(line);
                        if (message != null) dispatcher.BeginInvoke(new Action(() => Dispatch(message)));
                    }
                }
                catch (IOException) {}
                finally
                {
                    if (!dispatcher.HasShutdownStarted)
                        dispatcher.BeginInvoke(new Action(() => Application.Current.Shutdown()));
                }
            });
        }
    }
}
