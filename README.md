<div align="center">

# ✿ Sakura

**Agente de programação que vive no seu terminal.**

![Go 1.27](https://img.shields.io/badge/Go-1.27-e8a0b8?style=flat-square&logo=go&logoColor=white)
![Windows, macOS e Linux](https://img.shields.io/badge/Windows%20%7C%20macOS%20%7C%20Linux-c46b8a?style=flat-square)
![5 idiomas](https://img.shields.io/badge/idiomas-pt%20%C2%B7%20en%20%C2%B7%20ja%20%C2%B7%20ko%20%C2%B7%20zh-8a6450?style=flat-square)
[![Licença MIT](https://img.shields.io/badge/licen%C3%A7a-MIT-7fae92?style=flat-square)](LICENSE)

<img src="docs/assets/inicio.gif" alt="Tela inicial do Sakura: uma cerejeira em pixel art soltando pétalas ao vento, com o campo de mensagem embaixo" width="720">

[Instalação](#instalação) ·
[Primeiros passos](#primeiros-passos) ·
[Comandos](#no-dia-a-dia) ·
[Modo TikTok](#modo-tiktok) ·
[Segurança](#segurança) ·
[Documentação](docs/README.md)

</div>

O Sakura é uma ajuda para programar direto no terminal. Você pede o que precisa,
ele lê o projeto, propõe mudanças, edita arquivos e roda comandos. Você escolhe
o modelo e acompanha o que está acontecendo.

Dá para começar com uma pergunta simples:

```text
Me explica como este projeto funciona.
```

Ou pedir uma tarefa concreta:

```text
Encontre o motivo do teste que falhou e corrija o problema.
```

## Instalação

### Pacote pronto

Os pacotes para Linux, macOS e Windows ficam nas
[Releases](https://github.com/danjour/sakura/releases/latest). Como o repositório é privado,
baixe com o [GitHub CLI](https://cli.github.com) conectado a uma conta com acesso
(`gh auth login`). Num servidor Linux:

```bash
gh release download -R danjour/sakura -p '*linux-x64.tar.gz' -O /tmp/sakura.tar.gz --clobber
sudo mkdir -p /opt/sakura
sudo tar -xzf /tmp/sakura.tar.gz -C /opt/sakura
sudo ln -sf /opt/sakura/sakura /usr/local/bin/sakura
sudo apt install -y git bubblewrap   # o bubblewrap isola os comandos do agente
sakura doctor
```

Em servidor ARM, troque `linux-x64` por `linux-arm64`. Para atualizar, rode os quatro primeiros
comandos de novo. Mantenha os arquivos do pacote juntos: o `sakura-linux-sandbox`, ao lado
do `sakura`, faz parte do isolamento. O pacote precisa de um Linux com glibc, como Ubuntu,
Debian ou Fedora; no Alpine ele não roda.

No Windows, baixe com `-p '*windows-x64.zip'`, extraia numa pasta e coloque essa pasta no `PATH`.

### Pelo código

Com o Go instalado (a versão certa é baixada sozinha), na raiz do repositório:

```bash
make build                    # gera ./sakura (ou sakura.exe)
go install ./cmd/sakura       # ou instala direto na pasta de binários do Go
```

No Linux, instale também o ajudante do isolamento: `go install ./cmd/sakura-linux-sandbox`.

## Primeiros passos

1. Abra o terminal na pasta do seu projeto e rode `sakura`.
2. Digite `/connect` e escolha um provedor (com a sua conta ou com chave de API); depois, `/model` escolhe o modelo.
3. Escreva seu pedido e pressione Enter.

O sakura segue o idioma do computador: português, inglês, japonês, coreano ou chinês
simplificado. Para escolher outro, use "Idioma" no `/config` ou defina `SAKURA_LANG`
(por exemplo, `SAKURA_LANG=pt`). Se os dois estiverem definidos, vale o do `/config`.

Se algo não funcionar, `sakura doctor` ajuda a conferir a configuração e a conexão.

## Conectar provedores

O sakura não tem conta nem servidor próprio: você conecta os provedores que já usa, vários ao mesmo tempo.
Todos aparecem juntos no `/model`, e você troca de modelo e de provedor quando quiser.
No TUI, use `/connect`; no terminal, `sakura providers connect <catálogo>` (os ids estão em
`sakura providers catalog`). O provedor conectado passa a ficar ativo.

<details>
<summary><b>Com chave de API ou OAuth próprio</b></summary>

- Chave de API: `sakura providers connect openai` (ou `anthropic`, `google`, `openrouter`,
  `xai`, `groq`, `deepseek`, `mistral`) pede a chave sem mostrá-la; em scripts use
  `--api-key-stdin`. A chave é validada no provedor e guardada só no cofre de
  credenciais, nunca no `config.json`: se o cofre não estiver disponível (ou estiver em
  texto puro, `SAKURA_CRED_STORAGE=file`), nada é salvo. Para outro endpoint compatível com
  OpenAI: `sakura providers connect custom --base-url <url> --name <perfil> [--model <modelo>]`
  (https, ou http só para localhost e redes privadas).
- Para automação, não passe a chave como argumento (`--api-key`): ela ficaria no
  histórico do shell e na lista de processos. Use `--api-key-stdin`.
- Login OAuth em endpoint próprio:
  `sakura login --oauth <perfil> --base-url <url> [--model <modelo>] [--no-browser]` (PKCE,
  callback em 127.0.0.1). O cliente vem de `SAKURA_OAUTH_<PERFIL>_CLIENT_ID`,
  `_AUTHORIZE_URL` e `_TOKEN_URL` (ou `_ISSUER_URL`), só no login. O token é conferido
  em `<url>/models`, guardado criptografado por padrão e vale só para essa URL: se o perfil passar
  a apontar para outro endereço (por exemplo por um `.sakura/config.json` de projeto), o sakura
  recusa usá-lo e pede novo login. Renova sozinho quando vence, sem variáveis de ambiente.
  `sakura auth logout <perfil>` remove o login, `sakura providers remove <perfil>` também, e
  `sakura providers rename <antigo> <novo>` leva o login para o nome novo.
</details>

<details>
<summary><b>Com a sua conta: Claude, Codex, Grok, Antigravity e Devin</b></summary>

- Entrar com a conta (assinatura): o sakura não faz o login por você nem se apresenta como o
  app de outra empresa. Ele conversa com o **cliente oficial que você instalou**, que
  faz o login e as chamadas por conta própria, pelo protocolo ACP (Agent Client
  Protocol). O caminho mais simples é o `/connect`: ele mostra Codex, Claude, Grok,
  Antigravity e Devin com o estado de cada um. Se faltar o cliente, o sakura mostra o
  comando oficial de instalação e só o roda com a sua confirmação; depois, abre o login
  do próprio cliente. Pelo terminal, instale o cliente, entre na sua conta e rode
  `sakura providers connect <id>`:

  | Cliente | Instalar | Entrar na conta | Id |
  | --- | --- | --- | --- |
  | Claude | `npm i -g @agentclientprotocol/claude-agent-acp` | `claude-agent-acp --cli auth login` | `claude-agent` |
  | Codex | `npm i -g @agentclientprotocol/codex-acp` | pelo `/connect`, que abre o navegador | `codex-agent` |
  | Grok | Grok CLI | `grok login` | `grok-agent` |
  | Antigravity | Antigravity CLI | `agy login` | `antigravity-agent` |
  | Devin | Devin CLI | `devin auth login` | `devin-agent` |

  O comando do cliente é fixo no catálogo e vem do seu `PATH`; um `.sakura/config.json` de
  projeto não pode definir esse tipo de provedor. O sakura não guarda nenhuma credencial
  desse login, só confere que o cliente abre e está com sessão aberta. Com o cliente
  conectado, o `/model` lista os modelos que ele oferece e o `/effort`, os níveis de
  raciocínio dele.

  O cliente roda as próprias ferramentas na pasta do projeto, fora do isolamento do sakura.
  O que ele faz sem pedir, como ler e buscar arquivos, o sakura não controla. O que ele pede
  para aprovar segue o seu modo de permissão: no modo aprovação, o pedido aparece para
  você; no modo plano, é recusado; no modo inseguro, é aceito sem perguntar. A exceção é
  a ferramenta de subagentes, que o sakura oferece a ele: fora do modo aprovação, o uso é
  aceito sem perguntar, e o subagente segue o mesmo modo de permissão (no modo plano,
  ele só lê). Cada empresa define as regras de uso da própria assinatura; confira as do
  seu plano.
</details>

<details>
<summary><b>Várias contas e gerenciamento</b></summary>

- Várias contas por cliente oficial (`claude-agent`, `codex-agent` e `antigravity-agent`):
  `sakura providers accounts add claude-agent Trabalho` cria uma conta nomeada e entra nela com
  o cliente oficial apontado para a pasta dela (`--no-login` só cria a pasta);
  `sakura providers accounts list` mostra a conta `sistema` (login padrão) e as contas salvas,
  com estado e e-mail quando conhecido; `sakura providers accounts use claude-agent trabalho`
  faz o perfil passar a usar essa conta (`use ... sistema` volta ao padrão);
  `sakura providers accounts login claude-agent trabalho` entra de novo na conta,
  `sakura providers accounts rename claude-agent trabalho Pessoal` muda só o nome
  exibido da conta, e
  `sakura providers accounts remove claude-agent trabalho --yes` apaga a pasta da conta
  (sem `--yes`, mostra o que seria removido). A preferência de usuário
  `accountAutoSwitch` (no seu `config.json`, nunca no config de projeto; escolha em
  `/config` → “Troca automática de conta”: desligada, ao chegar em 98% ou ao chegar em
  100%) faz o sakura trocar sozinho para a próxima conta conectada do mesmo cliente quando
  a cota da conta em uso chega ao limite escolhido, sem sair da sessão. No macOS, o login do Claude também deixa
  uma entrada no Keychain, que a remoção não apaga. Contas múltiplas ainda não são
  suportadas para o Devin.
- `sakura providers list` (ou só `sakura providers`) mostra cada perfil com o estado: conectado,
  expirado, desconectado ou erro de vínculo. `sakura providers disconnect <perfil>` apaga as
  credenciais guardadas; o
  perfil continua salvo e pode ser conectado de novo (num cliente oficial remove o perfil
  e não mexe no login do cliente). No TUI, `/providers` mostra o
  mesmo painel.

</details>

## No dia a dia

| Comando | Para quê |
| --- | --- |
| `/model` | Escolher outro modelo. |
| `/connect` | Conectar um provedor, com a sua conta ou com chave de API. |
| `/conta` | Trocar a conta do cliente oficial (Claude, Codex, Antigravity) sem sair da sessão. |
| `/mega-brain` | Ativar o modo experimental que roda a suíte do projeto após cada edição; o resultado é evidência extra e a conferência final continua. Use `/mega-brain off` para desativar. |
| `/effort` | Ajustar o nível de raciocínio do modelo. |
| `/roles` | Escolher um modelo para cada papel, como subagentes, planejamento e resumo. |
| `/usage` | Ver tokens, cache, contexto e custo da sessão e os limites dos provedores conectados. |
| `/memory` | Guardar anotações que o agente recebe em toda conversa nova. |
| `/plan` | Planejar uma mudança antes de executá-la. |
| `/resume` | Continuar uma conversa salva. |
| `/new` | Começar outra conversa, mantendo a anterior salva. |
| `/fork` | Continuar em uma cópia da conversa, sem mexer na original. |
| `/voice` | Ditar por voz, com o reconhecimento feito no seu computador. |
| `/imagem` e `/video` | Gerar imagens e vídeos. Antes de gastar, o sakura mostra o preço e pede sua aprovação. |
| `/permissions` | Conferir as permissões da sessão. |
| `/tiktok` | Ver vídeos enquanto o agente trabalha. [Como usar](#modo-tiktok). |
| `/update` | Conferir se há versão nova do sakura e atualizar. [Detalhes](docs/UPDATES.md). |
| `/config` | Ajustar idioma, permissões, voz e outras preferências. |
| `/help` | Ver os outros comandos. |

Também dá para anexar imagens, vídeos e documentos com `/image <arquivo>`, arrastando
o arquivo para o terminal ou colando com `Ctrl+V`. PDF, DOCX e XLSX têm o texto
extraído e entram como `[Doc #N]` na próxima mensagem. Vídeos e GIFs animados entram
como quadros e precisam do ffmpeg: `sakura ffmpeg` mostra se ele está instalado, e
`sakura ffmpeg baixar` baixa uma versão se faltar.

Enquanto o agente trabalha, você já pode enviar a próxima mensagem: ela entra na fila
e é lida logo depois da ação atual. `Ctrl+Enter` ou `/agora` manda na hora. `Ctrl+R`
busca pedidos que você já fez nesta pasta. Quando o agente termina, o sakura sugere a
próxima mensagem em texto apagado, e `Tab` ou `→` aceita a sugestão.

Para voltar a uma conversa depois de fechar o terminal, anote o id mostrado
na saída (`Para continuar: sakura --continue <id>`):

```bash
sakura --continue            # sessão mais recente desta pasta
sakura --continue <id>       # aquela sessão (-c é o atalho)
sakura --resume              # escolhe numa lista (igual a /resume sem id)
sakura --resume <id>         # aquela sessão
```

O retorno volta exatamente aonde estava: a conversa, o modelo e o esforço
são restaurados e o turno seguinte continua do histórico real, sem resumo.

Para retomar em outro modelo, junte `-m` (`sakura -m <modelo> --continue <id>`):
o modelo pedido vence o gravado na sessão, e o sakura avisa da troca ao abrir.

Nos painéis de modelo e de nível, Enter aplica a escolha só nesta sessão, `Ctrl+D`
salva como padrão e Esc fecha. Use Shift+Tab para alternar o modo de permissão e
Shift+↑/Shift+↓ para subir e descer um nível de raciocínio na sessão, sem perder o
que você está digitando.

No modo aprovação, o sakura também abre páginas no navegador (`/browser-use`) e opera
janelas de outros programas (`/computer-use`), sempre com o seu aval. Os dois vêm
ligados; para desligar, use o `/config`. Para trabalhar sem mexer na pasta atual,
`sakura --worktree [nome]` (ou `-w`) abre o sakura em uma worktree git separada.

Também dá para fazer um pedido sem abrir a interface:

```bash
sakura exec "Explique os testes deste projeto"
```

Para scripts, `sakura exec` aceita limites de tempo e de gasto (`--timeout`,
`--max-budget-brl`) e entrega a resposta em JSON no formato que você definir
(`--json-schema`). Veja `sakura exec --help`.

`sakura models` lista os modelos disponíveis. `sakura --help` mostra os comandos do
terminal, incluindo as opções para usar o Sakura em scripts.

## Modo TikTok

Enquanto o agente trabalha, os vídeos tocam em cima do campo de mensagem. Quando ele
pergunta algo ou termina, tudo pausa e some; quando volta a trabalhar, o vídeo continua
de onde parou.

<div align="center">
<img src="docs/assets/tiktok.gif" alt="Modo TikTok do Sakura: um vídeo vertical e, ao lado, um gameplay de Subway Surfers, enquanto o agente trabalha" width="620">
</div>

### Como usar

1. Rode `/tiktok login` e entre na sua conta na janela que abrir. É um perfil de navegador
   separado, só para isso, e o login fica salvo nele. O sakura não vê nem guarda a sua senha.
2. Feche a janela e rode `/tiktok`. O seu feed "Para você" começa a tocar quando o agente
   estiver trabalhando.
3. Rode `/tiktok subway` para ter Subway Surfers ao lado. Na primeira vez, ele baixa o
   gameplay; depois, aparece sozinho junto com o `/tiktok`.

Prefere não entrar na conta? Coloque seus vídeos na pasta que o `/tiktok local` mostra, ou
passe um arquivo ou link.

| Comando | O que faz |
| --- | --- |
| `/tiktok` | Liga ou desliga. |
| `/tiktok login` | Abre a janela para entrar na conta. |
| `/tiktok local` | Toca os vídeos da sua pasta. |
| `/tiktok <arquivo, pasta ou link>` | Toca esse vídeo. |
| `/tiktok subway` | Mostra ou esconde o Subway Surfers. |
| `/tiktok subway <arquivo, pasta ou link>` | Troca o vídeo do lado. |

Com o campo de mensagem vazio: `espaço` pausa, `n` e `p` trocam de vídeo e `esc` sai.

### Do que precisa

| Para | Precisa de | Como instalar |
| --- | --- | --- |
| Feed da sua conta | Chrome, Chromium, Edge ou Brave | Site do navegador |
| Subway Surfers e vídeos da pasta | ffmpeg | `sakura ffmpeg baixar` |
| Baixar por link, incluindo o primeiro Subway | [yt-dlp](https://github.com/yt-dlp/yt-dlp) | `uv tool install yt-dlp` |

Os vídeos tocam sem som. A imagem fica nítida no Windows Terminal, kitty, WezTerm e
Ghostty; nos outros terminais, ela é desenhada com blocos coloridos. Se a janela for
estreita demais para dois vídeos, fica só o principal. Mais detalhes no
[guia do modo TikTok](docs/TIKTOK.md).

## Subagentes em outros provedores

O modelo principal pode delegar uma tarefa a um subagente rodando em outro
provedor ou modelo configurado no sakura. É só pedir, por exemplo: "use um
subagente da conta Codex para revisar isto" ou "use subagentes do sakura no
modelo `glm-5.2`".

<details>
<summary><b>Como funciona e como isolar os subagentes</b></summary>

Por baixo, a ferramenta `Task` aceita o parâmetro opcional `model` no formato
`<provedor>/<modelo>` (ex.: `codex-agent/gpt-6.3-astra`, `sakura/glm-5.2`,
`claude-agent/haiku`). Sem `model`, vale o modelo do manifesto do especialista,
depois o papel `task` da configuração, depois o modelo da sessão principal.
Fora do sakura, o mesmo subagente fica disponível para clientes oficiais pelo
servidor MCP `sakura serve --mcp --subagents`, que expõe só as ferramentas
`subagent` e `subagent_wait`. O `--permission-mode` desse servidor define o poder do subagente:
`plan` e `spec-draft` são só leitura; `ask`, `auto` e `member-auto` rodam como
no modo automático — o subagente edita arquivos na pasta e roda comandos sob
as regras do sandbox, e a aprovação acontece quando o cliente aprova a
chamada da ferramenta `subagent`; `unsafe` roda em bypass, com o mesmo poder
do pai.

Recomendação: deixe o sandbox ligado (`sandbox.enabled` na configuração)
quando usar subagentes. Com ele ligado e o backend disponível (confira com
`sakura doctor`), escrita e comandos do subagente ficam presos à pasta de
trabalho; sem backend, os comandos rodam sem o isolamento nativo. Com o sandbox desligado, um aprovador
automático libera escrita dentro da pasta e comandos comuns, e nega
`sudo`/`su`/`doas`, shell aninhado (`bash -c`, `eval`), escrita ou cópia
para fora da pasta, rede e comandos destrutivos; mas um programa qualquer
(por exemplo `python3 -c ...`) ainda pode alcançar arquivos fora da
pasta, porque nada isola o processo.

O recibo de cada chamada mostra o modelo, a velocidade em `tok/s`, quando há medição
real, e o custo. Clientes oficiais não mostram custo por chamada. Os totais de tokens
ficam no `/usage`. Os detalhes estão no
[guia de telemetria da interface](docs/TUI_TELEMETRY.md).

</details>

## Segurança

O Sakura pode alterar arquivos e executar comandos. Revise os pedidos de permissão
e confira as mudanças antes de incorporá-las ao seu projeto.

- No modo aprovação, que é o padrão, o sakura edita arquivos da pasta do projeto sem
  perguntar, menos em `.git`, `.sakura` e `.agents`. Com o isolamento do sistema ativo,
  ele também roda comandos sem perguntar, porque o sistema só deixa que eles gravem
  nessa pasta e em pastas temporárias e bloqueia a rede. Ele pergunta antes de acessar
  a rede, de mexer fora da pasta e de rodar comandos destrutivos. Sem o isolamento,
  pergunta antes de cada comando.
- Cada sistema isola os comandos do agente: Seatbelt no macOS, bwrap no Linux
  e o ambiente isolado do Windows. `sakura doctor` confere se o isolamento está ativo.
- Use `/permissions` para entender o que a sessão pode fazer.
- Para permitir escrita em outra pasta, use `--add-dir <pasta>` ou `/add-dir <pasta>`.
- `--yolo` é um atalho para `--dangerously-skip-permissions` na TUI e no `sakura exec`.
  O modo inseguro dispensa aprovações e pode desativar proteções do ambiente.
  O nome antigo, `--skip-permissions-unsafe`, continua funcionando.
- Não inclua chaves de API em mensagens, capturas de tela ou arquivos do projeto.

As conversas ficam salvas localmente. O conteúdo necessário para responder ao
pedido é enviado ao modelo que você escolheu.

## Quer ir além?

- [Mudar o tema](docs/THEMES.md)
- [Adicionar skills, ferramentas e integrações](docs/EXTENDING.md)
- [Usar o Sakura no seu código (SDK TypeScript e Python)](sdk/README.md)
- [Toda a documentação](docs/README.md)

Distribuído sob a [licença MIT](LICENSE).
