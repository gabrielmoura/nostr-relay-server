package blossom

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
)

func TestClassifyBlobAccess(t *testing.T) {
	tests := []struct {
		name         string
		blocked      bool
		blockedBy    string
		reviewState  string
		wantStatus   string
		wantFallback string
	}{
		{
			name:         "legacy object without admin row stays public",
			reviewState:  "",
			wantStatus:   blossomStatusApproved,
			wantFallback: fallbackImageNone,
		},
		{
			name:         "ready object stays public",
			reviewState:  "ready",
			wantStatus:   blossomStatusApproved,
			wantFallback: fallbackImageNone,
		},
		{
			name:         "approved object stays public",
			reviewState:  "approved",
			wantStatus:   blossomStatusApproved,
			wantFallback: fallbackImageNone,
		},
		{
			name:         "mandatory review upload is pending",
			blocked:      true,
			blockedBy:    "pending manual review",
			reviewState:  "pending_review",
			wantStatus:   blossomStatusPending,
			wantFallback: fallbackImagePending,
		},
		{
			name:         "pending reason without admin row is pending",
			blocked:      true,
			blockedBy:    "pending manual review",
			wantStatus:   blossomStatusPending,
			wantFallback: fallbackImagePending,
		},
		{
			name:         "flagged object is a tos violation",
			reviewState:  "flagged",
			wantStatus:   blossomStatusTOSViolation,
			wantFallback: fallbackImageRemovedTOS,
		},
		{
			name:         "explicit tos state wins over stale pending reason",
			blocked:      true,
			blockedBy:    "pending manual review",
			reviewState:  "tos_violation",
			wantStatus:   blossomStatusTOSViolation,
			wantFallback: fallbackImageRemovedTOS,
		},
		{
			name:         "blocked object is a tos violation",
			blocked:      true,
			blockedBy:    "terms of service",
			reviewState:  "ready",
			wantStatus:   blossomStatusTOSViolation,
			wantFallback: fallbackImageRemovedTOS,
		},
		{
			name:         "blocked object without reason is a tos violation",
			blocked:      true,
			reviewState:  "",
			wantStatus:   blossomStatusTOSViolation,
			wantFallback: fallbackImageRemovedTOS,
		},
		{
			name:         "rejected object is not public",
			reviewState:  "rejected",
			wantStatus:   blossomStatusRejected,
			wantFallback: fallbackImagePending,
		},
		{
			name:         "unknown review state is not public",
			reviewState:  "quarantined",
			wantStatus:   blossomStatusRejected,
			wantFallback: fallbackImagePending,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyBlobAccess(tt.blocked, tt.blockedBy, tt.reviewState)
			if got.status != tt.wantStatus {
				t.Fatalf("status = %q, want %q", got.status, tt.wantStatus)
			}
			if got.fallback != tt.wantFallback {
				t.Fatalf("fallback = %q, want %q", got.fallback, tt.wantFallback)
			}
		})
	}
}

func TestFallbackContentIsRenderable(t *testing.T) {
	for _, access := range []blobAccess{
		{status: blossomStatusPending, fallback: fallbackImagePending},
		{status: blossomStatusTOSViolation, fallback: fallbackImageRemovedTOS},
		{status: blossomStatusRejected, fallback: fallbackImagePending},
	} {
		t.Run(access.status, func(t *testing.T) {
			content, contentType := fallbackContent(access)
			if len(content) == 0 {
				t.Fatal("fallbackContent returned an empty file")
			}
			if len(contentType) < 6 || contentType[:6] != "image/" {
				t.Fatalf("content type = %q, want image/*", contentType)
			}
		})
	}
}

func TestSafeHeaderValue(t *testing.T) {
	if got := safeHeaderValue("blocked\r\ninjected", "fallback"); got != "blocked  injected" {
		t.Fatalf("safeHeaderValue stripped newlines incorrectly: %q", got)
	}
	if got := safeHeaderValue("", "pending"); got != "pending" {
		t.Fatalf("safeHeaderValue fallback = %q, want pending", got)
	}
	long := strings.Repeat("á", 200)
	got := safeHeaderValue(long, "pending")
	if len([]rune(got)) != 120 {
		t.Fatalf("safeHeaderValue rune length = %d, want 120", len([]rune(got)))
	}
	if !utf8.ValidString(got) {
		t.Fatalf("safeHeaderValue produced invalid UTF-8")
	}
}

func fallbackTestApp(access blobAccess) *fiber.App {
	app := fiber.New()
	handler := func(c *fiber.Ctx) error {
		statusCode := fiber.StatusOK
		errorCategory := ""
		return sendFallbackImage(c, access, &statusCode, &errorCategory)
	}
	app.Get("/blob/:id", handler)
	app.Head("/blob/:id", handler)
	return app
}

func TestSendFallbackImageHeaders(t *testing.T) {
	for _, access := range []blobAccess{
		{status: blossomStatusPending, fallback: fallbackImagePending, reason: "pending_review"},
		{status: blossomStatusTOSViolation, fallback: fallbackImageRemovedTOS, reason: "terms of service"},
		{status: blossomStatusRejected, fallback: fallbackImagePending, reason: "rejected"},
	} {
		t.Run(access.status, func(t *testing.T) {
			resp, err := fallbackTestApp(access).Test(httptest.NewRequest(http.MethodGet, "/blob/abc", nil))
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()

			if resp.StatusCode != fiber.StatusOK {
				t.Fatalf("status = %d, want %d", resp.StatusCode, fiber.StatusOK)
			}
			if got := resp.Header.Get(headerBlossomStatus); got != access.status {
				t.Fatalf("%s = %q, want %q", headerBlossomStatus, got, access.status)
			}
			if got := resp.Header.Get(headerBlossomFallback); got != "true" {
				t.Fatalf("%s = %q, want true", headerBlossomFallback, got)
			}
			if got := resp.Header.Get(headerBlossomReason); got == "" {
				t.Fatalf("%s is empty", headerBlossomReason)
			}
			if got := resp.Header.Get(fiber.HeaderContentType); !strings.HasPrefix(got, "image/") {
				t.Fatalf("Content-Type = %q, want image/*", got)
			}
			if got := resp.Header.Get(fiber.HeaderCacheControl); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatalf("read body: %v", err)
			}
			if len(body) == 0 {
				t.Fatal("fallback body is empty")
			}
		})
	}
}

func TestSendFallbackImageHead(t *testing.T) {
	access := blobAccess{status: blossomStatusPending, fallback: fallbackImagePending, reason: "pending_review"}
	resp, err := fallbackTestApp(access).Test(httptest.NewRequest(http.MethodHead, "/blob/abc", nil))
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != fiber.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, fiber.StatusOK)
	}
	content, _ := fallbackContent(access)
	if got := resp.Header.Get(fiber.HeaderContentLength); got != strconv.Itoa(len(content)) {
		t.Fatalf("Content-Length = %q, want %d", got, len(content))
	}
	if got := resp.Header.Get(fiber.HeaderContentType); !strings.HasPrefix(got, "image/") {
		t.Fatalf("Content-Type = %q, want image/*", got)
	}
	if got := resp.Header.Get(headerBlossomFallback); got != "true" {
		t.Fatalf("%s = %q, want true", headerBlossomFallback, got)
	}
}
