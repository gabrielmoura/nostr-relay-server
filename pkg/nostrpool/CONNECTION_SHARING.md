# Compartilhamento de conexões Nostr

## Introdução

`pkg/nostrpool` mantém uma conexão WebSocket supervisionada por URL normalizada e permite várias subscriptions sobre essa conexão. Isso permite que stream, ingestão e downloads executados no processo do servidor compartilhem o mesmo transporte.

## Conceitos principais

- **Pool:** gerencia relays, reconexões e encerramento do processo.
- **Relay:** representa a conexão persistente de uma URL.
- **Subscription:** representa um REQ independente; seu cancelamento envia CLOSE sem fechar o relay.
- **EOSE:** indica que o relay terminou de enviar os eventos armazenados para aquela subscription.

## Inicialização e configuração

O servidor inicializa `nostrpool` durante o startup, antes de iniciar stream, ingestão e workers de jobs. URLs de `stream.relays` e dos relays de ingestão habilitada são adicionadas no início. Quando ingest está habilitado, o `User-Agent` configurado para ingest é usado no handshake da conexão compartilhada. A inicialização também cria um pool vazio quando não há URLs, para que jobs possam adicionar relays posteriormente.

O pacote não requer variáveis de ambiente adicionais. `Pool.Add(url)` é idempotente e pode ser chamado quando um consumidor recebe uma URL que ainda não está no pool.

## Fluxo de funcionamento

1. O servidor cria o pool e conecta em segundo plano a cada relay configurado.
2. Cada consumidor adiciona uma subscription direcionada à URL com `Pool.Subscribe(ctx, filters, nostrpool.On(url))`.
3. O pool envia REQ pela conexão supervisionada já existente; se a conexão cair, o relay é reconectado e a subscription persistente é retomada.
4. Ingest mantém a subscription aberta durante a execução e encaminha os eventos ao sink durável.
5. Downloads paginados criam uma subscription por página e usam `CloseOnEOSE`; ao terminar a página, apenas aquela inscrição é encerrada. A conexão continua disponível para outros consumidores.
6. No shutdown, o servidor para ingestão, fecha o pool e então encerra os serviços restantes.

## Exemplos práticos

```go
pool := nostrpool.Default()
if _, err := pool.Add("wss://relay.example"); err != nil {
	return err
}

sub, err := pool.Subscribe(ctx, nostr.Filters{{Kinds: []int{1}}},

	nostrpool.On("wss://relay.example"),
	nostrpool.CloseOnEOSE(),
	nostrpool.EOSETimeout(0),
)
if err != nil {
	return err
}
defer sub.Close()

for delivery := range sub.Events() {
	process(delivery.Event)
}
```

`EOSETimeout(0)` desabilita EOSE sintético. Para um download finito, use um contexto com deadline para que uma falha do relay não seja interpretada como conclusão do histórico.

## Casos comuns

- **Stream contínuo:** use subscriptions de duração longa. Encerrar uma inscrição não encerra a conexão compartilhada.
- **Ingestão:** mantenha uma subscription por relay e deixe o pool cuidar da reconexão.
- **Download paginado:** crie uma subscription por página, limite-a ao relay correto e encerre-a em EOSE.
- **CLI standalone:** sem `nostrpool.Default()`, o download usa conexão própria, pois outro processo não pode reutilizar a conexão em memória do servidor.

## Troubleshooting

- **Nenhum relay selecionado:** confira a URL passada a `On(...)` e se ela foi adicionada ao pool.
- **Subscription não termina:** verifique se usa `CloseOnEOSE()` ou se o contexto tem deadline.
- **Download termina por deadline:** o relay não enviou EOSE a tempo; o resultado deve ser tratado como falha/incompleto.
- **Reconexões frequentes:** consulte os logs de `nostrpool` para erros de dial, CLOSED e backoff.

## Boas práticas

- Sempre forneça e cancele contextos no escopo correto.
- Feche subscriptions finitas após EOSE; não feche o relay compartilhado a partir de um consumidor.
- Use `On(url)` quando a operação for específica de um relay.
- Trate timeout e término da subscription separadamente de EOSE concluído.
- Deixe o pool fechar as conexões no shutdown do processo.

## Evolução futura

Pode-se adicionar métricas por consumidor/relay, limites configuráveis de subscriptions concorrentes e testes de integração com um relay WebSocket local para observar REQ/CLOSE e reconexão no transporte real.
