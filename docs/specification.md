# EventBridge — Especificação v1.0

## 01 | Visão e escopo

O EventBridge é uma ferramenta open source self-hosted para entrega confiável de webhooks, com possibilidade de SaaS futuro. O nome é provisório, pois coincide com um produto da AWS. Licença MIT. O objetivo educacional é aprender Go e sistemas distribuídos enquanto se constrói um projeto de portfólio.
Atores: administrador cadastra e autentica sua conta, gerencia aplicações, credenciais e destinos; produtor publica eventos; consumidor recebe webhooks; operador mantém a infraestrutura.
Exemplo fictício: um sistema publica contract.approved; financeiro, medições e notificações recebem entregas independentes. O produtor não conhece os destinos. A plataforma não executa as regras de negócio dos consumidores.
MVP: API administrativa autenticada desde o primeiro módulo funcional, cadastro de aplicações, API keys, endpoints, assinaturas, publicação, histórico, entrega assíncrona, HMAC, idempotência, retries, replay e retenção. RabbitMQ desde o início. Angular somente após o núcleo. Fora do MVP: organizações, cobrança, SDKs, filtros avançados, alta disponibilidade e garantia de ordem global.
Decisões confirmadas: Go sem framework full-stack; PostgreSQL; RabbitMQ; Docker Compose; monorepo; documentação em português e identificadores em inglês; uma história por vez com explicação, implementação, testes e revisão. Logs estruturados inicialmente; Prometheus, Grafana e OpenTelemetry depois.

## 02 | Requisitos funcionais

RF-01: cadastrar usuários, autenticar, encerrar sessão e proteger recursos por proprietário.
RF-02: cadastrar, listar, editar e desativar aplicações; gerar, expirar e revogar API keys.
RF-03: cadastrar e desativar endpoints HTTP; gerar segredo HMAC; gerenciar assinaturas exatas por tipo de evento.
RF-04: aceitar eventos JSON com tipo livre seguindo convenção de nomes e chave de idempotência obrigatória; persistir inclusive sem assinantes.
RF-05: criar uma entrega por endpoint ativo e inscrito; persistir evento, entregas e outbox atomicamente; retornar 202 após commit.
RF-06: publicar tarefas persistentes no RabbitMQ, consumir com ACK manual e executar webhooks assinados.
RF-07: registrar cada tentativa, classificar falhas, programar retries e recuperar reservas expiradas.
RF-08: consultar eventos, entregas e tentativas com paginação e filtros de estado; nunca expor credenciais ou segredos.
RF-09: reabrir entrega FAILED em novo ciclo, preservando histórico; usar configuração atual do endpoint e registrar destino efetivo.
RF-10: limpar histórico expirado por política configurável, inicialmente 30 dias, sem apagar trabalho ativo; disponibilizar health/readiness e logs estruturados.

## 03 | Regras de negócio e contratos

RN-01: aplicação inativa ou API key inválida, expirada ou revogada não publica. Recursos administrativos pertencem ao usuário autenticado; acesso cruzado deve ser negado.
RN-02: tipo de evento usa segmentos minúsculos separados por ponto (ex.: contract.approved); máximo proposto 150 caracteres; sem wildcard no MVP.
RN-03: chave de idempotência única por aplicação. Mesmo conteúdo lógico retorna o evento existente; conteúdo diferente retorna 409. Proposta: hash SHA-256 de tipo e JSON normalizado deterministicamente, com regras explícitas para números e chaves duplicadas; rejeitar JSON ambíguo.
RN-04: evento imutável; conjunto de destinatários fixado na publicação. Alterações nas assinaturas só afetam novos eventos. Endpoint atual é consultado a cada tentativa; se desativado, encerrar como FAILED com motivo registrado, sem enviar. Replay exige endpoint ativo.
RN-05: HTTP 2xx entrega com sucesso; 408, 429, 5xx e falhas transitórias de rede geram retry; demais 4xx e 3xx falham definitivamente. Não seguir redirects. Retry-After válido respeita teto configurado.
RN-06: at-least-once para processamento recuperável, não promessa de sucesso externo. Duplicidade externa é possível; consumidor deduplica pelo identificador estável da entrega. Não há garantia de ordem.
RN-07: replay apenas em FAILED, com incremento atômico de generation e reinício do contador do ciclo; tentativas anteriores preservadas. Requisições simultâneas de replay não podem abrir dois ciclos.
RN-08: retenção de 30 dias a partir da última atividade terminal do evento e entregas (proposta para preservar histórico recente); eventos sem entregas usam created_at. Chaves de idempotência podem ser reutilizadas após a exclusão.

## 04 | Arquitetura e fluxo de publicação

Monorepo com processos Go independentes: API, outbox publisher, delivery worker, maintenance e webhook-mock. PostgreSQL é a fonte de verdade; RabbitMQ distribui tarefas; Angular será adicionado depois.
Fluxo: produtor -> API -> transação PostgreSQL (event + deliveries + outbox) -> commit -> HTTP 202. Publisher reserva mensagens disponíveis, publica no RabbitMQ e aguarda confirmação e roteamento. Worker consome, reserva entrega, registra tentativa, envia HTTP, persiste resultado e ACK.
Transactional Outbox resolve o dual write: nenhuma chamada ao broker faz parte da transação de publicação da API. Se o broker falhar, outbox fica pendente. Se publisher cair após confirmação e antes de marcar publicado, pode republicar. O worker precisa tolerar duplicidades.
Reserva do publisher: transação curta com SELECT FOR UPDATE SKIP LOCKED, token e expiração. Publicação fora da transação; atualização condicionada ao token. Publisher confirms e mandatory publishing com tratamento de basic.return; reconectar e redeclarar topologia de forma segura.
Não manter transação aberta durante I/O HTTP ou AMQP. A manutenção deve reconciliar tarefas não terminais sem trabalho válido, inclusive após perda de mensagem no broker; não confiar apenas no ACK ou na existência de um registro publicado.

## 05 | Modelo relacional

Convenções: UUID como PK, TIMESTAMPTZ em UTC, snake_case, constraints NOT NULL e CHECK para estados, migrations SQL versionadas. JSONB armazena conteúdo lógico, não bytes originais.
users: id, name, email_normalized (UNIQUE), password_hash, active, created_at, updated_at.
sessions (proposta): id, user_id FK, token_hash UNIQUE, expires_at, revoked_at, created_at. Tokens opacos aleatórios, armazenados por hash.
applications: id, user_id FK, name, description, active, created_at, updated_at.
api_keys: id, application_id FK, name, key_prefix, key_hash UNIQUE, last_used_at, expires_at, revoked_at, created_at.
endpoints: id, application_id FK, name, url, signing_secret_ciphertext BYTEA, active, created_at, updated_at.
subscriptions: id, endpoint_id FK, event_type, active, created_at, updated_at; UNIQUE(endpoint_id,event_type).
events: id, application_id FK, type, payload JSONB, idempotency_key, request_hash, created_at; UNIQUE(application_id,idempotency_key).
deliveries: id, application_id FK, event_id FK, endpoint_id FK, status, generation, attempt_count, cycle_attempt_count, max_attempts, next_attempt_at, lease_token, lease_expires_at, delivered_at, failed_at, created_at, updated_at; UNIQUE(event_id,endpoint_id).
delivery_attempts: id, delivery_id FK, attempt_number, generation, cycle_attempt_number, status, target_url (redigida quando necessário), http_status, response_body (opcional e limitado), error_message, duration_ms, started_at, finished_at; UNIQUE(delivery_id,attempt_number).
outbox_messages: id, delivery_id FK, generation, attempt_number, message_type, payload JSONB, available_at, published_at, publish_attempts, last_error, lease_token, lease_expires_at, created_at; UNIQUE(delivery_id,generation,attempt_number). Para republicar a mesma tarefa na reconciliação, reutilizar a linha com controle transacional.
Integridade entre aplicações: adicionar UNIQUE(application_id,id) em events e endpoints; deliveries usa FKs compostas para impedir vínculo entre aplicações distintas. Usuário 1:N aplicações; aplicação 1:N eventos/endpoints/keys; endpoint 1:N assinaturas; evento 1:N entregas; entrega 1:N tentativas e outbox.

## 06 | Índices, transações e estados

Índices: applications(user_id); endpoints(application_id); api_keys(application_id); sessions(user_id); subscriptions(event_type,endpoint_id) WHERE active; events(application_id,created_at DESC,id); events(created_at); deliveries(endpoint_id); deliveries(status,next_attempt_at); deliveries(lease_expires_at) WHERE status='PROCESSING'; outbox_messages(available_at) WHERE published_at IS NULL. Constraints UNIQUE já geram índices; evitar duplicação. Medir com EXPLAIN ANALYZE antes de ampliar índices.
Estados de entrega: PENDING -> PROCESSING -> DELIVERED ou RETRYING ou FAILED. RETRYING -> PROCESSING quando disponível. FAILED -> PENDING somente por replay explícito. PROCESSING com lease vencido é recuperado por manutenção; registrar tentativa abandonada e agendar nova tentativa dentro do orçamento.
Reserva atômica verifica geração, tentativa esperada, status e horário. Incrementar contadores e criar tentativa STARTED na mesma transação; lease com token exclusivo. Finalização exige token vigente e geração compatível; persistir resultado e eventual nova outbox antes do ACK. Uma mensagem obsoleta pode ser confirmada sem reenviar; mensagem de uma reserva ainda ativa só pode ser descartada se a rotina de recuperação for garantida.
Idempotência concorrente: INSERT com conflito na constraint; ler registro vencedor em transação adequada; comparar hash e não criar novas entregas no caminho de duplicidade. Testar com requisições simultâneas.
Lease de 60 s e timeout HTTP de 10 s são propostas; validar orçamento de execução e impedir atualização por worker antigo. Lease não garante ausência absoluta de envio duplicado.

## 07 | RabbitMQ e retentativas

Exchange direct durável eventbridge.delivery; routing key delivery.requested; fila durável eventbridge.delivery.jobs; DLX eventbridge.dead-letter; DLQ eventbridge.delivery.dlq. Mensagens persistentes, publisher confirms, manual ACK, prefetch ajustável. Ambiente local de nó único não é alta disponibilidade.
Mensagem v1: version, message_id (UUID da outbox), type=delivery.requested, delivery_id, generation, attempt_number (global), created_at. Não enviar payload do evento nem segredos no broker.
Retry HTTP é agendado pela Outbox: salvar resultado e nova mensagem com available_at na mesma transação; ACK da anterior após commit. Não dormir dentro de goroutines nem usar requeue imediato infinito. Falhas internas transitórias sem commit devem levar a redelivery controlada (reconexão/backoff); mensagens inválidas vão à DLQ. Falha HTTP definitiva permanece no PostgreSQL, não é automaticamente DLQ.
Política proposta: 6 tentativas totais, intervalo inicial 30 s, multiplicador 2, teto 3600 s, jitter até 20% respeitando teto. Esperas sem jitter: 30, 60, 120, 240, 480 s; total 930 s. Snapshot de max_attempts por ciclo; demais parâmetros globais lidos da configuração do worker. Replay abre novo ciclo com orçamento atual.
Reconciliação: leases expirados, outbox abandonada, entregas pendentes antigas sem progresso. Limitar frequência, usar locks e revalidar estado antes de republicar. DLQ deve ter alerta/log e procedimento operacional de inspeção; não reintroduzir cegamente mensagens inválidas.

## 08 | API e segurança

API administrativa: POST /api/v1/users; POST /api/v1/auth/login; POST /api/v1/auth/logout; GET/POST /api/v1/applications; PATCH /api/v1/applications/{id}; POST /api/v1/applications/{id}/keys; DELETE /api/v1/api-keys/{id}; GET/POST /api/v1/applications/{id}/endpoints; PATCH /api/v1/endpoints/{id}; POST /api/v1/endpoints/{id}/subscriptions; DELETE /api/v1/subscriptions/{id}.
Publicação: POST /api/v1/events com Authorization: Bearer <api-key>, Idempotency-Key e JSON {"type":"contract.approved","data":{"contract_id":1052}}. Resposta 202 com id, type, status=accepted e deliveries_created. Repetição equivalente retorna o mesmo identificador. 400 JSON inválido, 401 credencial inválida, 403 aplicação desativada, 409 conflito, 413 limite excedido, 503 indisponibilidade temporária do banco.
Histórico: GET /api/v1/events, GET /api/v1/events/{id}, GET /api/v1/events/{id}/deliveries, GET /api/v1/deliveries/{id}/attempts, POST /api/v1/deliveries/{id}/replay (202). Paginação e erros JSON consistentes; acesso cruzado retorna 404 como proposta. GET /health e /ready; readiness da API depende do banco, não necessariamente do broker.
Senhas: Argon2id ou bcrypt com parâmetros revisados; proposta inicial Argon2id via biblioteca x/crypto. Tokens administrativos opacos de alta entropia, expiração e revogação. API keys aleatórias de alta entropia, hash SHA-256 e exibição única. Segredo HMAC criptografado com AES-GCM e chave externa ao banco.
Webhook: corpo JSON estável com id, type, data, created_at; headers X-Event-ID, X-Delivery-ID, X-Webhook-Timestamp e X-Webhook-Signature. HMAC-SHA256 sobre timestamp + ponto + bytes exatos do corpo enviado; consumidor usa comparação constante, janela proposta de 5 min e deduplicação por delivery ID. Nova tentativa assina novamente. Replay conserva delivery ID; consumidor pode ignorar duplicata já processada, por design.
SSRF: HTTPS em produção, resolver DNS e validar todos os IPs, bloquear loopback, privados, link-local, metadata e destinos reservados; conectar ao IP validado preservando hostname/TLS; não seguir redirects nem proxies não autorizados. Exceção somente para webhook-mock em perfil de teste isolado. Limitar payload a 256 KiB e resposta a 4 KiB; omitir corpo de resposta por padrão; redigir URLs, tokens e payloads em logs. Rate limiting de login e publicação antes de exposição pública.

## 09 | Docker, código e operação

Containers planejados: api (8080), worker, publisher, maintenance, migrate (one-shot), postgres (5432 interno), rabbitmq (5672 interno; 15672 management local), webhook-mock (somente testes). Volumes persistentes para banco e broker; healthchecks e reconexão em execução. Imagens com versões fixadas e usuário não root na implementação. Segredos via ambiente local não commitado; produção via gerenciador de segredos.
Estrutura: cmd/{api,worker,publisher,maintenance,webhook-mock}; internal/{user,auth,application,apikey,endpoint,subscription,event,delivery,outbox}; internal/platform/{postgres,rabbitmq,config,security,observability}; internal/transport/http; migrations; tests/{integration,e2e}; docs/adr; prompts; scripts; frontend (futuro).
Bibliotecas propostas: net/http, encoding/json, database/sql com pgx, amqp091-go, golang-migrate, google/uuid, log/slog, crypto/hmac, crypto/aes, testing, httptest. Validar versões e licenças antes de adicionar. Interfaces pequenas próximas ao consumidor; composição explícita em main; evitar camadas artificiais copiadas de PHP.
Configuração: APP_ENV, APP_PORT, DB_HOST/PORT/NAME/USER/PASSWORD, RABBITMQ_HOST/PORT/USER/PASSWORD, WORKER_CONCURRENCY=5, WORKER_PREFETCH=5, WORKER_LEASE_SECONDS=60, OUTBOX_POLL_INTERVAL_MS=1000, OUTBOX_BATCH_SIZE=100, WEBHOOK_TIMEOUT_SECONDS=10, WEBHOOK_MAX_PAYLOAD_BYTES=262144, WEBHOOK_MAX_RESPONSE_BYTES=4096, RETRY_MAX_ATTEMPTS=6, RETRY_INITIAL_DELAY_SECONDS=30, RETRY_MULTIPLIER=2, RETRY_MAX_DELAY_SECONDS=3600, RETRY_JITTER_PERCENT=20, DATA_RETENTION_DAYS=30, CLEANUP_INTERVAL_HOURS=24, LOG_LEVEL=info, APP_ENCRYPTION_KEY.
Retenção em lotes, locks e revalidação antes da exclusão; excluir somente agregados terminais sem outbox pendente. Não excluir configurações referenciadas. Logs JSON com correlation_id, event_id, delivery_id, geração, tentativa e duração. Sem payloads e segredos. Métricas e tracing em etapa posterior.

## 10 | Qualidade e critérios de release

RNF: API não aguarda destino externo; eventos aceitos permanecem recuperáveis sob falhas previstas; workers escaláveis; segurança por padrão; documentação OpenAPI; execução reproduzível por Docker; CI com testes; logs estruturados; benchmarks reproduzíveis. Metas quantitativas de latência e throughput serão estabelecidas após baseline real, sem números inventados.
Testes unitários: validação de tipos, hash, HMAC, transições e retry; table-driven tests, httptest e relógio injetável quando útil. Integração: PostgreSQL real, constraints, transações, isolamento, concorrência, RabbitMQ real, confirms, mandatory returns, ACK e redelivery. E2E: publicar até webhook-mock, destinos múltiplos e ausência de assinantes.
Falhas obrigatórias: broker indisponível durante ingestão; publisher cai após confirm; worker cai antes/depois do envio; duplicidade; lease vencido; timeout após efeito externo; retry esgotado; replay concorrente; endpoint alterado/desativado; retenção concorrente; SSRF e acesso cruzado.
Comandos previstos: go test ./..., go test -race ./..., go vet ./..., go test -bench=. -benchmem ./...; Docker Compose para dependências e testes de integração. Nenhum benchmark ou teste da aplicação foi executado nesta fase de planejamento.
Definition of Done: critérios atendidos, testes relevantes executados, gofmt, vet, documentação atualizada, decisões justificadas, sem segredos ou dependências injustificadas. Release público só após autenticação, autorização, SSRF, limites, retenção, recuperação, documentação de operação e revisão de segurança.

## 11 | Backlog e aprendizado

US-001 / Foundation: Inicializar módulo Go, estrutura mínima, configuração e Docker Compose para PostgreSQL/RabbitMQ; healthchecks; validar dependências. Estudo: go modules, packages, erros. Aceite: go.mod válido; compose config válido; serviços saudáveis quando Docker disponível; sem lógica de negócio.
US-002 / Foundation: Criar migrations e conexão PostgreSQL. Estudo: database/sql, migrations. Aceite: Schema inicial versionado; up/down em banco descartável; constraints verificadas.
US-003 / Auth: Cadastrar usuários e armazenar senha com hash seguro. Estudo: handlers, structs, hashing. Aceite: Email normalizado único; senha nunca retornada; testes de duplicidade e validação.
US-004 / Auth: Login, logout, sessão e middleware administrativo. Estudo: context, middleware, tokens. Aceite: Credencial inválida rejeitada; token expira e revoga; testes de acesso.
US-005 / Management: CRUD de aplicações e isolamento por proprietário. Estudo: SQL, interfaces. Aceite: Usuário só acessa próprios recursos; desativação persistida.
US-006 / Management: Gerar e revogar API keys. Estudo: crypto/rand, hashing. Aceite: Chave exibida uma vez; inválidas/revogadas/expiradas rejeitadas.
US-007 / Management: Gerenciar endpoints e segredos; proteção SSRF. Estudo: URL, DNS, TLS, crypto. Aceite: Destinos proibidos bloqueados; segredo criptografado; testes de DNS e redirect.
US-008 / Management: Gerenciar assinaturas exatas. Estudo: constraints, validação. Aceite: Sem duplicidade; isolamento por aplicação; tipos válidos.
US-009 / Events: Publicar evento com idempotência e transação de fan-out. Estudo: transações, JSON. Aceite: 202 pós-commit; zero ou N destinos; duplicidade concorrente sem fan-out; 409 conflito; rollback integral.
US-010 / Messaging: Implementar publisher Outbox e topologia RabbitMQ. Estudo: AMQP, leases. Aceite: Confirms e returns tratados; broker indisponível preserva outbox; duplicidade recuperável.
US-011 / Delivery: Implementar HTTP sender e HMAC. Estudo: http.Client, crypto. Aceite: Assinatura verificável; timeout, limite e classificação testados; sem redirects.
US-012 / Delivery: Implementar worker, reserva e histórico. Estudo: goroutines, context. Aceite: ACK pós-commit; duplicidade obsoleta ignorada; token antigo não finaliza.
US-013 / Delivery: Agendar retries por Outbox. Estudo: time, backoff. Aceite: Retry sem bloquear worker; teto, jitter e orçamento testados; falha terminal registrada.
US-014 / Resilience: Worker pool, graceful shutdown e reconciliação. Estudo: channels, sync, signals. Aceite: Concorrência limitada; recuperar lease expirado e tarefa perdida; race detector.
US-015 / Resilience: DLQ e procedimento operacional. Estudo: AMQP, falhas. Aceite: Mensagem inválida isolada; sem loop infinito; recuperação documentada.
US-016 / Monitoring: Histórico paginado e replay. Estudo: SQL, estados. Aceite: Replay de FAILED abre um ciclo; preserva tentativas; destino atual registrado; acesso cruzado bloqueado.
US-017 / Maintenance: Retenção configurável. Estudo: lotes, locks. Aceite: Não apaga agregados ativos; preserva histórico recente; teste de concorrência.
US-018 / Quality: E2E, CI e documentação OpenAPI. Estudo: testing, integração. Aceite: Cenários críticos reproduzíveis; pipeline e contrato documentados.
US-019 / Observability: Benchmarks e métricas/tracing. Estudo: profiling, OTel. Aceite: Baseline publicado com ambiente e método; sem alegações não medidas.
US-020 / Frontend: Dashboard Angular após núcleo validado. Estudo: integração API. Aceite: Login, aplicações, destinos, eventos, entregas e replay; autorização mantida no servidor.

## 12 | Processo de desenvolvimento e referências

Uma história por vez. Antes de implementar, Codex lê AGENTS.md e documentação, explica conceito Go, propõe plano, lista arquivos e riscos. Após aprovação do plano pelo desenvolvedor, implementa somente a história, executa testes e relata resultados reais. Revisão humana antes de commit; branch por história; não iniciar próxima automaticamente.
ADRs: Go nativo; monorepo modular; PostgreSQL como fonte de verdade; RabbitMQ desde início; Transactional Outbox; at-least-once e idempotência; separação evento/entrega/tentativa; retries na Outbox; Docker; retenção; replay e endpoint atual; autenticação inicial e segurança; observabilidade incremental. Decisões técnicas complementares neste documento são propostas revisáveis.
Referências para estudo (links de documentação, não verificados nesta geração): https://go.dev/tour/ ; https://go.dev/doc/effective_go ; https://pkg.go.dev/std ; https://www.postgresql.org/docs/ ; https://www.rabbitmq.com/docs/reliability ; https://www.rabbitmq.com/docs/confirms ; https://docs.docker.com/compose/ ; https://www.standardwebhooks.com/ ; https://owasp.org/www-project-cheat-sheets/ .
Próximo passo: extrair o pacote, inicializar Git, abrir a pasta no Codex e usar prompts/US-001.md. O pacote contém planejamento e ferramentas auxiliares, não um backend já implementado.
