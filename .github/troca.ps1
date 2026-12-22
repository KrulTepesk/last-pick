# Simula uma versao nova em um servidor local e confere a troca completa do programa.
$ErrorActionPreference = 'Stop'
$pasta = Join-Path $env:RUNNER_TEMP 'troca'; $serv = Join-Path $env:RUNNER_TEMP 'servidor'
New-Item -ItemType Directory -Force $pasta, $serv | Out-Null
$env:LASTPICK_DIR = Join-Path $env:RUNNER_TEMP 'dados'
$env:LASTPICK_ATUALIZA = 'http://127.0.0.1:9922'
foreach ($x in @(@($env:VERSAO, $pasta), @('99.0.0', $serv))) {
  $env:LASTPICK_VERSAO = $x[0]
  cargo build --locked --release --target-dir "$env:RUNNER_TEMP/teste"
  if ($LASTEXITCODE) { throw 'nao compilou' }
  Copy-Item "$env:RUNNER_TEMP/teste/release/LastPick.exe" $x[1]
}
$sha = (Get-FileHash "$serv/LastPick.exe" -Algorithm SHA256).Hash
@{versao='99.0.0'; titulo='Teste'; itens=@(); windows=@{url='http://127.0.0.1:9922/LastPick.exe'; sha256=$sha}} | ConvertTo-Json -Depth 5 | Set-Content "$serv/versao.json" -Encoding utf8NoBOM
$http = Start-Process python -ArgumentList '-m','http.server','9922','--bind','127.0.0.1','--directory',$serv -PassThru
for ($i = 0; $i -lt 30; $i++) { try { Invoke-RestMethod 'http://127.0.0.1:9922/versao.json' -TimeoutSec 2 | Out-Null; break } catch { Start-Sleep 1 } }
function Estado {
  $u = (Get-Content (Join-Path $env:LASTPICK_DIR 'url') -Raw).Trim() -split '/#'
  $script:H = @{'X-App' = $u[1]}; $script:B = $u[0]
  Invoke-RestMethod "$B/api/state" -Headers $H -TimeoutSec 5
}
function Espera($texto, $teste) {
  for ($i = 0; $i -lt 40; $i++) { Start-Sleep 1; try { if (& $teste) { Write-Host "ok: $texto"; return } } catch { $ultimo = $_ } }
  Write-Host "Ultimo erro: $ultimo"; try { (Estado).update | ConvertTo-Json -Depth 5 } catch {}
  throw "Falhou: $texto"
}
try {
  Start-Process "$pasta/LastPick.exe"
  Espera 'viu a versao nova' { (Estado).update.new.version -eq '99.0.0' }
  Invoke-RestMethod "$B/api/update/install" -Method Post -Headers $H -Body '{}' -TimeoutSec 60 | Out-Null
  Espera 'reabriu na versao nova' { (Estado).app -eq '99.0.0' }
  if ((Get-FileHash "$pasta/LastPick.exe").Hash -ne $sha) { throw 'O arquivo nao foi trocado' }
  Espera 'apagou a versao antiga' { -not (Test-Path "$pasta/LastPick.antigo.exe") }
} finally {
  Get-Process LastPick -ErrorAction SilentlyContinue | Stop-Process -Force
  $http | Stop-Process -Force
}
