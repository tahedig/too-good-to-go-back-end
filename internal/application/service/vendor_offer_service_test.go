package service

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type fakeVendorOfferRepo struct {
	listVendorID string
	listStoreID  string
	listFilter   model.VendorOfferFilter
	listPage     *model.VendorOfferPage
	listErr      error

	createVendorID string
	createInput    model.CreateVendorOfferInput
	createResult   *model.VendorOffer
	createErr      error

	getVendorID string
	getOfferID  string
	getResult   *model.VendorOffer
	getErr      error

	updateVendorID string
	updateOfferID  string
	updateInput    model.UpdateVendorOfferInput
	updateResult   *model.VendorOffer
	updateErr      error

	deleteVendorID string
	deleteOfferID  string
	deleteErr      error

	statusVendorID string
	statusOfferID  string
	statusValue    string
	statusResult   *model.VendorOffer
	statusErr      error
}

func (f *fakeVendorOfferRepo) ListByStore(_ context.Context, vendorUserID, storePublicID string, filter model.VendorOfferFilter) (*model.VendorOfferPage, error) {
	f.listVendorID = vendorUserID
	f.listStoreID = storePublicID
	f.listFilter = filter
	return f.listPage, f.listErr
}

func (f *fakeVendorOfferRepo) Create(_ context.Context, vendorUserID string, input model.CreateVendorOfferInput) (*model.VendorOffer, error) {
	f.createVendorID = vendorUserID
	f.createInput = input
	return f.createResult, f.createErr
}

func (f *fakeVendorOfferRepo) GetByID(_ context.Context, vendorUserID, offerPublicID string) (*model.VendorOffer, error) {
	f.getVendorID = vendorUserID
	f.getOfferID = offerPublicID
	return f.getResult, f.getErr
}

func (f *fakeVendorOfferRepo) Update(_ context.Context, vendorUserID, offerPublicID string, input model.UpdateVendorOfferInput) (*model.VendorOffer, error) {
	f.updateVendorID = vendorUserID
	f.updateOfferID = offerPublicID
	f.updateInput = input
	return f.updateResult, f.updateErr
}

func (f *fakeVendorOfferRepo) Delete(_ context.Context, vendorUserID, offerPublicID string) error {
	f.deleteVendorID = vendorUserID
	f.deleteOfferID = offerPublicID
	return f.deleteErr
}

func (f *fakeVendorOfferRepo) SetStatus(_ context.Context, vendorUserID, offerPublicID, status string) (*model.VendorOffer, error) {
	f.statusVendorID = vendorUserID
	f.statusOfferID = offerPublicID
	f.statusValue = status
	return f.statusResult, f.statusErr
}

func sampleVendorOffer(status string) *model.VendorOffer {
	ps := time.Date(2026, 12, 20, 16, 0, 0, 0, time.UTC)
	pe := ps.Add(2 * time.Hour)
	img := "https://cdn.example.com/offer.png"
	return &model.VendorOffer{
		ID:                1,
		PublicID:          "offer-111",
		StoreID:           10,
		StorePublicID:     "store-222",
		OfferType:         "surprise_bag",
		Title:             "بسته نان تازه",
		Description:       "شامل انواع نان‌های سنتی و شیرینی تازه",
		ImageURL:          &img,
		OriginalPrice:     120000,
		DiscountPrice:     50000,
		DiscountPercent:   58,
		QuantityTotal:     10,
		QuantityAvailable: 10,
		MaxPerUser:        2,
		PickupStart:       ps,
		PickupEnd:         pe,
		Allergens:         []string{"gluten"},
		AllergensDeclared: true,
		Status:            status,
		CreatedAt:         ps.Add(-3 * time.Hour),
		UpdatedAt:         ps.Add(-2 * time.Hour),
	}
}

func assertAppErrStatus(t *testing.T, err error, wantStatus int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with status %d, got nil", wantStatus)
	}
	appErr, ok := err.(exception.AppError)
	if !ok {
		t.Fatalf("expected AppError, got %T: %v", err, err)
	}
	if appErr.StatusCode() != wantStatus {
		t.Fatalf("got status %d (%s), want %d", appErr.StatusCode(), appErr.Message(), wantStatus)
	}
}

func TestVendorOfferServiceCreateDefaultsAndWindows(t *testing.T) {
	ps := time.Date(2026, 12, 20, 16, 0, 0, 0, time.UTC)
	pe := ps.Add(2 * time.Hour)
	cd := ps.Add(-30 * time.Minute)

	t.Run("defaults, image fallback, and allergen normalization", func(t *testing.T) {
		repo := &fakeVendorOfferRepo{createResult: sampleVendorOffer("draft")}
		svc := NewVendorOfferService(repo)

		resp, err := svc.Create(context.Background(), "vendor-1", "store-222", dto.CreateVendorOfferRequest{
			Title:                "  بسته غافلگیری  ",
			Description:          "  توضیحات کامل و معتبر برای بسته غذایی  ",
			Images:               []string{"  https://cdn.example.com/first.png  ", "https://cdn.example.com/second.png"},
			OriginalPrice:        120000,
			DiscountPrice:        45000,
			Quantity:             5,
			PickupStart:          &ps,
			PickupEnd:            &pe,
			CancellationDeadline: &cd,
			Allergens:            []string{" Gluten ", "dairy", "GLUTEN"},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.createVendorID != "vendor-1" || repo.createInput.StorePublicID != "store-222" {
			t.Fatalf("unexpected ownership args: vendor=%q store=%q", repo.createVendorID, repo.createInput.StorePublicID)
		}
		if repo.createInput.OfferType != "surprise_bag" {
			t.Errorf("offer_type = %q, want surprise_bag", repo.createInput.OfferType)
		}
		if repo.createInput.MaxPerUser != 2 {
			t.Errorf("max_per_user = %d, want 2", repo.createInput.MaxPerUser)
		}
		if repo.createInput.Status != "draft" {
			t.Errorf("status = %q, want draft", repo.createInput.Status)
		}
		if repo.createInput.ImageURL == nil || *repo.createInput.ImageURL != "https://cdn.example.com/first.png" {
			t.Errorf("image_url = %v, want first image trimmed", repo.createInput.ImageURL)
		}
		if !reflect.DeepEqual(repo.createInput.Allergens, []string{"gluten", "dairy"}) {
			t.Errorf("allergens = %v, want [gluten dairy]", repo.createInput.Allergens)
		}
		if !repo.createInput.AllergensDeclared {
			t.Error("expected allergens_declared=true when allergens are provided")
		}
		if resp.ID != "offer-111" || len(resp.Images) != 1 {
			t.Fatalf("unexpected response DTO: %+v", resp)
		}
	})

	t.Run("pickup date and time strings with status alias", func(t *testing.T) {
		cases := []struct {
			rawStatus  string
			wantStatus string
		}{
			{"published", "active"},
			{"unpublished", "inactive"},
			{"active", "active"},
			{"inactive", "inactive"},
		}
		for _, tc := range cases {
			repo := &fakeVendorOfferRepo{createResult: sampleVendorOffer(tc.wantStatus)}
			svc := NewVendorOfferService(repo)
			maxPU := int16(4)
			_, err := svc.Create(context.Background(), "vendor-1", "store-222", dto.CreateVendorOfferRequest{
				OfferType:       "specific_item",
				Title:           "نان سنگک",
				Description:     "نان سنگک تازه پخت روز",
				OriginalPrice:   50000,
				DiscountPrice:   0,
				Quantity:        3,
				MaxPerUser:      &maxPU,
				PickupDate:      "2026-12-20",
				PickupStartTime: "16:00",
				PickupEndTime:   "18:00",
				Status:          tc.rawStatus,
			})
			if err != nil {
				t.Fatalf("status=%q unexpected error: %v", tc.rawStatus, err)
			}
			if repo.createInput.Status != tc.wantStatus {
				t.Errorf("status=%q mapped to %q, want %q", tc.rawStatus, repo.createInput.Status, tc.wantStatus)
			}
			if !repo.createInput.PickupStart.Equal(ps) || !repo.createInput.PickupEnd.Equal(pe) {
				t.Errorf("pickup window = [%v, %v], want [%v, %v]", repo.createInput.PickupStart, repo.createInput.PickupEnd, ps, pe)
			}
			if repo.createInput.MaxPerUser != 4 {
				t.Errorf("max_per_user = %d, want 4", repo.createInput.MaxPerUser)
			}
		}
	})
}

func TestVendorOfferServiceCreateValidation(t *testing.T) {
	ps := time.Date(2026, 12, 20, 16, 0, 0, 0, time.UTC)
	pe := ps.Add(2 * time.Hour)
	badCD := ps.Add(time.Minute)
	zeroMax := int16(0)
	negMax := int16(-1)

	validBase := func() dto.CreateVendorOfferRequest {
		return dto.CreateVendorOfferRequest{
			OfferType:     "surprise_bag",
			Title:         "بسته نان",
			Description:   "توضیحات معتبر حداقل ده کاراکتر",
			OriginalPrice: 100000,
			DiscountPrice: 40000,
			Quantity:      5,
			PickupStart:   &ps,
			PickupEnd:     &pe,
		}
	}

	tests := []struct {
		name   string
		mutate func(*dto.CreateVendorOfferRequest)
	}{
		{"invalid offer_type", func(r *dto.CreateVendorOfferRequest) { r.OfferType = "bundle" }},
		{"empty title", func(r *dto.CreateVendorOfferRequest) { r.Title = "   " }},
		{"short persian description", func(r *dto.CreateVendorOfferRequest) { r.Description = "کوتاه است" }},
		{"original_price zero", func(r *dto.CreateVendorOfferRequest) { r.OriginalPrice = 0 }},
		{"original_price negative", func(r *dto.CreateVendorOfferRequest) { r.OriginalPrice = -100 }},
		{"discount_price negative", func(r *dto.CreateVendorOfferRequest) { r.DiscountPrice = -1 }},
		{"discount_price equals original", func(r *dto.CreateVendorOfferRequest) { r.DiscountPrice = r.OriginalPrice }},
		{"discount_price exceeds original", func(r *dto.CreateVendorOfferRequest) { r.DiscountPrice = r.OriginalPrice + 1 }},
		{"quantity zero", func(r *dto.CreateVendorOfferRequest) { r.Quantity = 0 }},
		{"quantity negative", func(r *dto.CreateVendorOfferRequest) { r.Quantity = -3 }},
		{"max_per_user zero", func(r *dto.CreateVendorOfferRequest) { r.MaxPerUser = &zeroMax }},
		{"max_per_user negative", func(r *dto.CreateVendorOfferRequest) { r.MaxPerUser = &negMax }},
		{"missing pickup window", func(r *dto.CreateVendorOfferRequest) { r.PickupStart = nil; r.PickupEnd = nil }},
		{"pickup_end equals pickup_start", func(r *dto.CreateVendorOfferRequest) { r.PickupEnd = &ps }},
		{"pickup_end before pickup_start", func(r *dto.CreateVendorOfferRequest) { t := ps.Add(-time.Hour); r.PickupEnd = &t }},
		{"bad pickup_date format", func(r *dto.CreateVendorOfferRequest) {
			r.PickupStart, r.PickupEnd = nil, nil
			r.PickupDate, r.PickupStartTime, r.PickupEndTime = "bad-date", "16:00", "18:00"
		}},
		{"pickup_date end before start", func(r *dto.CreateVendorOfferRequest) {
			r.PickupStart, r.PickupEnd = nil, nil
			r.PickupDate, r.PickupStartTime, r.PickupEndTime = "2026-12-20", "18:00", "16:00"
		}},
		{"cancellation_deadline after pickup_start", func(r *dto.CreateVendorOfferRequest) { r.CancellationDeadline = &badCD }},
		{"unsupported allergen", func(r *dto.CreateVendorOfferRequest) { r.Allergens = []string{"celery"} }},
		{"invalid status", func(r *dto.CreateVendorOfferRequest) { r.Status = "archived" }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeVendorOfferRepo{}
			svc := NewVendorOfferService(repo)
			req := validBase()
			tc.mutate(&req)
			_, err := svc.Create(context.Background(), "vendor-1", "store-222", req)
			assertAppErrStatus(t, err, http.StatusBadRequest)
		})
	}
}

func TestVendorOfferServiceUpdate(t *testing.T) {
	t.Run("partial update preserves existing fields and scopes to vendor", func(t *testing.T) {
		existing := sampleVendorOffer("draft")
		updated := sampleVendorOffer("active")
		updated.Title = "عنوان جدید"
		repo := &fakeVendorOfferRepo{getResult: existing, updateResult: updated}
		svc := NewVendorOfferService(repo)

		newTitle := "  عنوان جدید  "
		newStatus := "published"
		newQty := 20
		resp, err := svc.Update(context.Background(), "vendor-1", "offer-111", dto.UpdateVendorOfferRequest{
			Title:    &newTitle,
			Quantity: &newQty,
			Status:   &newStatus,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.getVendorID != "vendor-1" || repo.getOfferID != "offer-111" {
			t.Errorf("GetByID args = (%q, %q), want (vendor-1, offer-111)", repo.getVendorID, repo.getOfferID)
		}
		if repo.updateVendorID != "vendor-1" || repo.updateOfferID != "offer-111" {
			t.Errorf("Update args = (%q, %q), want (vendor-1, offer-111)", repo.updateVendorID, repo.updateOfferID)
		}
		if repo.updateInput.Title == nil || *repo.updateInput.Title != "عنوان جدید" {
			t.Errorf("updated title = %v", repo.updateInput.Title)
		}
		if repo.updateInput.QuantityTotal == nil || *repo.updateInput.QuantityTotal != 20 {
			t.Errorf("updated quantity_total = %v", repo.updateInput.QuantityTotal)
		}
		if repo.updateInput.Status == nil || *repo.updateInput.Status != "active" {
			t.Errorf("updated status = %v, want active", repo.updateInput.Status)
		}
		if resp.Status != "active" {
			t.Errorf("response status = %q, want active", resp.Status)
		}
	})

	t.Run("price and stock cross-field validation on update", func(t *testing.T) {
		existing := sampleVendorOffer("draft") // original=120000, discount=50000
		tooHighDiscount := int64(120000)
		tooLowOriginal := int64(50000)
		negDiscount := int64(-5)
		zeroOrig := int64(0)
		zeroQty := 0
		zeroMax := int16(0)
		badCD := existing.PickupStart.Add(time.Minute)

		tests := []struct {
			name string
			req  dto.UpdateVendorOfferRequest
		}{
			{"discount_price >= existing original_price", dto.UpdateVendorOfferRequest{DiscountPrice: &tooHighDiscount}},
			{"original_price <= existing discount_price", dto.UpdateVendorOfferRequest{OriginalPrice: &tooLowOriginal}},
			{"negative discount_price", dto.UpdateVendorOfferRequest{DiscountPrice: &negDiscount}},
			{"zero original_price", dto.UpdateVendorOfferRequest{OriginalPrice: &zeroOrig}},
			{"zero quantity", dto.UpdateVendorOfferRequest{Quantity: &zeroQty}},
			{"zero max_per_user", dto.UpdateVendorOfferRequest{MaxPerUser: &zeroMax}},
			{"cancellation_deadline after existing pickup_start", dto.UpdateVendorOfferRequest{CancellationDeadline: &badCD}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				repo := &fakeVendorOfferRepo{getResult: existing}
				svc := NewVendorOfferService(repo)
				_, err := svc.Update(context.Background(), "vendor-1", "offer-111", tc.req)
				assertAppErrStatus(t, err, http.StatusBadRequest)
			})
		}
	})
}

func TestVendorOfferServicePublishUnpublishListGetDelete(t *testing.T) {
	t.Run("publish and unpublish call SetStatus with active/inactive", func(t *testing.T) {
		repo := &fakeVendorOfferRepo{statusResult: sampleVendorOffer("active")}
		svc := NewVendorOfferService(repo)

		pub, err := svc.Publish(context.Background(), "vendor-1", "offer-111")
		if err != nil {
			t.Fatalf("publish error: %v", err)
		}
		if repo.statusVendorID != "vendor-1" || repo.statusOfferID != "offer-111" || repo.statusValue != "active" {
			t.Fatalf("unexpected publish args: vendor=%q offer=%q status=%q", repo.statusVendorID, repo.statusOfferID, repo.statusValue)
		}
		if pub.Status != "active" {
			t.Errorf("publish status = %q, want active", pub.Status)
		}

		repo.statusResult = sampleVendorOffer("inactive")
		unpub, err := svc.Unpublish(context.Background(), "vendor-1", "offer-111")
		if err != nil {
			t.Fatalf("unpublish error: %v", err)
		}
		if repo.statusValue != "inactive" || unpub.Status != "inactive" {
			t.Errorf("unpublish status args=%q resp=%q, want inactive", repo.statusValue, unpub.Status)
		}
	})

	t.Run("list clamps pagination and normalizes status filter", func(t *testing.T) {
		repo := &fakeVendorOfferRepo{listPage: &model.VendorOfferPage{
			Offers:     []model.VendorOffer{*sampleVendorOffer("active")},
			TotalItems: 41,
		}}
		svc := NewVendorOfferService(repo)

		res, err := svc.ListByStore(context.Background(), "vendor-1", "store-222", "published", 0, 250)
		if err != nil {
			t.Fatalf("list error: %v", err)
		}
		if repo.listVendorID != "vendor-1" || repo.listStoreID != "store-222" {
			t.Errorf("unexpected ownership args: vendor=%q store=%q", repo.listVendorID, repo.listStoreID)
		}
		if repo.listFilter.Page != 1 || repo.listFilter.Limit != 20 || repo.listFilter.Status != "active" {
			t.Errorf("unexpected filter: %+v", repo.listFilter)
		}
		if res.Pagination.TotalPages != 3 {
			t.Errorf("total_pages = %d, want 3", res.Pagination.TotalPages)
		}

		_, err = svc.ListByStore(context.Background(), "vendor-1", "store-222", "unpublished", 2, -5)
		if err != nil {
			t.Fatalf("list error: %v", err)
		}
		if repo.listFilter.Status != "inactive" || repo.listFilter.Limit != 20 || repo.listFilter.Page != 2 {
			t.Errorf("unexpected filter on second call: %+v", repo.listFilter)
		}
	})

	t.Run("get and delete happy paths", func(t *testing.T) {
		repo := &fakeVendorOfferRepo{getResult: sampleVendorOffer("draft")}
		svc := NewVendorOfferService(repo)

		got, err := svc.GetByID(context.Background(), "vendor-1", "offer-111")
		if err != nil {
			t.Fatalf("get error: %v", err)
		}
		if got.ID != "offer-111" || repo.getVendorID != "vendor-1" {
			t.Errorf("unexpected get result/args: %+v vendor=%q", got, repo.getVendorID)
		}

		if err := svc.Delete(context.Background(), "vendor-1", "offer-111"); err != nil {
			t.Fatalf("delete error: %v", err)
		}
		if repo.deleteVendorID != "vendor-1" || repo.deleteOfferID != "offer-111" {
			t.Errorf("unexpected delete args: vendor=%q offer=%q", repo.deleteVendorID, repo.deleteOfferID)
		}
	})
}

func TestVendorOfferServiceOwnershipAndPermissionErrors(t *testing.T) {
	tests := []struct {
		name       string
		repoErr    error
		wantStatus int
	}{
		{"store not found or not owned", repository.ErrStoreNotFound, http.StatusNotFound},
		{"offer not found or not owned", repository.ErrVendorOfferNotFound, http.StatusNotFound},
		{"store not approved to publish", repository.ErrVendorStoreNotApproved, http.StatusForbidden},
		{"offer has existing orders", repository.ErrVendorOfferHasOrders, http.StatusConflict},
		{"unexpected db error", errors.New("connection reset"), http.StatusInternalServerError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeVendorOfferRepo{
				getErr:    tc.repoErr,
				statusErr: tc.repoErr,
				deleteErr: tc.repoErr,
				listErr:   tc.repoErr,
			}
			svc := NewVendorOfferService(repo)

			_, err := svc.GetByID(context.Background(), "other-vendor", "offer-111")
			assertAppErrStatus(t, err, tc.wantStatus)

			_, err = svc.Publish(context.Background(), "other-vendor", "offer-111")
			assertAppErrStatus(t, err, tc.wantStatus)

			err = svc.Delete(context.Background(), "other-vendor", "offer-111")
			assertAppErrStatus(t, err, tc.wantStatus)

			_, err = svc.ListByStore(context.Background(), "other-vendor", "store-222", "", 1, 10)
			assertAppErrStatus(t, err, tc.wantStatus)
		})
	}
}
