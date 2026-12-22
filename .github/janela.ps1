# Abre o programa que vai ser publicado e espera a janela (WebView2) avisar que carregou.
$ErrorActionPreference = 'Stop'
New-Item -ItemType Directory -Force prints | Out-Null
$aviso = Join-Path $env:RUNNER_TEMP 'janela.json'
$env:ULTIMOPICK_AUTOTESTE = $aviso
$env:ULTIMOPICK_DIR = Join-Path $env:RUNNER_TEMP 'dados'
$p = Start-Process ./UltimoPick.exe -PassThru
$ok = $false
for ($i = 0; $i -lt 100 -and -not $ok; $i++) {
  Start-Sleep 2
  if ($p.HasExited) { throw "O app fechou sozinho (codigo $($p.ExitCode))" }
  if (Test-Path $aviso) {
    try { $r = Get-Content $aviso -Raw | ConvertFrom-Json } catch { continue }
    $ok = $r.pronto -and $r.janela -like '*Edg/*' -and $r.app -eq $env:VERSAO
  }
}
Start-Sleep 3
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$t = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
$b = New-Object System.Drawing.Bitmap $t.Width, $t.Height
[System.Drawing.Graphics]::FromImage($b).CopyFromScreen(0, 0, 0, 0, $b.Size)
$b.Save((Join-Path (Get-Location) 'prints/janela.png'))
if (Test-Path $aviso) { Get-Content $aviso -Raw }
$p.CloseMainWindow() | Out-Null
if (-not $p.WaitForExit(15000)) { $p.Kill(); throw 'O app nao fechou pelo X' }
Remove-Item Env:ULTIMOPICK_AUTOTESTE
if (-not $ok) { throw 'A janela nao carregou' }
