package blossom

import (
	"errors"
	"mime"
	"path"
	"strings"

	"github.com/gabrielmoura/nostr-relay-server/infra/log"
	"github.com/gabrielmoura/nostr-relay-server/pkg/magic"
	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

const (
	blobMimeType       = "application/octet-stream"
	blobExtension      = "bin"
	blobDisabledReason = "unrecognized file type and blob uploads are disabled"
)

type uploadType struct {
	MIME      string
	Extension string
	IsBlob    bool
}

// detectType resolves the upload type without modifying the request body. The
// SHA-256 of the complete body, computed by the caller, therefore always covers
// every byte received. Detection order is magic bytes, filename extension,
// Content-Type, and finally a generic binary blob.
func detectType(data []byte, filename string, contentType string) uploadType {
	fileType, err := magic.Lookup(data)
	switch {
	case err == nil:
		if fileType == nil {
			break
		}
		if mimeType := normalizeMimeType(fileType.MIME); mimeType != "" {
			return uploadType{MIME: mimeType, Extension: normalizeExtension(fileType.Extension)}
		}
		if extension := normalizeExtension(fileType.Extension); extension != "" {
			if mimeType := mimeTypeByExtension(extension); mimeType != "" {
				return uploadType{MIME: mimeType, Extension: extension}
			}
		}
	case errors.Is(err, magic.ErrUnknown):
		if log.Logger != nil {
			log.Logger.Warn("Magic type detection failed, falling back to filename or Content-Type", zap.Error(err))
		}
	default:
		if log.Logger != nil {
			log.Logger.Error("Magic type detection failed", zap.Error(err))
		}
	}

	if extension := normalizeExtension(path.Ext(filename)); extension != "" {
		if mimeType := mimeTypeByExtension(extension); mimeType != "" {
			return uploadType{MIME: mimeType, Extension: extension}
		}
	}

	if mimeType := normalizeMimeType(contentType); mimeType != "" {
		return uploadType{MIME: mimeType}
	}

	return uploadType{MIME: blobMimeType, Extension: blobExtension, IsBlob: true}
}

// validateDetectedType returns a non-zero HTTP status when the detected type
// must be rejected. Blob uploads are rejected before the MIME allow-list check
// so a disabled blob setting always produces 415 instead of 400.
func validateDetectedType(detected uploadType, allowBlob bool, acceptedMimetypes []string) (int, string) {
	if detected.IsBlob {
		if !allowBlob {
			return fiber.StatusUnsupportedMediaType, blobDisabledReason
		}
		return 0, ""
	}
	if !acceptMimeType(detected.MIME, acceptedMimetypes) {
		return fiber.StatusBadRequest, ""
	}
	return 0, ""
}

func uploadFilename(c *fiber.Ctx) string {
	for _, header := range []string{"X-Filename", "X-File-Name"} {
		if value := strings.TrimSpace(c.Get(header)); value != "" {
			return value
		}
	}
	if disposition := strings.TrimSpace(c.Get(fiber.HeaderContentDisposition)); disposition != "" {
		if _, params, err := mime.ParseMediaType(disposition); err == nil {
			return strings.TrimSpace(params["filename"])
		}
	}
	return ""
}

func normalizeMimeType(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil {
		return ""
	}
	mediaType = strings.ToLower(strings.TrimSpace(mediaType))
	if mediaType == "" || mediaType == "application/octet-stream" {
		return ""
	}
	return mediaType
}

func normalizeExtension(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.TrimPrefix(value, ".")
	if value == "" || strings.ContainsAny(value, `/\`) {
		return ""
	}
	return value
}

func mimeTypeByExtension(extension string) string {
	extension = normalizeExtension(extension)
	if extension == "" {
		return ""
	}
	return normalizeMimeType(mime.TypeByExtension("." + extension))
}
