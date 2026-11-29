Unicode true
RequestExecutionLevel user
ManifestDPIAware true
ManifestDPIAwareness PerMonitorV2
SetCompressor /SOLID lzma

!include "LogicLib.nsh"
!include "x64.nsh"
!include "nsDialogs.nsh"
!addplugindir /x86-unicode "${RHINE_PLUGIN_DIR}"

!define PRODUCT "Rhine M11"
!ifndef RHINE_TEST
  !define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\io.github.rhine.music"
  !define DESKTOP_LINK "$DESKTOP\Rhine M11.lnk"
  !define MENU_LINK "$SMPROGRAMS\Rhine M11.lnk"
  !define DATA_NAME "Rhine-M11"
  ; This portable build uses App.Name() for the credential service.
  !define DATA_CREDENTIAL "Rhine-M11/netease-session"
  InstallDir "$LOCALAPPDATA\Programs\Rhine-M11"
!else
  InstallDir "${RHINE_TEST_TARGET}"
!endif

Name "${PRODUCT} ${RHINE_VERSION}"
Caption "Rhine M11 安装程序"
UninstallCaption "Rhine M11 卸载程序"
BrandingText " "
Icon "${RHINE_ICON}"
UninstallIcon "${RHINE_ICON}"
OutFile "${RHINE_OUTPUT}"
InstallDirRegKey HKCU "${KEY}" "InstallLocation"
VIProductVersion "${RHINE_VERSION}.0"
VIAddVersionKey /LANG=2052 "LegalCopyright" "Rhine and Cloudy contributors"
VIAddVersionKey /LANG=2052 "ProductName" "${PRODUCT}"
VIAddVersionKey /LANG=2052 "FileDescription" "Rhine M11 安装程序"
VIAddVersionKey /LANG=2052 "FileVersion" "${RHINE_VERSION}"
VIAddVersionKey /LANG=2052 "ProductVersion" "${RHINE_VERSION}"

Page custom RhineWelcome RhineReadOptions
Page instfiles "" RhineInstallProgress
Page custom RhineFinish RhineFinishLeave
UninstPage custom un.RhineConfirm un.RhineReadOptions
UninstPage instfiles "" un.RhineRemoveProgress
UninstPage custom un.RhineRemoved
LoadLanguageFile "${NSISDIR}\Contrib\Language files\SimpChinese.nlf"
ShowInstDetails nevershow
ShowUninstDetails nevershow
AutoCloseWindow true

!include "${RHINE_PAYLOAD}"
!include "Rhine-UI.nsh"

!macro RhineAcquire
  RhineSkin::Acquire /NOUNLOAD "${KEY}"
  Pop $0
  ${If} $0 != 1
    MessageBox MB_OK|MB_ICONEXCLAMATION "已有 Rhine 安装或卸载任务正在运行。" /SD IDOK
    SetErrorLevel 2
    Abort
  ${EndIf}
!macroend

!macro RhineExtractIcon
  IfSilent +3
    InitPluginsDir
    File /oname=$PLUGINSDIR\logo.png "${RHINE_LOGO}"
!macroend

Function .onInit
  SetShellVarContext current
  ${IfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "此安装包需要支持 x64 应用的 64 位 Windows。" /SD IDOK
    SetErrorLevel 1
    Abort
  ${EndIf}
  !insertmacro RhineAcquire
  ReadRegStr $RhineRegistered HKCU "${KEY}" "InstallLocation"
  ${If} $RhineRegistered != ""
    StrCpy $INSTDIR "$RhineRegistered"
    StrCpy $RhineFixed 1
  ${EndIf}
  StrCpy $RhineDesktop 1
  StrCpy $RhineStartMenu 1
  StrCpy $RhineAutoStart 0
  !insertmacro RhineExtractIcon
FunctionEnd

Function un.onInit
  SetShellVarContext current
  !insertmacro RhineAcquire
  StrCpy $RhineKeepData 1
  !insertmacro RhineExtractIcon
FunctionEnd

; Check that existing executables can be written before extracting anything.
!macro VerifyWritableExecutable FILE
  ${If} ${FileExists} "$INSTDIR\${FILE}"
    System::Call 'kernel32::CreateFileW(w "$INSTDIR\${FILE}", i 0x40000000, i 7, p 0, i 3, i 0x80, p 0) p .r0'
    ${If} $0 == -1
      IfSilent +2
        RhineSkin::AbortView /NOUNLOAD
      MessageBox MB_OK|MB_ICONEXCLAMATION "无法替换 ${FILE}。请退出 Rhine（包括托盘）及 MCP 伴随程序，确认安装目录可写后重试。" /SD IDOK
      SetErrorLevel 2
      Abort
    ${EndIf}
    System::Call 'kernel32::CloseHandle(p r0)'
  ${EndIf}
!macroend

!macro RhineShortcut SELECTED STAGED DESTINATION
  ${If} ${SELECTED} == 1
    ClearErrors
    CreateShortCut "$RhineStage\${STAGED}" "$INSTDIR\Rhine-M11.exe" "" "$INSTDIR\Rhine-M11.ico"
    IfErrors failed
    !insertmacro RhinePublish "$RhineStage\${STAGED}" "${DESTINATION}"
  ${Else}
    !insertmacro RhinePublish "" "${DESTINATION}"
  ${EndIf}
!macroend

Section "Rhine M11"
  RhineSkin::NormalizePath /NOUNLOAD "$INSTDIR"
  Pop $0
  StrCmp $0 "" failed
  StrCpy $INSTDIR "$0"
  !insertmacro VerifyWritableExecutable "Rhine-M11.exe"
  !insertmacro VerifyWritableExecutable "rhine-mcp.exe"
  InitPluginsDir
  StrCpy $RhineStage "$PLUGINSDIR\payload"
  ClearErrors
  !insertmacro InstallRhinePayload
  SetOutPath "$RhineStage"
  IfErrors failed
  WriteUninstaller "$RhineStage\Uninstall.exe"
  IfErrors failed
  !insertmacro RhineCancelCheck staged

  RhineSkin::BeginFiles /NOUNLOAD "${KEY}"
  Pop $0
  StrCmp $0 0 failed
  !insertmacro PublishRhinePayload
  !insertmacro RhinePublish "$RhineStage\Uninstall.exe" "$INSTDIR\Uninstall.exe"
  StrCpy $OUTDIR "$INSTDIR"
  !insertmacro RhineShortcut "$RhineDesktop" "desktop.lnk" "${DESKTOP_LINK}"
  !insertmacro RhineShortcut "$RhineStartMenu" "start.lnk" "${MENU_LINK}"
  !insertmacro RhineCancelCheck commit
  StrCpy $RhineRegistryChanged 1
  ClearErrors
  WriteRegStr HKCU "${KEY}" "DisplayName" "${PRODUCT}"
  WriteRegStr HKCU "${KEY}" "DisplayVersion" "${RHINE_VERSION}"
  WriteRegStr HKCU "${KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${KEY}" "DisplayIcon" "$INSTDIR\Rhine-M11.ico"
  WriteRegStr HKCU "${KEY}" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
  WriteRegStr HKCU "${KEY}" "QuietUninstallString" '$\"$INSTDIR\Uninstall.exe$\" /S'
  WriteRegDWORD HKCU "${KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${KEY}" "NoRepair" 1
  IfErrors failed
  RhineSkin::EndFiles /NOUNLOAD "1" "$RhineRegistryChanged"
  Pop $0
  !insertmacro RhineReport 100 ""
  StrCpy $RhineSuccess 1
  Goto installed

  cancelled:
    RhineSkin::EndFiles /NOUNLOAD "0" "0"
    Pop $0
    ${If} $0 == 0
      Goto report_failure
    ${EndIf}
    SetOutPath "$TEMP"
    SetErrorLevel 1
    Quit

  failed:
    RhineSkin::EndFiles /NOUNLOAD "0" "$RhineRegistryChanged"
    Pop $0
  report_failure:
    IfSilent +2
      RhineSkin::AbortView /NOUNLOAD
    ${If} $0 == 0
      MessageBox MB_OK|MB_ICONSTOP "安装未完成，且部分文件无法恢复。请关闭正在使用 Rhine 文件的程序后重试。" /SD IDOK
    ${Else}
      MessageBox MB_OK|MB_ICONSTOP "安装未完成。请检查安装目录权限后重试。" /SD IDOK
    ${EndIf}
    SetErrorLevel 2
    Abort

  installed:
SectionEnd

Section "Uninstall"
  SetAutoClose true
  !insertmacro VerifyWritableExecutable "Rhine-M11.exe"
  !insertmacro VerifyWritableExecutable "rhine-mcp.exe"
  SetOutPath "$TEMP"
  ${If} $RhineKeepData == 0
    !insertmacro RhineReport 0 "清理: Rhine 用户数据"
    ReadEnvStr $0 "APPDATA"
    ReadEnvStr $1 "LOCALAPPDATA"
    RhineSkin::RemoveData /NOUNLOAD "$0" "$1" "${DATA_NAME}" "${DATA_CREDENTIAL}"
    Pop $0
    StrCmp $0 0 unfailed
  ${EndIf}
  ClearErrors
  !insertmacro UninstallRhinePayload
  IfErrors unfailed
  Delete "${DESKTOP_LINK}"
  Delete "${MENU_LINK}"
  IfErrors unfailed
  DeleteRegKey HKCU "${KEY}"
  IfErrors unfailed
  Delete "$INSTDIR\Uninstall.exe"
  IfErrors unfailed
  RMDir "$INSTDIR"
  !insertmacro RhineReport 100 ""
  StrCpy $RhineSuccess 1
  Goto removed

  unfailed:
    IfSilent +2
      RhineSkin::AbortView /NOUNLOAD
    MessageBox MB_OK|MB_ICONSTOP "卸载未完成。请关闭正在使用 Rhine 文件的程序并检查访问权限，然后重试。" /SD IDOK
    SetErrorLevel 2
    Abort

  removed:
SectionEnd
