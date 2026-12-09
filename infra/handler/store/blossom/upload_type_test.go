package blossom

import (
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestDetectTypeAndValidation(t *testing.T) {
	t.Parallel()

	pngSignature := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	unknownContent := []byte("not a recognized binary signature")
	accepted := []string{"image/png", "image/jpeg", "image/gif"}

	tests := []struct {
		name          string
		data          []byte
		filename      string
		contentType   string
		allowBlob     bool
		wantMIME      string
		wantExtension string
		wantBlob      bool
		wantStatus    int
	}{
		{
			name:          "magic bytes recognize the type",
			data:          pngSignature,
			filename:      "wrong.txt",
			contentType:   "text/plain",
			wantMIME:      "image/png",
			wantExtension: "png",
		},
		{
			name:          "magic failure falls back to filename extension",
			data:          unknownContent,
			filename:      "photo.jpg",
			contentType:   "application/octet-stream",
			wantMIME:      "image/jpeg",
			wantExtension: "jpg",
		},
		{
			name:        "magic failure falls back to content type",
			data:        unknownContent,
			contentType: "image/gif",
			wantMIME:    "image/gif",
		},
		{
			name:          "unresolved type becomes an allowed blob",
			data:          unknownContent,
			allowBlob:     true,
			wantMIME:      blobMimeType,
			wantExtension: blobExtension,
			wantBlob:      true,
		},
		{
			name:          "unresolved type is rejected when blobs are disabled",
			data:          unknownContent,
			wantMIME:      blobMimeType,
			wantExtension: blobExtension,
			wantBlob:      true,
			wantStatus:    fiber.StatusUnsupportedMediaType,
		},
		{
			name:        "client supplied blocked type is rejected",
			data:        unknownContent,
			contentType: "text/html",
			wantMIME:    "text/html",
			wantStatus:  fiber.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			detected := detectType(tt.data, tt.filename, tt.contentType)
			if detected.MIME != tt.wantMIME {
				t.Fatalf("MIME = %q, want %q", detected.MIME, tt.wantMIME)
			}
			if detected.Extension != tt.wantExtension {
				t.Fatalf("Extension = %q, want %q", detected.Extension, tt.wantExtension)
			}
			if detected.IsBlob != tt.wantBlob {
				t.Fatalf("IsBlob = %v, want %v", detected.IsBlob, tt.wantBlob)
			}

			status, _ := validateDetectedType(detected, tt.allowBlob, accepted)
			if status != tt.wantStatus {
				t.Fatalf("status = %d, want %d", status, tt.wantStatus)
			}
		})
	}
}

func TestUploadFilenameHeaders(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		header map[string]string
		want   string
	}{
		{
			name:   "x-filename header",
			header: map[string]string{"X-Filename": "image.png"},
			want:   "image.png",
		},
		{
			name:   "x-file-name header",
			header: map[string]string{"X-File-Name": "image.webp"},
			want:   "image.webp",
		},
		{
			name:   "content disposition",
			header: map[string]string{"Content-Disposition": `attachment; filename="image.jpg"`},
			want:   "image.jpg",
		},
		{
			name: "no filename",
			want: "",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := fiber.New()
			app.Get("/", func(c *fiber.Ctx) error {
				if got := uploadFilename(c); got != tt.want {
					t.Fatalf("uploadFilename() = %q, want %q", got, tt.want)
				}
				return nil
			})

			req := httptest.NewRequest("GET", "/", nil)
			for key, value := range tt.header {
				req.Header.Set(key, value)
			}
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			_ = resp.Body.Close()
		})
	}
}
