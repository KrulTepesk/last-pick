# Instala de verdade em uma pasta com espaco no nome, abre, instala por cima e remove.
$ErrorActionPreference = 'Stop'
$inst = Join-Path (Get-Location) 'LastPick-Instalador.exe'
$pasta = 'C:\Jogos Teste\LastPick'; $exe = "$pasta\LastPick.exe"
$chave = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\LastPick'
$nome = 'Last Pick'
$menu = Join-Path ([Environment]::GetFolderPath('Programs')) "$nome.lnk"
$mesa = Join-Path ([Environment]::GetFolderPath('Desktop')) "$nome.lnk"
$dados = Join-Path $env:APPDATA 'LastPick'
$versao = (Get-Content changelog.json -Raw -Encoding utf8 | ConvertFrom-Json)[0].versao
function Confere($texto, $ok) { if (-not $ok) { throw "Falhou: $texto" }; Write-Host "ok: $texto" }
function Espera($texto, $teste) { for ($i = 0; $i -lt 60; $i++) { if (& $teste) { Write-Host "ok: $texto"; return }; Start-Sleep 1 }; throw "Falhou: $texto" }
function Roda($arq, $arg) { $p = Start-Process $arq -ArgumentList $arg -PassThru; if (-not $p.WaitForExit(90000)) { $p.Kill(); throw "$arq travou" }; $p.ExitCode }

Confere 'instalou' ((Roda $inst "/S /D=$pasta") -eq 0)
Confere 'gravou na pasta escolhida' ((Test-Path $exe) -and (Test-Path "$pasta\Desinstalar.exe"))
$r = Get-ItemProperty $chave
Confere 'aparece em Aplicativos' ($r.DisplayName -eq $nome -and $r.DisplayVersion -eq $versao -and $r.InstallLocation -eq $pasta)
$sh = New-Object -ComObject WScript.Shell
Confere 'atalhos apontam para o app' (($sh.CreateShortcut($menu).TargetPath -eq $exe) -and ($sh.CreateShortcut($mesa).TargetPath -eq $exe))

Set-ItemProperty $chave DisplayVersion '0.0.1'
$aviso = Join-Path $env:RUNNER_TEMP 'instalado.json'; $env:LASTPICK_AUTOTESTE = $aviso
$p = Start-Process $exe -PassThru
Espera 'o app instalado abre a janela' { (Test-Path $aviso) -and ((Get-Content $aviso -Raw) -match 'Edg/') }
Confere 'o app corrige a versao em Aplicativos' ((Get-ItemProperty $chave).DisplayVersion -eq $versao)
Remove-Item Env:LASTPICK_AUTOTESTE

Remove-Item $mesa
# fecha a janela: o app fica na bandeja, e o instalador precisa fechar mesmo assim
$p.CloseMainWindow() | Out-Null
Start-Sleep 4
Confere 'continua na bandeja ao fechar a janela' (-not $p.HasExited)
$run = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"; if (-not (Test-Path $run)) { New-Item $run -Force | Out-Null }
Set-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' LastPick "`"$exe`""
Confere 'instalou por cima com o app aberto' ((Roda $inst '/S') -eq 0)
Confere 'fechou o app antes' $p.WaitForExit(2000)
Confere 'usou a mesma pasta' ((Get-ItemProperty $chave).InstallLocation -eq $pasta)
Confere 'manteve as escolhas de atalho' ((Test-Path $menu) -and -not (Test-Path $mesa))

Confere 'abrir com o Windows usa a bandeja' ((Get-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run').LastPick -eq "`"$exe`" --bandeja")

Set-Content "$pasta\meu.txt" 'arquivo da pessoa'
Roda "$pasta\Desinstalar.exe" '/S' | Out-Null
Espera 'removeu o programa' { -not (Test-Path $exe) -and -not (Test-Path "$pasta\Desinstalar.exe") }
Espera 'tirou atalho e registro' { -not (Test-Path $menu) -and -not (Test-Path $chave) }
Confere 'manteve os dados e os arquivos da pessoa' ((Test-Path $dados) -and (Test-Path "$pasta\meu.txt"))
