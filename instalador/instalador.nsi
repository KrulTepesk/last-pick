; Instalador do Last Pick. Para gerar, na raiz do repositório:
;   makensis -DVERSAO=0.5.0 instalador/instalador.nsi
; Instala só para o usuário atual, sem pedir administrador. Assim o app consegue se
; atualizar sozinho depois.
; Sem janela: LastPick-Instalador.exe /S /D=C:\Minha pasta   (o /D vem por último, sem aspas)

Unicode true
!ifdef TESTE64 ; só para testar no Wine de 64 bits
  Target amd64-unicode
!endif
!ifndef VERSAO
  !error "Informe a versão: makensis -DVERSAO=0.5.0 instalador/instalador.nsi"
!endif
!ifndef EXE
  !define EXE "..\LastPick.exe"
!endif
!define NOME "Last Pick"
!define CHAVE "Software\Microsoft\Windows\CurrentVersion\Uninstall\LastPick"
!define INICIAR "Software\Microsoft\Windows\CurrentVersion\Run"

!include MUI2.nsh
!include LogicLib.nsh
!include FileFunc.nsh
!include WinVer.nsh
!include x64.nsh

Name "${NOME}"
OutFile "..\LastPick-Instalador.exe"
InstallDir "$LOCALAPPDATA\Programs\LastPick"
InstallDirRegKey HKCU "${CHAVE}" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma
ManifestDPIAware true
ManifestSupportedOS all
BrandingText "${NOME} ${VERSAO}"
ShowInstDetails nevershow
ShowUninstDetails nevershow

VIProductVersion "${VERSAO}.0"
VIAddVersionKey /LANG=1046 "ProductName" "${NOME}"
VIAddVersionKey /LANG=1046 "FileDescription" "Instalador do ${NOME}"
VIAddVersionKey /LANG=1046 "FileVersion" "${VERSAO}"
VIAddVersionKey /LANG=1046 "ProductVersion" "${VERSAO}"
VIAddVersionKey /LANG=1046 "CompanyName" "KrulTepesk"
VIAddVersionKey /LANG=1046 "LegalCopyright" "KrulTepesk"

!define MUI_ICON "icone.ico"
!define MUI_UNICON "icone.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "lateral.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "lateral.bmp"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP "topo.bmp"
!define MUI_HEADERIMAGE_UNBITMAP "topo.bmp"
!define MUI_BGCOLOR "0D1A21"
!define MUI_TEXTCOLOR "EEF3F0"
!define MUI_ABORTWARNING
!define MUI_ABORTWARNING_TEXT "Sair sem instalar o ${NOME}?"

!define MUI_WELCOMEPAGE_TITLE "Instalar o ${NOME} ${VERSAO}"
!define MUI_WELCOMEPAGE_TEXT "Você escolhe a pasta e os atalhos nas próximas telas.$\r$\n$\r$\nSe você já usava o app sem instalar, sua chave, suas partidas e suas notas continuam aqui.$\r$\n$\r$\nDepois disso, as versões novas chegam pelo próprio app."
!insertmacro MUI_PAGE_WELCOME

!define MUI_PAGE_HEADER_TEXT "Onde instalar"
!define MUI_PAGE_HEADER_SUBTEXT "Escolha a pasta do ${NOME}."
!define MUI_DIRECTORYPAGE_TEXT_TOP "Para usar outra pasta, clique em Procurar. Escolha uma que seja sua: em Arquivos de Programas o app não conseguiria se atualizar sozinho."
!define MUI_PAGE_CUSTOMFUNCTION_LEAVE PastaServe
!insertmacro MUI_PAGE_DIRECTORY

!define MUI_PAGE_HEADER_TEXT "Atalhos"
!define MUI_PAGE_HEADER_SUBTEXT "Marque o que você quer."
!define MUI_COMPONENTSPAGE_NODESC
!define MUI_COMPONENTSPAGE_TEXT_TOP "O app em si é sempre instalado. O resto é opcional."
!insertmacro MUI_PAGE_COMPONENTS

!insertmacro MUI_PAGE_INSTFILES

!define MUI_FINISHPAGE_TITLE "Tudo pronto"
!define MUI_FINISHPAGE_TEXT "O ${NOME} está instalado.$\r$\n$\r$\nPara remover depois, use Aplicativos nas configurações do Windows."
!define MUI_FINISHPAGE_RUN "$INSTDIR\LastPick.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Abrir o ${NOME} agora"
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "PortugueseBR"

; Fecha o app do jeito normal (para ele salvar) e espera. Deixa "0" em $R9 se não fechou.
!macro FECHAR un
Function ${un}Fechar
  StrCpy $R8 0
  ${Do}
    StrCpy $R9 1
    !insertmacro PEDE_FECHAR "LastPick" "${NOME}"
    !insertmacro PEDE_FECHAR "UltimoPick" "Último Pick" ; o nome antigo do app
    ${If} $R9 = 1
      Return
    ${EndIf}
    Sleep 500
    IntOp $R8 $R8 + 1
  ${LoopUntil} $R8 > 24
FunctionEnd
!macroend
!macro PEDE_FECHAR trava janela
  System::Call 'kernel32::OpenMutexW(i 0x100000, i 0, w "Local\${trava}") p .R7'
  ${If} $R7 P<> 0
    StrCpy $R9 0
    System::Call 'kernel32::CloseHandle(p R7)'
    FindWindow $R7 "webview" "${janela}"
    ${If} $R7 <> 0
      System::Call 'user32::PostMessageW(p R7, i 0x10, p 0, p 0)'
    ${EndIf}
    FindWindow $R7 "LastPickBandeja" "" ; com a janela fechada, o app fica na bandeja
    ${If} $R7 <> 0
      System::Call 'user32::PostMessageW(p R7, i 0x10, p 0, p 0)'
    ${EndIf}
  ${EndIf}
!macroend
!insertmacro FECHAR ""
!insertmacro FECHAR "un."

!macro FECHAR_APP un
  ${Do}
    Call ${un}Fechar
    ${If} $R9 = 1
      ${ExitDo}
    ${EndIf}
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "O ${NOME} está aberto e não fechou. Feche o app e clique em Repetir." /SD IDCANCEL IDRETRY +2
    Abort "O ${NOME} está aberto."
  ${Loop}
!macroend

; Só segue se der para gravar na pasta: o app troca o próprio arquivo ao se atualizar.
Function PastaServe
  StrCpy $R5 0
  ${IfNot} ${FileExists} "$INSTDIR\*.*"
    StrCpy $R5 1
  ${EndIf}
  ClearErrors
  CreateDirectory "$INSTDIR"
  FileOpen $R6 "$INSTDIR\teste-de-gravacao.tmp" w
  ${If} ${Errors}
    MessageBox MB_OK|MB_ICONEXCLAMATION "Não dá para gravar nesta pasta:$\r$\n$INSTDIR$\r$\n$\r$\nEscolha outra, por exemplo dentro de Documentos ou em outro disco."
    Abort
  ${EndIf}
  FileClose $R6
  Delete "$INSTDIR\teste-de-gravacao.tmp"
  ${If} $R5 = 1
    RMDir "$INSTDIR" ; ainda não instalou: não deixa pasta vazia se a pessoa desistir
  ${EndIf}
FunctionEnd

Section "${NOME}" APP
  SectionIn RO
  !insertmacro FECHAR_APP ""
  SetOutPath "$INSTDIR"
  ClearErrors
  File "/oname=LastPick.exe" "${EXE}"
  ${If} ${Errors}
    Abort "Não deu para gravar em $INSTDIR."
  ${EndIf}
  Delete "$INSTDIR\LastPick.antigo.exe"
  Delete "$INSTDIR\LastPick.novo.exe"
  WriteUninstaller "$INSTDIR\Desinstalar.exe"

  WriteRegStr HKCU "${CHAVE}" "DisplayName" "${NOME}"
  WriteRegStr HKCU "${CHAVE}" "DisplayVersion" "${VERSAO}"
  WriteRegStr HKCU "${CHAVE}" "DisplayIcon" "$INSTDIR\LastPick.exe"
  WriteRegStr HKCU "${CHAVE}" "Publisher" "KrulTepesk"
  WriteRegStr HKCU "${CHAVE}" "URLInfoAbout" "https://github.com/KrulTepesk/last-pick"
  WriteRegStr HKCU "${CHAVE}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${CHAVE}" "UninstallString" '"$INSTDIR\Desinstalar.exe"'
  WriteRegStr HKCU "${CHAVE}" "QuietUninstallString" '"$INSTDIR\Desinstalar.exe" /S'
  WriteRegDWORD HKCU "${CHAVE}" "NoModify" 1
  WriteRegDWORD HKCU "${CHAVE}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K /G=0" $0 $1 $2
  WriteRegDWORD HKCU "${CHAVE}" "EstimatedSize" $0
SectionEnd

Section "Atalho no menu Iniciar" MENU
  CreateShortcut "$SMPROGRAMS\${NOME}.lnk" "$INSTDIR\LastPick.exe"
SectionEnd

Section "Atalho na área de trabalho" MESA
  CreateShortcut "$DESKTOP\${NOME}.lnk" "$INSTDIR\LastPick.exe"
SectionEnd

Section /o "Abrir com o Windows, na bandeja" INICIO
  WriteRegStr HKCU "${INICIAR}" "LastPick" '"$INSTDIR\LastPick.exe" --bandeja'
SectionEnd

; O que ficou desmarcado sai, também quando se instala por cima.
Section "-limpar"
  ${IfNot} ${SectionIsSelected} ${MENU}
    Delete "$SMPROGRAMS\${NOME}.lnk"
  ${EndIf}
  ${IfNot} ${SectionIsSelected} ${MESA}
    Delete "$DESKTOP\${NOME}.lnk"
  ${EndIf}
  ${IfNot} ${SectionIsSelected} ${INICIO}
    DeleteRegValue HKCU "${INICIAR}" "LastPick"
  ${EndIf}
  ; a janela do app usa o WebView2, que já vem no Windows 11 e em quase todo Windows 10
  StrCpy $1 "Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}"
  SetRegView 32
  ReadRegStr $0 HKLM $1 "pv"
  ${If} $0 == ""
    ReadRegStr $0 HKCU $1 "pv"
  ${EndIf}
  SetRegView default
  ${If} $0 == ""
  ${OrIf} $0 == "0.0.0.0"
    MessageBox MB_YESNO|MB_ICONINFORMATION "Falta o WebView2, uma peça gratuita da Microsoft que desenha a janela do app. Sem ele, o app abre no navegador.$\r$\n$\r$\nBaixar do site da Microsoft?" /SD IDNO IDNO +2
    ExecShell "open" "https://go.microsoft.com/fwlink/p/?LinkId=2124703"
  ${EndIf}
SectionEnd

Function .onInit
  ${IfNot} ${RunningX64}
  ${OrIfNot} ${AtLeastWin10}
    MessageBox MB_OK|MB_ICONSTOP "O ${NOME} precisa do Windows 10 ou 11 de 64 bits." /SD IDOK
    Quit
  ${EndIf}
  ; instalando por cima: mantém as escolhas da outra vez
  ReadRegStr $0 HKCU "${CHAVE}" "InstallLocation"
  ${If} $0 != ""
    ${IfNot} ${FileExists} "$SMPROGRAMS\${NOME}.lnk"
      !insertmacro UnselectSection ${MENU}
    ${EndIf}
    ${IfNot} ${FileExists} "$DESKTOP\${NOME}.lnk"
      !insertmacro UnselectSection ${MESA}
    ${EndIf}
    ReadRegStr $0 HKCU "${INICIAR}" "LastPick"
    ${If} $0 != ""
      !insertmacro SelectSection ${INICIO}
    ${EndIf}
  ${EndIf}
FunctionEnd

Section "Uninstall"
  !insertmacro FECHAR_APP "un."
  ; só o que o instalador e o app criaram: a pasta pode ter outras coisas suas
  Delete "$INSTDIR\LastPick.exe"
  Delete "$INSTDIR\LastPick.antigo.exe"
  Delete "$INSTDIR\LastPick.novo.exe"
  Delete "$INSTDIR\Desinstalar.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${NOME}.lnk"
  Delete "$DESKTOP\${NOME}.lnk"
  DeleteRegValue HKCU "${INICIAR}" "LastPick"
  DeleteRegKey HKCU "${CHAVE}"
  ${If} ${FileExists} "$APPDATA\LastPick\*.*"
    MessageBox MB_YESNO|MB_ICONQUESTION|MB_DEFBUTTON2 "Apagar também seus dados?$\r$\n$\r$\nSão a chave da Riot, as partidas guardadas e as suas notas. Se você for instalar de novo, escolha Não." /SD IDNO IDNO +2
    RMDir /r "$APPDATA\LastPick"
  ${EndIf}
SectionEnd
