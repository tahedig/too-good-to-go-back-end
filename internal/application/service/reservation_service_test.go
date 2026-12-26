package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
)

type fakeReservationRepo struct {
	createRes *repository.CreateReservationResult
	createErr error
	getRes    *model.Reservation
	getErr    error
	lastInput repository.CreateReservationParams
}

func (f *fakeReservationRepo) Create(_ context.Context, p repository.CreateReservationParams) (*repository.CreateReservationResult, error) {
	f.lastInput = p
	return f.createRes, f.createErr
}

func (f *fakeReservationRepo) GetByPublicIDAndUser(_ context.Context, _, _ string) (*model.Reservation, error) {
	return f.getRes, f.getErr
}

func TestReservationServiceValidationAndErrors(t *testing.T) {
	userID := "11111111-1111-4111-8111-111111111111"
	offerID := "22222222-2222-4222-8222-222222222222"
	resID := "33333333-3333-4333-8333-333333333333"
	falseVal := false

	repo := &fakeReservationRepo{}
	svc := NewReservationService(repo)

	// Missing auth -> 401
	if _, err := svc.CreateReservation(context.Background(), "", serviceinterface.CreateReservationInput{
		OfferID: offerID, Quantity: 1,
	}); err == nil {
		t.Fatal("expected 401")
	} else if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusUnauthorized {
		t.Fatalf("want 401, got %v", err)
	}

	// Validation errors -> 400
	badInputs := []serviceinterface.CreateReservationInput{
		{OfferID: "bad-uuid", Quantity: 1},
		{OfferID: offerID, Quantity: 0},
		{OfferID: offerID, Quantity: 51},
		{OfferID: offerID, Quantity: 1, TermsAccepted: &falseVal},
		{OfferID: offerID, Quantity: 1, IdempotencyKey: strings.Repeat("a", 129)},
	}
	for i, in := range badInputs {
		_, err := svc.CreateReservation(context.Background(), userID, in)
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
			t.Errorf("case %d: want 400, got %v", i, err)
		}
	}

	// Repository error mappings
	errCases := []struct {
		repoErr error
		want    int
	}{
		{repository.ErrUserNotFound, http.StatusUnauthorized},
		{repository.ErrOfferNotFound, http.StatusNotFound},
		{repository.ErrOfferUnavailable, http.StatusConflict},
		{repository.ErrInsufficientStock, http.StatusConflict},
		{repository.ErrExceedsMaxPerUser, http.StatusBadRequest},
		{repository.ErrIdempotencyConflict, http.StatusConflict},
	}
	for _, tc := range errCases {
		repo.createErr = tc.repoErr
		_, err := svc.CreateReservation(context.Background(), userID, serviceinterface.CreateReservationInput{
			OfferID: offerID, Quantity: 1, IdempotencyKey: "k1",
		})
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != tc.want {
			t.Errorf("repoErr=%v: want %d, got %v", tc.repoErr, tc.want, err)
		}
	}

	// Happy path
	ps := time.Date(2026, 11, 23, 14, 30, 0, 0, time.UTC)
	pe := ps.Add(time.Hour)
	repo.createErr = nil
	repo.createRes = &repository.CreateReservationResult{
		Reservation: &model.Reservation{
			ID:          resID,
			PickupCode:  "4821",
			Status:      enum.OrderStatusPaid,
			Store:       model.ReservationStore{ID: "44444444-4444-4444-8444-444444444444", Name: "نان صبحگاهی", City: "تهران", AddressLine: "خیابان ولیعصر"},
			Offer:       model.ReservationOffer{ID: offerID, Title: "بسته غافلگیری", Quantity: 2, UnitPrice: 40000, UnitOriginalPrice: 115000},
			ItemsTotal:  80000,
			TotalAmount: 80000,
			PickupStart: &ps,
			PickupEnd:   &pe,
			CreatedAt:   ps.Add(-2 * time.Hour),
		},
	}
	out, err := svc.CreateReservation(context.Background(), userID, serviceinterface.CreateReservationInput{
		OfferID: offerID, Quantity: 2, IdempotencyKey: "req-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Replayed || out.Reservation.ID != resID || out.Reservation.Reference != "THDG-33333333" || out.Reservation.Status != "paid" {
		t.Fatalf("unexpected reservation output: %+v", out.Reservation)
	}
	if repo.lastInput.IdempotencyPayloadHash == "" {
		t.Error("expected non-empty idempotency payload hash")
	}
	if out.Reservation.CancellationDeadline == nil || !out.Reservation.CancellationDeadline.Equal(ps.Add(-2*time.Hour)) {
		t.Errorf("got default cancellation deadline %v, want %v", out.Reservation.CancellationDeadline, ps.Add(-2*time.Hour))
	}

	// Explicit cancellation_deadline overrides the 2h default
	customCD := ps.Add(-30 * time.Minute)
	repo.createRes.Reservation.CancellationDeadline = &customCD
	out2, err := svc.CreateReservation(context.Background(), userID, serviceinterface.CreateReservationInput{
		OfferID: offerID, Quantity: 2, IdempotencyKey: "req-2",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out2.Reservation.CancellationDeadline == nil || !out2.Reservation.CancellationDeadline.Equal(customCD) {
		t.Errorf("got explicit cancellation deadline %v, want %v", out2.Reservation.CancellationDeadline, customCD)
	}

	// GetReservation: invalid UUID -> 400, not found -> 404, missing auth -> 401
	if _, err := svc.GetReservation(context.Background(), "", resID); err == nil {
		t.Fatal("expected 401")
	} else if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusUnauthorized {
		t.Fatalf("want 401, got %v", err)
	}
	if _, err := svc.GetReservation(context.Background(), userID, "invalid"); err == nil {
		t.Fatal("expected 400")
	} else if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
		t.Fatalf("want 400, got %v", err)
	}
	repo.getErr = repository.ErrReservationNotFound
	if _, err := svc.GetReservation(context.Background(), userID, resID); err == nil {
		t.Fatal("expected 404")
	} else if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusNotFound {
		t.Fatalf("want 404, got %v", err)
	}
}

func TestReservationServiceCheckoutBusinessLogic(t *testing.T) {
	userID := "11111111-1111-4111-8111-111111111111"
	offerID := "22222222-2222-4222-8222-222222222222"
	otherOfferID := "55555555-5555-4555-8555-555555555555"
	resID := "33333333-3333-4333-8333-333333333333"
	ps := time.Date(2026, 12, 20, 14, 30, 0, 0, time.UTC)
	pe := ps.Add(time.Hour)
	lat, lng := 35.6892, 51.3890
	trueVal := true
	falseVal := false

	newSample := func(status enum.OrderStatus, fee int64) *model.Reservation {
		return &model.Reservation{
			ID:         resID,
			PickupCode: "9182",
			Status:     status,
			Store: model.ReservationStore{
				ID:          "44444444-4444-4444-8444-444444444444",
				Name:        "نانوایی بهار",
				City:        "تهران",
				AddressLine: "خیابان انقلاب",
				Latitude:    &lat,
				Longitude:   &lng,
			},
			Offer: model.ReservationOffer{
				ID:                offerID,
				Title:             "بسته غافلگیری",
				OfferType:         "surprise_bag",
				Quantity:          3,
				UnitPrice:         45000,
				UnitOriginalPrice: 120000,
			},
			ItemsTotal:  135000,
			ServiceFee:  fee,
			TotalAmount: 135000 + fee,
			PickupStart: &ps,
			PickupEnd:   &pe,
			CreatedAt:   ps.Add(-3 * time.Hour),
		}
	}

	t.Run("successful reservation normalizes ids and maps price calculations", func(t *testing.T) {
		for _, tc := range []struct {
			name          string
			termsAccepted *bool
			serviceFee    int64
			currency      string
			wantCurrency  string
		}{
			{"terms nil and zero fee defaults currency", nil, 0, "", "تومان"},
			{"terms true and non-zero fee preserves currency", &trueVal, 5000, "تومان", "تومان"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo := &fakeReservationRepo{
					createRes: &repository.CreateReservationResult{
						Reservation: newSample(enum.OrderStatusPaid, tc.serviceFee),
					},
				}
				repo.createRes.Reservation.Currency = tc.currency
				svc := &reservationService{repo: repo, now: func() time.Time { return ps.Add(-2 * time.Hour) }}

				out, err := svc.CreateReservation(context.Background(), "  "+strings.ToUpper(userID)+"  ", serviceinterface.CreateReservationInput{
					OfferID:       "  " + strings.ToUpper(offerID) + "  ",
					Quantity:      3,
					TermsAccepted: tc.termsAccepted,
				})
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if repo.lastInput.UserPublicID != userID || repo.lastInput.OfferPublicID != offerID {
					t.Fatalf("ids not normalized: user=%q offer=%q", repo.lastInput.UserPublicID, repo.lastInput.OfferPublicID)
				}
				if repo.lastInput.IdempotencyPayloadHash != "" {
					t.Errorf("expected empty payload hash when idempotency key omitted, got %q", repo.lastInput.IdempotencyPayloadHash)
				}
				r := out.Reservation
				if r.Offer.Quantity != 3 || r.Offer.UnitPrice != 45000 || r.Offer.UnitOriginalPrice != 120000 {
					t.Errorf("unexpected offer pricing snapshot: %+v", r.Offer)
				}
				if r.ItemsTotal != 135000 || r.ServiceFee != tc.serviceFee || r.TotalAmount != 135000+tc.serviceFee {
					t.Errorf("price mismatch: items=%d fee=%d total=%d", r.ItemsTotal, r.ServiceFee, r.TotalAmount)
				}
				if r.Currency != tc.wantCurrency {
					t.Errorf("currency = %q, want %q", r.Currency, tc.wantCurrency)
				}
				if r.Store.Location == nil || r.Store.Location.Latitude != lat || r.Store.Location.Longitude != lng {
					t.Errorf("store location = %+v, want (%v, %v)", r.Store.Location, lat, lng)
				}
				if r.Store.PickupAddress != "تهران، خیابان انقلاب" {
					t.Errorf("pickup address = %q", r.Store.PickupAddress)
				}
				if r.PickupWindow == "" {
					t.Error("expected non-empty pickup window text")
				}
			})
		}
	})

	t.Run("quantity boundary values and invalid quantities", func(t *testing.T) {
		repo := &fakeReservationRepo{createRes: &repository.CreateReservationResult{Reservation: newSample(enum.OrderStatusPaid, 0)}}
		svc := NewReservationService(repo)

		for _, qty := range []int{1, 50} {
			if _, err := svc.CreateReservation(context.Background(), userID, serviceinterface.CreateReservationInput{
				OfferID: offerID, Quantity: qty,
			}); err != nil {
				t.Errorf("boundary quantity %d failed: %v", qty, err)
			}
		}

		for _, qty := range []int{-1, 0, 51} {
			_, err := svc.CreateReservation(context.Background(), userID, serviceinterface.CreateReservationInput{
				OfferID: offerID, Quantity: qty,
			})
			appErr, ok := err.(exception.AppError)
			if !ok || appErr.StatusCode() != http.StatusBadRequest {
				t.Errorf("quantity %d: want 400, got %v", qty, err)
			}
		}

		_, err := svc.CreateReservation(context.Background(), userID, serviceinterface.CreateReservationInput{
			OfferID: offerID, Quantity: 1, TermsAccepted: &falseVal,
		})
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusBadRequest {
			t.Errorf("terms_accepted=false: want 400, got %v", err)
		}
	})

	t.Run("insufficient stock, inactive or expired offers, and unexpected errors", func(t *testing.T) {
		cases := []struct {
			name string
			err  error
			want int
		}{
			{"insufficient stock", repository.ErrInsufficientStock, http.StatusConflict},
			{"inactive or expired offer", repository.ErrOfferUnavailable, http.StatusConflict},
			{"missing offer", repository.ErrOfferNotFound, http.StatusNotFound},
			{"exceeds max per user", repository.ErrExceedsMaxPerUser, http.StatusBadRequest},
			{"unexpected db error", errors.New("boom"), http.StatusInternalServerError},
		}
		for _, tc := range cases {
			repo := &fakeReservationRepo{createErr: tc.err}
			svc := NewReservationService(repo)
			_, err := svc.CreateReservation(context.Background(), userID, serviceinterface.CreateReservationInput{
				OfferID: offerID, Quantity: 2,
			})
			if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != tc.want {
				t.Errorf("%s: want %d, got %v", tc.name, tc.want, err)
			}
		}
	})

	t.Run("duplicate prevention via idempotency key and payload hash", func(t *testing.T) {
		repo := &fakeReservationRepo{createRes: &repository.CreateReservationResult{
			Reservation: newSample(enum.OrderStatusPaid, 0),
			Replayed:    true,
		}}
		svc := NewReservationService(repo)

		out1, err := svc.CreateReservation(context.Background(), userID, serviceinterface.CreateReservationInput{
			OfferID: offerID, Quantity: 2, IdempotencyKey: "  idem-key-1  ",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !out1.Replayed {
			t.Error("expected Replayed=true to be propagated")
		}
		hash1 := repo.lastInput.IdempotencyPayloadHash
		if repo.lastInput.IdempotencyKey != "idem-key-1" {
			t.Errorf("idempotency key not trimmed: %q", repo.lastInput.IdempotencyKey)
		}

		// Same logical payload with uppercase offer UUID produces identical hash.
		if _, err := svc.CreateReservation(context.Background(), userID, serviceinterface.CreateReservationInput{
			OfferID: strings.ToUpper(offerID), Quantity: 2, IdempotencyKey: "idem-key-1",
		}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.lastInput.IdempotencyPayloadHash != hash1 {
			t.Error("expected identical payload hash for same offer_id and quantity")
		}

		// Different quantity or different offer produces a different hash.
		if _, err := svc.CreateReservation(context.Background(), userID, serviceinterface.CreateReservationInput{
			OfferID: offerID, Quantity: 3, IdempotencyKey: "idem-key-1",
		}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.lastInput.IdempotencyPayloadHash == hash1 {
			t.Error("expected different payload hash for different quantity")
		}

		if _, err := svc.CreateReservation(context.Background(), userID, serviceinterface.CreateReservationInput{
			OfferID: otherOfferID, Quantity: 2, IdempotencyKey: "idem-key-1",
		}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.lastInput.IdempotencyPayloadHash == hash1 {
			t.Error("expected different payload hash for different offer_id")
		}

		repo.createErr = repository.ErrIdempotencyConflict
		_, err = svc.CreateReservation(context.Background(), userID, serviceinterface.CreateReservationInput{
			OfferID: offerID, Quantity: 3, IdempotencyKey: "idem-key-1",
		})
		if appErr, ok := err.(exception.AppError); !ok || appErr.StatusCode() != http.StatusConflict {
			t.Errorf("idempotency conflict: want 409, got %v", err)
		}
	})

	t.Run("address formatting and order status labels", func(t *testing.T) {
		if got := joinReservationAddress("تهران", "ولیعصر"); got != "تهران، ولیعصر" {
			t.Errorf("both parts: %q", got)
		}
		if got := joinReservationAddress("تهران", ""); got != "تهران" {
			t.Errorf("city only: %q", got)
		}
		if got := joinReservationAddress("", "ولیعصر"); got != "ولیعصر" {
			t.Errorf("line only: %q", got)
		}

		labels := map[enum.OrderStatus]string{
			enum.OrderStatusPendingPayment: "در انتظار پرداخت",
			enum.OrderStatusPaid:           "رزرو تأیید شده",
			enum.OrderStatusReady:          "آماده تحویل",
			enum.OrderStatusCompleted:      "تحویل داده شده",
			enum.OrderStatusCancelled:      "لغو شده",
			enum.OrderStatusExpired:        "منقضی شده",
			enum.OrderStatusNoShow:         "عدم مراجعه",
		}
		for st, want := range labels {
			if got := reservationStatusLabel(st); got != want {
				t.Errorf("status %q label = %q, want %q", st, got, want)
			}
		}

		// Nil store location remains nil on DTO.
		r := newSample(enum.OrderStatusPaid, 0)
		r.Store.Latitude = nil
		r.Store.Longitude = nil
		dtoResp := toReservationDTO(r, ps.Add(-time.Hour))
		if dtoResp.Store.Location != nil {
			t.Errorf("expected nil location when coordinates missing, got %+v", dtoResp.Store.Location)
		}
	})
}
