; Tauri NSIS installer hook
; Bundles and silently installs the Microsoft VC++ 2015-2022 Redistributable (x64)
; so the app does not fail to launch with "MSVCP140.dll not found".
; The vc_redist.x64.exe is packaged as a Tauri resource and extracted to
; $INSTDIR\resources\ BEFORE this post-install hook runs.

!macro NSIS_HOOK_POSTINSTALL
  ; Registry key set to 1 when any 14.x (2015-2022) x64 VC runtime is present.
  ; If missing, silently install the bundled redistributable.
  ReadRegDWORD $0 HKLM "SOFTWARE\Microsoft\VisualStudio\14.0\VC\Runtimes\X64" "Installed"
  ${If} $0 != 1
    DetailPrint "Visual C++ Redistributable not detected, installing..."
    IfFileExists "$INSTDIR\resources\vc_redist.x64.exe" 0 vc_redist_missing
    ExecWait '"$INSTDIR\resources\vc_redist.x64.exe" /install /quiet /norestart' $1
    ${If} $1 == 0
      DetailPrint "Visual C++ Redistributable installed successfully."
    ${ElseIf} $1 == 1638
      DetailPrint "A newer Visual C++ Redistributable is already installed; skipped."
    ${ElseIf} $1 == 3010
      DetailPrint "Visual C++ Redistributable installed (reboot recommended)."
    ${Else}
      DetailPrint "Visual C++ Redistributable exited with code $1 (may need manual install)."
    ${EndIf}
    ; Free ~24 MB disk space once the runtime is in place.
    Delete "$INSTDIR\resources\vc_redist.x64.exe"
    Goto vc_redist_done
    vc_redist_missing:
    DetailPrint "WARNING vc_redist.x64.exe was not found in $INSTDIR\resources\ ; skipping automatic install."
    vc_redist_done:
  ${Else}
    DetailPrint "Visual C++ Redistributable already installed; skipping."
  ${EndIf}
!macroend