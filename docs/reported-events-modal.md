# Reports do evento: contexto e navegação

## Objetivo

Manter o modal de reports legível enquanto oferece contexto do evento alvo e acesso direto aos eventos Nostr envolvidos.

## Componentes e dados

- `ReportedEventsPage` permanece o componente de página e orquestra `useEventReports`.
- O evento alvo vem de `ReportedEventItem.target_event`, já retornado pela consulta de eventos reportados.
- Cada `EventReport` fornece `report_event_id`, conteúdo do motivo, tipo, autor e data.
- A camada Apollo e o contrato GraphQL não mudam.

## Apresentação e navegação

- O resumo do evento alvo mostra autor, kind, data e identificador; conteúdo e tags ficam em uma seção expansível.
- Cada report tem um link para `/events/$eventId` usando `report_event_id`, abrindo o evento NIP-56 que gerou o report.
- O resumo do alvo também pode abrir `/events/$eventId` usando o identificador do evento reportado.
- A informação longa deve quebrar linha e permanecer em área rolável; não aumentar permanentemente a densidade do modal.

## Estados e validação

O carregamento, erro, retry e estado vazio dos reports continuam sob `useEventReports`. Validar `pnpm --dir infra/dash run typecheck` e `pnpm --dir infra/dash build`.
