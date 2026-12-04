!include "FileFunc.nsh"
!include "WinMessages.nsh"

; Put a new DeskPeer install in its own folder below the directory chosen
; on the directory page or with /D. Existing installs stay where they are,
; so upgrades and the app's updater keep their current layout.
; Collapse duplicated trailing \DeskPeer\DeskPeer segments (for example when
; NSIS's Browse dialog auto-appends \DeskPeer onto a folder already named
; DeskPeer) and sync the directory page edit control when collapsing.
!macro NormalizeDeskPeerInstallDir ID SYNC_UI
  Push $0
  Push $1
  Push $2
  Push $3
  StrCpy $3 "0"

trim_${ID}:
  StrCmp "$INSTDIR" "" done_${ID}
  StrCpy $0 "$INSTDIR" "" -1
  StrCmp $0 "\" trim_strip_${ID}
  StrCmp $0 " " trim_strip_${ID}
  Goto trim_done_${ID}
trim_strip_${ID}:
  StrCpy $INSTDIR "$INSTDIR" -1
  Goto trim_${ID}

trim_done_${ID}:
  StrCpy $0 "$INSTDIR" "" -1
  StrCmp $0 ":" append_${ID}

collapse_${ID}:
  IfFileExists "$INSTDIR\DeskPeer.exe" sync_${ID}
  ${GetFileName} "$INSTDIR" $0
  StrCmp $0 "DeskPeer" 0 append_${ID}
  ${GetParent} "$INSTDIR" $1
  StrCmp $1 "" sync_${ID}
  ${GetFileName} "$1" $2
  StrCmp $2 "DeskPeer" 0 sync_${ID}
  StrCpy $INSTDIR "$1"
  StrCpy $3 "1"
  Goto collapse_${ID}

append_${ID}:
  StrCpy $INSTDIR "$INSTDIR\DeskPeer"

sync_${ID}:
!if ${SYNC_UI} == 1
  StrCmp $3 "1" 0 done_${ID}
  FindWindow $0 "#32770" "" $HWNDPARENT
  StrCmp $0 0 done_${ID}
  GetDlgItem $1 $0 1019
  StrCmp $1 0 done_${ID}
  SendMessage $1 ${WM_SETTEXT} 0 "STR:$INSTDIR"
!endif

done_${ID}:
  Pop $3
  Pop $2
  Pop $1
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
  !insertmacro NormalizeDeskPeerInstallDir init 0
  !insertmacro StopDeskPeerProcesses
!macroend

Function .onVerifyInstDir
  !insertmacro NormalizeDeskPeerInstallDir verify 1
FunctionEnd

!macro customInstall
  CreateShortCut "$SMPROGRAMS\Uninstall DeskPeer.lnk" "$INSTDIR\Uninstall.exe"
  nsExec::ExecToStack 'netsh advfirewall firewall delete rule name="DeskPeer"'
  Pop $0
  Pop $0
  nsExec::ExecToStack 'netsh advfirewall firewall add rule name="DeskPeer" dir=in action=allow program="$INSTDIR\DeskPeer.exe" enable=yes profile=any'
  Pop $0
  Pop $0
  nsExec::ExecToStack 'netsh advfirewall firewall delete rule name="DeskPeer Agent"'
  Pop $0
  Pop $0
  nsExec::ExecToStack 'netsh advfirewall firewall add rule name="DeskPeer Agent" dir=in action=allow program="$INSTDIR\deskpeer-agent.exe" enable=yes profile=any'
  Pop $0
  Pop $0
  nsExec::ExecToStack 'sc.exe start DeskPeerService'
  Pop $0
  Pop $0
!macroend

!macro customUnInstall
  !insertmacro StopDeskPeerProcesses
  nsExec::ExecToStack 'netsh advfirewall firewall delete rule name="DeskPeer"'
  Pop $0
  Pop $0
  nsExec::ExecToStack 'netsh advfirewall firewall delete rule name="DeskPeer Agent"'
  Pop $0
  Pop $0
  nsExec::ExecToStack 'sc.exe delete DeskPeerService'
  Pop $0
  Pop $0
  Delete "$SMPROGRAMS\Uninstall DeskPeer.lnk"
!macroend
