package blossom

import (
	store "github.com/gabrielmoura/nostr-relay-server/infra/handler/store/blossom"
	"github.com/gofiber/fiber/v2"
)

func UploadHandler(c *fiber.Ctx) error {
	return store.UploadHandler(c)
}

func BlobHandler(c *fiber.Ctx) error {
	return store.BlobHandler(c)
}

// ManagementBlobHandler serves blobs on the internal management listener,
// including objects that are still pending review.
func ManagementBlobHandler(c *fiber.Ctx) error {
	return store.ManagementBlobHandler(c)
}

func ReportHandler(c *fiber.Ctx) error {
	return store.ReportHandler(c)
}

func MirrorHandler(c *fiber.Ctx) error {
	return store.MirrorHandler(c)
}

func MediaHandler(c *fiber.Ctx) error {
	return store.MediaHandler(c)
}

func ListHandler(c *fiber.Ctx) error {
	return store.ListHandler(c)
}
