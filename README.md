# EventBridge (nome provisório)

Motor open source de entrega confiável de webhooks em Go. A US-001 reúne o módulo Go, o pacote de configuração e o ambiente local com PostgreSQL e RabbitMQ.

## Preparar o ambiente local

Execute os comandos na raiz do repositório com Bash, Docker Engine e Docker Compose. O script de testes pode usar o Go em um contêiner temporário.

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

Edite o `.env` e preencha `DB_PASSWORD` e `RABBITMQ_PASSWORD` com senhas aleatórias distintas. Os serviços usam essas credenciais na inicialização dos volumes. Para validar o Compose sem exibir os valores, use `docker compose config --quiet`.

## Executar as verificações

```bash
bash scripts/check.sh
```

O script usa o Go local quando disponível. Caso contrário, executa `golang:1.27.5-trixie` com o UID e o GID locais, sem rede. O contêiner recebe `go.mod` e `internal/` em modo somente leitura. Os caches persistentes de compilação e módulos ficam em `.cache/go-build` e `.cache/go-mod` neste checkout.

O script verifica o módulo, a formatação com `gofmt`, a compilação, `go vet ./...`, `go test ./...` e `go test -race ./...`. A validação do Compose ocorre no host. Os testes unitários usam `t.Setenv` e podem rodar com os serviços parados.

O pacote `internal/platform/config` lê as variáveis do processo em `config.Load()`. O Compose usa `.env` para preencher as variáveis dos serviços. O pacote exige `APP_ENV`, `APP_PORT`, `LOG_LEVEL` e os campos `DB_*` e `RABBITMQ_*` do modelo. As portas devem estar entre 1 e 65535.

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

## Desenvolvimento

Leia [AGENTS.md](AGENTS.md) e trabalhe em uma história por vez. Consulte a [especificação](docs/specification.md), o [backlog](docs/backlog.md), o [roteiro de estudo](docs/learning-roadmap.md) e as [decisões arquiteturais](docs/adr/).

Licença [MIT](LICENSE). O nome EventBridge é provisório por coincidir com o de um produto da AWS.
