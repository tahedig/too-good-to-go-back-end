package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	handlerinterface "github.com/tahedig/too-good-to-go/backend/internal/presentation/handler/interface"
)

type locationHandler struct {
	svc serviceinterface.LocationService
}

// NewLocationHandler creates a LocationHandler.
func NewLocationHandler(svc serviceinterface.LocationService) handlerinterface.LocationHandler {
	return &locationHandler{svc: svc}
}

// ReverseGeocode godoc
// @Summary   Reverse geocode coordinates to a Persian location label
// @Tags      locations
// @Produce   json
// @Param     lat query number true "Latitude (-90 to 90)"
// @Param     lng query number true "Longitude (-180 to 180)"
// @Success   200 {object} dto.ReverseGeocodeResponse
// @Failure   400 {object} dto.ErrorResponse
// @Failure   429 {object} dto.ErrorResponse
// @Router    /locations/reverse-geocode [get]
func (h *locationHandler) ReverseGeocode(c *gin.Context) {
	q := newQueryReader(c)
	lat := q.floatp("lat")
	lng := q.floatp("lng")
	if err := q.err(); err != nil {
		abortWithError(c, err)
		return
	}

	var missing []exception.FieldError
	if lat == nil {
		missing = append(missing, exception.FieldError{Field: "lat", Message: "lat is required"})
	}
	if lng == nil {
		missing = append(missing, exception.FieldError{Field: "lng", Message: "lng is required"})
	}
	if len(missing) > 0 {
		abortWithError(c, exception.NewBadRequest("missing required coordinates", missing))
		return
	}

	res, err := h.svc.ReverseGeocode(c.Request.Context(), *lat, *lng)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// Search godoc
// @Summary   Search Persian locations and neighborhoods for manual selection
// @Tags      locations
// @Produce   json
// @Param     q     query string true  "Persian location or neighborhood query"
// @Param     limit query int    false "Maximum number of results (1-20, default 10)"
// @Success   200 {object} dto.LocationSearchResponse
// @Failure   400 {object} dto.ErrorResponse
// @Failure   429 {object} dto.ErrorResponse
// @Router    /locations/search [get]
func (h *locationHandler) Search(c *gin.Context) {
	q := newQueryReader(c)
	query := q.str("q")
	limitPtr := q.intp("limit")
	if err := q.err(); err != nil {
		abortWithError(c, err)
		return
	}

	limit := 0
	if limitPtr != nil {
		if *limitPtr < 1 {
			abortWithError(c, exception.NewBadRequest("invalid limit", []exception.FieldError{{
				Field:   "limit",
				Message: "must be at least 1",
			}}))
			return
		}
		limit = *limitPtr
	}

	res, err := h.svc.Search(c.Request.Context(), query, limit)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
