# ticketsystem

API em Go que implementa a parte de back-end do desafio de system design
[**Ticketmaster — Hello Interview**](https://www.hellointerview.com/learn/system-design/problem-breakdowns/ticketmaster).

## Sobre a autoria

Praticamente todo o código deste repositório foi **escrito à mão por mim**
(`hand‑crafted`), como exercício deliberado para aprender Go. O uso de IA
ficou restrito a dois papéis bem definidos:

- **Tomada de decisão / revisão** — discutir trade‑offs de design, idioms da
  linguagem, interpretação de erros de lint e CI.
- **Geração de testes** — a IA foi usada para rascunhar casos de teste (e
  explicar o porquê de cada um), que então foram revisados, ajustados e
  comitados por mim.

Nenhum handler, service, repositório, middleware ou configuração de infra
foi gerado de ponta a ponta por IA. Quando houve ajuda, ela veio como
sugestão pontual, não como “entrega pronta”.

## Objetivo do projeto

1. **Aprender Go construindo uma API real** — não um `hello world` de
   tutorial, e sim um sistema com várias camadas, concorrência, integração
   com serviços externos e testes de verdade.
2. **Reforçar fundamentos da linguagem** — interfaces, erros com `errors.Is`
   / `errors.As`, `context.Context`, goroutines, channels, testes com
   `testing` e `testcontainers`, etc.
3. **Resolver o desafio Ticketmaster do Hello Interview** como estudo
   prático de system design: eventos com muitos assentos, reservas
   concorrentes, expiração de reservas não confirmadas, autenticação, e
   separação clara entre caminho de leitura e de escrita.

## Stack

- **Go** (`go 1.26`)
- **Gin** — roteamento HTTP
- **GORM** + **PostgreSQL 18** — persistência
- **AWS SQS** (via `aws-sdk-go-v2`) — fila para expiração assíncrona de
  reservas pendentes; em desenvolvimento rodo contra **LocalStack**
- **JWT RSA** (`golang-jwt`) — autenticação baseada em chave assimétrica
- **testcontainers-go** — testes de integração com Postgres e LocalStack
  reais em contêiner
- **golangci-lint v2** — lint no CI
- **Docker / Docker Compose** — ambiente local

## Estrutura do repositório

```
cmd/api/              # entrypoint e wiring (DI manual)
internal/
  domain/             # modelos de negócio e erros de domínio
  repository/         # acesso a dados (GORM)
  service/            # regras de negócio + consumer SQS + expiração
  handler/            # handlers HTTP (Gin) e mapeamento de erros
  middlewares/        # autenticação JWT e checagem de scope
  routes/             # registro dos grupos de rotas
  auth/               # claims JWT
  aws/                # client SQS e gerenciamento de fila
  database/           # setup do GORM
  logger/             # slog configurado
  testutil/           # helpers de teste
```

## O que foi implementado

### Domínio e API HTTP

- **Eventos**: criação, listagem paginada, busca por id, listagem de
  assentos e listagem de assentos por status.
- **Reservas (Bookings)**: criação (segura contra duplo booking), consulta,
  confirmação e rejeição, com transições de estado controladas
  (`PENDING → CONFIRMED / REJECTED / EXPIRED / CANCELED`).
- **Usuários**: cadastro público; bootstrap de admin em endpoint
  `/setup-admin` que se auto‑desabilita depois do primeiro admin.
- **Aplicações (Client Credentials)**: cadastro de aplicações com escopos,
  para permitir que serviços externos (ex.: um gateway de pagamento)
  consumam a API.
- **Auth**: endpoint `/auth/token` emite JWT RSA com `scopes`, `roles` e
  `user_id` como claims. Middleware valida assinatura, expiração e escopo
  requerido por rota.
- **RFC 7807** (Problem Details): todos os erros respondem no formato
  `application/problem+json`, com mapeamento centralizado de erros de
  domínio → `APIError` em `internal/handler/error.go`.

### Concorrência e integridade

- **Transactional Update** no repositório de bookings/seats, garantindo que
  um assento não possa ser reservado por dois usuários simultaneamente.
- **Expiração assíncrona de reservas** via SQS: ao criar um `Booking`
  `PENDING`, uma mensagem com delay é publicada na fila; um `Consumer`
  com worker pool (goroutines + channels) consome essas mensagens e
  expira a reserva caso ainda não tenha sido confirmada.

### Infra e testes

- `docker-compose.yml` sobe Postgres + LocalStack para desenvolvimento.
- Testes **unitários** cobrem services, handlers, middlewares e rotas,
  com stubs manuais em vez de mocks gerados.
- Testes de **integração** (atrás da build tag `integration`) usam
  `testcontainers-go` com Postgres e LocalStack reais — inclusive para
  validar o `QueueManager` do SQS e o fluxo completo do consumer.
- `Makefile` com targets para `run`, `build`, `test`, `test-integration`,
  `cover`, `cover-all`, `lint`, `fmt`, `up`, `down`.
- Pipeline de **CI** no GitHub Actions executando build, testes e
  `golangci-lint v2`.

## O que ainda falta (em relação ao brief do Hello Interview)

O escopo do desafio original é bem amplo; o que ficou de fora
conscientemente, para outra etapa do estudo:

- **Busca de eventos em larga escala** — não há integração com Elasticsearch
  ou similar; a listagem hoje é via Postgres paginado.
- **Caching** — não existe camada de cache (Redis/CDN) nem para catálogo
  nem para seat map; toda leitura bate no banco.
- **Seat hold distribuído** — a proteção contra double booking hoje depende
  da transação no Postgres. Um cenário real de alta concorrência
  (ex.: show de um artista grande) exigiria algo como locks em Redis ou
  particionamento por evento, que não foi implementado.
- **Virtual waiting room** — fila de espera para eventos muito disputados,
  descrita no brief, não foi implementada.
- **Integração real com gateway de pagamento** — existe o conceito de
  aplicação cliente com escopo `bookings:confirm` (que um gateway usaria
  para confirmar a reserva), mas nenhum provedor real está conectado.
- **Observabilidade completa** — hoje há logs estruturados (`slog`); não há
  métricas (Prometheus) nem tracing distribuído.
- **Rate limiting** — não implementado.
- **Front-end** — o projeto é apenas back-end; não há UI.

Esses pontos estão listados mais como roadmap de estudo do que como
dívida: cada um é um tópico de system design que pretendo atacar
individualmente.

## Rodando localmente

Pré‑requisitos: Go 1.26+, Docker, Docker Compose.

```bash
# 1. Sobe Postgres + LocalStack
make up

# 2. Variáveis de ambiente — copie e ajuste um .env (JWT_PRIVATE_KEY_PATH,
#    JWT_PUBLIC_KEY_PATH, JWT_EXPIRES_IN, AWS_SQS_NAME, credenciais de
#    LocalStack, DSN do Postgres, etc.). As chaves RSA de exemplo estão
#    em publicKey.pem / rsaPrivateKey.pem (apenas para desenvolvimento).

# 3. Roda a API
make run
```

Testes:

```bash
make test               # unitários
make test-integration   # unitários + integração (sobe containers)
make cover              # cobertura dos unitários
make lint               # golangci-lint
```

## Licença

Projeto pessoal de estudo, sem licença formal — sinta‑se livre para ler
o código como referência.
