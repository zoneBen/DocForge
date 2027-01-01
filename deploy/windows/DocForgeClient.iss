; DocForge 单据坊 Windows x64 仅客户端安装包（Inno Setup 6）
; 构建：ISCC.exe /DDOCFORGE_VERSION=1.0.0 deploy\windows\DocForgeClient.iss
; 需要 release 工作流准备 staging 目录 dist\windows-client\bin\：
;   dist\windows-client\bin\DocForge.exe
;   dist\windows-client\bin\*.dll
;   dist\windows-client\bin\SumatraPDF.exe
; 仅安装桌面客户端；登录页填写局域网服务端地址（默认 http://<服务器IP>:8090）。

#ifndef DOCFORGE_VERSION
  #define DOCFORGE_VERSION "0.0.0"
#endif

#define MyAppName "DocForge 单据坊 客户端"
#define MyAppPublisher "DocForge"
#define MyAppExeName "DocForge.exe"

[Setup]
; AppId 必须与一体化安装包不同，避免互相覆盖或误卸载
AppId={{D0C4F0A1-7C2E-4B7A-9B1D-2F5E8A6C4D11}
AppName={#MyAppName}
AppVersion={#DOCFORGE_VERSION}
AppPublisher={#MyAppPublisher}
DefaultDirName={autopf}\DocForge Client
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
PrivilegesRequired=admin
OutputDir=..\..\dist\windows-client\installer
OutputBaseFilename=DocForge-Client-{#DOCFORGE_VERSION}-windows-x64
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

[Files]
Source: "..\..\dist\windows-client\bin\DocForge.exe"; DestDir: "{app}\bin"; Flags: ignoreversion
Source: "..\..\dist\windows-client\bin\*.dll"; DestDir: "{app}\bin"; Flags: ignoreversion skipifsourcedoesntexist
Source: "..\..\dist\windows-client\bin\SumatraPDF.exe"; DestDir: "{app}\bin"; Flags: ignoreversion skipifsourcedoesntexist
Source: "client-README.txt"; DestDir: "{app}"; DestName: "README.txt"; Flags: ignoreversion
Source: "SumatraPDF-LICENSE.txt"; DestDir: "{app}\share"; Flags: ignoreversion

[Icons]
Name: "{group}\DocForge 单据坊"; Filename: "{app}\bin\{#MyAppExeName}"
Name: "{group}\客户端说明"; Filename: "{app}\README.txt"
Name: "{group}\卸载 DocForge 单据坊 客户端"; Filename: "{uninstallexe}"
Name: "{autodesktop}\DocForge 单据坊"; Filename: "{app}\bin\{#MyAppExeName}"; Tasks: desktopicon

[Run]
Filename: "{app}\bin\{#MyAppExeName}"; Description: "启动 DocForge 单据坊"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
Type: filesandordirs; Name: "{app}\bin"
