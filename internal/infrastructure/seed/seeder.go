package seed

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tahedig/too-good-to-go/backend/internal/bootstrap"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/enum"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/seedmedia"
	"github.com/tahedig/too-good-to-go/backend/pkg/validation"
)

// Summary reports the counts of seeded records after a Run.
type Summary struct {
	AdminUsers          int
	VendorUsers         int
	CustomerUsers       int
	Stores              int
	Offers              int
	OfferTemplates      int
	Orders              int
	Refunds             int
	VendorSubscriptions int
	PayoutRequests      int
	StoreRequests       int
	FavoriteOffers      int
	CommissionOverrides int
	SupportTickets      int
	ActivityEntries     int
}

// Run seeds demo accounts, vendor profiles, stores, offers, and reservations
// idempotently inside a single transaction. It refuses to run in production.
func Run(ctx context.Context, pool *pgxpool.Pool, cfg Config) (*Summary, error) {
	if strings.EqualFold(strings.TrimSpace(cfg.AppEnv), bootstrap.EnvProduction) {
		return nil, errors.New("refusing to seed demo data when APP_ENV=production")
	}

	adminPhone, err := validation.NormalizePhone(cfg.AdminPhone)
	if err != nil {
		return nil, fmt.Errorf("invalid admin phone: %w", err)
	}
	if len(cfg.VendorPhones) < 2 {
		return nil, errors.New("at least 2 vendor phones are required")
	}
	if len(cfg.CustomerPhones) < 2 {
		return nil, errors.New("at least 2 customer phones are required")
	}

	vendorPhones := make([]string, len(cfg.VendorPhones))
	for i, raw := range cfg.VendorPhones {
		p, err := validation.NormalizePhone(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid vendor phone[%d]: %w", i, err)
		}
		vendorPhones[i] = p
	}

	customerPhones := make([]string, len(cfg.CustomerPhones))
	for i, raw := range cfg.CustomerPhones {
		p, err := validation.NormalizePhone(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid customer phone[%d]: %w", i, err)
		}
		customerPhones[i] = p
	}

	now := time.Now().UTC()
	summary := &Summary{}

	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := ensureCategoryIcons(ctx, tx, cfg.MediaBaseURL); err != nil {
			return fmt.Errorf("seed category icons: %w", err)
		}

		adminID, err := upsertUserWithRole(ctx, tx, adminPhone, "ادمین دمو", seedmedia.URL(cfg.MediaBaseURL, "user-admin.svg"), "admin")
		if err != nil {
			return fmt.Errorf("seed admin: %w", err)
		}
		summary.AdminUsers = 1

		vendorIDs := make([]int64, len(vendorPhones))
		vendorUserIDs := make([]int64, len(vendorPhones))
		vendorNames := []string{"فروشنده اول دمو (علی رضایی)", "فروشنده دوم دمو (مریم کریمی)"}
		businessNames := []string{"گروه غذایی ولیعصر", "هلدینگ کافه و سلامت رشد"}
		vendorRates := []float64{12.00, 14.50}
		for i, phone := range vendorPhones {
			name := fmt.Sprintf("فروشنده دمو %d", i+1)
			if i < len(vendorNames) {
				name = vendorNames[i]
			}
			avatar := seedmedia.URL(cfg.MediaBaseURL, fmt.Sprintf("user-vendor-%d.svg", i+1))
			uid, err := upsertUserWithRole(ctx, tx, phone, name, avatar, "vendor_owner")
			if err != nil {
				return fmt.Errorf("seed vendor user %d: %w", i, err)
			}
			biz := fmt.Sprintf("کسب‌وکار دمو %d", i+1)
			if i < len(businessNames) {
				biz = businessNames[i]
			}
			rate := 15.00
			if i < len(vendorRates) {
				rate = vendorRates[i]
			}
			vid, err := ensureVendor(ctx, tx, uid, biz, phone, rate)
			if err != nil {
				return fmt.Errorf("seed vendor %d: %w", i, err)
			}
			vendorIDs[i] = vid
			vendorUserIDs[i] = uid
		}
		summary.VendorUsers = len(vendorIDs)

		customerIDs := make([]int64, len(customerPhones))
		customerNames := []string{"سارا محمدی (مشتری دمو)", "امیر حسینی (مشتری دمو)"}
		for i, phone := range customerPhones {
			name := fmt.Sprintf("مشتری دمو %d", i+1)
			if i < len(customerNames) {
				name = customerNames[i]
			}
			avatar := seedmedia.URL(cfg.MediaBaseURL, fmt.Sprintf("user-customer-%d.svg", i+1))
			uid, err := upsertUserWithRole(ctx, tx, phone, name, avatar, "customer")
			if err != nil {
				return fmt.Errorf("seed customer user %d: %w", i, err)
			}
			if err := ensureCustomerAddress(ctx, tx, uid, i); err != nil {
				return fmt.Errorf("seed customer address %d: %w", i, err)
			}
			customerIDs[i] = uid
		}
		summary.CustomerUsers = len(customerIDs)

		storeIDs := make(map[string]int64, len(defaultStores))
		for i, st := range defaultStores {
			vid := vendorIDs[st.VendorIndex%len(vendorIDs)]
			sid, err := upsertStore(ctx, tx, st, vid, adminID, now, i, cfg.MediaBaseURL)
			if err != nil {
				return fmt.Errorf("seed store %s: %w", st.Slug, err)
			}
			storeIDs[st.Slug] = sid
		}
		summary.Stores = len(storeIDs)

		type offerMeta struct {
			id            int64
			storeID       int64
			title         string
			originalPrice int64
			discountPrice int64
		}
		offerMetas := make(map[string]offerMeta, len(defaultOffers))
		for _, off := range defaultOffers {
			sid, ok := storeIDs[off.StoreSlug]
			if !ok {
				return fmt.Errorf("unknown store slug %q for offer %s", off.StoreSlug, off.PublicID)
			}
			oid, err := upsertOffer(ctx, tx, off, sid, now, cfg.MediaBaseURL)
			if err != nil {
				return fmt.Errorf("seed offer %s: %w", off.PublicID, err)
			}
			offerMetas[off.PublicID] = offerMeta{
				id:            oid,
				storeID:       sid,
				title:         off.Title,
				originalPrice: off.OriginalPrice,
				discountPrice: off.DiscountPrice,
			}
		}
		summary.Offers = len(offerMetas)

		for _, tpl := range defaultOfferTemplates {
			sid, ok := storeIDs[tpl.StoreSlug]
			if !ok {
				return fmt.Errorf("unknown store slug %q for offer template", tpl.StoreSlug)
			}
			if err := ensureOfferTemplate(ctx, tx, tpl, sid, cfg.MediaBaseURL); err != nil {
				return fmt.Errorf("seed offer template %q: %w", tpl.Title, err)
			}
		}
		summary.OfferTemplates = len(defaultOfferTemplates)

		for _, ord := range defaultOrders {
			cid := customerIDs[ord.CustomerIndex%len(customerIDs)]
			om, ok := offerMetas[ord.OfferPublicID]
			if !ok {
				return fmt.Errorf("unknown offer %q for order %s", ord.OfferPublicID, ord.PublicID)
			}
			refunded, err := ensureOrder(ctx, tx, ord, cid, om.storeID, om.id, om.title, om.originalPrice, om.discountPrice, adminID, now)
			if err != nil {
				return fmt.Errorf("seed order %s: %w", ord.PublicID, err)
			}
			if refunded {
				summary.Refunds++
			}
		}
		summary.Orders = len(defaultOrders)

		for _, sub := range defaultVendorSubscriptions {
			vid := vendorIDs[sub.VendorIndex%len(vendorIDs)]
			if err := ensureVendorSubscription(ctx, tx, sub, vid, adminID, now); err != nil {
				return fmt.Errorf("seed vendor subscription %s: %w", sub.PublicID, err)
			}
		}
		summary.VendorSubscriptions = len(defaultVendorSubscriptions)

		for _, pr := range defaultPayoutRequests {
			idx := pr.VendorIndex % len(vendorIDs)
			sid, ok := storeIDs[pr.StoreSlug]
			if !ok {
				return fmt.Errorf("unknown store slug %q for payout request %s", pr.StoreSlug, pr.PublicID)
			}
			if err := ensurePayoutRequest(ctx, tx, pr, vendorIDs[idx], sid, vendorUserIDs[idx], adminID, now); err != nil {
				return fmt.Errorf("seed payout request %s: %w", pr.PublicID, err)
			}
		}
		summary.PayoutRequests = len(defaultPayoutRequests)

		for _, sr := range defaultStoreRequests {
			vid := vendorIDs[sr.VendorIndex%len(vendorIDs)]
			if err := ensureStoreRequest(ctx, tx, sr, vid); err != nil {
				return fmt.Errorf("seed store request %s: %w", sr.PublicID, err)
			}
		}
		summary.StoreRequests = len(defaultStoreRequests)

		for _, fav := range defaultFavoriteOffers {
			cid := customerIDs[fav.CustomerIndex%len(customerIDs)]
			om, ok := offerMetas[fav.OfferPublicID]
			if !ok {
				return fmt.Errorf("unknown offer %q for favorite", fav.OfferPublicID)
			}
			if err := ensureFavoriteOffer(ctx, tx, cid, om.id); err != nil {
				return fmt.Errorf("seed favorite offer %s: %w", fav.OfferPublicID, err)
			}
		}
		summary.FavoriteOffers = len(defaultFavoriteOffers)

		if cfg.SeedCategoryOverrides {
			for _, co := range defaultCommissionOverrides {
				if err := ensureCommissionOverride(ctx, tx, co, adminID); err != nil {
					return fmt.Errorf("seed commission override %d: %w", co.CategoryID, err)
				}
			}
			summary.CommissionOverrides = len(defaultCommissionOverrides)
		}

		for _, tk := range defaultSupportTickets {
			cid := customerIDs[tk.CustomerIndex%len(customerIDs)]
			if err := ensureSupportTicket(ctx, tx, tk, cid, adminID); err != nil {
				return fmt.Errorf("seed support ticket %s: %w", tk.PublicID, err)
			}
		}
		summary.SupportTickets = len(defaultSupportTickets)

		for _, act := range defaultAdminActivities {
			if err := ensureAdminActivity(ctx, tx, act, adminID); err != nil {
				return fmt.Errorf("seed admin activity %s: %w", act.PublicID, err)
			}
		}
		summary.ActivityEntries = len(defaultAdminActivities)

		return nil
	})
	if err != nil {
		return nil, err
	}
	return summary, nil
}

func ensureCategoryIcons(ctx context.Context, tx pgx.Tx, mediaBaseURL string) error {
	prefix := strings.TrimRight(strings.TrimSpace(mediaBaseURL), "/") + seedmedia.URLPrefix
	_, err := tx.Exec(ctx, `
		UPDATE categories
		SET icon = $1 || 'category-' || slug || '.svg'
		WHERE icon IS NULL OR icon = '' OR icon LIKE 'https://cdn.example.local/%' OR icon LIKE 'https://picsum.photos/%' OR icon LIKE '%/seed-media/%'`,
		prefix,
	)
	return err
}

func upsertUserWithRole(ctx context.Context, tx pgx.Tx, phone, fullName, avatarURL, roleCode string) (int64, error) {
	var userID int64
	err := tx.QueryRow(ctx, `
		INSERT INTO users (phone, full_name, avatar_url, status, last_login_at)
		VALUES ($1, $2, $3, 'active', now())
		ON CONFLICT (phone) DO UPDATE
			SET full_name = COALESCE(NULLIF(users.full_name, ''), EXCLUDED.full_name),
			    avatar_url = CASE
					WHEN users.avatar_url IS NULL OR users.avatar_url = '' OR users.avatar_url LIKE 'https://cdn.example.local/%' OR users.avatar_url LIKE 'https://picsum.photos/%' OR users.avatar_url LIKE '%/seed-media/%'
					THEN EXCLUDED.avatar_url
					ELSE users.avatar_url
				END
		RETURNING id`,
		phone, fullName, avatarURL,
	).Scan(&userID)
	if err != nil {
		return 0, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO user_roles (user_id, role_id)
		SELECT $1, id FROM roles WHERE code = $2
		ON CONFLICT DO NOTHING`,
		userID, roleCode,
	); err != nil {
		return 0, err
	}
	return userID, nil
}

func ensureVendor(ctx context.Context, tx pgx.Tx, ownerUserID int64, businessName, contactPhone string, commissionRate float64) (int64, error) {
	var vendorID int64
	err := tx.QueryRow(ctx, `
		SELECT id FROM vendors WHERE owner_user_id = $1 AND business_name = $2 LIMIT 1`,
		ownerUserID, businessName,
	).Scan(&vendorID)
	if err == nil {
		if _, err := tx.Exec(ctx, `
			UPDATE vendors SET commission_rate = COALESCE(commission_rate, $2) WHERE id = $1`,
			vendorID, commissionRate,
		); err != nil {
			return 0, err
		}
		return vendorID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO vendors (owner_user_id, business_name, contact_phone, commission_rate)
		VALUES ($1, $2, $3, $4)
		RETURNING id`,
		ownerUserID, businessName, contactPhone, commissionRate,
	).Scan(&vendorID)
	return vendorID, err
}

func ensureCustomerAddress(ctx context.Context, tx pgx.Tx, userID int64, index int) error {
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM user_addresses WHERE user_id = $1 AND deleted_at IS NULL)`,
		userID,
	).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO user_addresses (user_id, label, street_name, plaque_number, unit_number, is_default)
		VALUES ($1, 'خانه', $2, $3, $4, true)`,
		userID,
		fmt.Sprintf("خیابان ولیعصر، کوچه %d", index+1),
		fmt.Sprintf("%d", 10+index*2),
		fmt.Sprintf("%d", index+1),
	)
	return err
}

func upsertStore(ctx context.Context, tx pgx.Tx, st seedStore, vendorID, adminID int64, now time.Time, idx int, mediaBaseURL string) (int64, error) {
	logoURL := seedmedia.URL(mediaBaseURL, st.LogoURL)
	coverURL := seedmedia.URL(mediaBaseURL, st.ImageURL)
	var approvedBy *int64
	var approvedAt *time.Time
	if st.Status == enum.StoreStatusApproved {
		approvedBy = &adminID
		t := now.Add(-7 * 24 * time.Hour)
		approvedAt = &t
	}

	var storeID int64
	err := tx.QueryRow(ctx, `
		INSERT INTO stores (
			public_id, vendor_id, category_id, owner_name, name, slug, biography,
			phone, city, district, address_line, pickup_instructions, location,
			logo_url, cover_image_url, status, approved_by, approved_at, accepts_orders,
			rating_avg, rating_count, meals_saved
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11, $12, ST_SetSRID(ST_MakePoint($13, $14), 4326)::geography,
			$15, $16, $17::store_status, $18, $19, $20,
			$21, $22, $23
		)
		ON CONFLICT (slug) DO UPDATE SET
			name = EXCLUDED.name,
			biography = EXCLUDED.biography,
			pickup_instructions = EXCLUDED.pickup_instructions,
			logo_url = CASE
				WHEN stores.logo_url IS NULL OR stores.logo_url = '' OR stores.logo_url LIKE 'https://cdn.example.local/%' OR stores.logo_url LIKE 'https://picsum.photos/%' OR stores.logo_url LIKE '%/seed-media/%'
				THEN EXCLUDED.logo_url
				ELSE stores.logo_url
			END,
			cover_image_url = CASE
				WHEN stores.cover_image_url IS NULL OR stores.cover_image_url = '' OR stores.cover_image_url LIKE 'https://cdn.example.local/%' OR stores.cover_image_url LIKE 'https://picsum.photos/%' OR stores.cover_image_url LIKE '%/seed-media/%'
				THEN EXCLUDED.cover_image_url
				ELSE stores.cover_image_url
			END
		RETURNING id`,
		st.PublicID, vendorID, st.CategoryID, st.OwnerName, st.Name, st.Slug, st.Biography,
		st.Phone, st.City, st.District, st.AddressLine, st.PickupInstructions, st.Lng, st.Lat,
		logoURL, coverURL, string(st.Status), approvedBy, approvedAt, st.AcceptsOrders,
		st.RatingAvg, st.RatingCount, st.MealsSaved,
	).Scan(&storeID)
	if err != nil {
		return 0, err
	}

	for day := int16(0); day <= 6; day++ {
		if _, err := tx.Exec(ctx, `
			INSERT INTO store_working_hours (store_id, day_of_week, open_time, close_time, is_closed)
			VALUES ($1, $2, '09:00', '22:00', false)
			ON CONFLICT (store_id, day_of_week) DO NOTHING`,
			storeID, day,
		); err != nil {
			return 0, err
		}
	}

	imgPublicID := fmt.Sprintf("44444444-4444-4444-8444-444444444%03d", idx+1)
	if _, err := tx.Exec(ctx, `
		INSERT INTO store_images (public_id, store_id, image_url, is_primary, sort_order)
		VALUES ($1::uuid, $2, $3, true, 0)
		ON CONFLICT (public_id) DO UPDATE SET
			image_url = CASE
				WHEN store_images.image_url IS NULL OR store_images.image_url = '' OR store_images.image_url LIKE 'https://cdn.example.local/%' OR store_images.image_url LIKE 'https://picsum.photos/%' OR store_images.image_url LIKE '%/seed-media/%' THEN EXCLUDED.image_url
				ELSE store_images.image_url
			END`,
		imgPublicID, storeID, coverURL,
	); err != nil {
		return 0, err
	}
	if st.Status == enum.StoreStatusApproved {
		img2PublicID := fmt.Sprintf("44444444-4444-4444-8444-444444445%03d", idx+1)
		img2URL := seedmedia.URL(mediaBaseURL, fmt.Sprintf("store-%s-gallery-2.svg", strings.TrimPrefix(st.Slug, "seed-")))
		if _, err := tx.Exec(ctx, `
			INSERT INTO store_images (public_id, store_id, image_url, is_primary, sort_order)
			VALUES ($1::uuid, $2, $3, false, 1)
			ON CONFLICT (public_id) DO UPDATE SET
				image_url = CASE
					WHEN store_images.image_url IS NULL OR store_images.image_url = '' OR store_images.image_url LIKE 'https://cdn.example.local/%' OR store_images.image_url LIKE 'https://picsum.photos/%' OR store_images.image_url LIKE '%/seed-media/%' THEN EXCLUDED.image_url
					ELSE store_images.image_url
				END`,
			img2PublicID, storeID, img2URL,
		); err != nil {
			return 0, err
		}
	}

	if st.Status == enum.StoreStatusApproved {
		var histExists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM store_status_history WHERE store_id = $1)`, storeID).Scan(&histExists); err != nil {
			return 0, err
		}
		if !histExists {
			if _, err := tx.Exec(ctx, `
				INSERT INTO store_status_history (store_id, from_status, to_status, action, admin_id)
				VALUES ($1, 'pending', 'approved', 'approve', $2)`,
				storeID, adminID,
			); err != nil {
				return 0, err
			}
		}
	}

	return storeID, nil
}

func upsertOffer(ctx context.Context, tx pgx.Tx, off seedOffer, storeID int64, now time.Time, mediaBaseURL string) (int64, error) {
	pickupStart := now.Add(off.PickupStartOffset)
	pickupEnd := now.Add(off.PickupEndOffset)
	cancelDeadline := pickupStart.Add(-1 * time.Hour)
	var publishedAt *time.Time
	if off.Status != "draft" {
		t := now.Add(-2 * time.Hour)
		publishedAt = &t
	}

	imageURL := off.ImageURL
	if imageURL == "" {
		suffix := off.PublicID
		if len(suffix) > 4 {
			suffix = suffix[len(suffix)-4:]
		}
		storePart := strings.TrimPrefix(off.StoreSlug, "seed-")
		imageURL = seedmedia.URL(mediaBaseURL, fmt.Sprintf("offer-%s-%s.svg", storePart, suffix))
	} else {
		imageURL = seedmedia.URL(mediaBaseURL, imageURL)
	}

	var offerID int64
	err := tx.QueryRow(ctx, `
		INSERT INTO offers (
			public_id, store_id, offer_type, title, description, image_url, category_id,
			original_price, discount_price, quantity_total, quantity_available, max_per_user,
			pickup_start, pickup_end, cancellation_deadline,
			allergens, allergens_declared, status, published_at
		) VALUES (
			$1::uuid, $2, $3::offer_type, $4, $5, $6, $7,
			$8, $9, $10, $11, $12,
			$13, $14, $15,
			$16::allergen_type[], $17, $18::offer_status, $19
		)
		ON CONFLICT (public_id) DO UPDATE SET
			image_url = CASE
				WHEN offers.image_url IS NULL OR offers.image_url = '' OR offers.image_url LIKE 'https://cdn.example.local/%' OR offers.image_url LIKE 'https://picsum.photos/%' OR offers.image_url LIKE '%/seed-media/%'
				THEN EXCLUDED.image_url
				ELSE offers.image_url
			END,
			pickup_start = EXCLUDED.pickup_start,
			pickup_end = EXCLUDED.pickup_end,
			cancellation_deadline = EXCLUDED.cancellation_deadline
		RETURNING id`,
		off.PublicID, storeID, off.OfferType, off.Title, off.Description, imageURL, off.CategoryID,
		off.OriginalPrice, off.DiscountPrice, off.QuantityTotal, off.QuantityAvailable, off.MaxPerUser,
		pickupStart, pickupEnd, cancelDeadline,
		off.Allergens, off.AllergensDeclared, off.Status, publishedAt,
	).Scan(&offerID)
	if err != nil {
		return 0, err
	}

	for _, allergen := range off.Allergens {
		if _, err := tx.Exec(ctx, `
			INSERT INTO offer_allergens (offer_id, allergen_code)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING`,
			offerID, allergen,
		); err != nil {
			return 0, err
		}
	}

	return offerID, nil
}

func ensureOrder(
	ctx context.Context,
	tx pgx.Tx,
	ord seedOrder,
	customerID, storeID, offerID int64,
	offerTitle string,
	unitOriginalPrice, unitPrice int64,
	adminID int64,
	now time.Time,
) (bool, error) {
	var existingID int64
	err := tx.QueryRow(ctx, `SELECT id FROM orders WHERE public_id = $1::uuid`, ord.PublicID).Scan(&existingID)
	if err == nil {
		if ord.Status == enum.OrderStatusCancelled && ord.WithPayment {
			return ensureOrderRefund(ctx, tx, existingID, customerID, ord, now)
		}
		return false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}

	itemsTotal := unitPrice * int64(ord.Quantity)
	const commissionRate = 15.0
	commissionAmount := (itemsTotal * 15) / 100
	vendorPayout := itemsTotal - commissionAmount
	createdAt := now.Add(ord.CreatedOffset)
	reservedUntil := now.Add(ord.ReservedOffset)

	var paidAt, readyAt, completedAt, cancelledAt *time.Time
	var confirmedBy *int64
	var cancelledBy, cancelReason *string

	switch ord.Status {
	case enum.OrderStatusPaid:
		t := createdAt.Add(2 * time.Minute)
		paidAt = &t
	case enum.OrderStatusReady:
		t1 := createdAt.Add(2 * time.Minute)
		t2 := createdAt.Add(5 * time.Minute)
		paidAt, readyAt = &t1, &t2
	case enum.OrderStatusCompleted:
		t1 := createdAt.Add(2 * time.Minute)
		t2 := createdAt.Add(5 * time.Minute)
		t3 := createdAt.Add(20 * time.Minute)
		paidAt, readyAt, completedAt = &t1, &t2, &t3
		confirmedBy = &adminID
	case enum.OrderStatusNoShow:
		t1 := createdAt.Add(2 * time.Minute)
		t2 := createdAt.Add(5 * time.Minute)
		paidAt, readyAt = &t1, &t2
	case enum.OrderStatusCancelled:
		t := createdAt.Add(4 * time.Minute)
		cancelledAt = &t
		if ord.WithPayment {
			tp := createdAt.Add(1 * time.Minute)
			paidAt = &tp
		}
		if ord.CancelledBy != "" {
			cb := ord.CancelledBy
			cancelledBy = &cb
		}
		if ord.CancelReason != "" {
			cr := ord.CancelReason
			cancelReason = &cr
		}
	}

	var orderID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO orders (
			public_id, user_id, store_id, status, idempotency_key,
			items_total, service_fee, total_amount, commission_rate, commission_amount, vendor_payout,
			pickup_code, qr_token, reserved_until, confirmed_by,
			paid_at, ready_at, completed_at, cancelled_at, cancelled_by, cancel_reason,
			created_at
		) VALUES (
			$1::uuid, $2, $3, $4::order_status, $5,
			$6, 0, $6, $7, $8, $9,
			$10, $11, $12, $13,
			$14, $15, $16, $17, $18::actor_type, $19,
			$20
		)
		RETURNING id`,
		ord.PublicID, customerID, storeID, string(ord.Status), ord.IdempotencyKey,
		itemsTotal, commissionRate, commissionAmount, vendorPayout,
		ord.PickupCode, ord.QRToken, reservedUntil, confirmedBy,
		paidAt, readyAt, completedAt, cancelledAt, cancelledBy, cancelReason,
		createdAt,
	).Scan(&orderID)
	if err != nil {
		return false, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO order_items (
			order_id, store_id, offer_id, title_snapshot, quantity, unit_original_price, unit_price
		) VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (order_id, offer_id) DO NOTHING`,
		orderID, storeID, offerID, offerTitle, ord.Quantity, unitOriginalPrice, unitPrice,
	); err != nil {
		return false, err
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO order_status_history (order_id, from_status, to_status, actor_user_id, reason, created_at)
		VALUES ($1, NULL, $2::order_status, $3, $4, $5)`,
		orderID, string(ord.Status), customerID, cancelReason, createdAt,
	); err != nil {
		return false, err
	}

	refunded := false
	if ord.WithPayment && itemsTotal > 0 {
		authority := "seed-auth-" + ord.IdempotencyKey
		providerRef := "seed-ref-" + ord.PickupCode
		if _, err := tx.Exec(ctx, `
			INSERT INTO payments (order_id, provider, amount, status, authority, provider_ref, paid_at)
			VALUES ($1, 'internal_sandbox', $2, 'succeeded', $3, $4, $5)
			ON CONFLICT (provider, authority) DO NOTHING`,
			orderID, itemsTotal, authority, providerRef, paidAt,
		); err != nil {
			return false, err
		}

		if ord.Status == enum.OrderStatusCancelled {
			var err error
			refunded, err = ensureOrderRefund(ctx, tx, orderID, customerID, ord, now)
			if err != nil {
				return false, err
			}
		}
	}

	return refunded, nil
}

func ensureOrderRefund(
	ctx context.Context,
	tx pgx.Tx,
	orderID, customerID int64,
	ord seedOrder,
	now time.Time,
) (bool, error) {
	var paymentID int64
	var amount int64
	var paidAt *time.Time
	err := tx.QueryRow(ctx, `
		SELECT id, amount, paid_at
		FROM payments
		WHERE order_id = $1 AND status = 'succeeded'
		ORDER BY id DESC
		LIMIT 1`, orderID).Scan(&paymentID, &amount, &paidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	initiatedBy := ord.CancelledBy
	if initiatedBy == "" {
		initiatedBy = "customer"
	}
	reason := ord.CancelReason
	if reason == "" {
		reason = "لغو سفارش"
	}
	processedAt := now.Add(ord.CreatedOffset + 30*time.Minute)
	if paidAt != nil {
		processedAt = paidAt.Add(30 * time.Minute)
	}
	refundRef := "seed-refund-" + ord.PickupCode
	if _, err := tx.Exec(ctx, `
		INSERT INTO refunds (
			payment_id, order_id, amount, reason, initiated_by, status,
			provider_ref, requested_by, processed_at
		)
		SELECT $1, $2, $3, $4, $5::actor_type, 'succeeded', $6, $7, $8
		WHERE NOT EXISTS (SELECT 1 FROM refunds WHERE order_id = $2)`,
		paymentID, orderID, amount, reason, initiatedBy,
		refundRef, customerID, processedAt,
	); err != nil {
		return false, err
	}
	return true, nil
}

func ensureVendorSubscription(
	ctx context.Context,
	tx pgx.Tx,
	sub seedVendorSubscription,
	vendorID, adminID int64,
	now time.Time,
) error {
	var planID int16
	if err := tx.QueryRow(ctx, `SELECT id FROM subscription_plans WHERE code = $1`, sub.PlanCode).Scan(&planID); err != nil {
		return fmt.Errorf("lookup subscription plan %q: %w", sub.PlanCode, err)
	}

	var startsAt, endsAt, reviewedAt *time.Time
	var reviewedBy *int64
	var reviewNote *string
	if sub.Status != "pending_review" {
		s := now.Add(sub.StartOffset)
		e := now.Add(sub.EndOffset)
		r := s
		startsAt, endsAt, reviewedAt = &s, &e, &r
		reviewedBy = &adminID
	}
	if sub.ReviewNote != "" {
		rn := sub.ReviewNote
		reviewNote = &rn
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO vendor_subscriptions (
			public_id, vendor_id, plan_id, status, price_paid,
			starts_at, ends_at, reviewed_by, reviewed_at, review_note
		) VALUES (
			$1::uuid, $2, $3, $4::subscription_status, $5,
			$6, $7, $8, $9, $10
		)
		ON CONFLICT (public_id) DO NOTHING`,
		sub.PublicID, vendorID, planID, sub.Status, sub.PricePaid,
		startsAt, endsAt, reviewedBy, reviewedAt, reviewNote,
	)
	return err
}

func ensurePayoutRequest(
	ctx context.Context,
	tx pgx.Tx,
	pr seedPayoutRequest,
	vendorID, storeID, requestedBy, adminID int64,
	now time.Time,
) error {
	createdAt := now.Add(pr.CreatedOffset)
	var reviewedBy *int64
	var reviewedAt, paidAt *time.Time
	var bankRef, rejectionReason *string

	if pr.Status != "pending" {
		reviewedBy = &adminID
		rt := createdAt.Add(2 * time.Hour)
		reviewedAt = &rt
	}
	if pr.Status == "paid" {
		pt := createdAt.Add(4 * time.Hour)
		paidAt = &pt
	}
	if pr.BankReference != "" {
		br := pr.BankReference
		bankRef = &br
	}
	if pr.RejectionReason != "" {
		rr := pr.RejectionReason
		rejectionReason = &rr
	}

	_, err := tx.Exec(ctx, `
		INSERT INTO payout_requests (
			public_id, vendor_id, store_id, amount, status, iban, bank_reference,
			requested_by, reviewed_by, reviewed_at, paid_at, rejection_reason, created_at
		) VALUES (
			$1::uuid, $2, $3, $4, $5::payout_status, $6, $7,
			$8, $9, $10, $11, $12, $13
		)
		ON CONFLICT (public_id) DO NOTHING`,
		pr.PublicID, vendorID, storeID, pr.Amount, pr.Status, pr.IBAN, bankRef,
		requestedBy, reviewedBy, reviewedAt, paidAt, rejectionReason, createdAt,
	)
	return err
}

func ensureStoreRequest(ctx context.Context, tx pgx.Tx, sr seedStoreRequest, vendorID int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO store_requests (
			public_id, vendor_id, store_name, owner_name, category_id, address, status
		) VALUES (
			$1::uuid, $2, $3, $4, $5, $6, $7::store_request_status
		)
		ON CONFLICT (public_id) DO NOTHING`,
		sr.PublicID, vendorID, sr.StoreName, sr.OwnerName, sr.CategoryID, sr.Address, sr.Status,
	)
	return err
}

func ensureFavoriteOffer(ctx context.Context, tx pgx.Tx, userID, offerID int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO favorite_offers (user_id, offer_id)
		VALUES ($1, $2)
		ON CONFLICT (user_id, offer_id) DO NOTHING`,
		userID, offerID,
	)
	return err
}

func ensureOfferTemplate(ctx context.Context, tx pgx.Tx, tpl seedOfferTemplate, storeID int64, mediaBaseURL string) error {
	imgURL := seedmedia.URL(mediaBaseURL, tpl.ImageURL)
	if _, err := tx.Exec(ctx, `
		UPDATE offer_templates
		SET image_url = $1
		WHERE store_id = $2 AND title = $3
		  AND (image_url IS NULL OR image_url = '' OR image_url LIKE 'https://cdn.example.local/%' OR image_url LIKE 'https://picsum.photos/%' OR image_url LIKE '%/seed-media/%')`,
		imgURL, storeID, tpl.Title,
	); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO offer_templates (
			store_id, offer_type, title, description, allergens, image_url, category_id,
			original_price, discount_price, quantity, pickup_start_time, pickup_end_time,
			days_of_week, is_active
		)
		SELECT $1, $2::offer_type, $3, $4, $5::allergen_type[], $6, $7,
		       $8, $9, $10, $11::time, $12::time, $13::smallint[], $14
		WHERE NOT EXISTS (
			SELECT 1 FROM offer_templates WHERE store_id = $1 AND title = $3
		)`,
		storeID, tpl.OfferType, tpl.Title, tpl.Description, tpl.Allergens, imgURL, tpl.CategoryID,
		tpl.OriginalPrice, tpl.DiscountPrice, tpl.Quantity, tpl.PickupStart, tpl.PickupEnd,
		tpl.DaysOfWeek, tpl.IsActive,
	)
	return err
}

func ensureCommissionOverride(ctx context.Context, tx pgx.Tx, co seedCommissionOverride, adminID int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO category_commission_overrides (category_id, commission_rate, updated_by)
		VALUES ($1, $2, $3)
		ON CONFLICT (category_id) DO NOTHING`,
		co.CategoryID, co.CommissionRate, adminID,
	)
	return err
}

func ensureSupportTicket(ctx context.Context, tx pgx.Tx, tk seedSupportTicket, customerID, adminID int64) error {
	var ticketID int64
	err := tx.QueryRow(ctx, `
		INSERT INTO support_tickets (public_id, user_id, subject, body, status, resolved_at)
		VALUES ($1::uuid, $2, $3, $4, $5::ticket_status, CASE WHEN $5 = 'resolved' THEN now() ELSE NULL END)
		ON CONFLICT (public_id) DO UPDATE SET
			subject = EXCLUDED.subject,
			body = EXCLUDED.body
		RETURNING id`,
		tk.PublicID, customerID, tk.Subject, tk.Body, tk.Status,
	).Scan(&ticketID)
	if err != nil {
		return err
	}

	var msgCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM support_ticket_messages WHERE ticket_id = $1`, ticketID).Scan(&msgCount); err != nil {
		return err
	}
	if msgCount == 0 {
		if _, err := tx.Exec(ctx, `
			INSERT INTO support_ticket_messages (ticket_id, author_user_id, author_type, body)
			VALUES ($1, $2, 'customer', $3)`,
			ticketID, customerID, tk.Body,
		); err != nil {
			return err
		}
		if tk.AdminReply != "" {
			if _, err := tx.Exec(ctx, `
				INSERT INTO support_ticket_messages (ticket_id, author_user_id, author_type, body)
				VALUES ($1, $2, 'admin', $3)`,
				ticketID, adminID, tk.AdminReply,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func ensureAdminActivity(ctx context.Context, tx pgx.Tx, act seedAdminActivity, adminID int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO admin_activity_log (public_id, admin_user_id, action, entity_type, entity_id, details)
		VALUES ($1::uuid, $2, $3, $4, $5, $6::jsonb)
		ON CONFLICT (public_id) DO NOTHING`,
		act.PublicID, adminID, act.Action, act.EntityType, act.EntityID, act.Details,
	)
	return err
}
