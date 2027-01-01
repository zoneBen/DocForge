; DocForge 单据坊 Windows x64 一体化安装包（Inno Setup 6）
; 构建：ISCC.exe /DDOCFORGE_VERSION=1.0.0 deploy\windows\DocForge.iss
; 需要 release 工作流准备 staging 目录 dist\windows\：
;   dist\windows\DocForge.exe
;   dist\windows\*.dll
;   dist\windows\docforge-server.exe
;   dist\windows\SumatraPDF.exe
;   dist\windows\nssm.exe
;   dist\windows\mysql\bin\mysqld.exe ...
; 包含：桌面客户端 + 服务端 + 内嵌 MySQL + Windows 服务 + 防火墙规则

#ifndef DOCFORGE_VERSION
  #define DOCFORGE_VERSION "0.0.0"
#endif

#define MyAppName "DocForge 单据坊"
#define MyAppPublisher "DocForge"
#define MyAppExeName "DocForge.exe"

[Setup]
AppId={{D0C4F0A1-7C2E-4B7A-9B1D-2F5E8A6C4D10}
AppName={#MyAppName}
AppVersion={#DOCFORGE_VERSION}
AppPublisher={#MyAppPublisher}
DefaultDirName={autopf}\DocForge
DefaultGroupName=DocForge
DisableProgramGroupPage=yes
PrivilegesRequired=admin
OutputDir=..\..\dist\windows\installer
OutputBaseFilename=DocForge-{#DOCFORGE_VERSION}-windows-x64
Compression=lzma2/ultra64
SolidCompression=yes
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
WizardStyle=modern
SetupIconFile=..\..\desktop\src-tauri\icons\icon.ico
UninstallDisplayIcon={app}\bin\{#MyAppExeName}
CloseApplications=yes

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "创建桌面快捷方式"; GroupDescription: "快捷方式:"; Flags: checkedonce
Name: "startservice"; Description: "安装并启动 DocForge 服务（MySQL + 服务端，端口 8090）"; GroupDescription: "服务:"; Flags: checkedonce

[Files]
Source: "..\..\dist\windows\DocForge.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "..\..\dist\windows\*.dll"; DestDir: "{app}\bin"; Flags: ignoreversion skipifsourcedoesntexist
Source: "..\..\dist\windows\docforge-server.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "..\..\dist\windows\SumatraPDF.exe"; DestDir: "{app}\bin"; Flags: ignoreversion skipifsourcedoesntexist
Source: "..\..\dist\windows\nssm.exe"; DestDir: "{app}\tools"; Flags: ignoreversion
Source: "..\..\dist\windows\mysql\*"; DestDir: "{app}\mysql"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "install-service.ps1"; DestDir: "{app}\scripts"; Flags: ignoreversion
Source: "uninstall-service.ps1"; DestDir: "{app}\scripts"; Flags: ignoreversion
Source: "client-README.txt"; DestDir: "{app}"; DestName: "README.txt"; Flags: ignoreversion
Source: "..\..\deploy\env\config.example.yaml"; DestDir: "{app}\etc"; DestName: "config.example.yaml"; Flags: ignoreversion
Source: "SumatraPDF-LICENSE.txt"; DestDir: "{app}\share"; Flags: ignoreversion

[Dirs]
Name: "{app}\etc"; Permissions: admins-full system-full
Name: "{app}\data"; Permissions: admins-full system-full
Name: "{app}\data\files"; Permissions: admins-full system-full
Name: "{app}\data\pdf-cache"; Permissions: admins-full system-full
Name: "{app}\data\archive"; Permissions: admins-full system-full
Name: "{app}\data\backups"; Permissions: admins-full system-full
Name: "{app}\logs"; Permissions: admins-full system-full
Name: "{app}\share"; Permissions: admins-full system-full

[Icons]
Name: "{group}\DocForge 单据坊"; Filename: "{app}\bin\{#MyAppExeName}"
Name: "{group}\使用说明"; Filename: "{app}\README.txt"
Name: "{group}\卸载 DocForge 单据坊"; Filename: "{uninstallexe}"
Name: "{autodesktop}\DocForge 单据坊"; Filename: "{app}\bin\{#MyAppExeName}"; Tasks: desktopicon

[Run]
Filename: "powershell.exe"; Parameters: "-NoProfile -ExecutionPolicy Bypass -File ""{app}\scripts\install-service.ps1"" -AppDir ""{app}"" -Version ""{#DOCFORGE_VERSION}"""; StatusMsg: "正在初始化内嵌 MySQL 并安装 DocForge 服务..."; Flags: runhidden waituntilterminated; Tasks: startservice
Filename: "{app}\bin\{#MyAppExeName}"; Description: "启动 DocForge 单据坊"; Flags: nowait postinstall skipifsilent

[UninstallRun]
Filename: "powershell.exe"; Parameters: "-NoProfile -ExecutionPolicy Bypass -File ""{app}\scripts\uninstall-service.ps1"" -AppDir ""{app}"""; Flags: runhidden waituntilterminated; RunOnceId: "DocForgeRemoveServices"

[UninstallDelete]
Type: filesandordirs; Name: "{app}\mysql"
Type: filesandordirs; Name: "{app}\bin"
Type: filesandordirs; Name: "{app}\tools"
Type: filesandordirs; Name: "{app}\scripts"
Type: filesandordirs; Name: "{app}\share"
; data / logs / etc 保留，卸载不删除业务数据
