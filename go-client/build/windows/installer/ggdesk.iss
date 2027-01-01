; Compile via package-windows.ps1 -Installer. Never package an existing user profile.
[Setup]
AppId=LceAn.GGDesk
AppName=GGDesk
AppVersion={#AppVersion}
AppPublisher=LceAn
AppPublisherURL=https://github.com/LceAn/GGDesk
AppSupportURL=https://github.com/LceAn/GGDesk/issues
AppUpdatesURL=https://github.com/LceAn/GGDesk/releases
VersionInfoVersion={#AppVersion}.0
VersionInfoProductName=GGDesk
VersionInfoDescription=GGDesk Setup
DefaultDirName={localappdata}\Programs\GGDesk
DefaultGroupName=GGDesk
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0
DisableProgramGroupPage=yes
AllowNoIcons=yes
WizardStyle=modern
SetupIconFile=..\icon.ico
UninstallDisplayIcon={app}\GGDeskGo.exe
CloseApplications=no
RestartApplications=no
OutputDir={#ReleaseDir}
OutputBaseFilename=GGDesk-{#AppVersion}-windows-amd64-setup
Compression=lzma2
SolidCompression=yes

[Languages]
Name: "en"; MessagesFile: "compiler:Default.isl"
Name: "zh_CN"; MessagesFile: "compiler:Default.isl"

[LangOptions]
zh_CN.LanguageName=简体中文
zh_CN.LanguageID=$0804

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "{#ReleaseDir}\GGDeskGo.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\..\..\LICENSE"; DestDir: "{app}"
Source: "..\..\..\START-HERE.md"; DestDir: "{app}"
Source: "..\..\..\plugins\README.md"; DestDir: "{app}\plugins"
Source: "..\..\..\plugins\manifest.schema.json"; DestDir: "{app}\plugins"
Source: "..\..\..\plugins\examples\demo.reference-1.0.0.ggplugin"; DestDir: "{app}\plugins\examples"
Source: "..\..\..\plugins\examples\demo.study-1.0.0.ggplugin"; DestDir: "{app}\plugins\examples"

[Icons]
Name: "{autoprograms}\GGDesk"; Filename: "{app}\GGDeskGo.exe"; WorkingDir: "{app}"; Check: not WizardNoIcons
Name: "{autodesktop}\GGDesk"; Filename: "{app}\GGDeskGo.exe"; WorkingDir: "{app}"; Tasks: desktopicon

[Run]
Filename: "{app}\GGDeskGo.exe"; WorkingDir: "{app}"; Description: "{cm:LaunchProgram,GGDesk}"; Flags: nowait postinstall skipifsilent unchecked

[CustomMessages]
zh_CN.AdditionalIcons=快捷方式：
zh_CN.CreateDesktopIcon=在桌面创建快捷方式(&D)
zh_CN.LaunchProgram=启动 %1

[Messages]
zh_CN.SetupAppTitle=安装
zh_CN.SetupWindowTitle=安装 %1
zh_CN.UninstallAppTitle=卸载
zh_CN.UninstallAppFullTitle=卸载 %1
zh_CN.ButtonBack=< 上一步(&B)
zh_CN.ButtonNext=下一步(&N) >
zh_CN.ButtonInstall=安装(&I)
zh_CN.ButtonOK=确定
zh_CN.ButtonCancel=取消
zh_CN.ButtonYes=是(&Y)
zh_CN.ButtonNo=否(&N)
zh_CN.ButtonFinish=完成(&F)
zh_CN.ButtonBrowse=浏览(&B)...
zh_CN.ButtonWizardBrowse=浏览(&R)...
zh_CN.ButtonNewFolder=新建文件夹(&M)
zh_CN.ExitSetupTitle=退出安装
zh_CN.ExitSetupMessage=安装还没有完成，确定要退出吗？
zh_CN.BrowseDialogTitle=浏览文件夹
zh_CN.BrowseDialogLabel=选择文件夹，然后点击“确定”。
zh_CN.WizardSelectDir=选择安装位置
zh_CN.SelectDirDesc=将 [name] 安装到哪个文件夹？
zh_CN.SelectDirLabel3=将在当前用户的以下文件夹中安装 [name]。
zh_CN.SelectDirBrowseLabel=点击“下一步”继续，或点击“浏览”选择其他文件夹。请勿选择现有的便携版目录。
zh_CN.DiskSpaceGBLabel=安装至少需要 [gb] GB 可用空间。
zh_CN.DiskSpaceMBLabel=安装至少需要 [mb] MB 可用空间。
zh_CN.DirExistsTitle=文件夹已存在
zh_CN.DirExists=文件夹 %1 已存在。确定要安装到此处吗？
zh_CN.WizardSelectTasks=选择附加任务
zh_CN.SelectTasksDesc=要创建桌面快捷方式吗？
zh_CN.SelectTasksLabel2=选择需要的快捷方式，然后点击“下一步”。
zh_CN.WizardReady=准备安装
zh_CN.ReadyLabel1=已准备好在此电脑上安装 [name]。
zh_CN.ReadyLabel2a=请先退出正在运行的 GGDesk，再点击“安装”。要调整选项，请点击“上一步”。
zh_CN.ReadyLabel2b=请先退出正在运行的 GGDesk，再点击“安装”。
zh_CN.ReadyMemoDir=安装位置：
zh_CN.ReadyMemoGroup=开始菜单文件夹：
zh_CN.ReadyMemoTasks=附加任务：
zh_CN.WizardPreparing=正在准备安装
zh_CN.PreparingDesc=正在准备安装 [name]。
zh_CN.WizardInstalling=正在安装
zh_CN.InstallingLabel=正在安装 [name]，请稍候。
zh_CN.StatusCreateDirs=正在创建文件夹...
zh_CN.StatusExtractFiles=正在解压文件...
zh_CN.StatusCreateIcons=正在创建快捷方式...
zh_CN.StatusSavingUninstall=正在保存卸载信息...
zh_CN.StatusRunProgram=即将完成安装...
zh_CN.StatusRollback=正在撤销更改...
zh_CN.FinishedHeadingLabel=[name] 已安装
zh_CN.FinishedLabelNoIcons=已安装 [name]。
zh_CN.FinishedLabel=可从开始菜单启动 [name]。
zh_CN.ClickFinish=点击“完成”退出安装程序。
zh_CN.ConfirmUninstall=确定要卸载 %1 吗？个人配置和数据将保留。
zh_CN.UninstallStatusLabel=正在卸载 %1，请稍候。
zh_CN.UninstalledAll=已卸载 %1。
zh_CN.UninstalledMost=已卸载 %1。部分文件仍保留在安装目录中。
