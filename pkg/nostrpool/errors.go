package nostrpool

import (
	"errors"
	"strings"
)

var (
	ErrMaxConnectFailure    = errors.New("máximo de erros ao conectar")
	ErrPollNotInitialized   = errors.New("pool não inicializado, chame Init() primeiro")
	ErrNotRelayConnected    = errors.New("nenhum relay conectado")
	ErrNotRelayConnectedAll = errors.New("falha ao conectar a todos os relays")
	ErrPoolClosed           = errors.New("pool encerrado")
	ErrRelayClosed          = errors.New("relay removido do pool")
	ErrNoRelays             = errors.New("nenhum relay elegível")
	ErrQuorum               = errors.New("quórum de publicação não atingido")
	ErrUnconfirmed          = errors.New("conexão caiu antes da confirmação do relay")
	ErrRelaysClosedSub      = errors.New("todos os relays recusaram a inscrição")
	ErrNotFound             = errors.New("evento não encontrado")
	ErrNoSigner             = errors.New("relay exige autenticação e não há signer")
)

// RejectedError indica que o relay respondeu OK=false. A conexão está sã.
type RejectedError struct{ Reason string }

func (e *RejectedError) Error() string { return "rejeitado pelo relay: " + e.Reason }

// Prefixos padronizados do NIP-01/NIP-42.
func authRequired(reason string) bool { return strings.HasPrefix(reason, "auth-required:") }

func transient(reason string) bool {
	return strings.HasPrefix(reason, "rate-limited:") || strings.HasPrefix(reason, "error:")
}

func terminal(reason string) bool {
	for _, p := range []string{"blocked:", "invalid:", "restricted:", "unsupported:", "pow:"} {
		if strings.HasPrefix(reason, p) {
			return true
		}
	}
	return false
}
