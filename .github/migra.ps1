# A 0.6.0, em Go, grava ajustes e a chave cifrada; a versao nova precisa abrir os dois.
$ErrorActionPreference = 'Stop'
$go = Join-Path $env:RUNNER_TEMP 'go060'
git fetch -q --depth 1 origin tag v0.6.0
git worktree add -q $go v0.6.0
Push-Location $go
$env:CGO_ENABLED = '0'
go build -trimpath -ldflags '-H windowsgui -X main.updateBase=http://127.0.0.1:9' -o velho.exe .
if ($LASTEXITCODE) { throw 'nao compilou a 0.6.0' }
Pop-Location
$env:LASTPICK_VERSAO = $env:VERSAO; $env:LASTPICK_ATUALIZA = 'http://127.0.0.1:9'
cargo build --locked --release --target-dir "$env:RUNNER_TEMP/teste"
if ($LASTEXITCODE) { throw 'nao compilou' }
$env:LASTPICK_DIR = Join-Path $env:RUNNER_TEMP 'migra'
$velhoDados = Join-Path $env:RUNNER_TEMP 'dados'
if (Test-Path $velhoDados) { New-Item -ItemType Directory -Force $env:LASTPICK_DIR | Out-Null; Copy-Item "$velhoDados/ddragon", "$velhoDados/arte", "$velhoDados/img" $env:LASTPICK_DIR -Recurse -ErrorAction SilentlyContinue }
Copy-Item testes/elo.gob "$env:LASTPICK_DIR/elo-br1_EMERALD_DIAMOND.gob"
Add-Type @"
using System; using System.Runtime.InteropServices;
public class M {
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern IntPtr FindWindow(string c, string t);
  [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
}
"@
function Abre($exe) {
  Remove-Item "$env:LASTPICK_DIR/url" -ErrorAction SilentlyContinue
  $script:p = Start-Process $exe -PassThru
  for ($i = 0; $i -lt 60 -and -not (Test-Path "$env:LASTPICK_DIR/url"); $i++) { Start-Sleep 1 }
  $u = (Get-Content "$env:LASTPICK_DIR/url" -Raw).Trim() -split '/#'
  $script:B = $u[0]; $script:H = @{'X-App' = $u[1]}
  for ($i = 0; $i -lt 90; $i++) { $s = Invoke-RestMethod "$B/api/state" -Headers $H; if ($s.ready) { return $s }; Start-Sleep 1 }
  throw 'nao ficou pronto'
}
function Mede($nome, $exe) { # as duas versoes, na mesma maquina, com os mesmos dados
  $t = Get-Date; $null = Abre $exe
  $abre = ((Get-Date) - $t).TotalSeconds
  for ($i = 0; $i -lt 60 -and -not (Invoke-RestMethod "$B/api/state" -Headers $H).canRead; $i++) { Start-Sleep 1 }
  Start-Sleep 12; $p.Refresh()
  $nav = Get-CimInstance Win32_Process -Filter "Name='msedgewebview2.exe'" | Where-Object { $_.CommandLine -like "*$env:LASTPICK_DIR*" }
  $soma = 0; $nav | ForEach-Object { $soma += $_.PrivatePageCount }
  $cpu = $p.TotalProcessorTime.TotalSeconds; $propria = $p.PrivateMemorySize64
  $h = [M]::FindWindow('webview', 'Last Pick'); [M]::PostMessage($h, 0x10, 0, 0) | Out-Null; Start-Sleep 8; $p.Refresh()
  Write-Host ("tempo {0}: pronto em {1:N1} s, {2:N2} s de processador ao abrir, memoria propria {3:N0} MB, navegador {4:N0} MB, na bandeja {5:N0} MB" -f $nome, $abre, $cpu, ($propria / 1MB), ($soma / 1MB), ($p.PrivateMemorySize64 / 1MB))
  Fecha
}
function Fecha {
  for ($i = 0; $i -lt 20; $i++) { $h = [M]::FindWindow('LastPickBandeja', 'Last Pick'); if ($h -ne [IntPtr]::Zero) { break }; Start-Sleep 1 }
  [M]::PostMessage($h, 0x10, 0, 0) | Out-Null
  if (-not $p.WaitForExit(20000)) { $p.Kill(); throw 'nao fechou' }
}
$chave = 'RGAPI-11111111-1111-1111-1111-1111111abcde'
$a = Abre "$go/velho.exe"
Invoke-RestMethod "$B/api/config" -Method Post -Headers $H -Body (@{key=$chave; collect=$false; styles=@{T='champ:gangplank'; S='p'}; ui=@{tema='noite'}} | ConvertTo-Json) | Out-Null
$a = Invoke-RestMethod "$B/api/state" -Headers $H
Fecha
$b = Abre "$env:RUNNER_TEMP/teste/release/LastPick.exe"
Fecha
Write-Host "0.6.0: app $($a.app), chave $($a.hasKey) $($a.keyEnd), elo $($a.eloGames), tema $($a.ui.tema)"
Write-Host "nova:  app $($b.app), chave $($b.hasKey) $($b.keyEnd), elo $($b.eloGames), tema $($b.ui.tema)"
if ($a.app -ne '0.6.0' -or $b.app -ne $env:VERSAO) { throw 'versoes trocadas' }
foreach ($k in 'hasKey', 'keyEnd', 'eloGames', 'collect') { if ("$($a.$k)" -ne "$($b.$k)") { throw "Mudou: $k" } }
if (-not $b.hasKey -or $b.keyEnd -ne 'bcde' -or $b.eloGames -lt 1 -or $b.ui.tema -ne 'noite' -or $b.styles.S -ne 'p') { throw 'Perdeu dados' }
if (-not (Test-Path "$env:LASTPICK_DIR/elo-br1_EMERALD_DIAMOND.json.gz")) { throw 'Nao gravou a estatistica no formato novo' }
Mede '0.6.0' "$go/velho.exe"
Mede 'nova ' "$env:RUNNER_TEMP/teste/release/LastPick.exe"
Mede 'nova ' "$env:RUNNER_TEMP/teste/release/LastPick.exe"
Write-Host 'ok: a versao nova abre a chave, os ajustes e a estatistica da 0.6.0'
