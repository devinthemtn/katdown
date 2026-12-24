Unicode true

####
## Please note: Template replacements don't work in this file. They are provided with default defines like
## mentioned underneath.
## If the keyword is not defined, "wails_tools.nsh" will populate them.
## If they are defined here, "wails_tools.nsh" will not touch them. This allows you to use this project.nsi manually
## from outside of Wails for debugging and development of the installer.
## 
## For development first make a wails nsis build to populate the "wails_tools.nsh":
## > wails build --target windows/amd64 --nsis
## Then you can call makensis on this file with specifying the path to your binary:
## For a AMD64 only installer:
## > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\app.exe
## For a ARM64 only installer:
## > makensis -DARG_WAILS_ARM64_BINARY=..\..\bin\app.exe
## For a installer with both architectures:
## > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\app-amd64.exe -DARG_WAILS_ARM64_BINARY=..\..\bin\app-arm64.exe
####
## The following information is taken from the wails_tools.nsh file, but they can be overwritten here.
####
## !define INFO_PROJECTNAME    "my-project" # Default "katdown"
## !define INFO_COMPANYNAME    "My Company" # Default "My Company"
## !define INFO_PRODUCTNAME    "My Product Name" # Default "My Product"
## !define INFO_PRODUCTVERSION "1.0.0"     # Default "0.1.0"
## !define INFO_COPYRIGHT      "(c) Now, My Company" # Default "© 2026, My Company"
###
## !define PRODUCT_EXECUTABLE  "Application.exe"      # Default "${INFO_PROJECTNAME}.exe"
## !define UNINST_KEY_NAME     "UninstKeyInRegistry"  # Default "${INFO_COMPANYNAME}${INFO_PRODUCTNAME}"
####
## !define REQUEST_EXECUTION_LEVEL "admin"            # Default "admin"  see also https://nsis.sourceforge.io/Docs/Chapter4.html
## !define WAILS_INSTALL_SCOPE     "user"             # Default "machine" - set to "user" for per-user install ($LOCALAPPDATA) without UAC prompt
####
## katdown installs per user (no admin prompt) into %LOCALAPPDATA%\Programs\katdown,
## the same place `wails3 task install-windows` uses. `ifndef` because the
## windows:package task passes these with -D when INSTALL_SCOPE=user.
!ifndef REQUEST_EXECUTION_LEVEL
    !define REQUEST_EXECUTION_LEVEL "user"
!endif
!ifndef WAILS_INSTALL_SCOPE
    !define WAILS_INSTALL_SCOPE "user"
!endif
!define UNINST_KEY_NAME "katdown"
####
## Include the wails tools
####
!include "wails_tools.nsh"

# Registers katdown as an "Open with" handler for .md files, like build/windows/install.ps1.
# Windows won't let an installer make itself the default; pick katdown once via Open with -> Always.
!define KATDOWN_OPEN "$\"$INSTDIR\${PRODUCT_EXECUTABLE}$\" $\"%1$\""
!define KATDOWN_APP "Software\Classes\Applications\${PRODUCT_EXECUTABLE}"

!macro katdown.registerMarkdown
    WriteRegStr HKCU "Software\Classes\katdown.md" "" "Markdown document"
    WriteRegStr HKCU "Software\Classes\katdown.md\DefaultIcon" "" "$\"$INSTDIR\${PRODUCT_EXECUTABLE}$\",0"
    WriteRegStr HKCU "Software\Classes\katdown.md\shell\open\command" "" "${KATDOWN_OPEN}"
    WriteRegStr HKCU "Software\Classes\.md\OpenWithProgids" "katdown.md" ""
    WriteRegStr HKCU "Software\Classes\.markdown\OpenWithProgids" "katdown.md" ""

    WriteRegStr HKCU "${KATDOWN_APP}" "FriendlyAppName" "katdown"
    WriteRegStr HKCU "${KATDOWN_APP}\shell\open\command" "" "${KATDOWN_OPEN}"
    WriteRegStr HKCU "${KATDOWN_APP}\SupportedTypes" ".md" ""
    WriteRegStr HKCU "${KATDOWN_APP}\SupportedTypes" ".markdown" ""

    # Tell Explorer the associations changed so the Open with list refreshes.
    System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
!macroend

!macro katdown.unregisterMarkdown
    DeleteRegKey HKCU "Software\Classes\katdown.md"
    DeleteRegValue HKCU "Software\Classes\.md\OpenWithProgids" "katdown.md"
    DeleteRegValue HKCU "Software\Classes\.markdown\OpenWithProgids" "katdown.md"
    DeleteRegKey HKCU "${KATDOWN_APP}"
    System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'
!macroend

# Adds the install folder to, or removes it from, the user's PATH with ..\path.ps1
# (shared with `task install-windows`). PowerShell does the edit because NSIS strings
# are capped at 1024 characters, which would truncate a long PATH. The script is
# unpacked to the temporary plugins folder, so it isn't left in the install folder.
!macro katdown.path MODE
    InitPluginsDir
    File /oname=$PLUGINSDIR\path.ps1 "..\path.ps1"
    nsExec::ExecToLog '"powershell.exe" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "$PLUGINSDIR\path.ps1" -Dir "$INSTDIR" -Mode ${MODE}'
    Pop $0 # exit code: for check, 0 = already on PATH
!macroend

# The version information for this two must consist of 4 parts
VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"

VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME} Installer"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

# Enable HiDPI support. https://nsis.sourceforge.io/Reference/ManifestDPIAware
ManifestDPIAware true

!include "MUI.nsh"

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
# !define MUI_WELCOMEFINISHPAGE_BITMAP "resources\leftimage.bmp" #Include this to add a bitmap on the left side of the Welcome Page. Must be a size of 164x314
!define MUI_FINISHPAGE_NOAUTOCLOSE # Wait on the INSTFILES page so the user can take a look into the details of the installation steps
!define MUI_ABORTWARNING # This will warn the user if they exit from the installer.

!insertmacro MUI_PAGE_WELCOME # Welcome to the installer page.
# !insertmacro MUI_PAGE_LICENSE "resources\eula.txt" # Adds a EULA page to the installer
!insertmacro MUI_PAGE_DIRECTORY # In which folder install page.
!insertmacro MUI_PAGE_INSTFILES # Installing page.
!insertmacro MUI_PAGE_FINISH # Finished installation page.

!insertmacro MUI_UNPAGE_INSTFILES # Uninstalling page

!insertmacro MUI_LANGUAGE "English" # Set the Language of the installer

## The following two statements can be used to sign the installer and the uninstaller. The path to the binaries are provided in %1
#!uninstfinalize 'signtool --file "%1"'
#!finalize 'signtool --file "%1"'

Name "${INFO_PRODUCTNAME}"
OutFile "..\..\..\bin\${INFO_PROJECTNAME}-${ARCH}-installer.exe" # Name of the installer's file.
!if "${WAILS_INSTALL_SCOPE}" == "user"
    InstallDir "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
!else
    InstallDir "$PROGRAMFILES64\${INFO_COMPANYNAME}\${INFO_PRODUCTNAME}"
!endif
ShowInstDetails show # This will always show the installation details.

Function .onInit
   !insertmacro wails.checkArchitecture
FunctionEnd

Section
    !insertmacro wails.setShellContext

    !insertmacro wails.webview2runtime

    SetOutPath $INSTDIR
    
    !insertmacro wails.files

    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    CreateShortCut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"

    !insertmacro katdown.registerMarkdown
    !insertmacro wails.associateCustomProtocols

    # Ask only if katdown isn't on PATH yet (e.g. not on a reinstall).
    # Silent installs (/S) leave PATH alone.
    !insertmacro katdown.path "check"
    StrCmp $0 "0" katdown_skip_path
    MessageBox MB_YESNO|MB_ICONQUESTION "Add katdown to your PATH?$\r$\n$\r$\nThis lets you run katdown from a terminal, e.g. katdown notes.md. Terminals that are already open need restarting to see it." /SD IDNO IDNO katdown_skip_path
        !insertmacro katdown.path "add"
    katdown_skip_path:
    
    !insertmacro wails.writeUninstaller
SectionEnd

Section "uninstall" 
    !insertmacro wails.setShellContext

    RMDir /r "$AppData\${PRODUCT_EXECUTABLE}" # Remove the WebView2 DataPath

    # Only what was installed: $INSTDIR can be a folder that holds other files.
    Delete "$INSTDIR\${PRODUCT_EXECUTABLE}"
    # Old copies left by a self-update.
    Delete "$INSTDIR\${PRODUCT_EXECUTABLE}.old.*"
    Delete "$INSTDIR\${PRODUCT_EXECUTABLE}.bak"

    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"

    !insertmacro katdown.unregisterMarkdown
    !insertmacro katdown.path "remove" # no-op if it was never added
    !insertmacro wails.unassociateCustomProtocols

    !insertmacro wails.deleteUninstaller

    RMDir $INSTDIR # only if it is empty now
SectionEnd
