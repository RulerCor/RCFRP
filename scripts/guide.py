# SPDX-License-Identifier: Apache-2.0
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
    ('01-welcome', '安装与切换', '让桌面客户端接管隧道', [
        ('先保留回退方式', '首次使用可直接安装。正在用旧客户端时，先保留旧程序和配置。等没有活动会话，再停用旧版登录启动并退出旧客户端。'),
        ('完整解压', '把 Windows x64 安装器和管理员提供的 client.rcfrp 放在同一文件夹，双击安装器。保留安装后预览接入文件的选项。'),
        ('直接打开桌面窗口', '在开始菜单打开 RCFRP。已有网络的用户可直接看第 3 页。只收到访问文件的访客跳到第 6 页。')]),
    ('03-join', '组织接入', '核对组织和中继地址', [
        ('打开接入文件', '双击 client.rcfrp，或将它拖进客户端。只选择可信管理员提供的文件。'),
        ('核对后确认加入', '检查组织名称、每台中继的地址和端口。确认后客户端连接中继。选择应用并启用隧道后，才会申请公网监听。'),
        ('接入文件请保密', '文件包含长期凭据，限指定的发布主机使用。不要把接入文件或含它的安装包发给访客。')]),
    ('04-service', '一键启用', '按应用名或端口找到服务', [
        ('打开本机服务', '首次接入后会自动进入这个页面。以后点击左侧「本机服务」或主页「一键启用」。'),
        ('选择要开放的应用', '先启动服务，再按进程名或端口搜索。普通 TCP 可以直接点击「一键启用」。对多人均衡有需求时先看第 5 页。'),
        ('提前准备也可以', '应用还没开时，输入完整端口，点「预填端口」并保存为暂停。需要限制来源时先点「配置」。')]),
    ('20-direct', '直接连接', '复制一个已注册的入口', [
        ('核对两种状态', '「本机端口正在监听」说明应用已启动。「已注册」说明对应中继已接受监听申请。还要检查公网防火墙。'),
        ('把地址交给访客', '普通 TCP 或 UDP 可复制地址，访客在自己的应用中直接连接。复制域名使用第三方 sslip.io 临时解析。'),
        ('从外网验证', '两个地址各自连接一台中继。请从另一个网络实际连接并验证应用登录。网站还要配置 DNS 和相应协议。')]),
    ('05-balanced', '多人均衡', '让发布端分配新连接', [
        ('先确认使用条件', '发布端需要同一服务的两个可用 TCP 入口。访客也需要 RCFRP 0.4.0 或更新版本。'),
        ('选中多人均衡 TCP', '从服务列表勾选「多人均衡 TCP」，再点该行「一键启用」。已建好的隧道可在「编辑」中更改协议和入口。'),
        ('生成访问文件', '在隧道详情点击「生成访问文件」。只发送 .rcroute 文件。此模式通过访问文件核对发布端身份，应用仍需自行认证。')]),
    ('08-visitor', '访客操作', '用本机地址连接对方的服务', [
        ('打开访问文件', '安装公开 Windows 客户端，双击收到的 .rcroute 文件。访客无需拿到组织接入凭据。'),
        ('选择本机端口', '核对服务和入口，保留自动分配的空闲端口，选择「启用访问」。端口已被占用时可换一个。'),
        ('把本机地址填入应用', '在隧道详情点「复制地址」，把显示的 127.0.0.1 和端口填进应用。每位访客都连接自己电脑上的地址。')]),
    ('11-tunnels', '实时状态', '看各入口承担了多少连接', [
        ('看入口会话分布', '选择一条启用的多入口隧道。示例中有 30 条本机测试连接，两台中继各 15 条。实际分配会随线路负载改变。'),
        ('区分新旧连接', '均衡模式按活动会话和速率选择路径。一次连接只走一条线路。中继故障后，已中断的应用需要重新连接。'),
        ('快速切换', '列表开关可以暂停和恢复隧道。关闭窗口后核心仍在托盘运行。连接真正断开前，原有 TCP 流可能继续。')]),
    ('22-udp-stopped-app', '连接诊断', '入口已注册却连不上时', [
        ('本机服务尚未启动', '确认程序监听了正确的地址、端口和协议。回到「本机服务」刷新，确认应用归属。'),
        ('注册失败或持续等待', '确认中继在线，端口已授权且未被旧客户端占用。检查「运行记录」。TCP 和 UDP 的放行规则相互独立。'),
        ('本机与中继都就绪', '再查防火墙、白名单、应用认证和域名。组织网络页的空闲端口只表示本机未使用，公网可达性需单独验证。')]),
    ('15-history', '归档与恢复', '保留配置，按需要取回', [
        ('归档隧道', '点击详情中的「归档」。之后可以在「存档与历史」取回，默认保持暂停。检查配置再启用。'),
        ('恢复历史版本', '最近 50 版可先预览。恢复整版时会重新应用当时的启用状态。组织凭据和服务器配置需要单独备份。'),
        ('备份工作目录', '退出后加密备份配置库、网络、更新设置和证书目录。多人均衡的发布身份也在证书目录内，请一并保留。')]),
    ('19-updates', '更新与回退', '安排不会打断会话的更新', [
        ('默认空闲自动安装', '正式版默认使用稳定通道，约每 6 小时检查。更新包通过验证并连续空闲 60 秒后安装。'),
        ('按需要调整策略', '在「设置与更新」点「修改设置」。可改为仅提醒，或像图中的隔离测试环境一样固定当前版本。'),
        ('遇到异常', '启动检查失败会尝试恢复上一版。手动回退时先退出当前程序，保留数据副本，再恢复匹配的旧程序和数据。')]),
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
        c.drawImage(str(shot),34,sy,width=sw,height=sh,mask='auto')
        for j,(head,body) in enumerate(steps):
            x=889
            y=H-161-j*184
            rect(c,x,y-4,28,28,YELLOW)
            write(c,x+8,y+1,str(j+1),17,'Bold')
            write(c,x+39,y,head,20,'Bold')
            width=W-34-x
            for k,line in enumerate(lines(body,width-1,17)):
                if k>4 or pdfmetrics.stringWidth(line,'Normal',17)>width+1:
                    raise ValueError((i,j,k,line))
                write(c,x,y-36-k*25,line,17,'Normal',TEXT)
        rect(c,34,59,W-68,1,'#B8C2BE')
        write(c,34,26,'图中地址来自隔离测试网络。请以你自己的客户端显示为准。',15,'Normal',TEXT)
        for j in range(len(PAGES)):
            x=765+j*43
            color=BLACK if i==j+1 else '#DDE2E0'
            rect(c,x,16,37,29,color)
            write(c,x+8,24,f'{j+1:02d}',14,'Bold',YELLOW if i==j+1 else BLACK)
            c.linkRect('', 'page'+str(j+1),(x,16,x+37,45),relative=0,thickness=0)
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
