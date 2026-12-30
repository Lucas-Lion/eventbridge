#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
command -v git >/dev/null || { echo 'Instale Git.'; exit 1; }
if [[ ! -d .git ]]; then git init; fi
for tool in go docker; do
  if command -v "$tool" >/dev/null; then "$tool" version || true; else echo "Aviso: $tool não encontrado; necessário na implementação."; fi
done
if command -v docker >/dev/null; then docker compose version || echo 'Aviso: Docker Compose indisponível.'; fi
printf '%s\n' 'Abra prompts/US-001.md no Codex. Nenhum código de aplicação foi gerado.'
