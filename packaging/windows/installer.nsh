!include "FileFunc.nsh"

; Put a new DeskPeer install in its own folder below the directory chosen
; on the directory page or with /D. Existing installs stay where they are,
; so upgrades and the app's updater keep their current layout.
!macro NormalizeDeskPeerInstallDir ID
  Push $0
  StrCpy $0 "$INSTDIR" "" -1
  StrCmp $0 "\" 0 +2
  StrCpy $INSTDIR "$INSTDIR" -1
  ${GetFileName} "$INSTDIR" $0
  StrCmp $0 "DeskPeer" done_${ID}
  IfFileExists "$INSTDIR\DeskPeer.exe" done_${ID}
  StrCpy $INSTDIR "$INSTDIR\DeskPeer"
done_${ID}:
  Pop $0
!macroend

!macro StopDeskPeerProcesses
  nsExec::ExecToStack 'sc.exe stop DeskPeerService'
  Pop $0
  Pop $0
  nsExec::ExecToStack 'taskkill /F /T /IM DeskPeer.exe'
  Pop $0
  Pop $0
  nsExec::ExecToStack 'taskkill /F /T /IM deskpeer-agent.exe'
  Pop $0
  Pop $0
  Sleep 500
!macroend

!macro customInit
  !insertmacro NormalizeDeskPeerInstallDir init
  !insertmacro StopDeskPeerProcesses
!macroend

Function .onVerifyInstDir
  !insertmacro NormalizeDeskPeerInstallDir verify
FunctionEnd

!macro customInstall
  CreateShortCut "$SMPROGRAMS\Uninstall DeskPeer.lnk" "$INSTDIR\Uninstall.exe"
!macroend

!macro customUnInstall
  !insertmacro StopDeskPeerProcesses
  nsExec::ExecToStack 'sc.exe delete DeskPeerService'
  Pop $0
  Pop $0
  Delete "$SMPROGRAMS\Uninstall DeskPeer.lnk"
!macroend
