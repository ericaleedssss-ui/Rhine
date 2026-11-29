Var RhineDesktop
Var RhineStartMenu
Var RhineAutoStart
Var RhineKeepData
Var RhineRegistered
Var RhineFixed
Var RhineSuccess
Var RhineStage
Var RhineRegistryChanged

!macro RhineView PAGE
  RhineSkin::View /NOUNLOAD "${PAGE}" "$PLUGINSDIR\logo.png" "${RHINE_VERSION}" "$INSTDIR" "$RhineFixed" "${RHINE_REQUIRED}"
  Pop $0
  ${If} $0 != 1
    MessageBox MB_OK|MB_ICONSTOP "无法打开 Rhine 安装界面。" /SD IDOK
    SetErrorLevel 2
    Quit
  ${EndIf}
!macroend

!macro RhineCustom PAGE
  nsDialogs::Create 1018
  Pop $0
  ${If} $0 == error
    SetErrorLevel 2
    Quit
  ${EndIf}
  !insertmacro RhineView ${PAGE}
  nsDialogs::Show
!macroend

Function RhineWelcome
  !insertmacro RhineCustom 0
FunctionEnd

Function RhineReadOptions
  RhineSkin::Choice /NOUNLOAD
  Pop $RhineAutoStart
  Pop $RhineStartMenu
  Pop $RhineDesktop
  Pop $0
  ${If} $0 == ""
    Abort
  ${EndIf}
  StrCpy $INSTDIR "$0"
FunctionEnd

Function RhineInstallProgress
  !insertmacro RhineView 1
FunctionEnd

Function RhineFinish
  ${If} $RhineSuccess != 1
    Abort
  ${EndIf}
  ${If} $RhineAutoStart == 1
    Call RhineOpen
    Abort
  ${EndIf}
  !insertmacro RhineCustom 2
FunctionEnd

Function RhineFinishLeave
  RhineSkin::Choice /NOUNLOAD
  Pop $0
  ${If} $0 == 1
    Call RhineOpen
  ${EndIf}
FunctionEnd

Function RhineOpen
  SetOutPath "$INSTDIR"
  ClearErrors
  ExecShell "open" "$INSTDIR\Rhine-M11.exe"
  ${If} ${Errors}
    MessageBox MB_OK|MB_ICONEXCLAMATION "Rhine 已安装。请通过快捷方式或安装目录打开应用。"
  ${EndIf}
FunctionEnd

Function un.RhineConfirm
  !insertmacro RhineCustom 3
FunctionEnd

Function un.RhineReadOptions
  RhineSkin::Choice /NOUNLOAD
  Pop $RhineKeepData
FunctionEnd

Function un.RhineRemoveProgress
  !insertmacro RhineView 4
FunctionEnd

Function un.RhineRemoved
  ${If} $RhineSuccess != 1
    Abort
  ${EndIf}
  !insertmacro RhineCustom 5
FunctionEnd

!macro RhineReport PERCENT DETAIL
  IfSilent +2
    RhineSkin::ProgressFile /NOUNLOAD "${PERCENT}" "${DETAIL}"
!macroend

!macro RhineCancelCheck PHASE
  RhineSkin::CheckCancel /NOUNLOAD "${PHASE}"
  Pop $0
  StrCmp $0 0 cancelled
!macroend

!macro RhinePublish SOURCE TARGET
  !insertmacro RhineCancelCheck staged
  RhineSkin::PublishFile /NOUNLOAD "${SOURCE}" "${TARGET}"
  Pop $0
  StrCmp $0 0 failed
!macroend
