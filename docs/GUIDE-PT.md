---
layout: default
title: Guia de Uso
---

# VM RSync — Guia de Uso

Instalação, configuração, uso e solução de problemas do VM RSync.

## Sumário

- [Instalação](#instalação)
- [Configuração](#configuração)
- [Uso Básico](#uso-básico)
- [Uso Avançado](#uso-avançado)
- [Solução de Problemas](#solução-de-problemas)

## Instalação

### Pré-requisitos

Antes de instalar o VM RSync, certifique-se de ter:
- **Go** (versão 1.26 ou posterior)
- **rsync** (geralmente pré-instalado no Linux/macOS)
- **Cliente SSH** (geralmente pré-instalado no Linux/macOS)
- Para `sync`: uma **ferramenta SHA-256** (`sha256sum` ou `shasum`) no peer (usada para hashes de conteúdo remotos)

### Verificando Pré-requisitos

```bash
# Verificar versão do Go
go version

# Verificar disponibilidade do rsync
rsync --version

# Verificar disponibilidade do SSH
ssh -V
```

### Instalando VM RSync

1. **Clone o repositório**
```bash
git clone https://github.com/carlosrabelo/vmrsync.git
cd vmrsync
```

2. **Compile e instale**
```bash
make build-linux
make install         # → ~/.local/bin/vmrsync
make install-system  # → /usr/local/bin/vmrsync (sudo só se necessário)
make package         # → dist/*.deb (binário em /usr/bin; instale manualmente: sudo dpkg -i dist/*.deb)
```

3. **Instale o shell completion** (somente root, system-wide em `/usr/local`). Instale system-wide (`/usr/local/bin` ou `.deb`) para o `sudo vmrsync` estar no PATH (`secure_path` costuma omitir `~/.local/bin`):
```bash
make build-linux && make install-system   # ou: make package && sudo dpkg -i dist/*.deb
sudo vmrsync completion bash
sudo vmrsync completion zsh
sudo vmrsync completion fish

# após instalação local do usuário:
sudo "$(command -v vmrsync)" completion bash
```

4. **Verifique a instalação**
```bash
vmrsync version
```

### Instalação Manual

```bash
make build-linux
install -D target/release/vmrsync $HOME/.local/bin/vmrsync
# ou system-wide via .deb:
# make package && make install-system
sudo "$(command -v vmrsync)" completion bash
```

### Desinstalação

```bash
make uninstall         # → ~/.local/bin (sudo só se necessário)
make uninstall-system  # → /usr/local/bin (sudo só se necessário)
sudo apt remove vmrsync   # ou: sudo dpkg -r vmrsync
# Completion (se instalado):
sudo rm -f /usr/local/share/bash-completion/completions/vmrsync
sudo rm -f /usr/local/share/zsh/site-functions/_vmrsync
sudo rm -f /usr/local/share/fish/vendor_completions.d/vmrsync.fish
# Completion antigo do usuário (instalações antigas):
rm -f ~/.local/share/bash-completion/completions/vmrsync
```
## Configuração

### Variáveis de Ambiente

**VMRSYNC_PATH** - Diretório raiz de sincronização local (também usado no remoto por padrão)

```bash
# Definir raiz de sincronização personalizada
export VMRSYNC_PATH=$HOME/Projetos

# Adicionar ao perfil do shell
echo 'export VMRSYNC_PATH=$HOME/Projetos' >> ~/.bashrc
source ~/.bashrc
```

Padrão: `$HOME/Sources`

**XDG_STATE_HOME** - Diretório base dos baselines por máquina e da lixeira local

- Baselines: `$XDG_STATE_HOME/vmrsync/state/<chave>.json` (padrão `~/.local/state/vmrsync/state/`)
- Lixeira local: `$XDG_STATE_HOME/vmrsync/trash/<chave>/<timestamp>/`
- `VMRSYNC_PATH` aponta para a árvore sincronizada; mantenha `XDG_STATE_HOME` fora dela.

### Seleção de Raiz (`--root`)

Alterne raízes locais por invocação; opções vão antes do comando:

```bash
vmrsync --root 0 --dry-run sync outro-pc project1           # ~/Sources  -> ~/Sources
vmrsync --root 1 --dry-run sync outro-pc project1           # ~/Sources1 -> ~/Sources1
vmrsync --root 1 --staging --dry-run sync bridge project1   # ~/Sources1 -> /vmrsync/Sources1
vmrsync --root 2 --staging --dry-run sync bridge project1   # ~/Sources2 -> /vmrsync/Sources2
vmrsync --root Sources1 sync outro-pc project1              # $HOME/Sources1
vmrsync --root ~/Outro sync outro-pc project1               # caminho arbitrário
vmrsync -r 1 status                                         # forma curta
```

- Aliases numéricos: `--root 0` → `~/Sources`; `--root 1` → `~/Sources1`; `--root 2` → `~/Sources2`; `--root N` → `~/SourcesN`.
- `--root <n|nome|pasta>` resolve um número (`0`/`1`/`2`…), um caminho (`~/`, `/`, `.`), um diretório em `$HOME` ou um preset configurado.
- Presets opcionais em `$XDG_CONFIG_HOME/vmrsync/roots.json` (padrão `~/.config/vmrsync/roots.json`) definem nomes e remotos customizados para `--staging` e `prepare`:
  ```json
  {
    "work": {"local": "~/Sources1", "remote": "/vmrsync/custom"}
  }
  ```
  Depois `vmrsync --root work --staging sync bridge project1`; sem `remote`, staging usa `/vmrsync/<basename(local)>`. No modo direto (padrão), `remote` é ignorado e o peer usa o caminho absoluto local.
- O modo padrão usa o caminho absoluto local no peer; com `--staging`, a raiz de staging é `/vmrsync/<basename da raiz local>` (`~/Sources` → `/vmrsync/Sources`).
- Dados antigos em `/vmrsync/<pasta>` (layout legado) não são lidos nem tocados; o primeiro sync na nova raiz é seguro (sem exclusões). Para manter o mapa legado com `--staging`, use `"remote": "/vmrsync"` em um preset.

### Configuração SSH

#### Usando Chaves SSH (Recomendado)

```bash
# Gerar par de chaves SSH
ssh-keygen -t ed25519 -C "seu_email@example.com"

# Copiar chave pública para máquina remota
ssh-copy-id usuario@maquina-remota

# Testar conexão
ssh usuario@maquina-remota
```

#### Porta SSH Personalizada

```bash
# Especificar porta no comando
vmrsync --ssh-port 2222 restore vm21 project1

# Ou configurar em ~/.ssh/config
Host vm21
    Port 2222
    User seu-usuario
    IdentityFile ~/.ssh/id_rsa
```

#### Arquivo de Configuração SSH

Crie ou edite `~/.ssh/config`:

```
Host vm21
    HostName 192.168.1.100
    User ubuntu
    Port 2222
    IdentityFile ~/.ssh/id_rsa

Host vm22
    HostName 192.168.1.101
    User ubuntu
    Port 22
    IdentityFile ~/.ssh/id_rsa
```

Agora use aliases dos hosts:
```bash
vmrsync restore vm21 project1
vmrsync backup vm22 project2
```

### Preparando Máquinas Remotas

#### Modo Direto (Padrão)

Nenhuma configuração especial necessária. Apenas certifique-se que seu usuário remoto tem acesso de escrita aos diretórios que deseja sincronizar (correspondendo ao seu caminho absoluto local).

#### Modo Staging (`--staging`)

Configuração necessária para usar a raiz de staging derivada (`/vmrsync/Sources` para `~/Sources`, `/vmrsync/Sources1` para `~/Sources1`) em um servidor intermediário:

```bash
# Configurar servidor intermediário para a raiz padrão/selecionada (requer sudo no remoto)
vmrsync prepare <nome-da-maquina>
vmrsync --root 1 prepare <nome-da-maquina>

# Exemplos
vmrsync prepare bridge
vmrsync --root 1 prepare bridge

# Visualizar sem executar
vmrsync --dry-run prepare bridge
```

O comando prepare:
- Cria `/vmrsync/<basename da raiz local>` (ou o `remote` do preset) na máquina remota
- Define a propriedade para corresponder ao seu UID local
- Verifica se o diretório está pronto para sincronização

## Uso Básico

### Sintaxe do Comando

```
vmrsync [options] <command> <machine> [<folder>]
```

A ordem dos argumentos é fixa: opções opcionais primeiro, depois `command`, depois `machine`, depois `folder` opcional. Opções depois do comando ou entre argumentos posicionais são rejeitadas. `status` sem máquina é a única invocação sem argumento posicional.

### Comandos

| Comando      | Descrição                                     |
|--------------|-----------------------------------------------|
| `restore`    | Sincroniza DO remoto PARA o local (espelho bruto) |
| `backup`     | Sincroniza DO local PARA o remoto (espelho bruto) |
| `sync`       | Sync seguro de 3 vias com um peer (baseline, conflito aborta, lixeira) |
| `status`     | Resumo local (baselines/git); com máquina, o plano do peer |
| `check`      | Verifica SSH e se os caminhos de sync existem |
| `prepare`    | Cria e configura `/vmrsync/<basename>` no remoto |
| `completion` | Instala completion system-wide (somente root): bash, zsh ou fish |
| `version`    | Exibe a versão                                |
| `help`       | Exibe a ajuda (`-h`, `--help`)                |

### Opções

| Opção                   | Descrição                                                  |
|-------------------------|------------------------------------------------------------|
| `--root <n\|nome\|pasta>` | Seleciona a raiz local (`--root 0/1/2`, `--root Sources1`, `--root ~/Dir`); alias `-r` |
| `--dry-run`             | Exibe o comando rsync (restore/backup) ou o plano do sync (sync) sem executar |
| `--exclude <padrão>`    | Exclui arquivos com o padrão (repetível)                   |
| `--exclude-from <file>` | Lê padrões de exclusão de um arquivo                       |
| `--ssh-port <porta>`    | Porta SSH                                                  |
| `--ssh-key <caminho>`   | Caminho da chave privada SSH                               |
| `--verbose`             | Habilita saída detalhada do rsync                          |
| `--quiet`               | Suprime saída de progresso (erros ainda são exibidos)      |
| `--no-delete`           | Não deleta arquivos no destino / não propaga exclusões no `sync` |
| `--staging`             | Usa a raiz de staging (`/vmrsync/<basename>`) em um servidor intermediário em vez de espelhar o caminho local |
| `--timeout-seconds <n>` | Limite rígido de tempo do rsync em segundos (padrão `7200`; `0` desativa) |
| `-h`, `--help`, `help`  | Exibe a ajuda (exit 0)                                     |

### Exemplos

```bash
# Sincronizar toda a árvore de diretórios
vmrsync restore vm21
vmrsync backup vm21

# Sincronizar uma pasta específica
vmrsync restore vm21 project1
vmrsync backup vm21 project1

# Visualizar sem sincronizar
vmrsync --dry-run backup vm21 project1

# Excluir arquivos
vmrsync --exclude "*.log" --exclude "node_modules" backup vm21 project1

# Opções SSH personalizadas
vmrsync --ssh-port 2222 --ssh-key ~/.ssh/id_rsa restore vm21 project1

# Usar modo staging (/vmrsync/<basename> em servidor intermediário)
vmrsync --staging backup bridge project1

# Sync multi-máquina seguro: direto por padrão, ou com peer ponte usando --staging
vmrsync --dry-run sync outro-pc project1
vmrsync sync outro-pc project1
vmrsync --staging --dry-run sync bridge project1
vmrsync --root 1 --staging --dry-run sync bridge project1
vmrsync --staging sync bridge project1
vmrsync status
vmrsync --staging status bridge project1
```

### Estrutura de Caminhos

**Modo direto (padrão):**
```
Local:  $VMRSYNC_PATH/[pasta]/   →   Remoto: $VMRSYNC_PATH/[pasta]/
```

**Modo staging (`--staging`):**
```
Local:  $VMRSYNC_PATH/[pasta]/   →   Remoto: /vmrsync/<basename de $VMRSYNC_PATH>/[pasta]/
```
Exemplos: `~/Sources` → `/vmrsync/Sources`; `--root 1` (`~/Sources1`) → `/vmrsync/Sources1`.

Se nenhuma pasta for especificada, toda a raiz é sincronizada.

#### .vmrsyncignore

Coloque um arquivo `.vmrsyncignore` na pasta sincronizada (mesmo formato do rsync, um padrão por linha). Os padrões são carregados automaticamente a cada sync, junto com `--exclude-from` e `--exclude`.

```bash
# $VMRSYNC_PATH/project1/.vmrsyncignore
node_modules/
*.log
.git/
```

#### Verificação prévia

Antes da primeira sincronização, verifique SSH e caminhos:

```bash
vmrsync check vm21 project1
```

### Primeira Sincronização

Sempre teste com `--dry-run` primeiro:

```bash
# Testar sincronização do remoto para local
vmrsync --dry-run restore vm21 project1

# Testar sincronização do local para remoto
vmrsync --dry-run backup vm21 project1

# Executar sincronização real
vmrsync restore vm21 project1
```

## Uso Avançado

### Modos de Sincronização

#### Modo Direto (Padrão)

Replica sua estrutura de diretórios local diretamente na máquina remota.

```bash
# Local: /home/user/Sources/project1/
# Remoto: /home/user/Sources/project1/

vmrsync backup vm21 project1
```

**Casos de uso:**
- Sincronização direta máquina-a-máquina
- Ambientes de desenvolvimento que espelham produção
- Trabalhar com múltiplas VMs idênticas

#### Modo Staging (`--staging`)

Sincroniza tudo para `/vmrsync/<basename da raiz local>` (ex.: `/vmrsync/Sources`) em um servidor intermediário.

```bash
# Local: /home/user/Sources/project1/
# Remoto: /vmrsync/Sources/project1/

vmrsync --staging backup bridge project1

# Com --root 1 (local /home/user/Sources1)
# Remoto: /vmrsync/Sources1/project1/
vmrsync --root 1 --staging backup bridge project1
```

**Casos de uso:**
- Ponte intermediária de armazenamento entre máquinas
- Ambiente de teste centralizado
- Workspace compartilhado entre membros da equipe
- Staging temporário antes do deployment

### Sync Seguro Multi-Máquina (`sync` e `status`)

`restore` e `backup` são espelhos brutos de mão única: quem roda por último vence, e `--delete` remove tudo que não existe na origem. Use **`sync`** quando a mesma pasta existe em mais de uma máquina ou quando há uma ponte de armazenamento compartilhada.

#### Como o `sync` protege o ambiente

- **Baseline por máquina e peer**: o último estado sincronizado fica local em `$XDG_STATE_HOME/vmrsync/state/`, indexado por peer, raiz remota, raiz local e pasta. A ponte não guarda metadados de estado — é só armazenamento.
- **Plano de 3 vias**: mudanças locais e mudanças do peer desde o baseline são calculadas separadamente. Só mudanças de um lado propagam.
- **Conflitos abortam tudo**: se o mesmo caminho mudou nos dois lados desde o baseline (ou um lado mudou enquanto o outro apagou), o `sync` imprime `[CONFLICT] <caminho>: <motivo>` e sai não-zero **sem aplicar nenhuma mudança**, mantendo o baseline antigo.
- **Primeiro sync é seguro**: sem baseline nada é apagado; caminhos presentes só em um lado são transferidos; caminhos presentes nos dois com conteúdo diferente viram conflito (iguais reconciliam).
- **Sem `--delete` nas transferências**: listas exatas de caminhos são enviadas com `--files-from --checksum --delay-updates`; exclusões são movimentos separados para a lixeira.
- **Lixeira**: arquivos sobrescritos e apagados são recuperáveis.
  - Remota: `<remoteRoot>/.vmrsync-trash/<escopo>/<timestamp UTC>/` (padrão `<localRoot>/.vmrsync-trash/project1/...`; com `--staging`, `/vmrsync/Sources/.vmrsync-trash/project1/...`). `.vmrsync-trash` é reservado e sempre excluído.
  - Local: `$XDG_STATE_HOME/vmrsync/trash/<chave>/<timestamp>/`.
- **Baseline só depois do sucesso**: sync interrompido ou falho mantém o baseline anterior; o próximo run reconcilia o estado parcial com segurança.
- **`--no-delete`**: pula a propagação de exclusões e mantém essas entradas no baseline, então o próximo sync volta a propor.
- **`--staging`** funciona com `sync` ao sincronizar por meio de um servidor ponte intermediário (em `/vmrsync/<basename>` ou `remote` do preset).

#### Fluxo com ponte (PC do trabalho, PC de casa, notebook)

```bash
# uma vez por raiz/peer
vmrsync prepare bridge
vmrsync --root 1 prepare bridge

# em cada máquina, antes e depois do trabalho
vmrsync --staging status bridge project1     # revisar upload/download/exclusões/conflitos
vmrsync --staging --dry-run sync bridge project1
vmrsync --staging sync bridge project1

# raízes locais alternativas
vmrsync --root 1 --staging --dry-run sync bridge project1
vmrsync --root 2 --staging sync bridge project1

# visão geral local + estado do git
vmrsync status
vmrsync --root 1 status
```

Cada máquina mantém seu próprio baseline com a ponte. Mudanças feitas no PC do trabalho chegam em casa pela ponte; uma máquina que ainda não sincronizou vai baixar essas mudanças em vez de tratá-las como exclusões locais.

Nota de migração: o modo direto agora é o padrão e `--mirror` foi removido em favor de `--staging`. Baselines existentes continuam compatíveis porque cada chave inclui `(machine, remoteRoot, localRoot, folder)`. O layout antigo de staging `/vmrsync/<pasta>` (antes do staging por raiz) não é lido nem apagado; para reaproveitar o mapa legado com `--staging`, defina um preset com `"remote": "/vmrsync"`.

#### Fluxo direto entre máquinas

```bash
vmrsync sync outro-pc project1
```

O peer precisa só de `ssh`, `rsync` e `sha256sum` ou `shasum`; não precisa ter `vmrsync` instalado. As mesmas regras de conflito/lixeira/baseline valem, mas os baselines são mantidos por par de peers.

#### Git, arquivos gerados e `.vmrsyncignore`

- O `sync` sempre ignora `.git/` (metadados git ficam com os remotos git). `restore`/`backup` brutos ainda copiam, a menos que excluído no `.vmrsyncignore`.
- Mantenha gerados/build/caches fora do sync com `.vmrsyncignore` (ou `--exclude`); caminhos ignorados ficam fora de escopo nos dois lados e nunca geram transferência, exclusão ou conflito.
- `vmrsync status` mostra um resumo git local para pastas de projeto diretamente sob `$VMRSYNC_PATH` (branch, quantidade alterada, ahead/behind apenas de refs locais, sem fetch).

#### Revisando com `status`

- `vmrsync status` (sem peer): hostname local, raiz de sync, todos os baselines registrados com último sync e mudanças locais pendentes desde ele, além do resumo git.
- `vmrsync status <peer> [<pasta>]`: roda o scan somente leitura e imprime o plano 3-vias e conflitos sem alterar arquivos, lixeira ou baseline.
- Perder ou apagar o diretório de baseline equivale a um primeiro sync: nada é apagado, arquivos sobrepostos diferentes viram conflitos.

#### Quando usar restore/backup brutos

Use `restore`/`backup` apenas para cópias de mão única onde você controla uma única fonte da verdade (staging de deploy, espelhar uma VM). Não aponte esses comandos com `--delete` para uma ponte compartilhada que outras máquinas também escrevem.

### Filtragem Avançada

#### Múltiplos Padrões de Exclusão

```bash
vmrsync \
  --exclude "*.log" \
  --exclude "*.tmp" \
  --exclude "node_modules/" \
  --exclude ".git/" \
  --exclude "*.pyc" \
  --exclude "__pycache__/" \
  backup vm21 project1
```

#### Exclusões Específicas por Linguagem

**JavaScript/Node.js:**
```bash
vmrsync \
  --exclude "node_modules/" \
  --exclude "*.log" \
  --exclude ".npm/" \
  --exclude "dist/" \
  --exclude "build/" \
  backup vm21 project1
```

**Python:**
```bash
vmrsync \
  --exclude "__pycache__/" \
  --exclude "*.pyc" \
  --exclude "*.pyo" \
  --exclude ".venv/" \
  --exclude "*.egg-info/" \
  backup vm21 project1
```

**Go:**
```bash
vmrsync \
  --exclude "bin/" \
  --exclude "*.test" \
  --exclude "*.prof" \
  --exclude "vendor/" \
  --exclude ".go/" \
  backup vm21 project1
```

### Otimização de Performance

#### Manipulação de Arquivos Grandes

```bash
# Use --no-delete para evitar perda acidental de dados
vmrsync --no-delete backup vm21 project1

# Visualize o que será sincronizado
vmrsync --dry-run --verbose backup vm21 project1

# Sincronize múltiplos diretórios menores em vez de um grande
vmrsync --exclude "assets/" backup vm21 src
vmrsync backup vm21 assets
```

#### Otimização de Rede

**Conexões lentas:**
```bash
vmrsync \
  --exclude "*.log" \
  --exclude "*.tmp" \
  --exclude "node_modules/" \
  restore vm21 project1
```

**Rede local rápida:**
```bash
vmrsync --verbose backup vm21 project1
```

### Automação e Scripts

#### Hook Pre-commit

Crie `.git/hooks/pre-commit`:
```bash
#!/bin/bash
BRANCH=$(git rev-parse --abbrev-ref HEAD)

if [ "$BRANCH" = "main" ]; then
    vmrsync --exclude ".git/" --exclude "*.log" backup vm21 .
fi
```

Torne executável:
```bash
chmod +x .git/hooks/pre-commit
```

#### Hook Post-commit

Crie `.git/hooks/post-commit`:
```bash
#!/bin/bash
vmrsync --exclude ".git/" backup vm21 .
```

#### Tarefas Cron

```bash
# Sincronizar a cada 15 minutos (quiet para cron)
*/15 * * * * $HOME/.local/bin/vmrsync --quiet restore vm21 project1

# Sincronizar a cada hora com logging
0 * * * * $HOME/.local/bin/vmrsync restore vm21 project1 >> $HOME/vmrsync.log 2>&1

# Sincronizar todas as manhãs às 8 AM
0 8 * * * $HOME/.local/bin/vmrsync restore vm21 project1
```

### Workflows com Múltiplas Máquinas

#### Sincronização em Múltiplas VMs

```bash
#!/bin/bash
MACHINES="vm21 vm22 vm23"
PROJECT="project1"

for machine in $MACHINES; do
    echo "Sincronizando para $machine..."
    vmrsync --exclude "*.log" backup "$machine" "$PROJECT"
done
```

#### Teste Round-Robin

```bash
#!/bin/bash
MACHINES="vm21 vm22 vm23"
PROJECT="project1"

for machine in $MACHINES; do
    echo "Executando testes em $machine..."
    ssh "$machine" "cd ~/Sources/$PROJECT && make test"
done
```

### Backup e Recuperação

#### Estratégia de Backup

```bash
#!/bin/bash
DATE=$(date +%Y%m%d_%H%M%S)
BACKUP_DIR="$HOME/backups/vmrsync/$DATE"

mkdir -p "$BACKUP_DIR"
vmrsync --dry-run restore vm21 . | tee "$BACKUP_DIR/rsync-preview.log"

read -p "Prosseguir com backup? (y/n) " -n 1 -r
echo
if [[ $REPLY =~ ^[Yy]$ ]]; then
    vmrsync restore vm21 . | tee "$BACKUP_DIR/rsync.log"
    echo "Backup completado: $BACKUP_DIR"
fi
```

### Considerações de Segurança

#### Gerenciamento de Chaves SSH

```bash
# Chave de desenvolvimento
vmrsync --ssh-key ~/.ssh/id_dev backup dev-server project1

# Chave de produção
vmrsync --ssh-key ~/.ssh/id_prod backup prod-server project1
```

#### Segurança de Rede

O `vmrsync` recusa alvos que se referem a esta máquina: `localhost` (e variantes comuns), endereços de loopback (`127.0.0.1`, `::1`, etc.), o hostname local (`os.Hostname()`), e qualquer endereço atribuído a uma interface não-loopback da máquina onde o comando está rodando. Não existe flag para bypass. Isso evita sincronizações acidentais (principalmente com `--delete`) contra o próprio host.

Use um **hostname/IP remoto real** como argumento `machine` (não `localhost`). Se você acessa a VM por bastion/jump host, configure **`ProxyJump`** ou **`ProxyCommand`** no `~/.ssh/config`. O `vmrsync` invoca `ssh`/`rsync` de forma padrão, então essas entradas se aplicam automaticamente quando você usa o alias `Host`:

```bash
# Exemplo ~/.ssh/config:
# Host minha-vm
#   HostName 10.0.0.50
#   User dev
#   ProxyJump user@jump-server

vmrsync backup minha-vm project1
```

O modo direto (padrão) usa o **mesmo caminho absoluto do local** na máquina remota. Para uma árvore intermediária de staging (em `/vmrsync/<basename da raiz local>` após `vmrsync prepare`), use **`--staging`** — as mesmas regras de segurança do host ainda valem.

#### Notas de robustez do rsync

- Todas as invocações SSH usam `-o BatchMode=yes` e `-o ConnectTimeout=10` para falhar rápido em vez de pedir senha.
- Falhas de conexão SSH são reportadas separadamente de diretório remoto inexistente.
- O `vmrsync` passa `--protect-args` ao rsync para evitar problemas de interpretação de argumentos no remoto.
- O `vmrsync` usa `--mkpath` quando disponível; em versões antigas do rsync faz fallback criando o caminho remoto via SSH no `backup`.
- `--timeout-seconds` define um limite rígido de tempo do rsync (padrão: 7200 segundos; `0` desativa).
- As transferências do `sync` usam `--files-from --checksum --delay-updates --backup --backup-dir=<lixeira>` sem `--delete`; diretórios e pastas vazias entram na lista; `-rlptz` preserva permissões/tempos/symlinks sem owner/group.

## Solução de Problemas

### Problemas de Instalação

#### Binário Não Encontrado

```bash
# Verificar se o binário existe
ls -la $HOME/.local/bin/vmrsync

# Adicionar ao PATH se necessário
export PATH="$HOME/.local/bin:$PATH"

# Recarregar shell
source ~/.bashrc
```

#### Falha na Compilação

```bash
# Verificar instalação do Go
go version

# Limpar e recompilar
make clean
make build
```

### Problemas de Conexão

#### Conexão SSH Recusada

```bash
# Testar SSH independentemente
ssh <maquina>

# Verificar se servidor SSH está rodando
ssh <maquina> "systemctl status ssh"

# Tentar com porta personalizada
vmrsync --ssh-port 2222 restore <maquina> project1
```

#### Autenticação Falhou

```bash
# Testar SSH com saída verbose
ssh -v <maquina>

# Verificar permissões da chave SSH
ls -la ~/.ssh/id_rsa
chmod 600 ~/.ssh/id_rsa

# Copiar chave pública para remoto
ssh-copy-id <maquina>

# Especificar chave personalizada
vmrsync --ssh-key ~/.ssh/chave_personalizada restore <maquina> project1
```

#### Timeout de Conexão

```bash
# Testar conectividade de rede
ping <maquina>

# Verificar resolução DNS
nslookup <maquina>

# Tentar usar endereço IP
vmrsync restore 192.168.1.100 project1
```

### Erros de Sincronização

#### Diretório Não Existe

```bash
# Para modo direto (padrão), criar manualmente
ssh <maquina> "mkdir -p $HOME/Sources/project1"

# Para modo staging (--staging), prepare a raiz selecionada para este comando
vmrsync prepare <maquina>
vmrsync --root 1 prepare <maquina>

# Verificar se diretório existe
ssh <maquina> "ls -la $HOME/Sources/"
```

#### rsync Não Encontrado

```bash
# Instalar rsync no local
sudo apt-get install rsync  # Ubuntu/Debian
sudo yum install rsync      # CentOS/RHEL

# Instalar rsync no remoto
ssh <maquina> "sudo apt-get install rsync"
```

#### Deleções Inesperadas de Arquivos

```bash
# Prefira o sync seguro de 3 vias para pastas compartilhadas (conflitos abortam, exclusões vão para lixeira)
vmrsync status <maquina> project1
vmrsync --dry-run sync <maquina> project1
vmrsync --no-delete sync <maquina> project1 # não propaga exclusões

# Para restore/backup brutos: sempre teste com dry-run primeiro e verifique a direção
vmrsync --dry-run --verbose backup <maquina> project1
vmrsync restore <maquina> project1  # Remoto -> Local
vmrsync backup <maquina> project1  # Local -> Remoto
```

#### Conflitos de Sync (nada foi aplicado)

```bash
# Veja o plano exato e os caminhos em conflito
vmrsync status <peer> project1
vmrsync --dry-run sync <peer> project1
# O comando imprime [CONFLICT] <caminho>: <motivo> e sai não-zero; arquivos e baseline intactos.
# Resolva cada caminho (deixe os dois lados iguais ou escolha o lado desejado) e rode de novo:
vmrsync sync <peer> project1
```

Versões anteriores substituídas ou apagadas pelo `sync` ficam na lixeira:

- Remota: `<remoteRoot>/.vmrsync-trash/<escopo>/<timestamp>/`
- Local: `$XDG_STATE_HOME/vmrsync/trash/<chave>/<timestamp>/`

#### Ferramenta de Hash Ausente no Peer (`sync`)

O `sync` calcula SHA-256 no peer para candidatos alterados. Se o peer não tem `sha256sum` nem `shasum`, ele para antes de mudar qualquer coisa:

```bash
ssh <peer> "command -v sha256sum || command -v shasum"
# Peer Debian/Ubuntu: sudo apt-get install coreutils
```

#### Resetar um Baseline (equivale a um primeiro sync)

Remover o arquivo de baseline local faz o próximo `sync` tratar o peer como nunca sincronizado: nada é apagado, caminhos exclusivos transferem, arquivos sobrepostos diferentes viram conflito.

```bash
ls $XDG_STATE_HOME/vmrsync/state/   # padrão ~/.local/state/vmrsync/state/
vmrsync status                      # mostra Peer/Remote/Local/Folder por baseline
```

### Problemas de Performance

#### Sincronização Muito Lenta

```bash
# Verifique o que está sendo transferido
vmrsync --dry-run --verbose backup <maquina> project1

# Exclua arquivos desnecessários
vmrsync \
  --exclude "*.log" \
  --exclude "*.tmp" \
  --exclude "node_modules/" \
  --exclude ".git/" \
  backup <maquina> project1

# Sincronize subdiretórios separadamente
vmrsync backup <maquina> project1/src
vmrsync backup <maquina> project1/tests
```

#### Alto Uso de CPU

```bash
# Reduza verbosidade
vmrsync backup <maquina> project1  # sem --verbose

# Agende fora do horário de pico
# Adicione ao crontab: 0 2 * * * vmrsync backup <maquina> project1

# Exclua mais arquivos
vmrsync \
  --exclude "*.log" \
  --exclude "build/" \
  --exclude "dist/" \
  backup <maquina> project1
```

### Problemas de Permissão

#### Permissão Negada no Remoto

```bash
# Verificar permissões do diretório remoto
ssh <maquina> "ls -la $HOME/Sources/project1"

# Corrigir permissões
ssh <maquina> "chown -R $USER:$USER $HOME/Sources/project1"
ssh <maquina> "chmod -R u+rw $HOME/Sources/project1"

# Para modo staging, execute prepare
vmrsync prepare <maquina>
```

#### Erro de Sudo Requerido

```bash
# Execute prepare manualmente (para --staging)
ssh <maquina> "sudo mkdir -p '/vmrsync/Sources' && sudo chown $UID:$(id -g) '/vmrsync/Sources'"

# Ou use modo direto (padrão, sem precisar de sudo)
vmrsync backup <maquina> project1
```

### Obtendo Ajuda

#### Coletar Informações de Diagnóstico

```bash
# Informações do sistema
uname -a
go version
rsync --version
ssh -V

# Informações do VM RSync
vmrsync version

# Teste de rede
ping -c 4 <maquina>
ssh -v <maquina> "echo 'Conexão SSH funciona'"

# Dry run
vmrsync --dry-run --verbose backup <maquina> project1

# Variáveis de ambiente
echo "VMRSYNC_PATH=$VMRSYNC_PATH"
```

#### Habilitar Logging

```bash
# Redirecionar saída para arquivo de log
vmrsync --verbose backup <maquina> project1 > vmrsync.log 2>&1
```

### Mensagens de Erro Comuns

| Erro | Causa Comum | Solução |
|-------|-------------|---------|
| `command not found` | VM RSync não está no PATH | Adicione `$HOME/.local/bin` ao PATH |
| `connection refused` | Servidor SSH não está rodando | Inicie servidor SSH no remoto |
| `permission denied` | Chave SSH não configurada | Configure autenticação com chave SSH |
| `directory does not exist` | Diretório remoto ausente | Crie o diretório remoto (padrão) ou execute `vmrsync prepare <maquina>` (para `--staging`) |
| `rsync: command not found` | rsync não instalado | Instale rsync no local/remoto |
| `sha256sum`/`shasum` não encontrado | peer sem ferramenta SHA-256 para `sync` | Instale `coreutils` no peer |
| `[CONFLICT] ... no changes applied` | mesmo caminho mudou nos dois lados | Resolva os caminhos listados e rode `sync` de novo |
| `timeout` | Problemas de rede | Verifique conectividade de rede |

### Melhores Práticas

1. **Sempre teste com --dry-run primeiro**
2. **Use `sync` para pastas multi-máquina/ponte; mantenha `restore`/`backup` para espelhos de mão única**
3. **Use padrões de exclusão apropriados e `.vmrsyncignore` para arquivos gerados**
4. **Backups regulares antes de mudanças importantes**
5. **Monitore operações de sincronização com --verbose**
6. **Mantenha chaves SSH seguras (chmod 600)**
7. **Documente seu workflow de sincronização**
8. **Teste procedimentos de recuperação de desastres**
9. **Mantenha software atualizado**

## Recursos Adicionais

- [README Principal](../README-PT.md)
- [Repositório GitHub](https://github.com/carlosrabelo/vmrsync)
- [Documentação do rsync](https://linux.die.net/man/1/rsync)
- [Documentação do SSH](https://www.openssh.com/manual.html)

---

*Última atualização: Abril 2026*
