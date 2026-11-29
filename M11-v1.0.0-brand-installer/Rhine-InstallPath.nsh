!include "FileFunc.nsh"

; The picker chooses a parent. Accept the existing install or a folder
; already named Rhine-M11 as the destination without appending it again.
Function RhineFolderDestination
  Exch $0
  Push $1
  ${If} $0 != $INSTDIR
    ${GetFileName} "$0" $1
    ${If} $1 != "Rhine-M11"
      StrCpy $1 "$0" 1 -1
      ${If} $1 != "\"
        StrCpy $0 "$0\"
      ${EndIf}
      StrCpy $0 "$0Rhine-M11"
    ${EndIf}
  ${EndIf}
  Pop $1
  Exch $0
FunctionEnd
