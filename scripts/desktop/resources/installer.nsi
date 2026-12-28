Unicode true

!ifndef VERSION
  !define VERSION "0.0.0"
!endif
!ifndef VI_VERSION
  !define VI_VERSION "0.0.0.0"
!endif
!ifndef REVISION
  !define REVISION "unknown"
!endif
!ifndef DESKTOP_EXE_SRC
  !error "DESKTOP_EXE_SRC is required"
!endif
!ifndef CLI_EXE_SRC
  !error "CLI_EXE_SRC is required"
!endif
!ifndef ICON_FILE
  !error "ICON_FILE is required"
!endif
!ifndef LICENSE_FILE
  !error "LICENSE_FILE is required"
!endif
!ifndef NOTICE_FILE
  !error "NOTICE_FILE is required"
!endif
!ifndef OUT_FILE
  !error "OUT_FILE is required"
!endif

!define APP_NAME "Masih Awam Workspace"
!define APP_EXE "mawam-desktop.exe"
!define CLI_EXE "mawam.exe"
!define COMPANY "Masih Awam"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\MasihAwamWorkspace"

Name "${APP_NAME}"
OutFile "${OUT_FILE}"
InstallDir "$LOCALAPPDATA\Programs\Masih Awam Workspace"
InstallDirRegKey HKCU "${UNINSTALL_KEY}" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma

VIProductVersion "${VI_VERSION}"
VIFileVersion "${VI_VERSION}"
VIAddVersionKey "CompanyName" "Masih Awam"
VIAddVersionKey "FileDescription" "${APP_NAME} Setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "AGPL-3.0-only"
VIAddVersionKey "ProductName" "${APP_NAME}"
VIAddVersionKey "ProductVersion" "${VERSION}"

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"

!define MUI_ICON "${ICON_FILE}"
!define MUI_UNICON "${ICON_FILE}"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_NOAUTOCLOSE

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

Function CheckWebView2
  SetRegView 64
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  StrCmp $0 "" 0 found
  ReadRegStr $0 HKLM "SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  StrCmp $0 "" 0 found
  ReadRegStr $0 HKCU "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  StrCmp $0 "" 0 found
  MessageBox MB_YESNO|MB_ICONEXCLAMATION "Masih Awam Workspace requires the Microsoft Edge WebView2 Evergreen Runtime.$\n$\nOpen the official WebView2 download page now? After installing the runtime, run this setup again." IDNO no_download
  ExecShell "open" "https://developer.microsoft.com/microsoft-edge/webview2/"
no_download:
  Abort
found:
FunctionEnd

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_OK|MB_ICONSTOP "Masih Awam Workspace requires 64-bit Windows (AMD64)."
    Abort
  ${EndIf}
  Call CheckWebView2
FunctionEnd

Section "Masih Awam Workspace (required)" SEC_MAIN
  SectionIn RO
  SetOutPath "$INSTDIR"
  File /oname=${APP_EXE} "${DESKTOP_EXE_SRC}"
  File /oname=${CLI_EXE} "${CLI_EXE_SRC}"
  File /oname=LICENSE.txt "${LICENSE_FILE}"
  File /oname=NOTICE.txt "${NOTICE_FILE}"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  CreateDirectory "$SMPROGRAMS\Masih Awam Workspace"
  CreateShortcut "$SMPROGRAMS\Masih Awam Workspace\Masih Awam Workspace.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_EXE}" 0
  CreateShortcut "$SMPROGRAMS\Masih Awam Workspace\Masih Awam Workspace CLI.lnk" "$WINDIR\System32\cmd.exe" "/k $\"cd /d $INSTDIR && mawam.exe help$\"" "$INSTDIR\${CLI_EXE}" 0

  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "${APP_NAME}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "${COMPANY}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\${APP_EXE}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" "$\"$INSTDIR\uninstall.exe$\""
  WriteRegStr HKCU "${UNINSTALL_KEY}" "QuietUninstallString" "$\"$INSTDIR\uninstall.exe$\" /S"
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
  WriteRegStr HKCU "Software\Masih Awam\Workspace" "Version" "${VERSION}"
  WriteRegStr HKCU "Software\Masih Awam\Workspace" "Revision" "${REVISION}"
  WriteRegStr HKCU "Software\Masih Awam\Workspace" "InstallDir" "$INSTDIR"
SectionEnd

Section /o "Desktop shortcut" SEC_DESKTOP
  CreateShortcut "$DESKTOP\Masih Awam Workspace.lnk" "$INSTDIR\${APP_EXE}" "" "$INSTDIR\${APP_EXE}" 0
SectionEnd

Section "Uninstall"
  Delete "$SMPROGRAMS\Masih Awam Workspace\Masih Awam Workspace.lnk"
  Delete "$SMPROGRAMS\Masih Awam Workspace\Masih Awam Workspace CLI.lnk"
  RMDir "$SMPROGRAMS\Masih Awam Workspace"
  Delete "$DESKTOP\Masih Awam Workspace.lnk"
  Delete "$INSTDIR\${APP_EXE}"
  Delete "$INSTDIR\${CLI_EXE}"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\NOTICE.txt"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
  DeleteRegKey HKCU "Software\Masih Awam\Workspace"
  ; User projects, credentials, databases and runtime state are intentionally preserved.
SectionEnd
