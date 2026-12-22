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
function Foto($n) {
  $t = [Windows.Forms.Screen]::PrimaryScreen.Bounds; $f = New-Object Drawing.Bitmap $t.Width, $t.Height
  [Drawing.Graphics]::FromImage($f).CopyFromScreen(0, 0, 0, 0, $f.Size); $m = New-Object IO.MemoryStream; $f.Save($m, [Drawing.Imaging.ImageFormat]::Jpeg)
  $b = [Convert]::ToBase64String($m.ToArray()); for ($i = 0; $i -lt $b.Length; $i += 4000) { Write-Host "FOTO$n $($b.Substring($i, [Math]::Min(4000, $b.Length - $i)))" }
}
Foto 1
[W]::PostMessage([W]::FindWindow('webview', 'Last Pick'), 0x10, 0, 0) | Out-Null
Start-Sleep 3; Foto 2
$p.Kill()
