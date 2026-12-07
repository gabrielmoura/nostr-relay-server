package event

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gabrielmoura/nostr-relay-server/config"
	"github.com/gabrielmoura/nostr-relay-server/infra/handler/auth"
	"github.com/gabrielmoura/nostr-relay-server/infra/ingestion"
	"github.com/gabrielmoura/nostr-relay-server/infra/log"
	"github.com/gabrielmoura/nostr-relay-server/infra/metrics"
	nostr_custom "github.com/gabrielmoura/nostr-relay-server/infra/nostr-custom"
	"github.com/gabrielmoura/nostr-relay-server/internal/dmimport"
	"github.com/gabrielmoura/nostr-relay-server/internal/dto"
	policies "github.com/gabrielmoura/nostr-relay-server/internal/policies"
	"github.com/gabrielmoura/nostr-relay-server/internal/security"
	"github.com/nbd-wtf/go-nostr"
	"go.uber.org/zap"
)

type DecodeError struct {
	Err error
}

func (e *DecodeError) Error() string {
	return "failed to decode event: " + e.Err.Error()
}

func processEvent(ws *dto.WsServer, evt *nostr.Event) string {
	if evt == nil {
		return "failed to decode event: missing payload"
	}
	if ws.Inbox {
		return processInboxEvent(ws, evt)
	}
	if config.Cfg.Ws.RequireAuthForEvent() && ws.Authed == "" {
		auth.SendAuthChallenge(ws)
		rejectEvent(ws, evt, "auth-required: this relay requires NIP-42 authentication before EVENT")
		return ""
	}

	ctx := ws.Ctx
	if security.S != nil {
		var reject bool
		var reason string
		ctx, reject, reason = security.S.ValidateEvent(ctx, ws, evt)
		if reject {
			rejectEvent(ws, evt, reason)
			return ""
		}
	}

	// NIP-70: Protected Events — events carrying the ["-"] tag may only be
	// published by their author. When the client has not yet authenticated
	// we trigger the NIP-42 AUTH flow so it can retry after authenticating.
	if reject, reason := policies.P.RejectProtectedEvent(evt, ws.Authed); reject {
		if ws.Authed == "" {
			auth.SendAuthChallenge(ws)
		}
		rejectEvent(ws, evt, reason)
		return ""
	}

	if config.Cfg.DMImport.Enabled && dmimport.IsImportKind(evt.Kind) {
		if ws.Authed == "" {
			auth.SendAuthChallenge(ws)
			rejectEvent(ws, evt, "auth-required: DM import requires NIP-42 authentication")
			return ""
		}
		admission, admitted := dmimport.Authorize(ws.Authed, evt)
		if !admitted {
			rejectEvent(ws, evt, "restricted: authenticated pubkey is not involved in this DM event")
			return ""
		}
		if ws.DMImportAllow == nil || !ws.DMImportAllow(ws.Authed+"|"+ws.RemoteIP) {
			rejectEvent(ws, evt, "rate-limited: DM import rate limit exceeded")
			return ""
		}
		if len(evt.Serialize()) > config.Cfg.DMImport.MaxEventBytes {
			rejectEvent(ws, evt, "restricted: DM import event exceeds configured size")
			return ""
		}
		if reject, reason := policies.P.ValidateDMImportEvent(ctx, evt); reject {
			rejectEvent(ws, evt, reason)
			return ""
		}
		importCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		receipt, ok := ingestion.PushDMImport(importCtx, evt, admission)
		if !ok || receipt.Reason != "" {
			reason := receipt.Reason
			if reason == "" {
				reason = "error: DM import failed"
			}
			rejectEvent(ws, evt, reason)
			return ""
		}
		ws.Send(dmImportOK(evt.ID, receipt))
		return ""
	}

	if reject, reason := policies.P.ValidateIncomingEvent(ctx, evt); reject {
		rejectEvent(ws, evt, reason)
		return ""
	}

	// A content-discovery request is a normal signed event. Validate and
	// persist it before starting the bounded read-only discovery work.
	if evt.Kind == nostr_custom.KindContentDiscovery {
		if hasTag(evt.Tags, "-") || hasDiscoveryEncryption(evt.Tags) {
			rejectEvent(ws, evt, "unsupported: private discovery requests are not supported")
			return ""
		}
		if _, err := parseDiscoveryRequest(evt); err != nil {
			rejectEvent(ws, evt, "invalid: "+err.Error())
			return ""
		}
		if !reserveDiscovery(evt) {
			rejectEvent(ws, evt, "rate-limited: discovery service is busy")
			return ""
		}
		durableCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		workCtx := context.WithoutCancel(ctx)
		receipt, accepted, queued := ingestion.PushDurableWithCompletion(durableCtx, evt, func(result ingestion.Receipt) {
			if result.Inserted || result.Duplicate {
				startDiscovery(workCtx, evt)
			} else {
				releaseDiscovery(evt.ID)
			}
		})
		cancel()
		if !queued {
			releaseDiscovery(evt.ID)
		}
		if !accepted {
			rejectEvent(ws, evt, receipt.Reason)
			return ""
		}
		if receipt.Duplicate {
			ws.Send(nostr.OKEnvelope{EventID: evt.ID, OK: true, Reason: "duplicate: event already exists"})
			return ""
		}
		ws.Send(nostr.OKEnvelope{EventID: evt.ID, OK: true})
		return ""
	}

	if handled := handleSpecialEvent(ws, evt); handled {
		return ""
	}

	// Cordn requests are signed ContextVM events addressed to this relay. They
	// are handled only after the normal identity and policy checks, and remain
	// ephemeral: no coordinator request enters Nostr event ingestion.
	if handleCordnEvent(ws, evt) {
		return ""
	}

	runEventSideEffects(ws, evt)

	enqueueEvent(ws, evt, ingestion.Push)
	return ""
}

// processInboxEvent accepts private-message envelopes without requiring NIP-42
// for publication. Reads are authenticated and owner-scoped by the inbox policy.
func processInboxEvent(ws *dto.WsServer, evt *nostr.Event) string {
	ctx := ws.Ctx
	if security.S != nil {
		var reject bool
		var reason string
		ctx, reject, reason = security.S.ValidateEvent(ctx, ws, evt)
		if reject {
			rejectEvent(ws, evt, reason)
			return ""
		}
	}
	if reject, reason := policies.P.ValidateInboxEvent(ctx, evt); reject {
		rejectEvent(ws, evt, reason)
		return ""
	}
	enqueueEvent(ws, evt, ingestion.PushInbox)
	return ""
}

func dmImportOK(eventID string, receipt ingestion.Receipt) nostr.OKEnvelope {
	reason := ""
	if receipt.Duplicate {
		reason = "duplicate: event already exists"
	}
	return nostr.OKEnvelope{EventID: eventID, OK: true, Reason: reason}
}

// ProcessOneShot executes EVENT validation and ingestion without a WebSocket
// connection or listener. It is used by finite HTTP transports such as NIP-FE.
func ProcessOneShot(ctx context.Context, authed string, evt *nostr.Event) []any {
	ws := &dto.WsServer{
		Ctx:        ctx,
		Authed:     authed,
		ChanSender: make(chan any, 2),
	}
	_ = processEvent(ws, evt)
	frames := make([]any, 0, len(ws.ChanSender))
	for len(ws.ChanSender) > 0 {
		frames = append(frames, <-ws.ChanSender)
	}
	return frames
}

func handleSpecialEvent(ws *dto.WsServer, evt *nostr.Event) bool {
	switch {
	case evt.Kind == nostr.KindNostrConnect:
		_ = handleNostrConnect(ws, evt)
		return true
	case evt.Kind == nostr.KindDeletion:
		_ = handleDeletionEvent(ws, *evt)
		return true
	case evt.Kind == nostr_custom.KindVanish:
		_ = handleDeletionVanishEvent(ws, *evt)
		return true
	default:
		return false
	}
}

func runEventSideEffects(ws *dto.WsServer, evt *nostr.Event) {
	if evt.Kind == nostr.KindProfileMetadata {
		handleProfile(ws, evt)
	}
	if evt.Kind == nostr.KindReporting {
		reportingEvent(ws.Ctx, *evt)
	}
}

func enqueueEvent(ws *dto.WsServer, evt *nostr.Event, push func(*nostr.Event) bool) bool {
	if push(evt) {
		metrics.NostrEventsAcceptedTotal.Inc()
		log.Logger.Debug("event queued for ingestion", zap.String("event_id", evt.ID), zap.Int("kind", evt.Kind))
		ws.Send(nostr.OKEnvelope{EventID: evt.ID, OK: true})
		return true
	}

	ws.Send(nostr.OKEnvelope{EventID: evt.ID, OK: false, Reason: "error: ingestion queue is full"})
	return false
}

func rejectEvent(ws *dto.WsServer, evt *nostr.Event, reason string) {
	if evt != nil && strings.Contains(reason, "signature") {
		metrics.NostrRelayEventSignatureFailures.Inc()
	}
	if evt == nil {
		ws.Send(nostr.NoticeEnvelope(reason))
		return
	}
	ws.Send(nostr.OKEnvelope{EventID: evt.ID, OK: false, Reason: reason})
}

func wrapErr(prefix string, err error) error {
	if err == nil {
		return nil
	}
	return errors.New(prefix + ": " + err.Error())
}
