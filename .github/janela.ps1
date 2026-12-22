# Abre o programa que vai ser publicado e confere a janela (WebView2), a bandeja e a saida.
$ErrorActionPreference = 'Stop'
$aviso = Join-Path $env:RUNNER_TEMP 'janela.json'
$env:LASTPICK_AUTOTESTE = $aviso
$env:LASTPICK_DIR = Join-Path $env:RUNNER_TEMP 'dados'
Add-Type @"
using System; using System.Runtime.InteropServices;
public class W {
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern IntPtr FindWindow(string c, string t);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int how);
}
"@
function Janela { [W]::FindWindow('webview', 'Last Pick') -ne [IntPtr]::Zero }
function Navegadores { @(Get-CimInstance Win32_Process -Filter "Name='msedgewebview2.exe'" | Where-Object { $_.CommandLine -like "*$env:LASTPICK_DIR*" }).Count }
function Espera($texto, $teste, $vezes = 60) { for ($i = 0; $i -lt $vezes; $i++) { if (& $teste) { Write-Host "ok: $texto"; return }; if ($p.HasExited -and -not $fim) { throw "O app fechou sozinho (codigo $($p.ExitCode)) em: $texto" }; Start-Sleep 1 }; throw "Falhou: $texto" }
function Pronta { if (-not (Test-Path $aviso)) { return $false }; try { $r = Get-Content $aviso -Raw | ConvertFrom-Json } catch { return $false }; $r.pronto -and $r.janela -like '*Edg/*' -and $r.app -eq $env:VERSAO }
function Memoria { $p.Refresh(); $t = $p.WorkingSet64; Get-CimInstance Win32_Process -Filter "Name='msedgewebview2.exe'" | Where-Object { $_.CommandLine -like "*$env:LASTPICK_DIR*" } | ForEach-Object { $t += $_.WorkingSetSize }; [math]::Round($t / 1MB) }
$fim = $false
$p = Start-Process ./LastPick.exe -PassThru
Espera 'a janela abre e carrega' { Pronta } 200
Get-Content $aviso -Raw
Write-Host "memoria com a janela aberta: $(Memoria) MB, $(Navegadores) processos do navegador"
# uma foto da janela, para conferir icone, titulo e cores
Start-Sleep 6; New-Item -ItemType Directory -Force prints | Out-Null
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$tela = [Windows.Forms.Screen]::PrimaryScreen.Bounds; $foto = New-Object Drawing.Bitmap $tela.Width, $tela.Height
try { [Drawing.Graphics]::FromImage($foto).CopyFromScreen(0, 0, 0, 0, $foto.Size); $foto.Save("$PWD/prints/janela.png") } catch { Write-Host "sem foto: $_" }
# minimizada, a pagina para de consultar o app; ao voltar, continua de onde estava
$h = [W]::FindWindow('webview', 'Last Pick')
[W]::ShowWindow($h, 6) | Out-Null; Start-Sleep 4; Remove-Item $aviso -ErrorAction SilentlyContinue; Start-Sleep 8
if (Test-Path $aviso) { throw 'Minimizada, a janela devia ficar parada' }
Write-Host "memoria minimizada: $(Memoria) MB"
[W]::ShowWindow($h, 9) | Out-Null
Espera 'minimizar para a pagina e restaurar traz de volta' { Pronta } 20
foreach ($vez in 1..3) {
  [W]::PostMessage([W]::FindWindow('webview', 'Last Pick'), 0x10, 0, 0) | Out-Null
  Espera "[$vez] fechar a janela" { -not (Janela) }
  if ($vez -gt 1) { Espera "[$vez] o navegador embutido fechou" { (Navegadores) -eq 0 } 30 }
  if ($vez -eq 2) { Start-Sleep 5; Write-Host "memoria na bandeja: $(Memoria) MB" }
  if ($p.HasExited) { throw 'Devia continuar na bandeja' }
  Remove-Item $aviso -ErrorAction SilentlyContinue
  $q = Start-Process ./LastPick.exe -PassThru  # abrir de novo pelo atalho
  if (-not $q.WaitForExit(15000)) { throw 'A segunda copia devia passar a vez para a primeira' }
  Espera "[$vez] a janela volta" { (Janela) -and (Pronta) }
}
$fim = $true
[W]::PostMessage([W]::FindWindow('LastPickBandeja', 'Last Pick'), 0x10, 0, 0) | Out-Null
if (-not $p.WaitForExit(20000)) { $p.Kill(); throw 'O app nao saiu pela bandeja' }
Write-Host 'ok: sair pela bandeja fecha tudo'

# ao ligar o PC: so a bandeja, sem janela
$fim = $false; Remove-Item $aviso -ErrorAction SilentlyContinue
$p = Start-Process ./LastPick.exe -ArgumentList '--bandeja' -PassThru
Espera 'comeca so na bandeja' { [W]::FindWindow('LastPickBandeja', 'Last Pick') -ne [IntPtr]::Zero }
Start-Sleep 5
if (Janela) { throw 'Nao devia abrir janela' }
Start-Process ./LastPick.exe -Wait
Espera 'abre quando a pessoa pede' { (Janela) -and (Pronta) }
$fim = $true
[W]::PostMessage([W]::FindWindow('LastPickBandeja', 'Last Pick'), 0x10, 0, 0) | Out-Null
if (-not $p.WaitForExit(20000)) { $p.Kill(); throw 'O app nao saiu pela bandeja' }
Remove-Item Env:LASTPICK_AUTOTESTE
