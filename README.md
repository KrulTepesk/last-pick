# Último Pick

Ajudante para League of Legends no Windows: sugestões de draft, runas e builds do seu elo, dados da partida e análise dos seus jogos.

[Baixar a versão mais nova](https://github.com/KrulTepesk/ultimo-pick/releases/latest)

## O que faz

- **Draft:** opções para a sua rota com taxa de vitória, número de partidas e confiança. Cole um print da seleção (Alt+PrtSc no LoL, Ctrl+V no app) e ele preenche os campeões, os banimentos e a sua rota.
- **Partida:** elo, maestria e jogos recentes de aliados e inimigos quando a partida começa.
- **Runas e build:** runas, ordem de compra e o que muda contra cada time.
- **Meus jogos:** os erros que mais se repetem nas suas derrotas e onde você morre.
- **Atualização:** o app avisa quando sai versão nova e atualiza com um clique.

## Como começar

1. Abra o `UltimoPick.exe`. Ele não tem assinatura digital, então o Windows pode mostrar um aviso.
2. Em Ajustes, siga os passos para pegar **a sua própria chave** no [portal da Riot](https://developer.riotgames.com/) e informe seu Riot ID. A chave fica cifrada no seu computador.

## Regras da Riot

O app usa só a API oficial, com a chave de cada pessoa, e o Data Dragon (ícones de rota e elo: CommunityDragon). Não usa a API do cliente, não lê memória nem processos, não captura a tela, não tem overlay e não acompanha nada do que acontece durante a partida. Quem joga com o nome oculto continua oculto.

Último Pick não é endossado pela Riot Games e não reflete as visões ou opiniões da Riot Games nem de ninguém oficialmente envolvido na produção ou gestão de suas propriedades. Riot Games e todas as propriedades associadas são marcas comerciais ou registradas da Riot Games, Inc.

## Compilar

Com Go instalado:

    go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64
    go build -trimpath -ldflags "-H windowsgui" -o UltimoPick.exe .

Testes: `go test ./...`

| Arquivo | O que tem |
| --- | --- |
| `champs.txt` | posições, dano e características de cada campeão |
| `draft.go`, `model.go` | sugestões e o aprendizado dos pesos |
| `buys.go`, `report.go`, `stats.go` | builds, análise das partidas e confiança |
| `vision.go`, `live.go` | leitura do print e partida atual |
| `update.go` | atualização pelo GitHub |

Para publicar uma versão, veja o começo de `.github/workflows/publicar.yml`.

Fonte Archivo: SIL OFL 1.1. Tesseract.js: Apache 2.0.
