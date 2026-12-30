# EventBridge (nome provisório)

Motor open source de entrega confiável de webhooks em Go. O projeto inclui o ambiente local com PostgreSQL e RabbitMQ, a configuração da conexão e as migrations SQL versionadas.

## Preparar o ambiente local

Execute os comandos na raiz do repositório com Bash, Docker Engine e Docker Compose. As ferramentas Go rodam em contêineres temporários com o UID e o GID locais.

Na primeira execução, confira se o nome de projeto `eventbridge` e a porta TCP `15672` estão livres. No Linux, use os comandos abaixo.

```bash
docker compose ls --all --filter name=eventbridge
ss -H -ltn '( sport = :15672 )'
```

Crie o arquivo local `.env` a partir do modelo. O Git ignora esse arquivo.

```bash
(
  umask 077
  cp -n .env.example .env
)
```

Edite o `.env` e preencha `DB_PASSWORD`, `RABBITMQ_PASSWORD` e `DB_TEST_PASSWORD` com três senhas aleatórias distintas. Se já tiver um `.env` da US-001, acrescente apenas a senha de teste e preserve as credenciais dos volumes existentes. Para validar o Compose sem exibir os valores, use `docker compose config --quiet`.

## Configurar a conexão PostgreSQL

`config.LoadDatabase()` lê `DB_HOST`, `DB_PORT`, `DB_NAME`, `DB_USER` e `DB_PASSWORD` do ambiente do processo. O Compose fornece essas variáveis ao migrador. A configuração completa de `config.Load()` também exige as variáveis da aplicação e do RabbitMQ.

O serviço de desenvolvimento usa `postgres:5432` dentro de `eventbridge_backend`. As sessões usam UTC. O driver exige TLS com verificação do servidor (`verify-full`) fora dos pares locais `development/postgres` e `test/postgres-test`. Esses dois serviços usam autenticação por senha nas redes Docker do projeto.

Os limites abaixo são valores iniciais **por processo**. Variáveis ausentes usam os padrões. Valores vazios ou inválidos interrompem a inicialização.

| Variável | Padrão | Validação |
| --- | --- | --- |
| `DB_MAX_OPEN_CONNS` | `10` | Inteiro positivo |
| `DB_MAX_IDLE_CONNS` | `2` | Inteiro entre zero e o limite de conexões abertas |
| `DB_CONN_MAX_IDLE_TIME` | `5m` | Duração positiva de ociosidade |
| `DB_CONN_MAX_LIFETIME` | `30m` | Duração positiva de vida da conexão |
| `DB_PING_TIMEOUT` | `5s` | Duração positiva para a verificação inicial |

Use unidades de `time.ParseDuration`, como `750ms`, `5s` ou `30m`. O limite de conexões abertas inclui as ociosas. Ao dimensionar o banco, considere a soma dos limites de todos os processos.

## Baixar dependências e executar testes unitários

Na primeira execução ou após alterar `go.mod` ou `go.sum`, preencha os caches do checkout.

```bash
bash scripts/check.sh deps
bash scripts/check.sh
```

O modo `deps` acessa o proxy e o serviço de checksums do Go por uma rede temporária. O contêiner `golang:1.27.5-trixie` recebe os fontes e os arquivos do módulo em modo somente leitura. Os caches ficam em `.cache/go-build` e `.cache/go-mod`.

O modo padrão (`unit`) executa `go mod tidy -diff`, `go mod verify`, a checagem com `gofmt`, `go build ./...`, `go vet`, `go test ./...` e `go test -race ./...` sem rede. Também analisa o código de integração com `go vet -tags=integration`. A validação do Compose ocorre no host. Os serviços podem ficar parados durante essas verificações.

## Executar testes de integração

```bash
bash scripts/check.sh integration
```

Cada execução cria um projeto `eventbridge-it-<id>` com rede interna, PostgreSQL 18 em `tmpfs` e banco `eventbridge_test`. O script injeta `DB_TEST_PASSWORD` como senha desse banco. A rede é exclusiva da execução, sem portas publicadas ou volumes de desenvolvimento.

A suíte roda com `go test -tags=integration -count=1 -v ./tests/integration/...`. Ela verifica o pool, o prazo do ping, a autenticação, os tipos e as constraints de `users`. Exercita o ciclo `up → up → down → up` e usa uma linha de teste para comprovar que o rollback recusa uma tabela ocupada.

O script remove o projeto descartável após a execução. Se a suíte falhar e `version` confirmar `dirty=true`, ele preserva o banco para diagnóstico e informa o nome do projeto. O caso de falha controlada no fim da suíte verifica o estado `dirty` antes da limpeza.

## Iniciar os serviços

```bash
docker compose up -d --wait --wait-timeout 120
docker compose ps
```

O Compose cria a rede `eventbridge_backend` e os volumes `eventbridge_postgres_data` e `eventbridge_rabbitmq_data`. O PostgreSQL 18 usa o volume em `/var/lib/postgresql` e grava os dados em `/var/lib/postgresql/18/docker`. O RabbitMQ usa `/var/lib/rabbitmq` e mantém o hostname `rabbitmq` para preservar a identidade do nó.

Os dois serviços devem aparecer como `healthy`. A rede do projeto oferece `postgres:5432` e `rabbitmq:5672`. A única porta publicada no host é a do [painel do RabbitMQ](http://127.0.0.1:15672/). Entre com `RABBITMQ_USER` e `RABBITMQ_PASSWORD` do `.env`.

Para testar o acesso ao banco por TCP e consultar o estado do broker, execute os comandos abaixo. A consulta deve retornar `1`.

```bash
docker compose exec -T postgres sh -ec 'PGPASSWORD="$POSTGRES_PASSWORD" psql -X -w -qAt -h 127.0.0.1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT 1"'
docker compose exec -T rabbitmq rabbitmq-diagnostics -q check_running
docker compose exec -T rabbitmq rabbitmq-diagnostics -q check_port_listener 5672
```

Para parar os serviços e preservar os dados, use `docker compose stop`. Para retomá-los, repita o comando `up` acima.

## Consultar e aplicar migrations

Com o cache de dependências preparado e o PostgreSQL de desenvolvimento saudável, use o serviço `migrate` do perfil `tools`. O parâmetro `--user` permite gravar no cache com seu UID e GID. O comando `version` consulta o estado e `up` aplica as versões pendentes.

```bash
docker compose run --rm --no-deps -T --user "$(id -u):$(id -g)" migrate version
docker compose run --rm --no-deps -T --user "$(id -u):$(id -g)" migrate up
docker compose run --rm --no-deps -T --user "$(id -u):$(id -g)" migrate version
```

O primeiro `up` cria `public.users` e registra a versão 1. Uma segunda execução sem mudanças retorna `no_change=true`. A versão `-1` representa a ausência de uma versão aplicada. Consulte sempre o campo `dirty` junto com o número.

`down` reverte uma versão por vez e é exercitado pelo modo `integration`. O migrador verifica o ambiente, o host, a porta, o banco, o usuário e o identificador da execução configurado no servidor. A migration bloqueia `users`, verifica se está vazia e usa `DROP TABLE ... RESTRICT` na mesma transação.

Se `version` indicar `dirty=true`, preserve o banco para diagnóstico e confira o SQL da migration e o estado real do esquema. O migrador bloqueia novas alterações nesse estado. A correção exige revisão humana.

Os arquivos em `migrations/` são incorporados ao comando com `go:embed`. Para evoluir o esquema, acrescente uma nova versão em vez de editar uma migration já aplicada.

## Desenvolvimento

Leia [AGENTS.md](AGENTS.md) e trabalhe em uma história por vez. Consulte a [especificação](docs/specification.md), o [backlog](docs/backlog.md), o [roteiro de estudo](docs/learning-roadmap.md) e as [decisões arquiteturais](docs/adr/).

Licença [MIT](LICENSE). O nome EventBridge é provisório por coincidir com o de um produto da AWS.
