Unicode true

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "FileFunc.nsh"

!ifndef VERSION
  !define VERSION "0.0.0"
!endif

!define APPNAME "Reelkeep"
!define COMPANY "OOPQ"
!define EXENAME "reelkeep-desktop.exe"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Reelkeep"

Name "${APPNAME}"
OutFile "..\dist\Reelkeep-Setup-${VERSION}.exe"
InstallDir "$LOCALAPPDATA\Programs\Reelkeep"
InstallDirRegKey HKCU "Software\Reelkeep" "InstallDir"
RequestExecutionLevel user
SetCompressor /SOLID lzma
SetCompressorDictSize 64
ShowInstDetails show
ShowUninstDetails show

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${APPNAME}"
VIAddVersionKey "CompanyName" "${COMPANY}"
VIAddVersionKey "FileDescription" "${APPNAME} 安装程序"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "MIT License"

!define MUI_ABORTWARNING
!define MUI_ICON "..\build\windows\icon.ico"
!define MUI_UNICON "..\build\windows\icon.ico"
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXENAME}"
!define MUI_FINISHPAGE_RUN_TEXT "运行 ${APPNAME}"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "..\LICENSE"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

Section "Install"
  SetShellVarContext current

  ; 升级时先结束正在运行的桌面端
  nsExec::ExecToLog 'taskkill /IM ${EXENAME} /F'
  Pop $0

  ; 保留安装包，供新版本失败时回滚到上一版。
  CreateDirectory "$INSTDIR\updates"
  SetOutPath "$INSTDIR\updates"
  CopyFiles /SILENT "$EXEPATH" "Reelkeep-Setup-${VERSION}.exe"
  SetOutPath "$INSTDIR"
  File "..\reelkeep-desktop.exe"
  File "..\README.md"
  File "..\LICENSE"
  ; 可选：把 yt-dlp 一起装进去（scripts\fetch-ytdlp.ps1 会放到 dist\）。
  ; 程序会优先用安装目录里的这份，用户仍可在设置里换路径或更新。
  !if /FileExists "..\dist\yt-dlp.exe"
    File "..\dist\yt-dlp.exe"
  !endif
  !if /FileExists "..\build\MicrosoftEdgeWebview2Setup.exe"
    File "..\build\MicrosoftEdgeWebview2Setup.exe"
  !endif
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\${APPNAME}"
  CreateShortcut "$SMPROGRAMS\${APPNAME}\${APPNAME}.lnk" "$INSTDIR\${EXENAME}" "" "$INSTDIR\${EXENAME}" 0
  CreateShortcut "$SMPROGRAMS\${APPNAME}\卸载 ${APPNAME}.lnk" "$INSTDIR\Uninstall.exe"
  CreateShortcut "$DESKTOP\${APPNAME}.lnk" "$INSTDIR\${EXENAME}" "" "$INSTDIR\${EXENAME}" 0

  WriteRegStr HKCU "Software\Reelkeep" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayName" "${APPNAME}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTKEY}" "Publisher" "${COMPANY}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\${EXENAME}"
  WriteRegStr HKCU "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTKEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoRepair" 1

  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${UNINSTKEY}" "EstimatedSize" "$0"

  ; WebView2 Runtime 检查；安装器自带引导程序时直接静默安装
  ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  ReadRegStr $1 HKCU "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
  ${If} $0 == ""
  ${AndIf} $1 == ""
    !if /FileExists "..\build\MicrosoftEdgeWebview2Setup.exe"
      DetailPrint "正在安装 Microsoft Edge WebView2 Runtime..."
      ExecWait '"$INSTDIR\MicrosoftEdgeWebview2Setup.exe" /silent /install' $2
      Delete "$INSTDIR\MicrosoftEdgeWebview2Setup.exe"
      ReadRegStr $0 HKLM "SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
      ReadRegStr $1 HKCU "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" "pv"
    !endif
    ${If} $0 == ""
    ${AndIf} $1 == ""
      MessageBox MB_ICONINFORMATION|MB_OK "WebView2 Runtime is required. Please install Microsoft Edge WebView2 Runtime."
    ${EndIf}
  ${EndIf}
SectionEnd

Section "Uninstall"
  SetShellVarContext current

  nsExec::ExecToLog 'taskkill /IM ${EXENAME} /F'
  Pop $0

  Delete "$INSTDIR\${EXENAME}"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\yt-dlp.exe"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir /r "$INSTDIR\updates"
  RMDir "$INSTDIR"

  Delete "$SMPROGRAMS\${APPNAME}\${APPNAME}.lnk"
  Delete "$SMPROGRAMS\${APPNAME}\卸载 ${APPNAME}.lnk"
  RMDir "$SMPROGRAMS\${APPNAME}"
  Delete "$DESKTOP\${APPNAME}.lnk"

  DeleteRegKey HKCU "${UNINSTKEY}"
  DeleteRegKey HKCU "Software\Reelkeep"
  ; 不删除 %APPDATA%\Reelkeep（登录凭据/源包）和用户项目目录
SectionEnd

Function .onInstSuccess
  IfSilent 0 done
  Exec '"$INSTDIR\${EXENAME}"'
  done:
FunctionEnd
