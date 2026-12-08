# nostrpool

Pool de relays [Nostr](https://github.com/nostr-protocol/nostr) em Go, com conexões supervisionadas, inscrições persistentes e publicação concorrente.

Requer **Go 1.24+**.

## Recursos

- Reconexão automática com backoff configurável e suspensão temporária de relays instáveis
- Canal por inscrição ou canal agregado do pool
- EOSE por relay e agregado
- Deduplicação, validação de ID e instância única por evento (Flyweight)
- Publicação com quórum, novas tentativas e AUTH (NIP-42)
- Relays somente leitura ou somente escrita, contagem (NIP-45) e observadores

## Instalação

```sh
go get github.com/gabrielmoura/nostr-relay-server/pkg/nostrpool
```

## Início rápido

```go
pool := nostrpool.New(ctx)
defer pool.Close()

if _, err := pool.Add("wss://nos.lol"); err != nil {
	return err
}
events, err := pool.Query(ctx, nostr.Filters{{Kinds: []int{1}, Limit: 10}})
```

Exemplo completo em [`example/main.go`](example/main.go): `go run ./pkg/nostrpool/example`.

## Relays

```go
pool.Add(url)                          // leitura e escrita
pool.Add(url, nostrpool.ReadOnly())    // ou WriteOnly()
pool.Add(url, nostrpool.RelaySigner(signer), nostrpool.RelayBackoff(b))
pool.WaitConnected(ctx, 2)             // aguarda 2 conexões
pool.Remove(url)
```

`Add` não bloqueia: a conexão acontece em segundo plano.

## Inscrições

Persistem até `Close()` ou o fim do `ctx`, reinscrevendo-se após quedas.

```go
sub, err := pool.Subscribe(ctx, filters, nostrpool.Label("feed"))
if err != nil {
	return err
}
defer sub.Close()

for d := range sub.Events() {
	fmt.Println(d.Relay, d.Stored, d.Event.ID)
}
```

| Método | Função |
|---|---|
| `Events()` | canal próprio, fechado ao encerrar |
| `EOSE()` | fecha quando os relays iniciais terminam o histórico, ou no timeout |
| `RelayEOSE()` | URL de cada relay que enviou EOSE (descarta se o buffer encher) |
| `Pending()` | relays ainda sem EOSE |
| `UpdateFilters(f)` | troca os filtros sem recriar o canal |
| `Done()`, `Err()` | término e causa |
| `Dropped()` | eventos descartados por estouro |

| Opção | Padrão |
|---|---|
| `On(urls...)` | todos os relays de leitura, inclusive futuros |
| `Buffer(n)` | 128 |
| `OnOverflow(p)` | `Block` (ou `DropNewest`, `DropOldest`) |
| `DedupSize(n)` | 8192 IDs; 0 desliga |
| `EOSETimeout(d)` | 10s; 0 desliga |
| `ResumeOverlap(d)` | 30s |
| `CloseOnEOSE()` | desligado |
| `ToAggregate()` | desligado |

### Canal agregado

```go
_, err := pool.Subscribe(ctx, notas, nostrpool.ToAggregate())
// trate err; repita para outros filtros
for d := range pool.Events() { // fecha somente em pool.Close()
	fmt.Println(d.SubID, d.Event.ID)
}
```

A deduplicação é por inscrição: o mesmo evento pode chegar por duas inscrições diferentes.

## Consultas

```go
events, err := pool.Query(ctx, filters)  // até o EOSE, mais novos primeiro
event, err := pool.QueryOne(ctx, filter) // ErrNotFound se vazio
counts := pool.Count(ctx, filters)       // resultado por relay
```

Se o `EOSETimeout` vencer, `Query` devolve o que recebeu, sem erro.

## Publicação

O evento deve estar assinado.

```go
report, err := pool.Publish(ctx, ev, nostrpool.MinAcks(2), nostrpool.To(urlA, urlB))
// err: quórum não atingido (errors.Is(err, nostrpool.ErrQuorum))
// report.Results: tentativas, duração e erro de cada relay

results, err := pool.PublishAsync(ctx, ev) // um resultado por vez
```

O quórum padrão é 1. Use `report.Failures()` para ver falhas parciais.

## Configuração

```go
pool := nostrpool.New(ctx,
	nostrpool.WithBackoff(nostrpool.Schedule{time.Second, 5 * time.Second, 30 * time.Second}),
	nostrpool.WithConfig(func(c *nostrpool.Config) {
		c.MaxAttempts = 10
		c.PublishTimeout = 8 * time.Second
	}),
)
```

| Campo | Padrão |
|---|---|
| `Backoff` | exponencial de 500ms a 1min, jitter de 20% |
| `DialTimeout` | 7s |
| `MaxAttempts` | 5 (0 = nunca suspende) |
| `Cooldown` | 5min |
| `StableAfter` | 30s |
| `PublishTimeout` / `PublishAttempts` | 5s / 3 |
| `AggregateBuffer` | 256 |

Outras opções: `WithHeader`, `WithSigner`, `WithObserver`, `WithDialer`, `WithAggregateBuffer`.

## Observabilidade

```go
remove := pool.Observe(nostrpool.ObserverFunc(func(n nostrpool.Notification) {
	log.Println(n.Kind, n.Relay, n.Message, n.Err)
}))
defer remove()

stats := pool.Stats() // estado por relay e contadores
```

Observadores são síncronos: não bloqueie dentro deles.

## Baixo nível

```go
r, ok := pool.Relay(url)
if !ok {
	return nostrpool.ErrNoRelays
}
conn, err := r.Await(ctx) // bloqueia até conectar
r.Publish(ctx, ev)
r.Auth(ctx)
r.Reconnect()
r.Status()

if c, ok := conn.(*nostrpool.GoNostrConn); ok {
	raw := c.Raw() // *nostr.Relay; a referência vale só até a próxima queda
	_ = raw
}
```

Para outro transporte (Tor, mocks, outra biblioteca), implemente `Dialer` e `Conn`.

## API singleton (compatibilidade)

```go
err := nostrpool.Init(ctx, urls)        // relays com falha seguem tentando
ch, err := nostrpool.Subscribe(filters) // entrega por 10s e fecha
err = nostrpool.Publish(&ev)            // erro se qualquer relay falhar
stats := nostrpool.Stats()
p := nostrpool.Default()                // acesso à API completa
```

`Init` usa `config.Cfg` do projeto; chame-o após carregar a configuração.

## Cuidados

- `*nostr.Event` recebido é compartilhado: **não modifique**; copie antes.
- Com `Block`, um consumidor lento segura a inscrição. No canal agregado, afeta todas as que o usam.
- A retomada usa `since`: eventos com `created_at` anterior à folga, publicados durante uma queda, podem se perder.
- Inscrições com filtros iguais compartilham a conexão, mas cada uma envia seu próprio `REQ`.
- [go-nostr](https://github.com/nbd-wtf/go-nostr) está arquivado desde janeiro de 2026 e tem uma corrida conhecida no fechamento da conexão.

## Licença

MIT.