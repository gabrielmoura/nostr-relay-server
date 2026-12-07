package http

import (
	"net/http/httptest"
	"testing"

	"github.com/gabrielmoura/nostr-relay-server/config"
	"github.com/gabrielmoura/nostr-relay-server/internal/dto"
	"github.com/gofiber/fiber/v2"
)

func TestClassifyNetworkOrigin(t *testing.T) {
	tests := []struct {
		name          string
		host          string
		forwardedHost string
		trustedProxy  bool
		remoteIP      string
		want          string
	}{
		{
			name:     "onion host",
			host:     "kqzk4pnydptareyj7b4uzxg4rqkeh6wmntcjuoppy6wv72nkj3na2vad.onion",
			remoteIP: "127.0.0.1",
			want:     "tor",
		},
		{
			name:     "onion host with port and uppercase",
			host:     "ExampleOnionAddress.ONION:80",
			remoteIP: "127.0.0.1",
			want:     "tor",
		},
		{
			name:     "i2p b32 host",
			host:     "ukeu3k5oycgaauneqgtnvselmt4yemvoilkln7jpvamvfx7dnkdq.b32.i2p",
			remoteIP: "127.0.0.1",
			want:     "i2p",
		},
		{
			name:          "trusted proxy x-forwarded-host overrides local host",
			host:          "127.0.0.1:4869",
			forwardedHost: "relay.example.onion, proxy.internal",
			trustedProxy:  true,
			remoteIP:      "10.0.0.5",
			want:          "tor",
		},
		{
			name:          "untrusted proxy cannot spoof x-forwarded-host",
			host:          "relay.clearnet.example",
			forwardedHost: "spoofed.onion",
			trustedProxy:  false,
			remoteIP:      "198.51.100.12",
			want:          "clearnet",
		},
		{
			name:     "yggdrasil ipv6 address",
			host:     "[200:1234:5678::1]:4869",
			remoteIP: "127.0.0.1",
			want:     "yggdrasil",
		},
		{
			name:     "clearnet host and ip",
			host:     "relay.damus.io",
			remoteIP: "203.0.113.10",
			want:     "clearnet",
		},
		{
			name:     "missing host and ip",
			host:     "",
			remoteIP: "",
			want:     "unknown",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifyNetworkOrigin(tt.host, tt.forwardedHost, tt.trustedProxy, tt.remoteIP)
			if got != tt.want {
				t.Fatalf("ClassifyNetworkOrigin() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRootUpgradeRecordsNetworkOriginOnWsServer(t *testing.T) {
	tests := []struct {
		name string
		host string
		want string
	}{
		{name: "tor", host: "abcd.onion", want: "tor"},
		{name: "i2p", host: "abcd.b32.i2p", want: "i2p"},
		{name: "clearnet", host: "relay.example.com", want: "clearnet"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := fiber.New()
			var captured *dto.WsServer
			app.Use("/", RootUpgrade(&config.Config{}, nil))
			app.Get("/", func(c *fiber.Ctx) error {
				captured, _ = c.Locals("wss").(*dto.WsServer)
				return c.SendStatus(fiber.StatusOK)
			})

			req := httptest.NewRequest(fiber.MethodGet, "/", nil)
			req.Host = tt.host
			req.Header.Set("Connection", "Upgrade")
			req.Header.Set("Upgrade", "websocket")
			req.Header.Set("Sec-WebSocket-Version", "13")
			req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")

			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test() error = %v", err)
			}
			defer resp.Body.Close()

			if captured == nil {
				t.Fatal("expected wss local to be set")
			}
			if captured.NetworkOrigin != tt.want {
				t.Fatalf("wss.NetworkOrigin = %q, want %q", captured.NetworkOrigin, tt.want)
			}
		})
	}
}
