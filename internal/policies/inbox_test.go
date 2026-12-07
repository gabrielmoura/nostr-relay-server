package policies

import (
	"context"
	"database/sql"
	"testing"

	infradb "github.com/gabrielmoura/nostr-relay-server/infra/db"
	"github.com/gabrielmoura/nostr-relay-server/internal/db"
	"github.com/gabrielmoura/nostr-relay-server/internal/dto"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/nbd-wtf/go-nostr"
)

func TestValidateInboxEventAcceptsRelayVisiblePrivateMessageKinds(t *testing.T) {
	installInboxPolicyDB(t)
	p := Policies{Config: newTestPolicyConfig()}

	for _, event := range []nostr.Event{
		{Kind: nostr.KindEncryptedDirectMessage, Tags: nostr.Tags{{"p", testPrivKey}}},
		{Kind: KindGiftWrap, Tags: nostr.Tags{{"p", testPrivKey}}},
		{Kind: KindEphemeralGiftWrap, Tags: nostr.Tags{{"p", testPrivKey}}},
		{Kind: KindDMRelayList},
	} {
		signed := mustSignEvent(t, event)
		reject, reason := p.ValidateInboxEvent(context.Background(), signed)
		if reject {
			t.Fatalf("kind %d rejected: %s", event.Kind, reason)
		}
	}
}

func TestValidateInboxEventRejectsNonPrivateMessageKind(t *testing.T) {
	installInboxPolicyDB(t)
	p := Policies{Config: newTestPolicyConfig()}
	event := mustSignEvent(t, nostr.Event{Kind: nostr.KindTextNote, Content: "public"})

	reject, reason := p.ValidateInboxEvent(context.Background(), event)
	if !reject || reason == "" {
		t.Fatalf("non-DM kind accepted: reject=%v reason=%q", reject, reason)
	}
}

func TestValidateInboxEventRequiresRecipientTag(t *testing.T) {
	installInboxPolicyDB(t)
	p := Policies{Config: newTestPolicyConfig()}

	for _, event := range []nostr.Event{
		{Kind: nostr.KindEncryptedDirectMessage},
		{Kind: KindGiftWrap},
		{Kind: KindEphemeralGiftWrap},
		{Kind: KindGiftWrap, Tags: nostr.Tags{{"p", "a"}, {"p", "b"}}},
	} {
		signed := mustSignEvent(t, event)
		reject, _ := p.ValidateInboxEvent(context.Background(), signed)
		if !reject {
			t.Fatalf("kind %d without exactly one recipient was accepted", event.Kind)
		}
	}
}

func TestValidateInboxFilters(t *testing.T) {
	const owner = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const other = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	p := Policies{Config: newTestPolicyConfig()}
	ws := func(authed string) *dto.WsServer {
		return &dto.WsServer{Inbox: true, Authed: authed}
	}

	for _, tt := range []struct {
		name   string
		ws     *dto.WsServer
		filter nostr.Filter
		reject bool
	}{
		{"unauthenticated", ws(""), nostr.Filter{Kinds: []int{4}, Authors: []string{owner}}, true},
		{"non-inbox connection", &dto.WsServer{Authed: ""}, nostr.Filter{}, false},
		{"sent kind 4", ws(owner), nostr.Filter{Kinds: []int{4}, Authors: []string{owner}}, false},
		{"received kind 4", ws(owner), nostr.Filter{Kinds: []int{4}, Tags: nostr.TagMap{"p": []string{owner}}}, false},
		{"foreign author", ws(owner), nostr.Filter{Kinds: []int{4}, Authors: []string{other}}, true},
		{"foreign recipient", ws(owner), nostr.Filter{Kinds: []int{4}, Tags: nostr.TagMap{"p": []string{other}}}, true},
		{"unscoped kind 4", ws(owner), nostr.Filter{Kinds: []int{4}}, true},
		{"gift wrap recipient", ws(owner), nostr.Filter{Kinds: []int{KindGiftWrap}, Tags: nostr.TagMap{"p": []string{owner}}}, false},
		{"ephemeral gift wrap recipient", ws(owner), nostr.Filter{Kinds: []int{KindEphemeralGiftWrap}, Tags: nostr.TagMap{"p": []string{owner}}}, false},
		{"gift wrap without recipient", ws(owner), nostr.Filter{Kinds: []int{KindGiftWrap}}, true},
		{"gift wrap wrong recipient", ws(owner), nostr.Filter{Kinds: []int{KindGiftWrap}, Tags: nostr.TagMap{"p": []string{other}}}, true},
		{"relay list author", ws(owner), nostr.Filter{Kinds: []int{KindDMRelayList}, Authors: []string{owner}}, false},
		{"relay list without author", ws(owner), nostr.Filter{Kinds: []int{KindDMRelayList}}, true},
		{"relay list recipient only", ws(owner), nostr.Filter{Kinds: []int{KindDMRelayList}, Tags: nostr.TagMap{"p": []string{owner}}}, true},
		{"non-DM kind", ws(owner), nostr.Filter{Kinds: []int{nostr.KindTextNote}, Authors: []string{owner}}, true},
		{"empty kinds", ws(owner), nostr.Filter{Authors: []string{owner}}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reject, _ := p.ValidateInboxFilters(tt.ws, nostr.Filters{tt.filter})
			if reject != tt.reject {
				t.Fatalf("reject = %v, want %v", reject, tt.reject)
			}
		})
	}
}

func installInboxPolicyDB(t *testing.T) {
	t.Helper()
	previous := db.DbQueries
	db.DbQueries = infradb.New(noRowsDB{})
	t.Cleanup(func() { db.DbQueries = previous })
}

type noRowsDB struct{}

func (noRowsDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (noRowsDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, nil
}

func (noRowsDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return noRows{}
}

func (noRowsDB) SendBatch(context.Context, *pgx.Batch) pgx.BatchResults {
	return nil
}

type noRows struct{}

func (noRows) Scan(...any) error {
	return sql.ErrNoRows
}
