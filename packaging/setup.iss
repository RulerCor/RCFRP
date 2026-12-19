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
ArchitecturesAllowed=x64compatible
OutputDir=..\dist\release
OutputBaseFilename=RCFRP-v{#ReleaseVersion}-Windows-x64-Setup
Compression=lzma2
SolidCompression=yes
CloseApplications=yes
RestartApplications=no
UninstallDisplayIcon={app}\RCFRP.exe
[Tasks]
Name: startup; Description: "Start RCFRP when I sign in"
Name: desktop; Description: "Create a desktop shortcut"
[Files]
Source: "..\dist\RCFRP.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\LICENSE"; DestDir: "{app}"
Source: "..\NOTICE"; DestDir: "{app}"
Source: "stop.cmd"; DestDir: "{app}"
[Icons]
Name: "{userprograms}\RCFRP\RCFRP"; Filename: "{app}\RCFRP.exe"; WorkingDir: "{app}"; Parameters: "-open"
Name: "{userdesktop}\RCFRP"; Filename: "{app}\RCFRP.exe"; WorkingDir: "{app}"; Parameters: "-open"; Tasks: desktop
Name: "{userprograms}\RCFRP\Stop RCFRP"; Filename: "{app}\stop.cmd"; Flags: runminimized
Name: "{userstartup}\RCFRP"; Filename: "{app}\RCFRP.exe"; WorkingDir: "{app}"; Tasks: startup
[Run]
Filename: "{app}\RCFRP.exe"; WorkingDir: "{app}"; Parameters: "-open"; Flags: nowait skipifsilent
[UninstallRun]
Filename: "{app}\stop.cmd"; Flags: runhidden waituntilterminated
