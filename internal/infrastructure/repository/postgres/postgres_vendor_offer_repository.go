package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
	"github.com/tahedig/too-good-to-go/backend/pkg/security"
)

type vendorOfferRepository struct {
	pool *pgxpool.Pool
}

// NewVendorOfferRepository creates a PostgreSQL-backed VendorOfferRepository.
func NewVendorOfferRepository(pool *pgxpool.Pool) repository.VendorOfferRepository {
	return &vendorOfferRepository{pool: pool}
}

const selectVendorOfferCols = `
	o.id, o.public_id::text, o.store_id, s.public_id::text, o.offer_type::text,
	o.category_id, o.title, o.description, o.image_url,
	o.original_price, o.discount_price, o.discount_percent,
	o.quantity_total, o.quantity_available, o.max_per_user,
	o.pickup_start, o.pickup_end, o.cancellation_deadline,
	COALESCE(o.allergens::text[], '{}'), o.allergens_declared,
	o.status::text, o.published_at, o.created_at, o.updated_at`

func scanVendorOffer(row pgx.Row) (*model.VendorOffer, error) {
	var o model.VendorOffer
	err := row.Scan(
		&o.ID, &o.PublicID, &o.StoreID, &o.StorePublicID, &o.OfferType,
		&o.CategoryID, &o.Title, &o.Description, &o.ImageURL,
		&o.OriginalPrice, &o.DiscountPrice, &o.DiscountPercent,
		&o.QuantityTotal, &o.QuantityAvailable, &o.MaxPerUser,
		&o.PickupStart, &o.PickupEnd, &o.CancellationDeadline,
		&o.Allergens, &o.AllergensDeclared,
		&o.Status, &o.PublishedAt, &o.CreatedAt, &o.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if o.Allergens == nil {
		o.Allergens = []string{}
	}
	return &o, nil
}

func (r *vendorOfferRepository) findOwnedStore(ctx context.Context, vendorUserID, storePublicID string) (int64, string, error) {
	if !security.IsID(vendorUserID) || !security.IsID(storePublicID) {
		return 0, "", repository.ErrStoreNotFound
	}
	var storeID int64
	var status string
	err := r.pool.QueryRow(ctx, `
		SELECT s.id, s.status::text
		FROM stores s
		JOIN vendors v ON v.id = s.vendor_id
		JOIN users u ON u.id = v.user_id
		WHERE u.public_id = $1::uuid AND s.public_id = $2::uuid AND s.deleted_at IS NULL`,
		vendorUserID, storePublicID,
	).Scan(&storeID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", repository.ErrStoreNotFound
	}
	if err != nil {
		return 0, "", fmt.Errorf("find owned store: %w", err)
	}
	return storeID, status, nil
}

func (r *vendorOfferRepository) ListByStore(
	ctx context.Context,
	vendorUserID, storePublicID string,
	filter model.VendorOfferFilter,
) (*model.VendorOfferPage, error) {
	storeID, _, err := r.findOwnedStore(ctx, vendorUserID, storePublicID)
	if err != nil {
		return nil, err
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	limit := filter.Limit
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	var total int
	err = r.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM offers o
		WHERE o.store_id = $1 AND o.deleted_at IS NULL
		  AND ($2::text = '' OR o.status::text = $2)`,
		storeID, filter.Status,
	).Scan(&total)
	if err != nil {
		return nil, fmt.Errorf("count vendor offers: %w", err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT `+selectVendorOfferCols+`
		FROM offers o
		JOIN stores s ON s.id = o.store_id
		WHERE o.store_id = $1 AND o.deleted_at IS NULL
		  AND ($2::text = '' OR o.status::text = $2)
		ORDER BY o.created_at DESC
		LIMIT $3 OFFSET $4`,
		storeID, filter.Status, limit, offset,
	)
	if err != nil {
		return nil, fmt.Errorf("list vendor offers: %w", err)
	}
	defer rows.Close()

	offers := make([]model.VendorOffer, 0)
	for rows.Next() {
		o, err := scanVendorOffer(rows)
		if err != nil {
			return nil, fmt.Errorf("scan vendor offer: %w", err)
		}
		offers = append(offers, *o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate vendor offers: %w", err)
	}

	return &model.VendorOfferPage{Offers: offers, TotalItems: total}, nil
}

func (r *vendorOfferRepository) Create(
	ctx context.Context,
	vendorUserID string,
	input model.CreateVendorOfferInput,
) (*model.VendorOffer, error) {
	storeID, storeStatus, err := r.findOwnedStore(ctx, vendorUserID, input.StorePublicID)
	if err != nil {
		return nil, err
	}
	if input.Status == "active" && storeStatus != "approved" {
		return nil, repository.ErrVendorStoreNotApproved
	}

	var publishedAt *time.Time
	if input.Status == "active" {
		now := time.Now().UTC()
		publishedAt = &now
	}

	allergens := input.Allergens
	if allergens == nil {
		allergens = []string{}
	}

	var created *model.VendorOffer
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			WITH ins AS (
				INSERT INTO offers (
					store_id, offer_type, category_id, title, description, image_url,
					original_price, discount_price, quantity_total, quantity_available, max_per_user,
					pickup_start, pickup_end, cancellation_deadline,
					allergens, allergens_declared, status, published_at
				) VALUES (
					$1, $2::offer_type, $3, $4, $5, $6,
					$7, $8, $9, $9, $10,
					$11, $12, $13,
					$14::allergen_type[], $15, $16::offer_status, $17
				)
				RETURNING *
			)
			SELECT `+strings.ReplaceAll(selectVendorOfferCols, "o.", "ins.")+`
			FROM ins
			JOIN stores s ON s.id = ins.store_id`,
			storeID, input.OfferType, input.CategoryID, input.Title, input.Description, input.ImageURL,
			input.OriginalPrice, input.DiscountPrice, input.Quantity, input.MaxPerUser,
			input.PickupStart, input.PickupEnd, input.CancellationDeadline,
			allergens, input.AllergensDeclared, input.Status, publishedAt,
		)
		var scanErr error
		created, scanErr = scanVendorOffer(row)
		if scanErr != nil {
			return fmt.Errorf("insert vendor offer: %w", scanErr)
		}
		if err := syncOfferAllergens(ctx, tx, created.ID, allergens); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (r *vendorOfferRepository) GetByID(ctx context.Context, vendorUserID, offerPublicID string) (*model.VendorOffer, error) {
	if !security.IsID(vendorUserID) || !security.IsID(offerPublicID) {
		return nil, repository.ErrVendorOfferNotFound
	}
	row := r.pool.QueryRow(ctx, `
		SELECT `+selectVendorOfferCols+`
		FROM offers o
		JOIN stores s ON s.id = o.store_id
		JOIN vendors v ON v.id = s.vendor_id
		JOIN users u ON u.id = v.user_id
		WHERE u.public_id = $1::uuid AND o.public_id = $2::uuid
		  AND s.deleted_at IS NULL AND o.deleted_at IS NULL`,
		vendorUserID, offerPublicID,
	)
	o, err := scanVendorOffer(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, repository.ErrVendorOfferNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get vendor offer: %w", err)
	}
	return o, nil
}

func (r *vendorOfferRepository) Update(
	ctx context.Context,
	vendorUserID, offerPublicID string,
	input model.UpdateVendorOfferInput,
) (*model.VendorOffer, error) {
	existing, err := r.GetByID(ctx, vendorUserID, offerPublicID)
	if err != nil {
		return nil, err
	}

	offerType := existing.OfferType
	if input.OfferType != nil {
		offerType = *input.OfferType
	}
	categoryID := existing.CategoryID
	if input.CategoryID != nil {
		categoryID = input.CategoryID
	}
	title := existing.Title
	if input.Title != nil {
		title = *input.Title
	}
	desc := existing.Description
	if input.Description != nil {
		desc = *input.Description
	}
	imageURL := existing.ImageURL
	if input.ImageURL != nil {
		imageURL = input.ImageURL
	}
	origPrice := existing.OriginalPrice
	if input.OriginalPrice != nil {
		origPrice = *input.OriginalPrice
	}
	discPrice := existing.DiscountPrice
	if input.DiscountPrice != nil {
		discPrice = *input.DiscountPrice
	}
	qtyTotal := existing.QuantityTotal
	qtyAvail := existing.QuantityAvailable
	if input.QuantityTotal != nil {
		delta := *input.QuantityTotal - existing.QuantityTotal
		qtyTotal = *input.QuantityTotal
		qtyAvail += delta
		if qtyAvail < 0 {
			qtyAvail = 0
		}
		if qtyAvail > qtyTotal {
			qtyAvail = qtyTotal
		}
	}
	maxPerUser := existing.MaxPerUser
	if input.MaxPerUser != nil {
		maxPerUser = *input.MaxPerUser
	}
	pickupStart := existing.PickupStart
	if input.PickupStart != nil {
		pickupStart = *input.PickupStart
	}
	pickupEnd := existing.PickupEnd
	if input.PickupEnd != nil {
		pickupEnd = *input.PickupEnd
	}
	cancelDeadline := existing.CancellationDeadline
	if input.CancellationDeadline != nil {
		cancelDeadline = input.CancellationDeadline
	}
	allergens := existing.Allergens
	if input.Allergens != nil {
		allergens = *input.Allergens
	}
	allergensDeclared := existing.AllergensDeclared
	if input.AllergensDeclared != nil {
		allergensDeclared = *input.AllergensDeclared
	}
	status := existing.Status
	if input.Status != nil {
		status = *input.Status
	}

	var updated *model.VendorOffer
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx, `
			WITH upd AS (
				UPDATE offers SET
					offer_type = $2::offer_type,
					category_id = $3,
					title = $4,
					description = $5,
					image_url = $6,
					original_price = $7,
					discount_price = $8,
					quantity_total = $9,
					quantity_available = $10,
					max_per_user = $11,
					pickup_start = $12,
					pickup_end = $13,
					cancellation_deadline = $14,
					allergens = $15::allergen_type[],
					allergens_declared = $16,
					status = $17::offer_status,
					published_at = CASE WHEN $17 = 'active' AND published_at IS NULL THEN now() ELSE published_at END,
					version = version + 1
				WHERE id = $1
				RETURNING *
			)
			SELECT `+strings.ReplaceAll(selectVendorOfferCols, "o.", "upd.")+`
			FROM upd
			JOIN stores s ON s.id = upd.store_id`,
			existing.ID, offerType, categoryID, title, desc, imageURL,
			origPrice, discPrice, qtyTotal, qtyAvail, maxPerUser,
			pickupStart, pickupEnd, cancelDeadline,
			allergens, allergensDeclared, status,
		)
		var scanErr error
		updated, scanErr = scanVendorOffer(row)
		if scanErr != nil {
			return fmt.Errorf("update vendor offer: %w", scanErr)
		}
		if input.Allergens != nil {
			if err := syncOfferAllergens(ctx, tx, updated.ID, allergens); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (r *vendorOfferRepository) Delete(ctx context.Context, vendorUserID, offerPublicID string) error {
	existing, err := r.GetByID(ctx, vendorUserID, offerPublicID)
	if err != nil {
		return err
	}
	var hasOrders bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM order_items WHERE offer_id = $1)`, existing.ID).Scan(&hasOrders); err != nil {
		return fmt.Errorf("check offer orders: %w", err)
	}
	if hasOrders {
		return repository.ErrVendorOfferHasOrders
	}
	if _, err := r.pool.Exec(ctx, `UPDATE offers SET deleted_at = now() WHERE id = $1`, existing.ID); err != nil {
		return fmt.Errorf("delete vendor offer: %w", err)
	}
	return nil
}

func (r *vendorOfferRepository) SetStatus(ctx context.Context, vendorUserID, offerPublicID, status string) (*model.VendorOffer, error) {
	if !security.IsID(vendorUserID) || !security.IsID(offerPublicID) {
		return nil, repository.ErrVendorOfferNotFound
	}
	var offerID int64
	var storeStatus string
	err := r.pool.QueryRow(ctx, `
		SELECT o.id, s.status::text
		FROM offers o
		JOIN stores s ON s.id = o.store_id
		JOIN vendors v ON v.id = s.vendor_id
		JOIN users u ON u.id = v.user_id
		WHERE u.public_id = $1::uuid AND o.public_id = $2::uuid
		  AND s.deleted_at IS NULL AND o.deleted_at IS NULL`,
		vendorUserID, offerPublicID,
	).Scan(&offerID, &storeStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, repository.ErrVendorOfferNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find vendor offer for status: %w", err)
	}
	if status == "active" && storeStatus != "approved" {
		return nil, repository.ErrVendorStoreNotApproved
	}

	row := r.pool.QueryRow(ctx, `
		WITH upd AS (
			UPDATE offers SET
				status = $2::offer_status,
				published_at = CASE WHEN $2 = 'active' AND published_at IS NULL THEN now() ELSE published_at END,
				version = version + 1
			WHERE id = $1
			RETURNING *
		)
		SELECT `+strings.ReplaceAll(selectVendorOfferCols, "o.", "upd.")+`
		FROM upd
		JOIN stores s ON s.id = upd.store_id`,
		offerID, status,
	)
	updated, err := scanVendorOffer(row)
	if err != nil {
		return nil, fmt.Errorf("set vendor offer status: %w", err)
	}
	return updated, nil
}

func syncOfferAllergens(ctx context.Context, tx pgx.Tx, offerID int64, allergens []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM offer_allergens WHERE offer_id = $1`, offerID); err != nil {
		return fmt.Errorf("clear offer allergens: %w", err)
	}
	for _, code := range allergens {
		if _, err := tx.Exec(ctx,
			`INSERT INTO offer_allergens (offer_id, allergen_code) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			offerID, code,
		); err != nil {
			return fmt.Errorf("insert offer allergen %s: %w", code, err)
		}
	}
	return nil
}
