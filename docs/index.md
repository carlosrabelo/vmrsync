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
vmrsync --dry-run sync other-pc project1
vmrsync sync other-pc project1
vmrsync status
vmrsync prepare bridge
vmrsync --root 1 --staging --dry-run sync bridge project1   # ~/Sources1 -> /vmrsync/Sources1
vmrsync --staging sync bridge project1
vmrsync --root 2 --staging status bridge project1
```

## Quick install

```bash
git clone https://github.com/carlosrabelo/vmrsync.git
cd vmrsync
make build-linux
make install-system   # or: make package && sudo dpkg -i dist/*.deb
sudo vmrsync completion bash
```
## Repository

Source and issues: [github.com/carlosrabelo/vmrsync](https://github.com/carlosrabelo/vmrsync)
