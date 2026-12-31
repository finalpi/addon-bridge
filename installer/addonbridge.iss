; AddonBridge Windows Installer (Inno Setup 6)
; Compiled by build_release.py with:
;   /DMyAppVersion=0.5.1
;   /DMyAppArch=amd64 (or arm64)
;   /DMySourceDir=...
;   /DMyOutputDir=...
;   /DMyOutputBaseFilename=AddonBridge-Setup-windows-amd64
;   [/DHasChineseSimplified=1]

#ifndef MyAppVersion
  #define MyAppVersion "0.5.1"
#endif
#ifndef MyAppArch
  #define MyAppArch "amd64"
#endif
#ifndef MySourceDir
  #define MySourceDir "..\dist\build\windows-amd64"
#endif
#ifndef MyOutputDir
  #define MyOutputDir "..\dist"
#endif
#ifndef MyOutputBaseFilename
  #define MyOutputBaseFilename "AddonBridge-Setup-windows-amd64"
#endif

[Setup]
AppId={{8E3C2F7B-74F4-4B1C-B7C9-8A543E9D1C02}
AppName=AddonBridge
AppVersion={#MyAppVersion}
AppVerName=AddonBridge {#MyAppVersion}
AppPublisher=finalpi
AppPublisherURL=https://github.com/finalpi/addon-bridge
AppSupportURL=https://github.com/finalpi/addon-bridge/issues
AppUpdatesURL=https://github.com/finalpi/addon-bridge/releases
DefaultDirName={autopf}\AddonBridge
DefaultGroupName=AddonBridge
DisableProgramGroupPage=yes
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
OutputDir={#MyOutputDir}
OutputBaseFilename={#MyOutputBaseFilename}
SetupIconFile=addonbridge.ico
UninstallDisplayIcon={app}\addonbridge.ico
UninstallDisplayName=AddonBridge
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
CloseApplications=force
RestartApplications=no
ChangesEnvironment=yes
#if MyAppArch == "arm64"
ArchitecturesAllowed=arm64
ArchitecturesInstallIn64BitMode=arm64
#else
ArchitecturesAllowed=x64
ArchitecturesInstallIn64BitMode=x64
#endif

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"
#ifdef HasChineseSimplified
Name: "chinesesimplified"; MessagesFile: "compiler:Languages\ChineseSimplified.isl"
#endif

[CustomMessages]
english.AddToPath=Add addonbridge-cli to PATH
english.LaunchApp=Launch AddonBridge after installation
#ifdef HasChineseSimplified
chinesesimplified.AddToPath=将 addonbridge-cli 添加到系统 PATH
chinesesimplified.LaunchApp=安装完成后立即启动 AddonBridge
#endif

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked
Name: "addtopath"; Description: "{cm:AddToPath}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#MySourceDir}\AddonBridge.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MySourceDir}\addonbridge-cli.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MySourceDir}\README.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MySourceDir}\README.zh-CN.md"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#MySourceDir}\validation.json"; DestDir: "{app}"; Flags: ignoreversion
Source: "addonbridge.ico"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\AddonBridge"; Filename: "{app}\AddonBridge.exe"; IconFilename: "{app}\addonbridge.ico"
Name: "{autodesktop}\AddonBridge"; Filename: "{app}\AddonBridge.exe"; IconFilename: "{app}\addonbridge.ico"; Tasks: desktopicon

[Run]
Filename: "{app}\AddonBridge.exe"; Description: "{cm:LaunchApp}"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
Type: dirifempty; Name: "{app}"

[Code]
procedure StopRunningAddonBridge();
var
  ResultCode: Integer;
begin
  Exec(ExpandConstant('{sys}\taskkill.exe'), '/IM AddonBridge.exe /T /F', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
  Sleep(350);
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  StopRunningAddonBridge();
  Result := '';
end;

function InitializeUninstall(): Boolean;
begin
  StopRunningAddonBridge();
  Result := True;
end;

procedure AddDirToUserPath(DirPath: String);
var
  OrigPath: String;
  CheckPath: String;
begin
  if not RegQueryStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', OrigPath) then
    OrigPath := '';
  CheckPath := ';' + Uppercase(OrigPath) + ';';
  if Pos(';' + Uppercase(DirPath) + ';', CheckPath) > 0 then
    Exit;
  if (OrigPath <> '') and (OrigPath[Length(OrigPath)] <> ';') then
    OrigPath := OrigPath + ';';
  RegWriteExpandStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', OrigPath + DirPath);
end;

procedure RemoveDirFromUserPath(DirPath: String);
var
  OrigPath, NewPath, Part: String;
  P: Integer;
begin
  if not RegQueryStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', OrigPath) then
    Exit;
  NewPath := '';
  while OrigPath <> '' do
  begin
    P := Pos(';', OrigPath);
    if P = 0 then
    begin
      Part := OrigPath;
      OrigPath := '';
    end
    else
    begin
      Part := Copy(OrigPath, 1, P - 1);
      Delete(OrigPath, 1, P);
    end;
    if (Part <> '') and (Uppercase(Part) <> Uppercase(DirPath)) then
    begin
      if NewPath <> '' then
        NewPath := NewPath + ';';
      NewPath := NewPath + Part;
    end;
  end;
  RegWriteExpandStringValue(HKEY_CURRENT_USER, 'Environment', 'Path', NewPath);
end;

procedure CurStepChanged(CurStep: TSetupStep);
var
  RunVal: String;
begin
  if CurStep = ssPostInstall then
  begin
    if WizardIsTaskSelected('addtopath') then
      AddDirToUserPath(ExpandConstant('{app}'));
    // If autostart was already enabled from a previous portable path, refresh it to the installed path.
    if RegQueryStringValue(HKEY_CURRENT_USER, 'Software\Microsoft\Windows\CurrentVersion\Run', 'AddonBridge', RunVal) and (RunVal <> '') then
      RegWriteStringValue(HKEY_CURRENT_USER, 'Software\Microsoft\Windows\CurrentVersion\Run', 'AddonBridge', '"' + ExpandConstant('{app}\AddonBridge.exe') + '" gui --background');
  end;
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
  begin
    RemoveDirFromUserPath(ExpandConstant('{app}'));
    RegDeleteValue(HKEY_CURRENT_USER, 'Software\Microsoft\Windows\CurrentVersion\Run', 'AddonBridge');
  end;
end;
