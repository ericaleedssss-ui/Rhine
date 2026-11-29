Unicode true
RequestExecutionLevel user
ManifestDPIAware true
SetCompressor /SOLID lzma

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"
!include "nsDialogs.nsh"
!include "WinMessages.nsh"

!define PRODUCT "Rhine M11"
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\io.github.rhine.music"
!define MUI_ICON "${RHINE_ICON}"
!define MUI_UNICON "${RHINE_ICON}"
!define MUI_BGCOLOR "FAF7F2"

Name "${PRODUCT} ${RHINE_VERSION}"
Caption "Rhine M11 安装程序"
BrandingText " "
OutFile "${RHINE_OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\Rhine-M11"
InstallDirRegKey HKCU "${KEY}" "InstallLocation"
VIProductVersion "${RHINE_VERSION}.0"
VIAddVersionKey /LANG=2052 "LegalCopyright" "Rhine and Cloudy contributors"
VIAddVersionKey /LANG=2052 "ProductName" "${PRODUCT}"
VIAddVersionKey /LANG=2052 "FileDescription" "Rhine M11 安装程序"
VIAddVersionKey /LANG=2052 "FileVersion" "${RHINE_VERSION}"
VIAddVersionKey /LANG=2052 "ProductVersion" "${RHINE_VERSION}"

Page custom RhineStart RhineChooseLocation
!define MUI_PAGE_HEADER_TEXT "正在安装 Rhine M11"
!define MUI_PAGE_HEADER_SUBTEXT "正在写入应用文件，请稍候。"
!insertmacro MUI_PAGE_INSTFILES
Page custom RhineFinish RhineLaunch
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
ShowInstDetails nevershow
AutoCloseWindow true

!include "${RHINE_PAYLOAD}"
!include "Rhine-InstallPath.nsh"
!include "Rhine-UI.nsh"

Function .onInit
  SetShellVarContext current
  ${IfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "此安装包需要支持 x64 应用的 64 位 Windows。" /SD IDOK
    SetErrorLevel 1
    Abort
  ${EndIf}
  IfSilent ready
  InitPluginsDir
  File /oname=$PLUGINSDIR\Rhine-M11.ico "${RHINE_ICON}"
  File /oname=$PLUGINSDIR\install.bmp "${RHINE_ART}\install.bmp"
  File /oname=$PLUGINSDIR\finish.bmp "${RHINE_ART}\finish.bmp"
  File /oname=$PLUGINSDIR\options-open.bmp "${RHINE_ART}\options-open.bmp"
  File /oname=$PLUGINSDIR\options-closed.bmp "${RHINE_ART}\options-closed.bmp"
  File /oname=$PLUGINSDIR\browse.bmp "${RHINE_ART}\browse.bmp"
  File /oname=$PLUGINSDIR\done.bmp "${RHINE_ART}\done.bmp"
  ready:
FunctionEnd

Function un.onInit
  SetShellVarContext current
FunctionEnd

; Check that existing executables can be written before extracting anything.
!macro VerifyWritableExecutable FILE
  ${If} ${FileExists} "$INSTDIR\${FILE}"
    System::Call 'kernel32::CreateFileW(w "$INSTDIR\${FILE}", i 0x40000000, i 7, p 0, i 3, i 0x80, p 0) p .r0'
    ${If} $0 == -1
      MessageBox MB_OK|MB_ICONEXCLAMATION "无法替换 ${FILE}。请退出 Rhine（包括托盘）及 MCP 伴随程序，确认安装目录可写后重试。" /SD IDOK
      SetErrorLevel 2
      Abort
    ${EndIf}
    System::Call 'kernel32::CloseHandle(p r0)'
  ${EndIf}
!macroend

Section "Rhine M11"
  !insertmacro VerifyWritableExecutable "Rhine-M11.exe"
  !insertmacro VerifyWritableExecutable "rhine-mcp.exe"
  ClearErrors
  CreateDirectory "$INSTDIR"
  IfErrors failed
  !insertmacro InstallRhinePayload
  SetOutPath "$INSTDIR"
  IfErrors failed
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  IfErrors failed
  CreateShortCut "$SMPROGRAMS\Rhine M11.lnk" "$INSTDIR\Rhine-M11.exe" "" "$INSTDIR\Rhine-M11.ico"
  WriteRegStr HKCU "${KEY}" "DisplayName" "${PRODUCT}"
  WriteRegStr HKCU "${KEY}" "DisplayVersion" "${RHINE_VERSION}"
  WriteRegStr HKCU "${KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${KEY}" "DisplayIcon" "$INSTDIR\Rhine-M11.ico"
  WriteRegStr HKCU "${KEY}" "UninstallString" '$\"$INSTDIR\Uninstall.exe$\"'
  WriteRegStr HKCU "${KEY}" "QuietUninstallString" '$\"$INSTDIR\Uninstall.exe$\" /S'
  WriteRegDWORD HKCU "${KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${KEY}" "NoRepair" 1
  IfErrors 0 installed
  failed:
    MessageBox MB_OK|MB_ICONSTOP "安装未完成。请检查安装目录权限后重试。" /SD IDOK
    SetErrorLevel 2
    Abort
  installed:
  StrCpy $RhineInstalled 1
SectionEnd

Section "Uninstall"
  !insertmacro VerifyWritableExecutable "Rhine-M11.exe"
  !insertmacro VerifyWritableExecutable "rhine-mcp.exe"
  SetOutPath "$TEMP"
  !insertmacro UninstallRhinePayload
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$SMPROGRAMS\Rhine M11.lnk"
  DeleteRegKey HKCU "${KEY}"
  RMDir "$INSTDIR"
SectionEnd
