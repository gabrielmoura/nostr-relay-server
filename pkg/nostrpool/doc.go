// Package nostrpool mantém conexões supervisionadas com vários relays Nostr.
//
// Alto nível:  New, Add, Subscribe, Query, QueryOne, Publish, PublishAsync, Count, Events.
// Baixo nível: Relay (Await, Publish, Auth, Count, Reconnect), Conn, Dialer, Backoff.
//
// Os *nostr.Event entregues são compartilhados (Flyweight): trate-os como
// imutáveis e copie antes de alterar.
//
// Requer Go 1.24+ (pacote weak e runtime.AddCleanup).
package nostrpool
