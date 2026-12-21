# SPDX-License-Identifier: LicenseRef-MITNC-1.0
"""Build the offline Windows guide from isolated WPF test renders."""
from pathlib import Path
import os

from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont
from reportlab.pdfgen import canvas
from reportlab.lib.colors import HexColor
from pypdf import PdfReader

ROOT = Path(__file__).resolve().parents[1]
VERSION = (ROOT / 'VERSION').read_text().strip()
PATH = ROOT / 'dist' / 'validation' / 'ui'
DEST = ROOT / 'output' / 'pdf' / f'RCFRP-v{VERSION}-Windows-Guide.pdf'
PAGES = [
    ('40-account-provider', '登录账号', '在桌面端登录 GitHub，稍后再接入组织', [
        ('打开「账号与用量」', '把 organization.rcorg 放在安装器旁边，安装时保留预览选项。便携版可将文件放在 RCFRP.exe 旁边。'),
        ('选择登录服务', '核对组织名称和标识。没有预设服务时，点「登录 GitHub」并选择管理员提供的公开 .rcorg 文件。'),
        ('选择操作', '「登录 GitHub」只保存账号。「登录并接入」会同时向组织申请成员资格。登录本身不会开放新服务。')]),
    ('28-org-login', '组织接入', '在发布服务的电脑上加入组织', [
        ('安装桌面端', '完整解压 Windows x64 安装器和 organization.rcorg。放在一起可在安装后直接预览，也可以拖入桌面端。'),
        ('核对组织身份', '向管理员确认组织名称、标识和节点地址。第一台兼任 Hub，统一管理权限、端口和用量。'),
        ('确认后接入', '已有账号时点「确认接入」。还没登录时可点「登录并接入」，也可以点「仅登录 GitHub，稍后接入」。')]),
    ('29-device', '首次授权', '只在 GitHub 官方页面确认自己的设备码', [
        ('核对授权页面', '客户端会尝试复制设备码并打开 github.com/login/device。请使用本机刚生成的码，图中为演示码。'),
        ('确认应用权限', '核对应用名称和数字账号。只使用公开身份，无需授予仓库、邮箱或写入权限。不要向他人转发验证码。'),
        ('回到桌面客户端', '授权后自动读取账号。新成员通常需要管理员批准。登录会话保留 30 天，换电脑请在新电脑重新登录。')]),
    ('39-clipboard-busy', '手动授权', '复制不成功时，仍可继续登录', [
        ('直接输入设备码', '其他程序占用剪贴板时，授权页仍能打开。照着桌面端显示的设备码输入，也可以选中后按 Ctrl+C 重试。'),
        ('浏览器没有打开', '在浏览器地址栏输入 github.com/login/device，检查域名和登录账号，再输入本次授权的设备码。'),
        ('过期后重新申请', '回到桌面端取消登录，重新点击登录按钮。旧码不再使用。不要把个人设备码或授权截图发给他人。')]),
    ('36-github-saved', '自动识别', '已保存账号，接入组织时自动识别身份', [
        ('账号保存在本机', 'Windows 使用当前用户加密保存凭证，最长 30 天。换电脑、凭证失效或首次从旧版保存身份时需要重新授权。'),
        ('点击「接入组织」', '也可打开另一份邀请。信任同一登录服务的组织会识别 GitHub 数字 ID，分别审批、分配等级和管理权限。'),
        ('离开或退出', '断开组织可保留账号，重新接入会尝试恢复原来已启用的隧道。退出 GitHub 会注销本机的两种会话。')]),
    ('04-service', '一键启用', '按应用名或端口找到要发布的服务', [
        ('先启动目标应用', '在「隧道」点「发布本机服务」，输入进程名或端口，用 TCP 或 UDP 筛选。也可以手动填写端口。'),
        ('决定谁可以访问', '快捷隧道允许所有来源。敏感应用请先点「配置」，限制来源 IP 或网段，确认应用已开启认证与加密。'),
        ('选择发布方式', '选择普通直连或匹配的协议，核对入口后点击启用。关闭窗口后程序保留在托盘，可以随时启停。')]),
    ('20-direct', '直接访问', '普通 TCP 和 UDP 应用可以直接连', [
        ('先确认两种状态', '「本机端口正在监听」表示应用已启动。「已注册」表示中继已接受端口请求。还要核对云防火墙。'),
        ('分享一个入口', '复制已就绪的地址给访客，在原应用中连接。不同地址对应不同节点，普通直连固定使用选中的入口。'),
        ('网站与自有域名', '网站按 HTTP Host 或 HTTPS SNI 选后端。使用自有域名时需指向对应中继。请从外网确认访问和身份验证。')]),
    ('24-java-address', '游戏玩家', '一个服务器地址，直接填进 Minecraft Java', [
        ('玩家只做这一步', '打开「多人游戏 → 添加服务器」，将服主发来的完整地址粘到「服务器地址」。保留末尾的端口号。'),
        ('只准备游戏和模组', '玩家无需安装 RCFRP、导入文件、登录 GitHub 或挑选线路。请使用游戏服要求的版本和模组。'),
        ('服主看这里', '右边的「复制玩家地址」只复制一项。图中 30 条模拟登录来自同一入口，两台测试中继各承载 15 条会话。')]),
    ('25-java-settings', '服主准备', '开启登录转移，保留正版验证和白名单', [
        ('在开服电脑上操作', '点「检查服务器设置」，或打开开始菜单的「Minecraft Java 服主工具」，选择游戏服生成的 server.properties。'),
        ('先停服，再核对', '检查文件路径、端口、正版验证和白名单。「备份并开启」只修改 accepts-transfers，原文件在同目录备份。'),
        ('重新启动游戏服', '核对 accepts-transfers=true。用两个外部客户端试连，模组不兼容时可选 Java 直通模式。')]),
    ('37-special', '专属入口', '已获专属入口时，直接启用预设隧道', [
        ('确认账号与电脑', '仅启用此选项的多节点组织向 Owner 提供该预设。在开服电脑登录并接入后，预设首次为暂停状态。'),
        ('检查开服设置', '目标固定为 127.0.0.1:25565。先按上页说明开启游戏的登录转移。旧客户端仍占用相同公网端口时先退出。'),
        ('一键启用', '在专属隧道详情点「一键启用」。同一时间只允许一台电脑使用这组入口。暂停后仍为账号保留一个隧道名额。')]),
    ('38-special-enabled', '分享地址', '确认两个入口已注册，再复制玩家地址', [
        ('检查入口和监听', '两个入口都已注册时才可分流。本机端口未监听时请先启动游戏服。只显示一台时先检查另一台中继。'),
        ('分享一个地址', '只把「复制玩家地址」得到的文字发给玩家。不要发组织邀请、配置、登录文件、设备码或管理端截图。'),
        ('确认实际连接', '用两台外部游戏客户端试连。在「入口会话分布」查看每台中继承载的连接数，图中为演示数据。')]),
    ('23-java-quick', '单地址发布', '服主点一次，把游戏服接到多台中继', [
        ('选择游戏进程', '在「发布本机服务」中，Java 的 25565 会被自动识别。其他端口手选「Minecraft Java 单地址」。'),
        ('点「启用单地址」', '核对目标进程和端口。两条已注册的 TCP 入口可参与分配。图中为隔离测试进程，实际以自己的游戏进程为准。'),
        ('回到「隧道」', '启用后会自动选中对应隧道。确认本机监听和入口注册正常，再复制玩家地址。也可以提前保存为暂停。')]),
    ('java-flow', '分流原理', '看懂每一位新玩家走了哪条线路', [
        ('游戏负责自动改连', '协议 766–775 的新登录按近期下行速率、会话和临时预留选择线路。需要时游戏自己改连一次，保留 5 秒名额。'),
        ('会话各走一条线路', '列表查询、改连后的请求和未知版本沿原入口直达。已连接的玩家留在现有线路。实际比例会随用量变化。'),
        ('首入口故障时', '免费 sslip.io 域名依赖第三方解析和首入口。如果入口离线，服主需重新复制可用地址并告知玩家。')]),
    ('05-balanced', '可选均衡', '通用 TCP 需要分流时，双方可选客户端均衡', [
        ('先确认使用条件', '发布者和访客都使用 RCFRP 0.4.0 或更新版本。游戏玩家直接使用服主复制的服务器地址。'),
        ('选择「客户端均衡 TCP」', '准备两个或更多可用 TCP 入口，确认同一个后端和来源范围，再启用。'),
        ('生成访问文件', '从隧道详情导出 .rcroute，仅把该文件交给访客。它可以核对发布端身份，应用仍需验证访问者。')]),
    ('08-visitor', '可选访客', '导入访问文件，连接本机分配的端口', [
        ('打开访问文件', '只在收到 .rcroute 并决定使用访客选路时操作。无需组织邀请和发布者的接入凭据。'),
        ('选择本机端口', '核对协议、服务和入口，保留自动选出的本机空闲端口，点击「启用访问」。端口冲突时可以更换。'),
        ('把本机地址填入应用', '复制显示的 127.0.0.1 和端口，填进自己电脑上的应用。既有连接固定在一条线路，断线需要重连。')]),
    ('30-account-vip', '我的用量', '查看额度，释放旧电脑占用的端口', [
        ('查看等级和用量', '普通用户默认 10 Mbps、1 条、100 GB。VIP 默认 25 Mbps、2 条、500 GB。以组织当前设置为准。'),
        ('按账号累计', '每条隧道的所有中继和连接共用速率。上下行流量合计，每月按 UTC 重置。多个设备共享名额。'),
        ('释放闲置名额', '暂停仍会保留名额，归档后释放。换机时核对「其他设备或未关联的隧道」，只释放确定不用的分配。')]),
    ('31-admin', '组织管理', '管理员和 Owner 统一管理成员', [
        ('确认组织权限', '管理员和 Owner 登录后会看到「组织管理」。其他账号无法操作管理功能。成员角色由当前组织维护。'),
        ('核对数字身份', '按 GitHub 用户名、数字 ID 或等级检索。查看待批准账号前，请通过可信渠道确认数字 ID。'),
        ('发放邀请', '「导出邀请」可生成组织邀请文件。默认需审批。开启自动批准后，持邀请登录的用户可直接开通普通隧道。')]),
    ('32-member', '成员权限', '审批、分配等级与撤销会话', [
        ('批准成员', '查看账号的 GitHub ID 和申请状态。审批通过后，对方可在客户端刷新用量，再启用服务。'),
        ('管理等级和角色', '管理员可调整普通成员的等级。Owner 还可授予或收回管理权限。管理员同样受自己的套餐限制。'),
        ('处理丢失设备', '可撤销会话、停用账号或收回已分配端口。收回会影响当前隧道，处理前先核对成员和端口。')]),
    ('33-owner', '等级额度', '由 Owner 设置三个独立限额', [
        ('调整对应等级', '从普通用户、VIP 或 Owner 卡片进入。每项都可单独设置，0 表示该项不限。Owner 默认三项不限。'),
        ('核对生效范围', '保存后影响该等级全部账号。降低名额时优先保留最早的分配。额度改变可能让已连接的隧道重新注册。'),
        ('留出容量', '服务端计量允许短时突发。实际速度还受公网套餐、本地上行、服务器处理能力和网络质量影响。')]),
    ('35-hub', '中继节点', '在同一个 Hub 上查看和管理所有节点', [
        ('看哪一台在线', '从「组织管理」点「节点」。第一台兼任 Hub。其他节点每 8 秒上报，连续 24 秒没收到报告会标记超时。'),
        ('区分两种用量', '节点显示进程本次启动后的转发量、登记数和会话。账号的计费周期请到「账号与用量」核对。'),
        ('安排维护', 'Owner 可暂停某台中继的新注册。当前登记继续转发，断线后需恢复接入才能注册。Hub 须持续在线才能续期。')]),
    ('27-org-setup', '自建网络', '创建自己的组织，按编号安装中继', [
        ('准备组织信息', '在 GitHub 注册专用 OAuth 应用并启用 Device Flow。准备公开 Client ID、Owner 数字 ID 和各节点 IPv4。'),
        ('设置中继顺序', '在「账号与用量」选择搭建组织。第一台作为 Hub。控制端口和业务池应避开现有服务及系统临时端口。'),
        ('保护部署包', '按组织指南先部署 Hub，再部署各中继。每台只用自己的 server-N 目录。向成员仅发送 organization.rcorg。')]),
    ('22-udp-stopped-app', '排查连接', '入口已注册，却连不上应用时', [
        ('先查本机服务', '确认程序仍在运行，核对监听地址、端口和协议。游戏服未运行时，保持穿透连接也无法进入游戏。'),
        ('再查中继和配额', '检查账号是否获批、月流量是否用完。核对节点是否允许注册、端口是否被旧版占用，并查看运行记录。'),
        ('最后从外网测试', '核对主机和云防火墙。TCP 与 UDP 需分别放行。再检查 DNS、白名单和应用认证，实际完成一次登录。')]),
    ('15-history', '存档恢复', '归档隧道，按需要恢复历史配置', [
        ('归档与取回', '在详情页选「归档」。从「存档与历史」取回后默认为暂停。组织端口需重新获批，请核对后再启用。'),
        ('先预览历史版本', '保留最近 50 版。恢复会应用当时的启用状态，只影响当前账号和独立网络可见的项目。'),
        ('单独备份', '退出后加密备份客户端配置和证书。部署包、Hub 账号库和流量记录另行备份。游戏世界由游戏服自行保存。')]),
    ('19-updates', '签名更新', '安排空闲更新，保留可恢复的版本', [
        ('查看客户端策略', '正式版默认使用稳定通道，约每 6 小时检查。通过签名校验并连续空闲 60 秒后安装。图中测试环境固定版本。'),
        ('安排中继维护', '托管中继默认定时检查，至少空闲 90 秒才更新。主节点也会考虑其他节点的活动和待授权登录。'),
        ('需要回退时', '启动检查失败会尝试恢复。手动回退前请先停用并备份当前工作区，再使用匹配的程序和数据。')]),
]

W, H = 1220, 765
BLACK, TEXT, PAPER, YELLOW = '#171B1E', '#273033', '#F3F4F1', '#FFDA24'
FONTDIR = Path(os.environ.get('WINDIR', 'C:/Windows')) / 'Fonts'
for alias, font in (('Normal', 'msyh.ttc'), ('Bold', 'msyhbd.ttc')):
    pdfmetrics.registerFont(TTFont(alias, str(FONTDIR / font), subfontIndex=1))

def write(c, x, y, value, size=17, font='Normal', color=BLACK):
    c.setFont(font, size)
    c.setFillColor(HexColor(color))
    c.drawString(x, y, value)

def rect(c, x, y, width, height, color):
    c.setFillColor(HexColor(color))
    c.rect(x, y, width, height, fill=1, stroke=0)

def lines(value, width, size):
    import re
    chunks = re.findall(r'[a-zA-Z0-9_./:+-]+|.', value)
    row = ''
    for piece in chunks:
        if row and pdfmetrics.stringWidth(row + piece, 'Normal', size) > width:
            if piece in '，、。）」；：？！' and len(row)>1:
                yield row[:-1].strip()
                row = row[-1]+piece
            elif row[-1] == '「':
                yield row[:-1].strip()
                row = row[-1]+piece
            else:
                yield row.strip()
                row = piece.lstrip()
        else:
            row += piece
    if row:
        yield row.strip()

def flow_diagram(c, x, y, sw, sh):
    c.saveState()
    c.translate(x, y)
    rect(c, 0, 0, sw, sh, '#FFFFFF')
    rect(c, 0, sh-66, sw, 66, BLACK)
    rect(c, 22, sh-43, 5, 22, YELLOW)
    write(c, 40, sh-42, '单地址登录', 23, 'Bold', '#FFFFFF')
    write(c, 566, sh-40, '30 条模拟登录   /   负载相近', 16, 'Bold', YELLOW)

    def arrow(points, color):
        c.setStrokeColor(HexColor(color))
        c.setFillColor(HexColor(color))
        c.setLineWidth(3)
        for a, b in zip(points, points[1:]):
            c.line(*a, *b)
        sx, sy = points[-1]
        path = c.beginPath()
        path.moveTo(sx-7, sy+9)
        path.lineTo(sx+7, sy+9)
        path.lineTo(sx, sy-2)
        path.close()
        c.drawPath(path, fill=1, stroke=0)

    rect(c, 77, 373, 674, 78, PAPER)
    rect(c, 77, 373, 8, 78, YELLOW)
    write(c, 100, 420, '玩家在游戏中填入同一个地址', 21, 'Bold')
    write(c, 100, 392, '30 次新登录先到入口 A，发布端根据当前负载选择线路。', 17)
    for i, (name, detail, color) in enumerate((
        ('入口 A', '保留原连接', BLACK),
        ('入口 B', '游戏收到 Transfer 后自动改连', '#986300'),
    )):
        left = 32 + 389*i
        center = left+187
        arrow([(414,373),(414,349),(center,349),(center,323)],color)
        rect(c,left,201,374,118,PAPER)
        rect(c,left,313,374,6,color)
        write(c,left+19,269,name,23,'Bold')
        write(c,left+260,267,'15',34,'Bold')
        write(c,left+309,270,'条',17)
        write(c,left+19,229,detail,18)
        arrow([(center,201),(center,160)],color)
    rect(c,77,65,674,91,BLACK)
    write(c,100,118,'同一台开服电脑',22,'Bold',YELLOW)
    write(c,100,88,'30 个独立会话由同一个游戏服完成认证，游戏进度留在原服。',17,'Normal','#FFFFFF')
    write(c,78,28,'示例只说明新连接如何分配。单个玩家使用一条线路，比例随负载变化。',15,'Normal',TEXT)
    c.restoreState()

def build():
    DEST.parent.mkdir(exist_ok=True,parents=True)
    c=canvas.Canvas(str(DEST), pagesize=(W,H), pageCompression=1)
    c.setTitle('RCFRP Windows 桌面客户端使用图解')
    c.setAuthor('RulerCor')
    for i,(file, category, title, steps) in enumerate(PAGES,1):
        dest='page'+str(i)
        c.bookmarkPage(dest)
        c.addOutlineEntry(f'{i:02d}  {category}',dest,0,False)
        rect(c,0,0,W,H,PAPER)
        rect(c,0,H-52,W,52,BLACK)
        rect(c,34,H-36,7,21,YELLOW)
        write(c,53,H-35,'RCFRP',21,'Bold','#FFFFFF')
        write(c,150,H-34,f'Windows 桌面客户端    /    v{VERSION}',16,'Normal','#FFFFFF')
        write(c,1002,H-34,category,16,'Bold',YELLOW)
        write(c,1103,H-35,f'{i:02d}  /  {len(PAGES):02d}',18,'Bold','#FFFFFF')
        write(c,34,H-110,title,32,'Bold')
        shot=PATH/(file+'.png')
        sw=828
        sh=sw*780/1180
        sy=H-138-sh
        rect(c,33,sy-1,sw+2,sh+2,'#CBD2D0')
        if file == 'java-flow':
            flow_diagram(c,34,sy,sw,sh)
        else:
            c.drawImage(str(shot),34,sy,width=sw,height=sh,mask='auto',preserveAspectRatio=True,anchor='c')
        for j,(head,body) in enumerate(steps):
            x=889
            y=H-161-j*184
            rect(c,x,y-4,28,28,YELLOW)
            write(c,x+8,y+1,str(j+1),17,'Bold')
            assert pdfmetrics.stringWidth(head,'Bold',20) <= W-34-x-39, (i,head)
            write(c,x+39,y,head,20,'Bold')
            width=W-34-x
            for k,line in enumerate(lines(body,width-1,17)):
                if k>4 or pdfmetrics.stringWidth(line,'Normal',17)>width+1:
                    raise ValueError((i,j,k,line))
                write(c,x,y-36-k*25,line,17,'Normal',TEXT)
        rect(c,34,59,W-68,1,'#B8C2BE')
        write(c,34,26,'图中账号与地址均为示例。',15,'Normal',TEXT)
        for j in range(len(PAGES)):
            x=W-34-len(PAGES)*37+j*37
            color=BLACK if i==j+1 else '#DDE2E0'
            rect(c,x,16,34,29,color)
            write(c,x+8,24,f'{j+1:02d}',14,'Bold',YELLOW if i==j+1 else BLACK)
            c.linkRect('', 'page'+str(j+1),(x,16,x+34,45),relative=0,thickness=0)
        c.showPage()
    c.save()
    book=PdfReader(DEST)
    assert len(book.pages)==len(PAGES)
    for page,(_,_,title,_) in zip(book.pages,PAGES):
        assert title in page.extract_text()
        assert len(page['/Annots'])==len(PAGES)
        for ref in page['/Annots']:
            assert '/Dest' in ref.get_object()
    print('Verified',DEST.name,len(book.pages),'pages with internal navigation and Chinese titles.')

if __name__=='__main__':
    build()
