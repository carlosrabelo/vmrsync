# VM RSync

Sincronização bidirecional de arquivos entre uma árvore de trabalho local e máquinas remotas, com rsync sobre SSH, comandos seguros de 3 vias `sync`/`status` e espelhos brutos `restore`/`backup`.

[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](https://www.gnu.org/licenses/gpl-3.0)
[![Go Version](https://img.shields.io/badge/Go-1.26%2B-blue.svg)](https://go.dev/)
[![Release](https://img.shields.io/github/release/carlosrabelo/vmrsync.svg)](https://github.com/carlosrabelo/vmrsync/releases)

## Destaques

- `vmrsync sync <peer> [<folder>]` seguro de 3 vias com baseline por máquina e por peer, suportando tanto pontes de armazenamento quanto sync direto entre máquinas
- Aborta o plano inteiro em conflitos sem nenhuma alteração, nunca apaga no primeiro sync e move sobrescritas/exclusões para `.vmrsync-trash/` local ou remoto
- Exclui `.git/` e `.vmrsync-trash/` automaticamente do `sync`, além de suportar `.vmrsyncignore`, `--exclude`, `--exclude-from` e `--no-delete`
- Inspeciona baselines conhecidos, mudanças locais pendentes, resumo git por projeto e planos 3-vias do peer sem modificar arquivos via `vmrsync status`
- Puxa ou envia para o host remoto com espelhos brutos `vmrsync restore` e `vmrsync backup` (não use em pontes compartilhadas)
- Inicializa a raiz de staging `/vmrsync/<basename da raiz local>` em hosts remotos com `vmrsync prepare` (usa `sudo` no remoto)
- Alterne entre raízes locais com `--root <n|nome|pasta>` (`0` → `~/Sources`, `1` → `~/Sources1`, `2` → `~/Sources2`); presets opcionais em `~/.config/vmrsync/roots.json`
- Staging mapeia `~/Sources` → `/vmrsync/Sources`, `~/Sources1` → `/vmrsync/Sources1`, etc.; use `--mirror` para espelhar o caminho local
- Recusa alvos que se resolvem para a máquina local (localhost, loopback, hostname local, IPs locais), incluindo formas `host:porta`
- Pré-visualiza com `--dry-run`, limita o tempo com `--timeout-seconds`, ajusta SSH com `--ssh-port` / `--ssh-key` e verifica conectividade com `vmrsync check`
- Instala shell completion system-wide via `sudo vmrsync completion bash|zsh|fish`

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
make build-linux
```

Instale em `~/.local/bin` (padrão), defina `PREFIX` para um prefixo customizado ou instale em `/usr/local/bin` com `make install-system` (`sudo` só se necessário). Também é possível gerar um `.deb` em `dist/` para instalação manual via `dpkg`:

```bash
make install
make uninstall
make install-system     # Instala o binário em /usr/local/bin (sudo só se necessário)
make uninstall-system   # Remove de /usr/local/bin (sudo só se necessário)
make package            # Gera .deb em dist/ — instale manualmente: sudo dpkg -i dist/*.deb
```

Instale system-wide (`/usr/local/bin` via `make install-system`, ou `/usr/bin` via instalação manual do `.deb`) antes do completion para o `sudo vmrsync` estar no PATH (`secure_path` costuma omitir `~/.local/bin`):

```bash
make build-linux
make install-system            # ou: make package && sudo dpkg -i dist/*.deb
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
vmrsync prepare bridge               # cria /vmrsync/Sources no peer (staging, uma vez por raiz)
vmrsync --root 1 prepare bridge          # cria /vmrsync/Sources1
vmrsync --dry-run sync bridge project1
vmrsync --root 1 --dry-run sync bridge project1   # local ~/Sources1 -> /vmrsync/Sources1
vmrsync sync bridge project1         # sync seguro de 3 vias com a ponte (só armazenamento)
vmrsync status                       # baselines, mudanças locais pendentes, resumo git
vmrsync --root 2 status bridge project1  # plano 3-vias + conflitos para ~/Sources2, sem mudanças
vmrsync --mirror sync outro-pc project1 # direto máquina-a-máquina (mesmo caminho local no peer)
vmrsync check bridge project1
vmrsync backup bridge project1       # espelho bruto de mão única (não use em ponte compartilhada)
vmrsync restore bridge project1
sudo vmrsync completion bash
```

Ordem fixa dos argumentos: `vmrsync [options] <command> <machine> [<folder>]`. As opções são opcionais e devem preceder o comando; opções depois do comando ou entre argumentos posicionais são rejeitadas. `status` sem máquina é a única invocação sem argumento posicional.

A raiz padrão é `$HOME/Sources` (`VMRSYNC_PATH`). No modo staging (padrão) o remoto usa `/vmrsync/<basename da raiz local>` (ex.: `/vmrsync/Sources`, `/vmrsync/Sources1`); com `--mirror` o remoto usa o mesmo caminho. Seletores de raiz (`--root <n|nome|pasta>`, `-r`) sobrescrevem a raiz local por invocação.

## Configuração

| Variável / flag | Padrão | Descrição |
|-----------------|--------|-----------|
| `VMRSYNC_PATH` | `$HOME/Sources` | Raiz de sync local (também remota com `--mirror`) |
| `--root <n\|nome\|pasta>`, `-r` | — | Seleciona a raiz local; `0` → `~/Sources`, `1` → `~/Sources1`, `2` → `~/Sources2` |
| `XDG_STATE_HOME` | `~/.local/state` | Base dos baselines (`vmrsync/state/`) e lixeira local (`vmrsync/trash/`) |
| `XDG_CONFIG_HOME/vmrsync/roots.json` | ausente | Presets nomeados opcionais (`local`, `remote` opcional) |
| `--mirror` | off | Espelha o caminho local no remoto em vez de `/vmrsync/<basename>` |
| `--timeout-seconds` | `7200` | Limite rígido do rsync (`0` desativa) |
| `.vmrsyncignore` | — | Padrões de exclusão carregados automaticamente |
| `.vmrsync-trash` | reservado | Raiz oculta de lixeira no peer; sempre excluída e rejeitada como nome de pasta |

## Estrutura do Projeto

```
vmrsync/cmd/vmrsync/   # Ponto de entrada da CLI
vmrsync/internal/      # cli, config, roots, hostcheck, rsyncrun, inventory, syncstate, syncplan, remote, syncrun, status, completion, …
target/                  # Saída de build: target/debug/, target/release/ (git-ignored)
.make/                 # Scripts de build e install
docs/                  # Guias de uso + GitHub Pages
```

## Desenvolvimento

```bash
make build             # Build de debug em target/debug/vmrsync
make build-linux       # Build de release em target/release/vmrsync
make test              # Executa todos os testes
make quality           # Formata, vet e testa
make install           # Instala o binário em ~/.local/bin
make uninstall         # Remove de ~/.local/bin
make install-system    # Instala o binário em /usr/local/bin
make uninstall-system  # Remove de /usr/local/bin
make package           # Gera .deb em dist/ (binário em /usr/bin)
```

## Contribuição

1. Faça um fork do repositório
2. Crie uma branch de feature: `git checkout -b feat/description`
3. Commit com Conventional Commits: `git commit -m "feat: add X"`
4. Envie e abra um pull request

Mantenha a documentação bilíngue (inglês e português).

## Licença

Este projeto é licenciado sob a GNU General Public License v3.0 — veja [LICENSE](LICENSE) para detalhes.
