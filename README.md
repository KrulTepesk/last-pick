# Last Pick

(antes, Último Pick)

Ajudante para League of Legends no Windows: sugestões de draft, runas e builds do seu elo, dados da partida e análise dos seus jogos.

[Baixar a versão mais nova](https://github.com/KrulTepesk/last-pick/releases/latest): `LastPick-Instalador.exe` para instalar, ou `LastPick.exe` para usar sem instalar.

## O que faz

- **Draft:** opções para a sua rota com taxa de vitória, número de partidas e confiança. Cole um print da seleção (Alt+PrtSc no LoL, Ctrl+V no app) e ele preenche os campeões, os banimentos e a sua rota.
- **Partida:** elo, maestria e jogos recentes de aliados e inimigos quando a partida começa.
- **Automático:** reconhece seu campeão, sua rota, aliados e inimigos na partida e, se você ligar, na seleção.
- **Runas e build:** runas, ordem de compra e o que muda contra cada time.
- **Meus jogos:** resumo ao fim de cada partida, uma meta por vez, sua evolução por semana, os erros que mais se repetem nas derrotas e onde você morre.
- **Segundo plano:** continua na bandeja juntando partidas do seu elo.
- **Aparência:** cinco temas.
- **Atualização:** o app avisa quando sai versão nova e atualiza com um clique.

## Como começar

1. Abra o `LastPick-Instalador.exe` e escolha a pasta e os atalhos. Ele não pede administrador. Como não tem assinatura digital, o Windows pode mostrar um aviso.
2. Em Ajustes, siga os passos para pegar **a sua própria chave** no [portal da Riot](https://developer.riotgames.com/) e informe seu Riot ID. A chave fica cifrada no seu computador.

## Regras da Riot

- Elo, partidas e estatísticas vêm só da API oficial, com a chave de cada pessoa. Os textos e ícones vêm do Data Dragon (ícones de rota e elo: CommunityDragon).
- Na partida, o app lê uma vez a [Live Client Data API](https://developer.riotgames.com/docs/lol), a API local do próprio jogo, só para saber campeões, times, rotas, feitiços e o Riot ID de quem o jogo mostra com nome. Placar, itens, ouro e tempos não são usados.
- Na seleção de campeões, se você ligar em Ajustes, ele lê `GET /lol-champ-select/v1/session` da API do cliente. Para descobrir a sua conta, lê também `/lol-summoner/v1/current-summoner` e `/riotclient/region-locale`. Se a Riot não achar a partida pela sua conta, lê `/lol-gameflow/v1/session` para perguntar pela mesma partida com os outros jogadores dela. Só aparece o que a Riot devolve, e quem ela esconde continua oculto. A Riot não dá suporte oficial a essa API e pede que o app registrado informe os endereços que usa. Nomes de outros jogadores são ignorados.
- Ele só lê: não escolhe, não bane, não aceita fila e não importa runas. Não lê memória nem processos, não captura a tela, não tem overlay e não acompanha nada do que acontece durante a partida. Quem joga com o nome oculto continua oculto.

Last Pick não é endossado pela Riot Games e não reflete as visões ou opiniões da Riot Games nem de ninguém oficialmente envolvido na produção ou gestão de suas propriedades. Riot Games e todas as propriedades associadas são marcas comerciais ou registradas da Riot Games, Inc.

## Compilar

Com [Rust](https://rustup.rs) instalado, no Windows:

    cargo build --release

O programa fica em `target/release/LastPick.exe`. Até a versão 0.6.0 o app era em Go; esse código está na etiqueta `v0.6.0`.

Testes: `cargo test`

| Arquivo | O que tem |
| --- | --- |
| `champs.txt` | posições, dano e características de cada campeão |
| `src/app.rs`, `src/riot.rs` | tarefas de fundo e a API da Riot |
| `src/agg.rs`, `src/model.rs`, `src/draft.rs` | estatística do elo, aprendizado dos pesos e sugestões |
| `src/buys.rs`, `src/report.rs`, `src/stats.rs` | builds, análise das partidas e confiança |
| `src/evolve.rs` | meta, resumo da partida e evolução |
| `src/vision.rs`, `src/live.rs`, `src/local.rs` | leitura do print, partida atual e reconhecimento automático |
| `src/server.rs`, `ui/` | servidor local e interface |
| `src/os_windows.rs` | janela, bandeja, avisos e registro |
| `src/gob.rs` | abre a estatística gravada até a 0.6.0 |
| `src/update.rs` | atualização pelo GitHub |
| `instalador/` | instalador do Windows |

Para publicar uma versão, veja o começo de `.github/workflows/publicar.yml`.

Fonte Archivo: SIL OFL 1.1. Tesseract.js: Apache 2.0.
