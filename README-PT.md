# VM RSync

Sincronização bidirecional de arquivos entre uma árvore de trabalho local e máquinas remotas, com rsync sobre SSH, comandos seguros de 3 vias `sync`/`status` e espelhos brutos `restore`/`backup`.

[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](https://www.gnu.org/licenses/gpl-3.0)
[![Go Version](https://img.shields.io/badge/Go-1.26%2B-blue.svg)](https://go.dev/)
[![Release](https://img.shields.io/github/release/carlosrabelo/vmrsync.svg)](https://github.com/carlosrabelo/vmrsync/releases)

## Destaques

- **`vmrsync sync <peer> [<folder>]` seguro de 3 vias**: baseline por máquina e por peer, então a ponte é só armazenamento e o sync direto entre máquinas também funciona
  - Conflitos abortam o plano inteiro (nada é aplicado); sem sobrescrita silenciosa
  - O primeiro sync nunca apaga; transferências usam `--files-from --checksum` e nunca `--delete`
  - Sobrescritas e exclusões vão para a lixeira (remota em `<remoteRoot>/.vmrsync-trash/`, local no estado)
  - `.git/` e `.vmrsync-trash/` são sempre excluídos do `sync`; use `.vmrsyncignore` para outros gerados/build
  - `--no-delete` desliga a propagação de exclusões; `--dry-run` mostra as ações planejadas
- **`vmrsync status`** / **`vmrsync status <peer> [<folder>]`**: baselines conhecidos, mudanças locais pendentes, resumo git por projeto (branch/dirty/ahead-behind) e o plano 3-vias do peer sem aplicar nada (reconciles são contados, não listados)
- Puxe ou envie para o host remoto com espelhos brutos `vmrsync restore` e `vmrsync backup` (não use em pontes compartilhadas)
- Inicialize `/vmrsync` no remoto com `vmrsync prepare` (usa `sudo` no remoto)
- Sincronize para `/vmrsync` no remoto por padrão, ou `--mirror` para usar o mesmo caminho do local
- Recusa alvos que se resolvem para esta máquina (localhost, loopback, hostname local, IPs locais), inclusive formas `host:porta`
- Visualize com `--dry-run`, limite o tempo com `--timeout-seconds`, ajuste SSH via `--ssh-port` / `--ssh-key`
- `--exclude`, `--exclude-from`, `.vmrsyncignore` automático (use para gerados/build), `--no-delete`, `--verbose`, `--quiet`
- `vmrsync check` verifica SSH e se os caminhos de sync existem antes de sincronizar
- Completion system-wide via `sudo vmrsync completion bash|zsh|fish`

## Pré-requisitos

- **Go 1.26+** — build a partir do código; [download](https://go.dev/dl/)
- **rsync** e **cliente OpenSSH** (`ssh`) na máquina onde você executa o `vmrsync`
- **Ferramenta SHA-256** (`sha256sum` ou `shasum`) nos peers com os quais você faz `sync` (usada para hashes remotos; o `sync` falha com mensagem clara se faltar)
- **Acesso SSH** ao host remoto (e `sudo` no remoto para `prepare`)
- **Root** — necessário para `completion` system-wide em `/usr/local`

## Instalação

### Build a partir do código

```bash
git clone https://github.com/carlosrabelo/vmrsync.git
cd vmrsync
make build
```

Instale em `~/.local/bin` (padrão), ou defina `PREFIX` para um prefixo customizado. Instalação system-wide é via `.deb`:

```bash
make install
make uninstall
make package
sudo dpkg -i dist/*.deb
```

Prefira o `.deb` (binário em `/usr/bin`) antes do completion para o `sudo vmrsync` estar no PATH (`secure_path` costuma omitir `~/.local/bin`):

```bash
make build
make package
sudo dpkg -i dist/*.deb
sudo vmrsync completion bash   # ou zsh / fish

# após instalação local do usuário:
sudo "$(command -v vmrsync)" completion bash
```

Veja o [Guia de Uso](docs/GUIDE-PT.md) para caminhos de limpeza do completion (system-wide e legado user-local).

### Com `go install`

```bash
go install github.com/carlosrabelo/vmrsync/vmrsync/cmd/vmrsync@latest
```

## Uso

Guias completos (também em [GitHub Pages](https://carlosrabelo.github.io/vmrsync/)): [User Guide](docs/GUIDE.md) · [Guia de Uso](docs/GUIDE-PT.md)

```bash
vmrsync prepare bridge               # cria /vmrsync no peer (staging, uma vez por peer)
vmrsync --dry-run sync bridge project1
vmrsync sync bridge project1         # sync seguro de 3 vias com a ponte (só armazenamento)
vmrsync status                       # baselines, mudanças locais pendentes, resumo git
vmrsync status bridge project1       # plano 3-vias + conflitos, sem mudanças
vmrsync --mirror sync outro-pc project1 # direto máquina-a-máquina (mesmo caminho local no peer)
vmrsync check bridge project1
vmrsync backup bridge project1       # espelho bruto de mão única (não use em ponte compartilhada)
vmrsync restore bridge project1
sudo vmrsync completion bash
```

Ordem fixa dos argumentos: `vmrsync [options] <command> <machine> [<folder>]`. As opções são opcionais e devem preceder o comando; opções depois do comando ou entre argumentos posicionais são rejeitadas. `status` sem máquina é a única invocação sem argumento posicional.

A raiz padrão é `$HOME/Sources` (`VMRSYNC_PATH`). No modo staging (padrão) o remoto usa `/vmrsync`; com `--mirror` o remoto usa o mesmo caminho.

## Configuração

| Variável / flag | Padrão | Descrição |
|-----------------|--------|-----------|
| `VMRSYNC_PATH` | `$HOME/Sources` | Raiz de sync local (também remota com `--mirror`) |
| `XDG_STATE_HOME` | `~/.local/state` | Base dos baselines (`vmrsync/state/`) e lixeira local (`vmrsync/trash/`) |
| `--mirror` | off | Espelha o caminho local no remoto em vez de `/vmrsync` |
| `--timeout-seconds` | `7200` | Limite rígido do rsync (`0` desativa) |
| `.vmrsyncignore` | — | Padrões de exclusão carregados automaticamente |
| `.vmrsync-trash` | reservado | Raiz oculta de lixeira no peer; sempre excluída e rejeitada como nome de pasta |

## Estrutura do Projeto

```
vmrsync/cmd/vmrsync/   # Ponto de entrada da CLI
vmrsync/internal/      # cli, config, hostcheck, rsyncrun, inventory, syncstate, syncplan, remote, syncrun, status, completion, …
bin/                   # Binários compilados (git-ignored)
.make/                 # Scripts de build e install
docs/                  # Guias de uso + GitHub Pages
```

## Desenvolvimento

```bash
make build           # Compila o binário em bin/vmrsync
make test            # Executa todos os testes
make quality         # Formata, vet e lint
make install         # Instala o binário em ~/.local/bin
make uninstall       # Remove de ~/.local/bin
make package         # Gera .deb em dist/ (binário em /usr/bin)
make deb             # Alias de package
```

## Contribuição

1. Faça um fork do repositório
2. Crie uma branch de feature: `git checkout -b feat/description`
3. Commit com Conventional Commits: `git commit -m "feat: add X"`
4. Envie e abra um pull request

Mantenha a documentação bilíngue (inglês e português).

## Licença

Este projeto é licenciado sob a GNU General Public License v3.0 — veja [LICENSE](LICENSE) para detalhes.
