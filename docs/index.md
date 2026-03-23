---
layout: default
title: Home
---

# VM RSync

Bidirectional file synchronization between a local workspace tree and remote machines, driven by rsync over SSH, with safe three-way `sync`/`status` commands and raw `restore`/`backup` mirrors.

## Documentation

| English | Português |
|---------|-----------|
| [User Guide](GUIDE.md) | [Guia de Uso](GUIDE-PT.md) |

## Quick usage

```bash
vmrsync prepare bridge
vmrsync --dry-run sync bridge project1
vmrsync sync bridge project1
vmrsync status
vmrsync status bridge project1
```

## Quick install

```bash
git clone https://github.com/carlosrabelo/vmrsync.git
cd vmrsync
make build-linux
make package
make install-system
sudo vmrsync completion bash
```
## Repository

Source and issues: [github.com/carlosrabelo/vmrsync](https://github.com/carlosrabelo/vmrsync)
