Var RhinePage
Var RhineActionImage
Var RhineLogoImage
Var RhineTitleFont
Var RhineBodyFont
Var RhineOptions
Var RhineOptionsImage
Var RhineSecondaryImage
Var RhineFolderLabel
Var RhineFolderBackground
Var RhineFolder
Var RhineBrowse
Var RhineRule
Var RhineExpanded
Var RhineInstalled
Var RhineOpen
Var RhinePageWidth
Var RhinePageHeight
Var RhineCompactHeight
Var RhineExpandedHeight

; NSIS still owns navigation and cancellation. Hide its wizard controls
; while our start or finish page is visible, then restore them for progress.
!macro RhineWizardControls COMMAND
  ShowWindow $mui.Header.Text ${COMMAND}
  ShowWindow $mui.Header.SubText ${COMMAND}
  ShowWindow $mui.Branding.Background ${COMMAND}
  ShowWindow $mui.Branding.Text ${COMMAND}
  ShowWindow $mui.Line.Standard ${COMMAND}
  ShowWindow $mui.Button.Next ${COMMAND}
  ShowWindow $mui.Button.Cancel ${COMMAND}
!macroend

!macro RhineLabel TEXT TOP HEIGHT COLOR
  nsDialogs::CreateControl STATIC "${DEFAULT_STYLES}|${SS_CENTER}" 0 8u ${TOP} -16u ${HEIGHT} "${TEXT}"
  Pop $0
  SetCtlColors $0 "${COLOR}" "FAF7F2"
!macroend

!macro RhineSetButtonImage ART IMAGE
  Call RhineControlSize
  System::Call 'user32::LoadImageW(p 0, w "$PLUGINSDIR\${ART}", i 0, i r2, i r3, i 0x10) p .s'
  Pop ${IMAGE}
  SendMessage $4 ${BM_SETIMAGE} 0 ${IMAGE} $5
  ${If} $5 != 0
    System::Call 'gdi32::DeleteObject(p r5)'
  ${EndIf}
!macroend

!macro RhineButton TEXT X Y WIDTH HEIGHT ART CONTROL IMAGE HANDLER RADIUS
  nsDialogs::CreateControl BUTTON "${DEFAULT_STYLES}|${WS_TABSTOP}|${BS_BITMAP}" 0 ${X} ${Y} ${WIDTH} ${HEIGHT} "${TEXT}"
  Pop ${CONTROL}
  StrCpy $4 ${CONTROL}
  !insertmacro RhineSetButtonImage "${ART}" ${IMAGE}
  !if "${RADIUS}" == "pill"
    StrCpy $9 $3
  !else
    StrCpy $9 ${RADIUS}
  !endif
  Call RhineRoundControl
  ${NSD_OnClick} ${CONTROL} ${HANDLER}
!macroend

Function RhineControlSize
  System::Call 'USER32::GetClientRect(p r4, @r1)'
  System::Call '*$1(i,i,i.r2,i.r3)'
FunctionEnd

; $4 is the control, $9 its corner diameter in physical pixels.
Function RhineRoundControl
  IntOp $2 $2 + 1
  IntOp $3 $3 + 1
  System::Call 'gdi32::CreateRoundRectRgn(i 0, i 0, i r2, i r3, i r9, i r9) p.r1'
  System::Call 'user32::SetWindowRgn(p r4, p r1, i 1) i.r0'
  ${If} $0 == 0
    System::Call 'gdi32::DeleteObject(p r1)'
  ${EndIf}
FunctionEnd

Function RhinePageBase
  nsDialogs::Create 1044
  Pop $RhinePage
  ${If} $RhinePage == error
    Abort
  ${EndIf}
  System::Call 'dwmapi::DwmSetWindowAttribute(p $HWNDPARENT, i 33, *i 2, i 4)'
  System::Call 'user32::GetWindowRect(p $HWNDPARENT, @r1)'
  System::Call '*$1(i.r0,i.r1,i.r2,i.r3)'
  IntOp $RhinePageWidth $2 - $0
  IntOp $RhinePageHeight $3 - $1
  SetCtlColors $HWNDPARENT "" "FAF7F2"
  SetCtlColors $RhinePage "" "FAF7F2"
  ; The stock wizard's content rectangle ends above our expanded options.
  System::Call 'user32::GetClientRect(p $RhinePage, @r1)'
  System::Call '*$1(i,i,i.r2,i)'
  System::Call 'user32::SetWindowPos(p $RhinePage, p 0, i 0, i 0, i r2, i $RhinePageHeight, i 0x16)'
  CreateFont $RhineBodyFont "Microsoft YaHei UI" 9 400
  nsDialogs::CreateControl STATIC "${DEFAULT_STYLES}|${SS_ICON}|${SS_CENTERIMAGE}" 0 0 17u 100% 49u ""
  Pop $4
  SetCtlColors $4 "" "FAF7F2"
  Call RhineControlSize
  IntOp $RhineCompactHeight $RhinePageHeight - $3
  IntOp $0 $3 / 4
  IntOp $RhineExpandedHeight $RhinePageHeight - $0
  System::Call 'user32::LoadImageW(p 0, w "$PLUGINSDIR\Rhine-M11.ico", i 1, i r3, i r3, i 0x10) p .s'
  Pop $RhineLogoImage
  SendMessage $4 ${STM_SETIMAGE} 1 $RhineLogoImage
FunctionEnd

Function RhinePageShow
  !insertmacro RhineWizardControls ${SW_HIDE}
  ShowWindow $mui.Button.Back ${SW_HIDE}
  nsDialogs::Show
  StrCpy $8 $RhinePageHeight
  Call RhineSetHeight
  !insertmacro RhineWizardControls ${SW_SHOW}
  System::Call 'user32::DestroyIcon(p $RhineLogoImage)'
  System::Call 'gdi32::DeleteObject(p $RhineActionImage)'
  System::Call 'gdi32::DeleteObject(p $RhineBodyFont)'
FunctionEnd

Function RhineSetHeight
  System::Call 'user32::SetWindowPos(p $HWNDPARENT, p 0, i 0, i 0, i $RhinePageWidth, i r8, i 0x16)'
FunctionEnd

Function RhineRoundSecondary
  Call RhineControlSize
  IntOp $9 $3 / 2
  Call RhineRoundControl
FunctionEnd

Function RhineStart
  Call RhinePageBase
  !insertmacro RhineLabel "Rhine M11" 70u 22u "1C1D21"
  CreateFont $RhineTitleFont "Segoe UI" 15 700
  SendMessage $0 ${WM_SETFONT} $RhineTitleFont 1
  !insertmacro RhineButton "立即安装" 28% 100u 44% 25u "install.bmp" $4 $RhineActionImage RhineNext pill

  ${NSD_CreateLabel} 17u 140u 48% 12u "v${RHINE_VERSION}  ·  Windows x64"
  Pop $0
  SetCtlColors $0 "66646A" "FAF7F2"
  SendMessage $0 ${WM_SETFONT} $RhineBodyFont 1
  !insertmacro RhineButton "安装选项" 73% 136u 22% 16u "options-closed.bmp" $RhineOptions $RhineOptionsImage RhineToggleOptions 10

  ${NSD_CreateLabel} 17u 159u -34u 1u ""
  Pop $RhineRule
  SetCtlColors $RhineRule "EEE7DD" "EEE7DD"
  ${NSD_CreateLabel} 17u 164u -34u 12u "安装位置"
  Pop $RhineFolderLabel
  SetCtlColors $RhineFolderLabel "444348" "FAF7F2"
  SendMessage $RhineFolderLabel ${WM_SETFONT} $RhineBodyFont 1
  StrCpy $8 "$INSTDIR"
  ${If} $8 == "$LOCALAPPDATA\Programs\Rhine-M11"
    StrCpy $8 "%LOCALAPPDATA%\Programs\Rhine-M11"
  ${EndIf}
  ${NSD_CreateLabel} 17u 177u 69% 16u ""
  Pop $RhineFolderBackground
  SetCtlColors $RhineFolderBackground "F0EAE2" "F0EAE2"
  StrCpy $4 $RhineFolderBackground
  Call RhineRoundSecondary
  nsDialogs::CreateControl EDIT "${DEFAULT_STYLES}|${WS_TABSTOP}|${ES_AUTOHSCROLL}" 0 22u 180u 65% 11u "$8"
  Pop $RhineFolder
  System::Call 'user32::SetWindowPos(p $RhineFolderBackground, p 1, i 0, i 0, i 0, i 0, i 0x13)'
  SetCtlColors $RhineFolder "514943" "F0EAE2"
  SendMessage $RhineFolder ${WM_SETFONT} $RhineBodyFont 1
  !insertmacro RhineButton "浏览…" 77% 177u 18% 16u "browse.bmp" $RhineBrowse $RhineSecondaryImage RhineBrowseLocation 10

  StrCpy $RhineExpanded 0
  Call RhineShowOptions
  Call RhinePageShow
  System::Call 'gdi32::DeleteObject(p $RhineOptionsImage)'
  System::Call 'gdi32::DeleteObject(p $RhineSecondaryImage)'
  System::Call 'gdi32::DeleteObject(p $RhineTitleFont)'
FunctionEnd

Function RhineNext
  Pop $0
  GetDlgItem $1 $HWNDPARENT 1
  System::Call 'user32::PostMessageW(p $HWNDPARENT, i ${WM_COMMAND}, p 1, p r1)'
FunctionEnd

Function RhineToggleOptions
  Pop $0
  IntOp $RhineExpanded 1 - $RhineExpanded
  Call RhineShowOptions
FunctionEnd

Function RhineShowOptions
  ${If} $RhineExpanded == 1
    StrCpy $8 $RhineExpandedHeight
    Call RhineSetHeight
    StrCpy $4 $RhineOptions
    !insertmacro RhineSetButtonImage "options-open.bmp" $RhineOptionsImage
    StrCpy $0 ${SW_SHOW}
  ${Else}
    StrCpy $8 $RhineCompactHeight
    Call RhineSetHeight
    StrCpy $4 $RhineOptions
    !insertmacro RhineSetButtonImage "options-closed.bmp" $RhineOptionsImage
    StrCpy $0 ${SW_HIDE}
  ${EndIf}
  ShowWindow $RhineFolderLabel $0
  ShowWindow $RhineFolderBackground $0
  ShowWindow $RhineFolder $0
  ShowWindow $RhineBrowse $0
  ShowWindow $RhineRule $0
  System::Call 'user32::InvalidateRect(p $RhinePage, p 0, i 1)'
FunctionEnd

Function RhineBrowseLocation
  Pop $0
  ${NSD_GetText} $RhineFolder $0
  ExpandEnvStrings $0 "$0"
  nsDialogs::SelectFolderDialog "选择安装目录，Rhine M11 会创建自己的文件夹" "$0"
  Pop $0
  ${If} $0 != error
    Push $0
    Call RhineFolderDestination
    Pop $0
    ${NSD_SetText} $RhineFolder "$0"
  ${EndIf}
FunctionEnd

Function RhineChooseLocation
  ${NSD_GetText} $RhineFolder $0
  ExpandEnvStrings $0 "$0"
  System::Call 'shlwapi::PathIsRelativeW(w r0) i .r1'
  ${If} $0 == ""
  ${OrIf} $1 != 0
    Goto invalid
  ${EndIf}
  System::Call 'kernel32::GetFullPathNameW(w r0, i ${NSIS_MAX_STRLEN}, w .r2, p 0) i.r3'
  ${If} $3 < 4
  ${OrIf} $3 >= ${NSIS_MAX_STRLEN}
    Goto invalid
  ${EndIf}
  System::Call 'shlwapi::PathIsRootW(w r2) i.r1'
  ${If} $1 != 0
    Goto invalid
  ${EndIf}
  StrCpy $INSTDIR "$2"
  Return
  invalid:
  StrCpy $RhineExpanded 1
  Call RhineShowOptions
  MessageBox MB_OK|MB_ICONEXCLAMATION "请选择一个有效的安装文件夹。"
  Abort
FunctionEnd

Function RhineFinish
  ${If} $RhineInstalled != 1
    Abort
  ${EndIf}
  Call RhinePageBase
  !insertmacro RhineLabel "Rhine M11 已安装" 70u 22u "1C1D21"
  CreateFont $RhineTitleFont "Microsoft YaHei UI" 14 700
  SendMessage $0 ${WM_SETFONT} $RhineTitleFont 1
  !insertmacro RhineButton "打开 Rhine" 28% 100u 44% 25u "finish.bmp" $4 $RhineActionImage RhineNext pill
  !insertmacro RhineButton "完成" 39% 136u 22% 16u "done.bmp" $4 $RhineSecondaryImage RhineClose 10
  StrCpy $RhineOpen 1
  StrCpy $8 $RhineCompactHeight
  Call RhineSetHeight
  Call RhinePageShow
  System::Call 'gdi32::DeleteObject(p $RhineSecondaryImage)'
  System::Call 'gdi32::DeleteObject(p $RhineTitleFont)'
FunctionEnd

Function RhineClose
  StrCpy $RhineOpen 0
  Call RhineNext
FunctionEnd

Function RhineLaunch
  ${If} $RhineOpen == 1
    SetOutPath "$INSTDIR"
    ExecShell "open" "$INSTDIR\Rhine-M11.exe"
  ${EndIf}
FunctionEnd
