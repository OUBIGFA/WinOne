!ifndef WINONE_UNINSTALL_INCLUDED
!define WINONE_UNINSTALL_INCLUDED
; Expand each inventory once per executable. Installation rollback and
; uninstall recovery call the same guarded remover instead of duplicating
; thousands of validation/delete instructions in the installer section.
!macro WinOneRemovalFunctions Prefix GuardFunction
Function ${Prefix}WinOneRemovePayload
  !insertmacro WinOneRemoveFiles ${GuardFunction} removalFailed
  ClearErrors
  Return
removalFailed:
  SetErrors
FunctionEnd

Function ${Prefix}WinOneRemoveDirectories
  !insertmacro WinOneRemoveEmptyDirectories ${GuardFunction} removalFailed
  ClearErrors
  Return
removalFailed:
  SetErrors
FunctionEnd
!macroend

!macro WinOneCallRemoval Operation FailureLabel
  !ifdef __UNINSTALL__
    Call un.WinOneRemove${Operation}
  !else
    Call WinOneRemove${Operation}
  !endif
  IfErrors ${FailureLabel}
!macroend

; Both uninstall and explicit interrupted-uninstall recovery use the same
; cleanup helper. It runs outside the payload while the existing guard holds
; the leases. A failure stops before unregistering the usable uninstall entry.
!macro WinOneHistoryCleanup Prefix GuardFunction
Function ${Prefix}WinOneCleanupHistory
  StrCpy $WinOneUpdateError ""
  Call ${GuardFunction}
  IfErrors historyFailed
  SetOutPath "$PLUGINSDIR"
  ClearErrors
  File /oname=WinOne.Cleanup.exe "${WINONE_UPDATE_HELPER}"
  IfErrors historyFailed
  StrCpy $3 ""
  !ifdef __UNINSTALL__
    StrCpy $3 "--remove-installed-payload"
  !else
    ${If} $WinOneUninstallRecovery == 1
      StrCpy $3 "--remove-installed-payload"
    ${EndIf}
  !endif
  Delete "${WINONE_PROFILE_DIR}\installer-error.txt"
  ClearErrors
  ExecWait '"$PLUGINSDIR\WinOne.Cleanup.exe" --cleanup-history $3 --installation "$INSTDIR" --profile "${WINONE_PROFILE_DIR}" --registry-key "${WINONE_REGISTRY_KEY}" --shortcut "${WINONE_SHORTCUT}" --active-installer "$EXEPATH" --report "${WINONE_PROFILE_DIR}\installer-error.txt"' $0
  IfErrors historyFailed
  ${If} $0 != 0
    Goto historyFailed
  ${EndIf}
  Call ${GuardFunction}
  Return
historyFailed:
  FileOpen $1 "${WINONE_PROFILE_DIR}\installer-error.txt" r
  IfErrors reportUnavailable
readHistoryReport:
  ClearErrors
  FileReadUTF16LE $1 $2
  IfErrors historyReportRead
  StrCpy $WinOneUpdateError "$WinOneUpdateError$2"
  Goto readHistoryReport
historyReportRead:
  FileClose $1
reportUnavailable:
  SetErrors
FunctionEnd
!macroend
!insertmacro WinOneHistoryCleanup "" WinOneCheckGuard
!insertmacro WinOneHistoryCleanup "un." un.WinOneCheckGuard

; Shared by the installed uninstaller and the original package's recovery path.
; Resource restoration must already have completed before this macro is used.
!macro WinOneCompleteUninstall GuardFunction ClearPendingFunction FailureLabel
  !ifdef __UNINSTALL__
    Call un.WinOneCleanupHistory
  !else
    Call WinOneCleanupHistory
  !endif
  IfErrors ${FailureLabel}
  !insertmacro WinOneCallRemoval Payload ${FailureLabel}
  !ifdef WINONE_TEST_BUILD
    ${If} $WinOneFailurePoint == "interrupt-after-removal"
      System::Call 'kernel32::TerminateProcess(p -1, i 32)'
    ${EndIf}
  !endif
  Call ${GuardFunction}
  IfErrors ${FailureLabel}
  ClearErrors
  Delete "${WINONE_SHORTCUT}"
  IfErrors ${FailureLabel}
  SetRegView 64
  ; A prior attempt may already have removed registration. Distinguish a
  ; missing key from access/query failures instead of treating both as absent.
  StrCpy $0 "${WINONE_REGISTRY_KEY}"
  System::Call 'advapi32::RegOpenKeyExW(p 0x80000001, w r0, i 0, i 0x20119, *p .r1) i.r2'
  ${If} $2 == 0
    System::Call 'advapi32::RegCloseKey(p r1)'
    DeleteRegKey HKCU "${WINONE_REGISTRY_KEY}"
    IfErrors ${FailureLabel}
  ${ElseIf} $2 != 2
    Goto ${FailureLabel}
  ${EndIf}
  !ifdef WINONE_TEST_BUILD
    ${If} $WinOneFailurePoint == "interrupt-after-registration-removal"
      System::Call 'kernel32::TerminateProcess(p -1, i 33)'
    ${EndIf}
  !endif
  Delete "$INSTDIR\Uninstall.exe"
  IfErrors ${FailureLabel}
  !insertmacro WinOneCallRemoval Directories ${FailureLabel}
  Call ${ClearPendingFunction}
  IfErrors ${FailureLabel}
  RMDir "$INSTDIR"
!macroend
!endif
