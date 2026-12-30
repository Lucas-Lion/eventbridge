# Backlog

## US-001 — Foundation

- Objetivo: Inicializar módulo Go, estrutura mínima, configuração e Docker Compose para PostgreSQL/RabbitMQ; healthchecks; validar dependências.
- Estudo: go modules, packages, erros
- Critérios de aceite: go.mod válido; compose config válido; serviços saudáveis quando Docker disponível; sem lógica de negócio.
- Estado: concluído

## US-002 — Foundation

- Objetivo: Criar migrations e conexão PostgreSQL.
- Estudo: database/sql, migrations
- Critérios de aceite: Schema inicial versionado; up/down em banco descartável; constraints verificadas.
- Estado: aguardando revisão

## US-003 — Auth

- Objetivo: Cadastrar usuários e armazenar senha com hash seguro.
- Estudo: handlers, structs, hashing
- Critérios de aceite: Email normalizado único; senha nunca retornada; testes de duplicidade e validação.
- Estado: pendente

## US-004 — Auth

- Objetivo: Login, logout, sessão e middleware administrativo.
- Estudo: context, middleware, tokens
- Critérios de aceite: Credencial inválida rejeitada; token expira e revoga; testes de acesso.
- Estado: pendente

## US-005 — Management

- Objetivo: CRUD de aplicações e isolamento por proprietário.
- Estudo: SQL, interfaces
- Critérios de aceite: Usuário só acessa próprios recursos; desativação persistida.
- Estado: pendente

## US-006 — Management

- Objetivo: Gerar e revogar API keys.
- Estudo: crypto/rand, hashing
- Critérios de aceite: Chave exibida uma vez; inválidas/revogadas/expiradas rejeitadas.
- Estado: pendente

## US-007 — Management

- Objetivo: Gerenciar endpoints e segredos; proteção SSRF.
- Estudo: URL, DNS, TLS, crypto
- Critérios de aceite: Destinos proibidos bloqueados; segredo criptografado; testes de DNS e redirect.
- Estado: pendente

## US-008 — Management

- Objetivo: Gerenciar assinaturas exatas.
- Estudo: constraints, validação
- Critérios de aceite: Sem duplicidade; isolamento por aplicação; tipos válidos.
- Estado: pendente

## US-009 — Events

- Objetivo: Publicar evento com idempotência e transação de fan-out.
- Estudo: transações, JSON
- Critérios de aceite: 202 pós-commit; zero ou N destinos; duplicidade concorrente sem fan-out; 409 conflito; rollback integral.
- Estado: pendente

## US-010 — Messaging

- Objetivo: Implementar publisher Outbox e topologia RabbitMQ.
- Estudo: AMQP, leases
- Critérios de aceite: Confirms e returns tratados; broker indisponível preserva outbox; duplicidade recuperável.
- Estado: pendente

## US-011 — Delivery

- Objetivo: Implementar HTTP sender e HMAC.
- Estudo: http.Client, crypto
- Critérios de aceite: Assinatura verificável; timeout, limite e classificação testados; sem redirects.
- Estado: pendente

## US-012 — Delivery

- Objetivo: Implementar worker, reserva e histórico.
- Estudo: goroutines, context
- Critérios de aceite: ACK pós-commit; duplicidade obsoleta ignorada; token antigo não finaliza.
- Estado: pendente

## US-013 — Delivery

- Objetivo: Agendar retries por Outbox.
- Estudo: time, backoff
- Critérios de aceite: Retry sem bloquear worker; teto, jitter e orçamento testados; falha terminal registrada.
- Estado: pendente

## US-014 — Resilience

- Objetivo: Worker pool, graceful shutdown e reconciliação.
- Estudo: channels, sync, signals
- Critérios de aceite: Concorrência limitada; recuperar lease expirado e tarefa perdida; race detector.
- Estado: pendente

## US-015 — Resilience

- Objetivo: DLQ e procedimento operacional.
- Estudo: AMQP, falhas
- Critérios de aceite: Mensagem inválida isolada; sem loop infinito; recuperação documentada.
- Estado: pendente

## US-016 — Monitoring

- Objetivo: Histórico paginado e replay.
- Estudo: SQL, estados
- Critérios de aceite: Replay de FAILED abre um ciclo; preserva tentativas; destino atual registrado; acesso cruzado bloqueado.
- Estado: pendente

## US-017 — Maintenance

- Objetivo: Retenção configurável.
- Estudo: lotes, locks
- Critérios de aceite: Não apaga agregados ativos; preserva histórico recente; teste de concorrência.
- Estado: pendente

## US-018 — Quality

- Objetivo: E2E, CI e documentação OpenAPI.
- Estudo: testing, integração
- Critérios de aceite: Cenários críticos reproduzíveis; pipeline e contrato documentados.
- Estado: pendente

## US-019 — Observability

- Objetivo: Benchmarks e métricas/tracing.
- Estudo: profiling, OTel
- Critérios de aceite: Baseline publicado com ambiente e método; sem alegações não medidas.
- Estado: pendente

## US-020 — Frontend

- Objetivo: Dashboard Angular após núcleo validado.
- Estudo: integração API
- Critérios de aceite: Login, aplicações, destinos, eventos, entregas e replay; autorização mantida no servidor.
- Estado: pendente
