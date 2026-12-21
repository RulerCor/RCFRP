#ifndef ReleaseVersion
#error ReleaseVersion required
#endif
[Setup]
AppId=RulerCor.RCFRP
AppName=RCFRP
AppVersion={#ReleaseVersion}
AppPublisher=RulerCor
AppPublisherURL=https://github.com/RulerCor/RCFRP
VersionInfoVersion={#ReleaseVersion}.0
DefaultDirName={localappdata}\Programs\RCFRP
PrivilegesRequired=lowest
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableWelcomePage=yes
DisableReadyPage=yes
WizardStyle=modern
ChangesAssociations=yes
SetupIconFile=..\cmd\rcfrp\icon.ico
ArchitecturesAllowed=x64compatible
OutputDir=..\dist\release
OutputBaseFilename=RCFRP-v{#ReleaseVersion}-Windows-x64-Setup
Compression=lzma2
SolidCompression=yes
AppMutex=RCFRP.Client.LocalConsole
CloseApplications=no
RestartApplications=no
UninstallDisplayIcon={app}\RCFRP.exe
[Messages]
SetupAppRunningError=%1 正在使用。请在方便中断连接时从托盘退出客户端，再继续安装。取消安装不会影响现有连接。
UninstallAppRunningError=请先从托盘退出 %1，再继续卸载。
SetupWindowTitle=安装 %1
WizardSelectTasks=安装 RCFRP
SelectTasksDesc=选择你习惯的启动方式
SelectTasksLabel2=安装到当前用户目录。已有的网络、隧道和历史配置会保留。
ButtonInstall=安装(&I)
ButtonNext=下一步(&N)
ButtonBack=上一步(&B)
ButtonCancel=取消
ButtonFinish=完成
WizardInstalling=正在安装
InstallingLabel=正在安装 [name]，请稍候。
FinishedHeadingLabel=RCFRP 已安装
FinishedLabel=左键单击托盘图标打开桌面窗口，右键可以快速管理隧道。%n%n首次使用时，可以直接双击组织发来的接入文件。
FinishedLabelNoIcons=RCFRP 已安装。请在安装目录中打开 RCFRP.exe。
ClickFinish=点击「完成」启动客户端。
[Tasks]
Name: startup; Description: "登录 Windows 时在托盘启动"
Name: desktop; Description: "在桌面创建快捷方式"
Name: associate; Description: "双击打开组织邀请、接入文件和多入口访问文件"
Name: review; Description: "记住同目录的组织邀请并预览，确认后才接入"; Check: HasNetworkFile
[Registry]
Root: HKCU; Subkey: "Software\Classes\.rcorg"; ValueType: string; ValueData: "RCFRP.Organization"; Tasks: associate; Flags: uninsdeletevalue uninsdeletekeyifempty
Root: HKCU; Subkey: "Software\Classes\RCFRP.Organization"; ValueType: string; ValueData: "RCFRP 组织邀请"; Tasks: associate; Flags: uninsdeletekey
Root: HKCU; Subkey: "Software\Classes\RCFRP.Organization\DefaultIcon"; ValueType: string; ValueData: """{app}\RCFRP.exe"",0"; Tasks: associate
Root: HKCU; Subkey: "Software\Classes\RCFRP.Organization\shell\open\command"; ValueType: string; ValueData: """{app}\RCFRP.exe"" -open-file ""%1"""; Tasks: associate
Root: HKCU; Subkey: "Software\Classes\.rcfrp"; ValueType: string; ValueData: "RCFRP.Network"; Tasks: associate; Flags: uninsdeletevalue uninsdeletekeyifempty
Root: HKCU; Subkey: "Software\Classes\.rcroute"; ValueType: string; ValueData: "RCFRP.Route"; Tasks: associate; Flags: uninsdeletevalue uninsdeletekeyifempty
Root: HKCU; Subkey: "Software\Classes\RCFRP.Network"; ValueType: string; ValueData: "RCFRP 组织网络"; Tasks: associate; Flags: uninsdeletekey
Root: HKCU; Subkey: "Software\Classes\RCFRP.Network\DefaultIcon"; ValueType: string; ValueData: """{app}\RCFRP.exe"",0"; Tasks: associate
Root: HKCU; Subkey: "Software\Classes\RCFRP.Network\shell\open\command"; ValueType: string; ValueData: """{app}\RCFRP.exe"" -open-file ""%1"""; Tasks: associate
Root: HKCU; Subkey: "Software\Classes\RCFRP.Route"; ValueType: string; ValueData: "RCFRP 多入口访问"; Tasks: associate; Flags: uninsdeletekey
Root: HKCU; Subkey: "Software\Classes\RCFRP.Route\DefaultIcon"; ValueType: string; ValueData: """{app}\RCFRP.exe"",0"; Tasks: associate
Root: HKCU; Subkey: "Software\Classes\RCFRP.Route\shell\open\command"; ValueType: string; ValueData: """{app}\RCFRP.exe"" -open-file ""%1"""; Tasks: associate
[Files]
Source: "..\dist\RCFRP.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\LICENSE"; DestDir: "{app}"
Source: "..\LICENSE.frp"; DestDir: "{app}"
Source: "..\NOTICE"; DestDir: "{app}"
Source: "stop.cmd"; DestDir: "{app}"
; Only a public login-service descriptor can become a suggestion on first use.
Source: "{src}\organization.rcorg"; DestDir: "{app}"; Flags: external skipifsourcedoesntexist onlyifdoesntexist; Tasks: review
[Icons]
Name: "{userprograms}\RCFRP\RCFRP"; Filename: "{app}\RCFRP.exe"; WorkingDir: "{app}"; Parameters: "-open"
Name: "{userdesktop}\RCFRP"; Filename: "{app}\RCFRP.exe"; WorkingDir: "{app}"; Parameters: "-open"; Tasks: desktop
Name: "{userprograms}\RCFRP\Stop RCFRP"; Filename: "{app}\stop.cmd"; Flags: runminimized
Name: "{userstartup}\RCFRP"; Filename: "{app}\RCFRP.exe"; WorkingDir: "{app}"; Parameters: "-background"; Tasks: startup
Name: "{userprograms}\RCFRP\Minecraft Java 服主工具"; Filename: "{app}\RCFRP.exe"; WorkingDir: "{app}"; Parameters: "-minecraft-settings"
[Run]
Filename: "{app}\RCFRP.exe"; WorkingDir: "{app}"; Parameters: "-open-file ""{code:InvitationPath}"""; Check: ReviewNetwork; Flags: nowait skipifsilent
Filename: "{app}\RCFRP.exe"; WorkingDir: "{app}"; Parameters: "-open"; Check: not ReviewNetwork; Flags: nowait skipifsilent
[UninstallDelete]
Type: files; Name: "{app}\.rcfrp-desktop\RCFRP.Desktop-*.exe"
Type: dirifempty; Name: "{app}\.rcfrp-desktop"
Type: files; Name: "{app}\RCFRP.exe.previous"
Type: files; Name: "{app}\.rcfrp-update\RCFRP.exe"
Type: dirifempty; Name: "{app}\.rcfrp-update"
[Code]
function InvitationPath(Param: String): String;
begin
  Result := ExpandConstant('{src}\organization.rcorg');
  if not FileExists(Result) then Result := ExpandConstant('{src}\client.rcfrp');
end;

function HasNetworkFile: Boolean;
begin
  Result := FileExists(InvitationPath(''));
end;

function ReviewNetwork: Boolean;
begin
  Result := HasNetworkFile and WizardIsTaskSelected('review');
end;
