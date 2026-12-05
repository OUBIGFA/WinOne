; Mark our private NSIS workspace before extracting product helpers/payload.
; A later setup can reclaim it after a crash without touching other ns*.tmp
; directories or guessing ownership from a generic temporary-directory name.
!macro WinOneScratchFunctions Prefix
Function ${Prefix}WinOneRegisterScratch
  InitPluginsDir
  ClearErrors
  System::Call 'kernel32::GetCurrentProcessId() i.r0'
  FileOpen $1 "$PLUGINSDIR\.winone-installer-work.ini" w
  IfErrors scratchFailed
  FileWriteUTF16LE /BOM $1 "[WinOneInstaller]$\r$\nSchema=1$\r$\nInstallation=$INSTDIR$\r$\nProfile=${WINONE_PROFILE_DIR}$\r$\nPID=$0$\r$\n"
  IfErrors scratchWriteFailed
  FileClose $1
  IfErrors scratchFailed
  Return
scratchWriteFailed:
  FileClose $1
scratchFailed:
  SetErrorLevel 1
  Abort
FunctionEnd
!macroend
!insertmacro WinOneScratchFunctions ""
!insertmacro WinOneScratchFunctions "un."
