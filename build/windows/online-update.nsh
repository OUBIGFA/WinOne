; Online setup waits for the old Host before it changes installed files.
; The normal installer retains the license and directory pages.
Function WinOneOnlineSkipPage
  ${If} $WinOneOnlineUpdate == 1
    Abort
  ${EndIf}
FunctionEnd

Function WinOneOnlineHandoff
  StrCpy $WinOneOnlineUpdate 0
  ${GetParameters} $0
  ClearErrors
  ${GetOptions} $0 "/UPDATEPID=" $1
  ${If} ${Errors}
    ClearErrors
    Return
  ${EndIf}
  ${If} $1 <= 0
    Goto failedOnlineHandoff
  ${EndIf}
  System::Call 'kernel32::OpenProcess(i 0x100000, i 0, i r1) p.r2 ?e'
  Pop $3
  ${If} $2 == 0
    ; ERROR_INVALID_PARAMETER means the old process has already exited.
    ${If} $3 != 87
      Goto failedOnlineHandoff
    ${EndIf}
  ${Else}
    System::Call 'kernel32::WaitForSingleObject(p r2, i 60000) i.r3'
    System::Call 'kernel32::CloseHandle(p r2)'
    ${If} $3 != 0
      Goto failedOnlineHandoff
    ${EndIf}
  ${EndIf}
  StrCpy $WinOneOnlineUpdate 1
  StrCpy $WinOneOnlineDirectory $INSTDIR
  ClearErrors
  Return
failedOnlineHandoff:
  MessageBox MB_ICONSTOP "$(OnlineExitFailed)" /SD IDOK
  SetErrorLevel 4
  Abort
FunctionEnd
