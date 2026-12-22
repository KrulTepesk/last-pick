# Simula uma versao nova em um servidor local e confere a troca completa do programa.
$ErrorActionPreference = 'Stop'
$pasta = Join-Path $env:RUNNER_TEMP 'troca'; $serv = Join-Path $env:RUNNER_TEMP 'servidor'
New-Item -ItemType Directory -Force $pasta, $serv | Out-Null
$env:ULTIMOPICK_DIR = Join-Path $env:RUNNER_TEMP 'dados'
$base = '-H windowsgui -X main.updateBase=http://127.0.0.1:9922'
go build -trimpath -ldflags "$base -X main.appVersion=$env:VERSAO" -o "$pasta/UltimoPick.exe" .
go build -trimpath -ldflags "$base -X main.appVersion=99.0.0" -o "$serv/UltimoPick.exe" .
$sha = (Get-FileHash "$serv/UltimoPick.exe" -Algorithm SHA256).Hash
@{versao='99.0.0'; titulo='Teste'; itens=@(); windows=@{url='http://127.0.0.1:9922/UltimoPick.exe'; sha256=$sha}} | ConvertTo-Json -Depth 5 | Set-Content "$serv/versao.json" -Encoding utf8NoBOM
$http = Start-Process python -ArgumentList '-m','http.server','9922','--bind','127.0.0.1','--directory',$serv -PassThru
for ($i = 0; $i -lt 30; $i++) { try { Invoke-RestMethod 'http://127.0.0.1:9922/versao.json' -TimeoutSec 2 | Out-Null; break } catch { Start-Sleep 1 } }
function Estado {
  $u = (Get-Content (Join-Path $env:ULTIMOPICK_DIR 'url') -Raw).Trim() -split '/#'
  $script:H = @{'X-App' = $u[1]}; $script:B = $u[0]
  Invoke-RestMethod "$B/api/state" -Headers $H -TimeoutSec 5
}
function Espera($texto, $teste) {
  for ($i = 0; $i -lt 40; $i++) { Start-Sleep 1; try { if (& $teste) { Write-Host "ok: $texto"; return } } catch { $ultimo = $_ } }
  Write-Host "Ultimo erro: $ultimo"; try { (Estado).update | ConvertTo-Json -Depth 5 } catch {}
  throw "Falhou: $texto"
}
try {
  Start-Process "$pasta/UltimoPick.exe"
  Espera 'viu a versao nova' { (Estado).update.new.version -eq '99.0.0' }
  Invoke-RestMethod "$B/api/update/install" -Method Post -Headers $H -Body '{}' -TimeoutSec 60 | Out-Null
  Espera 'reabriu na versao nova' { (Estado).app -eq '99.0.0' }
  if ((Get-FileHash "$pasta/UltimoPick.exe").Hash -ne $sha) { throw 'O arquivo nao foi trocado' }
  Espera 'apagou a versao antiga' { -not (Test-Path "$pasta/UltimoPick.antigo.exe") }
} finally {
  Get-Process UltimoPick -ErrorAction SilentlyContinue | Stop-Process -Force
  $http | Stop-Process -Force
}
