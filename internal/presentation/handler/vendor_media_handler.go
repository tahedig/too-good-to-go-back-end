package handler

import (
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/storage"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
)

const defaultMediaMaxBytes int64 = 5 << 20 // 5 MiB

var allowedImageExt = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

type vendorMediaHandler struct {
	store    storage.MediaStore
	maxBytes int64
}

// NewVendorMediaHandler creates a VendorMediaHandler.
func NewVendorMediaHandler(store storage.MediaStore, maxBytes int64) handlerinterface.VendorMediaHandler {
	if maxBytes <= 0 {
		maxBytes = defaultMediaMaxBytes
	}
	return &vendorMediaHandler{store: store, maxBytes: maxBytes}
}

// Upload godoc
// @Summary      Upload a vendor image
// @Tags         vendor-media
// @Accept       multipart/form-data
// @Produce      json
// @Security     BearerAuth
// @Param        file formData file true "Image file (jpeg, png, webp)"
// @Success      201 {object} dto.VendorMediaUploadResponse
// @Router       /vendor/media [post]
func (h *vendorMediaHandler) Upload(c *gin.Context) {
	if c.GetString(bootstrap.CtxKeyUserID) == "" {
		abortWithError(c, exception.NewUnauthorized("authentication required"))
		return
	}

	fh, err := c.FormFile("file")
	if err != nil {
		fh, err = c.FormFile("image")
	}
	if err != nil || fh == nil {
		abortWithError(c, exception.NewBadRequest("image file is required", []exception.FieldError{{
			Field: "file", Message: "multipart form field 'file' (or 'image') is required",
		}}))
		return
	}
	if fh.Size > h.maxBytes {
		abortWithError(c, exception.NewBadRequest("file too large", []exception.FieldError{{
			Field: "file", Message: "file exceeds maximum allowed size",
		}}))
		return
	}

	f, err := fh.Open()
	if err != nil {
		abortWithError(c, exception.NewInternalServer(err))
		return
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, h.maxBytes+1))
	if err != nil {
		abortWithError(c, exception.NewInternalServer(err))
		return
	}
	if int64(len(data)) > h.maxBytes {
		abortWithError(c, exception.NewBadRequest("file too large", []exception.FieldError{{
			Field: "file", Message: "file exceeds maximum allowed size",
		}}))
		return
	}

	contentType := http.DetectContentType(data)
	ext, ok := allowedImageExt[contentType]
	if !ok {
		abortWithError(c, exception.NewBadRequest("unsupported image format", []exception.FieldError{{
			Field: "file", Message: "only JPEG, PNG, and WebP images are allowed",
		}}))
		return
	}

	id := uuid.NewString()
	key := id + ext
	publicURL, err := h.store.PutObject(c.Request.Context(), key, contentType, data)
	if err != nil {
		abortWithError(c, exception.NewInternalServer(err))
		return
	}

	c.JSON(http.StatusCreated, dto.VendorMediaUploadResponse{
		ID:          id,
		URL:         publicURL,
		ContentType: contentType,
		Size:        int64(len(data)),
	})
}
