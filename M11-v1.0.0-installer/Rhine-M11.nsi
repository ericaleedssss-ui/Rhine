Unicode true
RequestExecutionLevel user
ManifestDPIAware true
SetCompressor /SOLID lzma

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"

!define PRODUCT "Rhine M11"
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\io.github.rhine.music"
!define MUI_ICON "${RHINE_ICON}"
!define MUI_UNICON "${RHINE_ICON}"

Name "${PRODUCT} ${RHINE_VERSION}"
OutFile "${RHINE_OUTPUT}"
InstallDir "$LOCALAPPDATA\Programs\Rhine-M11"
InstallDirRegKey HKCU "${KEY}" "InstallLocation"
VIProductVersion "${RHINE_VERSION}.0"
VIAddVersionKey /LANG=2052 "LegalCopyright" "Rhine and Cloudy contributors"
VIAddVersionKey /LANG=2052 "ProductName" "${PRODUCT}"
VIAddVersionKey /LANG=2052 "FileDescription" "Rhine M11 安装程序"
VIAddVersionKey /LANG=2052 "FileVersion" "${RHINE_VERSION}"
VIAddVersionKey /LANG=2052 "ProductVersion" "${RHINE_VERSION}"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"

!include "${RHINE_PAYLOAD}"

Function .onInit
  SetShellVarContext current
  ${IfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "此安装包需要支持 x64 应用的 64 位 Windows。" /SD IDOK
    SetErrorLevel 1
    Abort
  ${EndIf}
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
  !insertmacro InstallRhinePayload
  SetOutPath "$INSTDIR"
  File /oname=Rhine-M11.ico "${RHINE_ICON}"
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
SectionEnd

Section "Uninstall"
  !insertmacro VerifyWritableExecutable "Rhine-M11.exe"
  !insertmacro VerifyWritableExecutable "rhine-mcp.exe"
  SetOutPath "$TEMP"
  !insertmacro UninstallRhinePayload
  Delete "$INSTDIR\Rhine-M11.ico"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$SMPROGRAMS\Rhine M11.lnk"
  DeleteRegKey HKCU "${KEY}"
  RMDir "$INSTDIR"
SectionEnd
