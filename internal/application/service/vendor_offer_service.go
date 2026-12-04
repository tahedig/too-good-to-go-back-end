package service

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

var validAllergens = map[string]bool{
	"gluten": true, "dairy": true, "egg": true, "peanut": true, "nuts": true,
	"soy": true, "fish": true, "shellfish": true, "sesame": true,
}

type vendorOfferService struct {
	repo repository.VendorOfferRepository
}

// NewVendorOfferService creates a VendorOfferService.
func NewVendorOfferService(repo repository.VendorOfferRepository) serviceinterface.VendorOfferService {
	return &vendorOfferService{repo: repo}
}

func (s *vendorOfferService) ListByStore(ctx context.Context, vendorUserID, storeID, status string, page, limit int) (*dto.VendorOfferListResponse, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	status = normalizeOfferStatusFilter(status)
	res, err := s.repo.ListByStore(ctx, vendorUserID, storeID, model.VendorOfferFilter{
		Status: status, Page: page, Limit: limit,
	})
	if err != nil {
		return nil, mapVendorOfferErr(err)
	}
	items := make([]dto.VendorOfferResponse, 0, len(res.Offers))
	for i := range res.Offers {
		items = append(items, toVendorOfferDTO(&res.Offers[i]))
	}
	totalPages := 0
	if res.TotalItems > 0 {
		totalPages = (res.TotalItems + limit - 1) / limit
	}
	return &dto.VendorOfferListResponse{
		Offers: items,
		Pagination: dto.VendorPaginationDTO{
			Page:       page,
			Limit:      limit,
			TotalItems: res.TotalItems,
			TotalPages: totalPages,
		},
	}, nil
}

func (s *vendorOfferService) Create(ctx context.Context, vendorUserID, storeID string, req dto.CreateVendorOfferRequest) (*dto.VendorOfferResponse, error) {
	offerType := strings.TrimSpace(req.OfferType)
	if offerType == "" {
		offerType = "surprise_bag"
	}
	if offerType != "surprise_bag" && offerType != "specific_item" {
		return nil, exception.NewBadRequest("invalid offer_type", []exception.FieldError{{
			Field: "offer_type", Message: "must be surprise_bag or specific_item",
		}})
	}

	title := strings.TrimSpace(req.Title)
	if utf8.RuneCountInString(title) == 0 {
		return nil, exception.NewBadRequest("invalid title", []exception.FieldError{{
			Field: "title", Message: "title is required",
		}})
	}
	desc := strings.TrimSpace(req.Description)
	if utf8.RuneCountInString(desc) < 10 {
		return nil, exception.NewBadRequest("invalid description", []exception.FieldError{{
			Field: "description", Message: "must be at least 10 characters",
		}})
	}
	if req.OriginalPrice <= 0 {
		return nil, exception.NewBadRequest("invalid original_price", []exception.FieldError{{
			Field: "original_price", Message: "must be greater than 0",
		}})
	}
	if req.DiscountPrice < 0 || req.DiscountPrice >= req.OriginalPrice {
		return nil, exception.NewBadRequest("invalid discount_price", []exception.FieldError{{
			Field: "discount_price", Message: "must be >= 0 and less than original_price",
		}})
	}
	if req.Quantity <= 0 {
		return nil, exception.NewBadRequest("invalid quantity", []exception.FieldError{{
			Field: "quantity", Message: "must be greater than 0",
		}})
	}
	maxPerUser := int16(2)
	if req.MaxPerUser != nil {
		if *req.MaxPerUser <= 0 {
			return nil, exception.NewBadRequest("invalid max_per_user", []exception.FieldError{{
				Field: "max_per_user", Message: "must be greater than 0",
			}})
		}
		maxPerUser = *req.MaxPerUser
	}

	pickupStart, pickupEnd, err := resolvePickupWindow(req.PickupStart, req.PickupEnd, req.PickupDate, req.PickupStartTime, req.PickupEndTime)
	if err != nil {
		return nil, err
	}
	if req.CancellationDeadline != nil && req.CancellationDeadline.After(pickupStart) {
		return nil, exception.NewBadRequest("invalid cancellation_deadline", []exception.FieldError{{
			Field: "cancellation_deadline", Message: "must be on or before pickup_start",
		}})
	}

	allergens, err := normalizeAllergens(req.Allergens)
	if err != nil {
		return nil, err
	}
	declared := len(allergens) > 0
	if req.AllergensDeclared != nil {
		declared = *req.AllergensDeclared
	}

	status, err := normalizeCreateOfferStatus(req.Status)
	if err != nil {
		return nil, err
	}

	imgURL := req.ImageURL
	if imgURL == nil && len(req.Images) > 0 && strings.TrimSpace(req.Images[0]) != "" {
		u := strings.TrimSpace(req.Images[0])
		imgURL = &u
	}

	created, err := s.repo.Create(ctx, vendorUserID, model.CreateVendorOfferInput{
		StorePublicID:        storeID,
		OfferType:            offerType,
		CategoryID:           req.CategoryID,
		Title:                title,
		Description:          desc,
		ImageURL:             imgURL,
		OriginalPrice:        req.OriginalPrice,
		DiscountPrice:        req.DiscountPrice,
		Quantity:             req.Quantity,
		MaxPerUser:           maxPerUser,
		PickupStart:          pickupStart,
		PickupEnd:            pickupEnd,
		CancellationDeadline: req.CancellationDeadline,
		Allergens:            allergens,
		AllergensDeclared:    declared,
		Status:               status,
	})
	if err != nil {
		return nil, mapVendorOfferErr(err)
	}
	out := toVendorOfferDTO(created)
	return &out, nil
}

func (s *vendorOfferService) GetByID(ctx context.Context, vendorUserID, offerID string) (*dto.VendorOfferResponse, error) {
	o, err := s.repo.GetByID(ctx, vendorUserID, offerID)
	if err != nil {
		return nil, mapVendorOfferErr(err)
	}
	out := toVendorOfferDTO(o)
	return &out, nil
}

func (s *vendorOfferService) Update(ctx context.Context, vendorUserID, offerID string, req dto.UpdateVendorOfferRequest) (*dto.VendorOfferResponse, error) {
	existing, err := s.repo.GetByID(ctx, vendorUserID, offerID)
	if err != nil {
		return nil, mapVendorOfferErr(err)
	}

	var in model.UpdateVendorOfferInput
	if req.OfferType != nil {
		t := strings.TrimSpace(*req.OfferType)
		if t != "surprise_bag" && t != "specific_item" {
			return nil, exception.NewBadRequest("invalid offer_type", []exception.FieldError{{
				Field: "offer_type", Message: "must be surprise_bag or specific_item",
			}})
		}
		in.OfferType = &t
	}
	in.CategoryID = req.CategoryID
	if req.Title != nil {
		t := strings.TrimSpace(*req.Title)
		if utf8.RuneCountInString(t) == 0 {
			return nil, exception.NewBadRequest("invalid title", []exception.FieldError{{
				Field: "title", Message: "cannot be empty",
			}})
		}
		in.Title = &t
	}
	if req.Description != nil {
		d := strings.TrimSpace(*req.Description)
		if utf8.RuneCountInString(d) < 10 {
			return nil, exception.NewBadRequest("invalid description", []exception.FieldError{{
				Field: "description", Message: "must be at least 10 characters",
			}})
		}
		in.Description = &d
	}
	in.ImageURL = req.ImageURL
	if in.ImageURL == nil && len(req.Images) > 0 && strings.TrimSpace(req.Images[0]) != "" {
		u := strings.TrimSpace(req.Images[0])
		in.ImageURL = &u
	}

	orig := existing.OriginalPrice
	if req.OriginalPrice != nil {
		if *req.OriginalPrice <= 0 {
			return nil, exception.NewBadRequest("invalid original_price", []exception.FieldError{{
				Field: "original_price", Message: "must be greater than 0",
			}})
		}
		orig = *req.OriginalPrice
		in.OriginalPrice = req.OriginalPrice
	}
	disc := existing.DiscountPrice
	if req.DiscountPrice != nil {
		if *req.DiscountPrice < 0 {
			return nil, exception.NewBadRequest("invalid discount_price", []exception.FieldError{{
				Field: "discount_price", Message: "must be >= 0",
			}})
		}
		disc = *req.DiscountPrice
		in.DiscountPrice = req.DiscountPrice
	}
	if disc >= orig {
		return nil, exception.NewBadRequest("invalid discount_price", []exception.FieldError{{
			Field: "discount_price", Message: "must be less than original_price",
		}})
	}
	if req.Quantity != nil {
		if *req.Quantity <= 0 {
			return nil, exception.NewBadRequest("invalid quantity", []exception.FieldError{{
				Field: "quantity", Message: "must be greater than 0",
			}})
		}
		in.QuantityTotal = req.Quantity
	}
	if req.MaxPerUser != nil {
		if *req.MaxPerUser <= 0 {
			return nil, exception.NewBadRequest("invalid max_per_user", []exception.FieldError{{
				Field: "max_per_user", Message: "must be greater than 0",
			}})
		}
		in.MaxPerUser = req.MaxPerUser
	}

	if req.PickupStart != nil || req.PickupEnd != nil || (req.PickupDate != nil && req.PickupStartTime != nil && req.PickupEndTime != nil) {
		var dateStr, startStr, endStr string
		if req.PickupDate != nil {
			dateStr = *req.PickupDate
		}
		if req.PickupStartTime != nil {
			startStr = *req.PickupStartTime
		}
		if req.PickupEndTime != nil {
			endStr = *req.PickupEndTime
		}
		ps, pe, err := resolvePickupWindow(req.PickupStart, req.PickupEnd, dateStr, startStr, endStr)
		if err != nil {
			return nil, err
		}
		in.PickupStart = &ps
		in.PickupEnd = &pe
	}
	if req.CancellationDeadline != nil {
		ps := existing.PickupStart
		if in.PickupStart != nil {
			ps = *in.PickupStart
		}
		if req.CancellationDeadline.After(ps) {
			return nil, exception.NewBadRequest("invalid cancellation_deadline", []exception.FieldError{{
				Field: "cancellation_deadline", Message: "must be on or before pickup_start",
			}})
		}
		in.CancellationDeadline = req.CancellationDeadline
	}
	if req.Allergens != nil {
		normalized, err := normalizeAllergens(*req.Allergens)
		if err != nil {
			return nil, err
		}
		in.Allergens = &normalized
	}
	in.AllergensDeclared = req.AllergensDeclared
	if req.Status != nil {
		st, err := normalizeCreateOfferStatus(*req.Status)
		if err != nil {
			return nil, err
		}
		in.Status = &st
	}

	updated, err := s.repo.Update(ctx, vendorUserID, offerID, in)
	if err != nil {
		return nil, mapVendorOfferErr(err)
	}
	out := toVendorOfferDTO(updated)
	return &out, nil
}

func (s *vendorOfferService) Delete(ctx context.Context, vendorUserID, offerID string) error {
	if err := s.repo.Delete(ctx, vendorUserID, offerID); err != nil {
		return mapVendorOfferErr(err)
	}
	return nil
}

func (s *vendorOfferService) Publish(ctx context.Context, vendorUserID, offerID string) (*dto.VendorOfferResponse, error) {
	updated, err := s.repo.SetStatus(ctx, vendorUserID, offerID, "active")
	if err != nil {
		return nil, mapVendorOfferErr(err)
	}
	out := toVendorOfferDTO(updated)
	return &out, nil
}

func (s *vendorOfferService) Unpublish(ctx context.Context, vendorUserID, offerID string) (*dto.VendorOfferResponse, error) {
	updated, err := s.repo.SetStatus(ctx, vendorUserID, offerID, "inactive")
	if err != nil {
		return nil, mapVendorOfferErr(err)
	}
	out := toVendorOfferDTO(updated)
	return &out, nil
}

func resolvePickupWindow(start, end *time.Time, dateStr, startTime, endTime string) (time.Time, time.Time, error) {
	if start != nil && end != nil {
		if !end.After(*start) {
			return time.Time{}, time.Time{}, exception.NewBadRequest("invalid pickup window", []exception.FieldError{{
				Field: "pickup_end", Message: "pickup_end must be after pickup_start",
			}})
		}
		return start.UTC(), end.UTC(), nil
	}
	if dateStr != "" && startTime != "" && endTime != "" {
		ps, err1 := time.Parse("2006-01-02 15:04", strings.TrimSpace(dateStr)+" "+strings.TrimSpace(startTime))
		pe, err2 := time.Parse("2006-01-02 15:04", strings.TrimSpace(dateStr)+" "+strings.TrimSpace(endTime))
		if err1 != nil || err2 != nil || !pe.After(ps) {
			return time.Time{}, time.Time{}, exception.NewBadRequest("invalid pickup window", []exception.FieldError{{
				Field: "pickup_date", Message: "invalid pickup_date / pickup_start_time / pickup_end_time",
			}})
		}
		return ps.UTC(), pe.UTC(), nil
	}
	return time.Time{}, time.Time{}, exception.NewBadRequest("invalid pickup window", []exception.FieldError{{
		Field: "pickup_start", Message: "pickup_start and pickup_end (or pickup_date, pickup_start_time, pickup_end_time) are required",
	}})
}

func normalizeAllergens(in []string) ([]string, error) {
	if len(in) == 0 {
		return []string{}, nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, a := range in {
		code := strings.ToLower(strings.TrimSpace(a))
		if !validAllergens[code] {
			return nil, exception.NewBadRequest("invalid allergen", []exception.FieldError{{
				Field: "allergens", Message: "unsupported allergen: " + a,
			}})
		}
		if !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	return out, nil
}

func normalizeCreateOfferStatus(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "draft":
		return "draft", nil
	case "active", "published":
		return "active", nil
	case "inactive", "unpublished":
		return "inactive", nil
	default:
		return "", exception.NewBadRequest("invalid status", []exception.FieldError{{
			Field: "status", Message: "must be draft, active, or inactive",
		}})
	}
}

func normalizeOfferStatusFilter(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "published":
		return "active"
	case "unpublished":
		return "inactive"
	default:
		return strings.ToLower(strings.TrimSpace(s))
	}
}

func toVendorOfferDTO(o *model.VendorOffer) dto.VendorOfferResponse {
	var images []string
	if o.ImageURL != nil && *o.ImageURL != "" {
		images = []string{*o.ImageURL}
	}
	allergens := o.Allergens
	if allergens == nil {
		allergens = []string{}
	}
	return dto.VendorOfferResponse{
		ID:                   o.PublicID,
		StoreID:              o.StorePublicID,
		OfferType:            o.OfferType,
		CategoryID:           o.CategoryID,
		Title:                o.Title,
		Description:          o.Description,
		ImageURL:             o.ImageURL,
		Images:               images,
		OriginalPrice:        o.OriginalPrice,
		DiscountPrice:        o.DiscountPrice,
		DiscountPercent:      o.DiscountPercent,
		QuantityTotal:        o.QuantityTotal,
		QuantityAvailable:    o.QuantityAvailable,
		MaxPerUser:           o.MaxPerUser,
		PickupStart:          o.PickupStart,
		PickupEnd:            o.PickupEnd,
		CancellationDeadline: o.CancellationDeadline,
		Allergens:            allergens,
		AllergensDeclared:    o.AllergensDeclared,
		Status:               o.Status,
		PublishedAt:          o.PublishedAt,
		CreatedAt:            o.CreatedAt,
		UpdatedAt:            o.UpdatedAt,
	}
}

func mapVendorOfferErr(err error) error {
	switch {
	case errors.Is(err, repository.ErrStoreNotFound):
		return exception.NewNotFound("store not found")
	case errors.Is(err, repository.ErrVendorOfferNotFound):
		return exception.NewNotFound("offer not found")
	case errors.Is(err, repository.ErrVendorOfferHasOrders):
		return exception.NewConflict("offer has existing reservations and cannot be deleted; unpublish it instead")
	case errors.Is(err, repository.ErrVendorStoreNotApproved):
		return exception.NewForbidden("store must be approved before publishing offers")
	default:
		return exception.NewInternalServer(err)
	}
}
