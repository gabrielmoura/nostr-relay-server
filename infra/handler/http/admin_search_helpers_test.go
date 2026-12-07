package http

import (
	"strings"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"
)

func TestNormalizeSearchQuerySupportsNpubNprofileAndHex(t *testing.T) {
	priv := nostr.GeneratePrivateKey()
	pubkey, err := nostr.GetPublicKey(priv)
	if err != nil {
		t.Fatalf("GetPublicKey() error = %v", err)
	}
	npub, err := nip19.EncodePublicKey(pubkey)
	if err != nil {
		t.Fatalf("EncodePublicKey() error = %v", err)
	}
	nprofile, err := nip19.EncodeProfile(pubkey, []string{"wss://relay.example.com"})
	if err != nil {
		t.Fatalf("EncodeProfile() error = %v", err)
	}

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "npub", input: npub, want: pubkey},
		{name: "uppercase npub", input: strings.ToUpper(npub), want: pubkey},
		{name: "nostr uri npub", input: "nostr:" + npub, want: pubkey},
		{name: "nprofile", input: nprofile, want: pubkey},
		{name: "uppercase nprofile", input: strings.ToUpper(nprofile), want: pubkey},
		{name: "nostr uri nprofile", input: "NOSTR:" + nprofile, want: pubkey},
		{name: "hex lowercase", input: pubkey, want: pubkey},
		{name: "hex uppercase", input: strings.ToUpper(pubkey), want: pubkey},
		{name: "partial hex", input: pubkey[:12], want: pubkey[:12]},
		{name: "display name", input: "alice", want: "alice"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeSearchQuery(tt.input)
			if err != nil {
				t.Fatalf("normalizeSearchQuery(%q) error = %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("normalizeSearchQuery(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
