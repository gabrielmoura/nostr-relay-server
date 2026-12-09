package blossom

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gabrielmoura/nostr-relay-server/infra/dash"
	"github.com/gabrielmoura/nostr-relay-server/infra/log"
	"github.com/gabrielmoura/nostr-relay-server/infra/metrics"
	"github.com/gabrielmoura/nostr-relay-server/internal/blobstore"
	"github.com/gabrielmoura/nostr-relay-server/internal/db"
	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

const (
	blossomStatusPending      = "pending"
	blossomStatusApproved     = "approved"
	blossomStatusRejected     = "rejected"
	blossomStatusTOSViolation = "tos_violation"

	headerBlossomStatus   = "X-Blossom-Status"
	headerBlossomFallback = "X-Blossom-Fallback"
	headerBlossomReason   = "X-Reason"

	fallbackImageNone       = ""
	fallbackImagePending    = "pending"
	fallbackImageRemovedTOS = "removed-tos"
)

// blobAccess classifies how a blob may be served and which placeholder, if
// any, replaces it on public listeners.
type blobAccess struct {
	status   string
	fallback string
	reason   string
}

// BlobHandler serves blobs on the public listener. Unapproved or removed blobs
// are replaced by a placeholder image so their content never leaks before
// moderation.
func BlobHandler(c *fiber.Ctx) error {
	return serveBlob(c, false)
}

// ManagementBlobHandler serves blobs on the internal management listener. It
// lets operators preview pending or blocked blobs from the admin panel.
func ManagementBlobHandler(c *fiber.Ctx) error {
	return serveBlob(c, true)
}

func serveBlob(c *fiber.Ctx, management bool) error {
	startedAt := time.Now()
	statusCode := fiber.StatusOK
	errorCategory := ""
	defer func() {
		observeBlossomRequest("/blob/:id", c.Method(), startedAt)
		if statusCode >= 400 {
			observeBlossomError("/blob/:id", c.Method(), statusCode, errorCategory)
		}
	}()

	if c.Method() != fiber.MethodHead && c.Method() != fiber.MethodGet {
		statusCode = fiber.StatusMethodNotAllowed
		errorCategory = "invalid_method"
		return c.Status(fiber.StatusMethodNotAllowed).SendString("Invalid request method")
	}

	id := normalizeBlobID(c.Params("id"))
	if id == "" {
		statusCode = fiber.StatusBadRequest
		errorCategory = "invalid_request"
		return c.Status(fiber.StatusBadRequest).SendString("Invalid file ID")
	}

	o, err := db.DbQueries.GetObjectByHash(c.UserContext(), id)
	if err != nil {
		statusCode = fiber.StatusNotFound
		errorCategory = "not_found"
		return c.Status(fiber.StatusNotFound).SendString("File not found")
	}
	if o.Hash == "" {
		statusCode = fiber.StatusNotFound
		errorCategory = "not_found"
		return c.Status(fiber.StatusNotFound).SendString("File not found")
	}
	if !o.ExpiresAt.IsZero() && time.Now().After(o.ExpiresAt) {
		go func() {
			store, storeErr := currentStore()
			if storeErr != nil {
				log.Logger.Error("Failed to access blob store for expiration", zap.Error(storeErr), zap.String("id", id))
			} else if deleteErr := store.Delete(c.UserContext(), id); deleteErr != nil && !errors.Is(deleteErr, blobstore.ErrNotFound) {
				log.Logger.Error("Failed to remove expired blob", zap.Error(deleteErr), zap.String("id", id))
			}
			if err := db.DbQueries.RemoveObject(c.Context(), id); err != nil {
				log.Logger.Error("Failed to remove object", zap.Error(err), zap.String("id", id))
			}
		}()
		statusCode = fiber.StatusGone
		errorCategory = "not_found"
		return c.Status(fiber.StatusGone).SendString("File has expired")
	}

	reviewState := ""
	if state, _, ok, stateErr := db.DbQueries.GetBlossomObjectReviewState(c.UserContext(), id); stateErr != nil {
		log.Logger.Warn("Failed to read Blossom review state", zap.Error(stateErr), zap.String("id", id))
	} else if ok {
		reviewState = state
	}
	access := classifyBlobAccess(o.Blocked, o.BlockedByReason, reviewState)

	if !management && access.fallback != fallbackImageNone {
		return sendFallbackImage(c, access, &statusCode, &errorCategory)
	}

	if !management {
		metrics.DownloadCounter.Inc()
		_ = db.DbQueries.RecordBlossomDownload(c.UserContext(), id, o.Size, time.Now().UTC())
	}

	store, err := currentStore()
	if err != nil {
		log.Logger.Error("Blossom blob store unavailable", zap.Error(err))
		statusCode = fiber.StatusInternalServerError
		errorCategory = "storage_unavailable"
		return c.Status(fiber.StatusInternalServerError).SendString("Blob storage is unavailable")
	}
	fileInfo, err := store.Stat(c.UserContext(), id)
	if err != nil {
		if errors.Is(err, blobstore.ErrNotFound) {
			statusCode = fiber.StatusNotFound
			errorCategory = "not_found"
			return c.Status(fiber.StatusNotFound).SendString("File not found")
		}
		log.Logger.Error("Failed to retrieve blob info", zap.Error(err), zap.String("id", id))
		statusCode = fiber.StatusInternalServerError
		errorCategory = "storage_error"
		return c.Status(fiber.StatusInternalServerError).SendString("Unable to retrieve file info")
	}

	// Suporte a Range Requests
	r, err := c.Range(int(fileInfo.Size))
	if err != nil && c.Get("Range") != "" {
		statusCode = fiber.StatusRequestedRangeNotSatisfiable
		errorCategory = "range_invalid"
		return c.Status(fiber.StatusRequestedRangeNotSatisfiable).SendString("Invalid range")
	}

	c.Set(headerBlossomStatus, access.status)
	c.Set(headerBlossomFallback, "false")
	c.Set(headerBlossomReason, safeHeaderValue(access.reason, access.status))
	if management {
		c.Set(fiber.HeaderCacheControl, "no-store")
	} else {
		c.Set(fiber.HeaderCacheControl, "public, max-age=31536000, immutable")
	}
	if o.MimeType != "" {
		c.Set(fiber.HeaderContentType, o.MimeType)
	}
	c.Set(fiber.HeaderAcceptRanges, "bytes")
	c.Set(fiber.HeaderLastModified, o.CreatedAt.Format(http.TimeFormat))
	c.Set(fiber.HeaderContentLength, fmt.Sprintf("%d", fileInfo.Size))

	if len(r.Ranges) == 0 {
		if c.Method() == fiber.MethodHead {
			c.Status(fiber.StatusOK)
			return nil
		}
		reader, _, err := store.Get(c.UserContext(), id, blobstore.ByteRange{Offset: 0, Length: -1})
		if err != nil {
			return sendBlobReadError(c, err, &statusCode, &errorCategory)
		}
		return c.Status(fiber.StatusOK).SendStream(reader, int(fileInfo.Size))
	}

	// Serve apenas o primeiro range, como no original
	start := r.Ranges[0].Start
	end := r.Ranges[0].End
	length := int64(end - start + 1)
	c.Set(fiber.HeaderContentRange, fmt.Sprintf("bytes %d-%d/%d", start, end, fileInfo.Size))
	c.Set(fiber.HeaderContentLength, fmt.Sprintf("%d", length))

	if c.Method() == fiber.MethodHead {
		c.Status(fiber.StatusPartialContent)
		return nil
	}
	reader, _, err := store.Get(c.UserContext(), id, blobstore.ByteRange{Offset: int64(start), Length: length})
	if err != nil {
		return sendBlobReadError(c, err, &statusCode, &errorCategory)
	}

	return c.Status(fiber.StatusPartialContent).SendStream(reader, int(length))
}

// classifyBlobAccess maps the persisted moderation signals to a public access
// decision. It only relies on data the project already stores: the legacy
// blocked flags and the blossom admin review_state.
func classifyBlobAccess(blocked bool, blockedReason, reviewState string) blobAccess {
	state := strings.ToLower(strings.TrimSpace(reviewState))
	reason := strings.ToLower(strings.TrimSpace(blockedReason))

	switch {
	case state == "flagged" || state == "tos_violation":
		return blobAccess{status: blossomStatusTOSViolation, fallback: fallbackImageRemovedTOS, reason: reasonOrDefault(blockedReason, "tos_violation")}
	case state == "rejected" || state == "deleted":
		return blobAccess{status: blossomStatusRejected, fallback: fallbackImagePending, reason: reasonOrDefault(blockedReason, "rejected")}
	case state == "pending_review" || strings.Contains(reason, "pending manual review"):
		return blobAccess{status: blossomStatusPending, fallback: fallbackImagePending, reason: "pending_review"}
	case blocked:
		return blobAccess{status: blossomStatusTOSViolation, fallback: fallbackImageRemovedTOS, reason: reasonOrDefault(blockedReason, "tos_violation")}
	case state == "" || state == "approved" || state == "ready":
		return blobAccess{status: blossomStatusApproved, reason: "approved"}
	default:
		return blobAccess{status: blossomStatusRejected, fallback: fallbackImagePending, reason: "not_approved"}
	}
}

func sendFallbackImage(c *fiber.Ctx, access blobAccess, statusCode *int, errorCategory *string) error {
	content, contentType := fallbackContent(access)
	if len(content) == 0 {
		*statusCode = fiber.StatusInternalServerError
		*errorCategory = "fallback_missing"
		return c.Status(fiber.StatusInternalServerError).SendString("Fallback image is unavailable")
	}

	c.Set(headerBlossomStatus, access.status)
	c.Set(headerBlossomFallback, "true")
	c.Set(headerBlossomReason, safeHeaderValue(access.reason, access.status))
	c.Set(fiber.HeaderContentType, contentType)
	c.Set(fiber.HeaderCacheControl, "no-store")
	c.Set(fiber.HeaderContentLength, strconv.Itoa(len(content)))
	c.Set("X-Content-Type-Options", "nosniff")

	if c.Method() == fiber.MethodHead {
		// Keep the representation's Content-Length instead of SendStatus, which
		// would replace the body (and length) with the status text.
		c.Status(fiber.StatusOK)
		return nil
	}
	return c.Status(fiber.StatusOK).Send(content)
}

// fallbackContent prefers the operator-provided placeholder image and falls
// back to an inline SVG while those files are still empty placeholders.
func fallbackContent(access blobAccess) ([]byte, string) {
	if content, err := dash.PublicFallbackImage(access.fallback); err == nil && len(content) > 0 {
		return content, http.DetectContentType(content)
	} else if err != nil && log.Logger != nil {
		// Debug level: the shipped placeholder files may intentionally be empty
		// until operators add real artwork, so this runs on every fallback hit.
		log.Logger.Debug("Blossom fallback image unavailable, using inline placeholder", zap.String("image", access.fallback), zap.Error(err))
	}
	return fallbackPlaceholderSVG(access.status), "image/svg+xml; charset=utf-8"
}

func fallbackPlaceholderSVG(status string) []byte {
	title := "Conteúdo indisponível"
	message := "Este conteúdo não está disponível."
	accent := "#64748b"
	switch status {
	case blossomStatusPending:
		title = "Arquivo aguardando aprovação"
		message = "Este conteúdo ainda não foi aprovado pelos moderadores."
		accent = "#d97706"
	case blossomStatusTOSViolation:
		title = "Conteúdo removido"
		message = "Removido por violação dos Termos de Uso."
		accent = "#dc2626"
	}
	return []byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="1280" height="720" viewBox="0 0 1280 720" role="img" aria-label="%s">
<rect width="1280" height="720" fill="#0f172a"/>
<rect x="40" y="40" width="1200" height="640" rx="24" fill="#111827" stroke="%s" stroke-width="4"/>
<text x="640" y="340" fill="#f8fafc" font-family="sans-serif" font-size="48" font-weight="700" text-anchor="middle">%s</text>
<text x="640" y="410" fill="#cbd5e1" font-family="sans-serif" font-size="28" text-anchor="middle">%s</text>
</svg>`, title, accent, title, message))
}

func reasonOrDefault(reason, fallback string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return fallback
	}
	return reason
}

// safeHeaderValue keeps diagnostic header values single-line and bounded.
func safeHeaderValue(reason, fallback string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = fallback
	}
	reason = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, reason)
	if runes := []rune(reason); len(runes) > 120 {
		reason = string(runes[:120])
	}
	return reason
}

func sendBlobReadError(c *fiber.Ctx, err error, statusCode *int, errorCategory *string) error {
	if errors.Is(err, blobstore.ErrNotFound) {
		*statusCode = fiber.StatusNotFound
		*errorCategory = "not_found"
		return c.Status(fiber.StatusNotFound).SendString("File not found")
	}
	log.Logger.Error("Failed to read blob", zap.Error(err))
	*statusCode = fiber.StatusInternalServerError
	*errorCategory = "storage_error"
	return c.Status(fiber.StatusInternalServerError).SendString("Unable to read file")
}
