package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/tahedig/too-good-to-go/backend/internal/application/dto"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/embedding"
)

const (
	catDefaultLimit = 20
	catMaxLimit     = 50

	homeDefaultLimit = 10
	homeMaxLimit     = 30

	mapDefaultLimit = 100
	mapMaxLimit     = 300

	catMaxRadiusKm        = 100.0
	catNearbyRadiusKm     = 5.0
	homeDefaultRadiusKm   = 8.0 // same radius the SQL tests use for "popular nearby"
	mapDefaultRadiusKm    = 5.0
	catPickupTimeMin      = "08:00"
	catPickupTimeMax      = "23:00"
	catPickupTimeStepMin  = 30
	catPickupMinDaysAhead = 0
	catPickupMaxDaysAhead = 2
	catTimezone           = "Asia/Tehran"
	catMaxQueryLen        = 100
	catMaxListItems       = 20
	catMaxCategoryID      = 32767
	catCursorMaxEncoded   = 200
	catSortRelevance      = "relevance"
	catSortNearest        = "nearest"
	catSortPriceAsc       = "price_asc"
	catSortPriceDesc      = "price_desc"
	catSortNewest         = "newest"
	catCursorScopeFavs    = "favorites"
	catKindBakery         = "bakery"
	catKindReadyMeal      = "ready_meal"
	catKindGrocery        = "grocery"

	defaultCancellationCutoff = 2 * time.Hour
	defaultMetadataCacheTTL   = 30 * time.Second
)

var catAllergenCodes = []string{"gluten", "dairy", "egg", "peanut", "nuts", "soy", "fish", "shellfish", "sesame"}

type catalogueService struct {
	repo     repository.CatalogueRepository
	embedder serviceinterface.EmbeddingService
	now      func() time.Time
	cacheTTL time.Duration

	catMu      sync.RWMutex
	catRefresh sync.Mutex
	cats       []model.CatalogueCategory
	catsExp    time.Time

	filterMu      sync.RWMutex
	filterRefresh sync.Mutex
	filterData    model.CatalogueFilterData
	filterExp     time.Time
}

// NewCatalogueService creates a CatalogueService without vector embeddings (keyword+trigram only).
func NewCatalogueService(repo repository.CatalogueRepository) serviceinterface.CatalogueService {
	return &catalogueService{repo: repo, now: time.Now, cacheTTL: defaultMetadataCacheTTL}
}

// NewCatalogueServiceWithEmbedding creates a CatalogueService with hybrid semantic search enabled.
func NewCatalogueServiceWithEmbedding(repo repository.CatalogueRepository, embedder serviceinterface.EmbeddingService) serviceinterface.CatalogueService {
	return &catalogueService{repo: repo, embedder: embedder, now: time.Now, cacheTTL: defaultMetadataCacheTTL}
}

// ---------------------------------------------------------------- home

func (s *catalogueService) cachedCategories(ctx context.Context) ([]model.CatalogueCategory, error) {
	if s.cacheTTL <= 0 {
		return s.repo.Categories(ctx)
	}
	now := s.now()
	s.catMu.RLock()
	if s.cats != nil && now.Before(s.catsExp) {
		cats := s.cats
		s.catMu.RUnlock()
		return cats, nil
	}
	s.catMu.RUnlock()

	s.catRefresh.Lock()
	defer s.catRefresh.Unlock()
	now = s.now()
	s.catMu.RLock()
	if s.cats != nil && now.Before(s.catsExp) {
		cats := s.cats
		s.catMu.RUnlock()
		return cats, nil
	}
	s.catMu.RUnlock()

	rows, err := s.repo.Categories(ctx)
	if err != nil {
		return nil, err
	}
	s.catMu.Lock()
	s.cats = rows
	s.catsExp = s.now().Add(s.cacheTTL)
	s.catMu.Unlock()
	return rows, nil
}

func (s *catalogueService) cachedFilterData(ctx context.Context) (model.CatalogueFilterData, error) {
	if s.cacheTTL <= 0 {
		return s.repo.FilterData(ctx)
	}
	now := s.now()
	s.filterMu.RLock()
	if !s.filterExp.IsZero() && now.Before(s.filterExp) {
		d := s.filterData
		s.filterMu.RUnlock()
		return d, nil
	}
	s.filterMu.RUnlock()

	s.filterRefresh.Lock()
	defer s.filterRefresh.Unlock()
	now = s.now()
	s.filterMu.RLock()
	if !s.filterExp.IsZero() && now.Before(s.filterExp) {
		d := s.filterData
		s.filterMu.RUnlock()
		return d, nil
	}
	s.filterMu.RUnlock()

	d, err := s.repo.FilterData(ctx)
	if err != nil {
		return model.CatalogueFilterData{}, err
	}
	s.filterMu.Lock()
	s.filterData = d
	s.filterExp = s.now().Add(s.cacheTTL)
	s.filterMu.Unlock()
	return d, nil
}

func (s *catalogueService) HomeCategories(ctx context.Context) (*dto.HomeCategoriesResponse, error) {
	rows, err := s.cachedCategories(ctx)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	items := make([]dto.HomeCategoryResponse, 0, len(rows))
	for _, c := range rows {
		items = append(items, dto.HomeCategoryResponse{ID: c.ID, Slug: c.Slug, Name: c.NameFA, Kind: c.Kind})
	}
	return &dto.HomeCategoriesResponse{Items: items}, nil
}

func (s *catalogueService) HomeToday(ctx context.Context, q dto.HomeQuery) (*dto.CatalogueOfferList, error) {
	return s.home(ctx, model.HomeSectionToday, q)
}

func (s *catalogueService) HomePopularNearby(ctx context.Context, q dto.HomeQuery) (*dto.CatalogueOfferList, error) {
	return s.home(ctx, model.HomeSectionPopularNearby, q)
}

func (s *catalogueService) HomeLastChance(ctx context.Context, q dto.HomeQuery) (*dto.CatalogueOfferList, error) {
	return s.home(ctx, model.HomeSectionLastChance, q)
}

func (s *catalogueService) home(ctx context.Context, section model.HomeSection, q dto.HomeQuery) (*dto.CatalogueOfferList, error) {
	v := &catValidator{}
	lat, lng := v.latLng(q.Lat, q.Lng)
	radius := v.radius(q.RadiusKm, homeDefaultRadiusKm)
	limit := v.limit(q.Limit, homeDefaultLimit, homeMaxLimit)
	cur := v.cursor(q.Cursor, string(section))
	if err := v.err(); err != nil {
		return nil, err
	}

	rows, err := s.repo.Home(ctx, section, model.HomeSearch{
		Lat: lat, Lng: lng, RadiusKm: radius, Cursor: cur, UserID: q.UserID, Limit: limit + 1,
	})
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	now := s.now()
	items := make([]dto.CatalogueOfferCard, 0, len(rows))
	for _, r := range rows {
		items = append(items, dto.CatalogueOfferCard{
			ID: r.PublicID, Title: r.Title, ImageURL: r.ImageURL,
			Price: r.Price, OriginalPrice: r.OriginalPrice, DiscountPercent: r.DiscountPercent, Currency: r.Currency,
			QuantityAvailable: r.QuantityAvailable, AvailabilityBadge: availabilityBadge(r.QuantityAvailable),
			PickupStart: r.PickupStart, PickupEnd: r.PickupEnd, PickupWindow: pickupWindowText(r.PickupStart, r.PickupEnd, now),
			DistanceM: r.DistanceM, DistanceText: distanceText(r.DistanceM),
			Store:      dto.CatalogueStoreRef{ID: r.StorePublicID, Name: r.StoreName},
			IsFavorite: r.IsFavorite,
		})
	}
	var next *string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		next = encodeCatCursor(string(section), last.K1, last.K2, last.ID)
	}
	return &dto.CatalogueOfferList{Items: items, HasMore: hasMore, NextCursor: next}, nil
}

// ---------------------------------------------------------------- catalogue

func (s *catalogueService) SearchOffers(ctx context.Context, q dto.CatalogueQuery) (*dto.CatalogueOfferList, error) {
	return s.search(ctx, "", q)
}

func (s *catalogueService) StoreOffers(ctx context.Context, storePublicID string, q dto.CatalogueQuery) (*dto.CatalogueOfferList, error) {
	id, err := uuid.Parse(strings.TrimSpace(storePublicID))
	if err != nil {
		return nil, exception.NewBadRequest("invalid store id: must be a UUID", nil)
	}
	return s.search(ctx, id.String(), q)
}

func (s *catalogueService) search(ctx context.Context, storeID string, q dto.CatalogueQuery) (*dto.CatalogueOfferList, error) {
	v := &catValidator{}
	lat, lng := v.latLng(q.Lat, q.Lng)

	text := normalizeCatQuery(q.Q)
	if len([]rune(text)) > catMaxQueryLen {
		v.add("q", fmt.Sprintf("at most %d characters", catMaxQueryLen))
	}
	cats := v.categoryIDs(q.CategoryIDs)
	kind := v.kind(q.Kind)
	allergens := v.allergens(q.ExcludeAllergens)
	if q.PriceMin != nil && *q.PriceMin < 0 {
		v.add("price_min", "must be >= 0")
	}
	if q.PriceMax != nil && *q.PriceMax < 0 {
		v.add("price_max", "must be >= 0")
	}
	if q.PriceMin != nil && q.PriceMax != nil && *q.PriceMin > *q.PriceMax {
		v.add("price_min", "must not exceed price_max")
	}
	if q.PickupFrom != nil && q.PickupTo != nil && !q.PickupFrom.Before(*q.PickupTo) {
		v.add("pickup_from", "must be earlier than pickup_to")
	}
	pickupTimeFrom, fromMin, okFrom := parseTimeOfDay(q.PickupTimeFrom)
	if !okFrom {
		v.add("pickup_time_from", "must be in HH:MM format (00:00 to 23:59)")
	}
	pickupTimeTo, toMin, okTo := parseTimeOfDay(q.PickupTimeTo)
	if !okTo {
		v.add("pickup_time_to", "must be in HH:MM format (00:00 to 23:59)")
	}
	if pickupTimeFrom != "" && pickupTimeTo != "" && okFrom && okTo && fromMin >= toMin {
		v.add("pickup_time_from", "must be earlier than pickup_time_to")
	}
	var radius *float64
	if q.RadiusKm != nil {
		if lat == nil {
			v.add("radius_km", "requires lat and lng")
		}
		r := v.radius(q.RadiusKm, 0)
		radius = &r
	}
	if q.Nearby != nil && *q.Nearby {
		if lat == nil {
			v.add("nearby", "requires lat and lng")
		} else if radius == nil {
			r := catNearbyRadiusKm
			radius = &r
		}
	}

	sort := strings.ToLower(strings.TrimSpace(q.Sort))
	switch sort {
	case "":
		if text != "" {
			sort = catSortRelevance
		} else if lat != nil {
			sort = catSortNearest
		} else {
			sort = catSortNewest
		}
	case catSortNearest:
		if lat == nil {
			v.add("sort", "nearest requires lat and lng")
		}
	case catSortRelevance, catSortPriceAsc, catSortPriceDesc, catSortNewest:
	default:
		v.add("sort", "must be one of relevance, nearest, price_asc, price_desc, newest")
	}
	limit := v.limit(q.Limit, catDefaultLimit, catMaxLimit)
	cur := v.cursor(q.Cursor, "catalogue:"+sort)
	if err := v.err(); err != nil {
		return nil, err
	}

	var rawQuery, queryVector, queryModel string
	if text != "" {
		rawQuery = embedding.NormalizeText(text)
		if s.embedder != nil && s.embedder.Enabled() {
			if vec, embErr := s.embedder.Embed(ctx, rawQuery); embErr == nil {
				queryVector = embedding.FormatVectorLiteral(vec)
				queryModel = s.embedder.ModelID()
			}
		}
	}

	rows, err := s.repo.Search(ctx, model.CatalogueSearch{
		Query: text, RawQuery: rawQuery, QueryVector: queryVector, QueryModel: queryModel,
		CategoryIDs: cats, Kind: kind, PriceMin: q.PriceMin, PriceMax: q.PriceMax,
		PickupFrom: q.PickupFrom, PickupTo: q.PickupTo,
		PickupTimeFrom: pickupTimeFrom, PickupTimeTo: pickupTimeTo,
		ExcludeAllergens: allergens,
		StorePublicID:    storeID, Lat: lat, Lng: lng, RadiusKm: radius, Sort: sort,
		Cursor: cur, UserID: q.UserID, Limit: limit + 1,
	})
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	var total int64
	if len(rows) > 0 {
		total = rows[0].TotalCount
		if total == 0 {
			total = int64(len(rows))
		}
	}
	list := s.catalogueList(rows, limit, "catalogue:"+sort)
	list.TotalCount = &total
	return list, nil
}

func (s *catalogueService) catalogueList(rows []model.CatalogueOffer, limit int, scope string) *dto.CatalogueOfferList {
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	now := s.now()
	items := make([]dto.CatalogueOfferCard, 0, len(rows))
	for _, r := range rows {
		items = append(items, dto.CatalogueOfferCard{
			ID: r.PublicID, Title: r.Title, ImageURL: r.ImageURL,
			Price: r.Price, OriginalPrice: r.OriginalPrice, DiscountPercent: r.DiscountPercent, Currency: r.Currency,
			QuantityAvailable: r.QuantityAvailable, AvailabilityBadge: availabilityBadge(r.QuantityAvailable),
			PickupStart: r.PickupStart, PickupEnd: r.PickupEnd, PickupWindow: pickupWindowText(r.PickupStart, r.PickupEnd, now),
			CategorySlug: r.CategorySlug, CategoryName: r.CategoryName,
			DistanceM: r.DistanceM, DistanceText: distanceText(r.DistanceM),
			Store:      dto.CatalogueStoreRef{ID: r.StorePublicID, Name: r.StoreName, LogoURL: r.StoreLogoURL},
			IsFavorite: r.IsFavorite,
		})
	}
	var next *string
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		next = encodeCatCursor(scope, last.SortKey, 0, last.ID)
	}
	return &dto.CatalogueOfferList{Items: items, HasMore: hasMore, NextCursor: next}
}

func (s *catalogueService) Filters(ctx context.Context) (*dto.CatalogueFiltersResponse, error) {
	var (
		cats    []model.CatalogueCategory
		data    model.CatalogueFilterData
		catsErr error
		dataErr error
		wg      sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		cats, catsErr = s.cachedCategories(ctx)
	}()
	go func() {
		defer wg.Done()
		data, dataErr = s.cachedFilterData(ctx)
	}()
	wg.Wait()

	if catsErr != nil {
		return nil, exception.NewInternalServer(catsErr)
	}
	if dataErr != nil {
		return nil, exception.NewInternalServer(dataErr)
	}
	res := &dto.CatalogueFiltersResponse{
		// Labels of the three home tabs: adjust to the final product copy.
		Kinds: []dto.FilterOption{
			{Value: catKindBakery, Label: "نانوایی و شیرینی"},
			{Value: catKindReadyMeal, Label: "غذای آماده"},
			{Value: catKindGrocery, Label: "مواد غذایی"},
		},
		Categories: make([]dto.HomeCategoryResponse, 0, len(cats)),
		Allergens:  make([]dto.FilterOption, 0, len(data.Allergens)),
		Price:      dto.FilterPriceRange{Min: data.PriceMin, Max: data.PriceMax},
		SortOptions: []dto.FilterOption{
			{Value: catSortRelevance, Label: "مرتبط‌ترین"},
			{Value: catSortNearest, Label: "نزدیک‌ترین"},
			{Value: catSortPriceAsc, Label: "ارزان‌ترین"},
			{Value: catSortPriceDesc, Label: "گران‌ترین"},
			{Value: catSortNewest, Label: "جدیدترین"},
		},
		OfferCount:     data.OfferCount,
		NearbyRadiusKm: catNearbyRadiusKm,
		PickupTime: dto.FilterPickupTimeConfig{
			Min:         catPickupTimeMin,
			Max:         catPickupTimeMax,
			StepMinutes: catPickupTimeStepMin,
		},
		PickupDayRange: dto.FilterPickupDayRange{
			MinDaysAhead: catPickupMinDaysAhead,
			MaxDaysAhead: catPickupMaxDaysAhead,
		},
		Timezone: catTimezone,
	}
	for _, c := range cats {
		res.Categories = append(res.Categories, dto.HomeCategoryResponse{ID: c.ID, Slug: c.Slug, Name: c.NameFA, Kind: c.Kind})
	}
	for _, a := range data.Allergens {
		res.Allergens = append(res.Allergens, dto.FilterOption{Value: a.Code, Label: a.NameFA})
	}
	return res, nil
}

func (s *catalogueService) MapOffers(ctx context.Context, q dto.MapQuery) (*dto.CatalogueMapResponse, error) {
	v := &catValidator{}
	if q.Lat == nil || q.Lng == nil {
		v.add("lat", "lat and lng are required")
	}
	lat, lng := v.latLng(q.Lat, q.Lng)
	radius := v.radius(q.RadiusKm, mapDefaultRadiusKm)
	cats := v.categoryIDs(q.CategoryIDs)
	kind := v.kind(q.Kind)
	limit := v.limit(q.Limit, mapDefaultLimit, mapMaxLimit)
	if err := v.err(); err != nil {
		return nil, err
	}

	rows, err := s.repo.Map(ctx, model.CatalogueMapSearch{
		Lat: *lat, Lng: *lng, RadiusKm: radius, CategoryIDs: cats, Kind: kind, UserID: q.UserID, Limit: limit,
	})
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	now := s.now()
	items := make([]dto.CatalogueMapOffer, 0, len(rows))
	for _, r := range rows {
		items = append(items, dto.CatalogueMapOffer{
			ID: r.PublicID, Title: r.Title, ImageURL: r.ImageURL,
			Price: r.Price, OriginalPrice: r.OriginalPrice, DiscountPercent: r.DiscountPercent, Currency: r.Currency,
			QuantityAvailable: r.QuantityAvailable, PickupWindow: pickupWindowText(r.PickupStart, r.PickupEnd, now),
			CategorySlug: r.CategorySlug, DistanceM: r.DistanceM, DistanceText: distanceText(r.DistanceM),
			Store:      dto.CatalogueStoreRef{ID: r.StorePublicID, Name: r.StoreName},
			Location:   dto.StoreLocationResponse{Latitude: r.StoreLat, Longitude: r.StoreLng},
			IsFavorite: r.IsFavorite,
		})
	}
	return &dto.CatalogueMapResponse{
		Center:   dto.StoreLocationResponse{Latitude: *lat, Longitude: *lng},
		RadiusKm: radius,
		Items:    items,
	}, nil
}

// ---------------------------------------------------------------- favorites

func (s *catalogueService) ListFavorites(ctx context.Context, userPublicID string, q dto.FavoritesQuery) (*dto.CatalogueOfferList, error) {
	v := &catValidator{}
	lat, lng := v.latLng(q.Lat, q.Lng)
	limit := v.limit(q.Limit, catDefaultLimit, catMaxLimit)
	cur := v.cursor(q.Cursor, catCursorScopeFavs)
	if err := v.err(); err != nil {
		return nil, err
	}
	rows, err := s.repo.Favorites(ctx, model.CatalogueFavoritesSearch{
		UserPublicID: userPublicID, Lat: lat, Lng: lng, Cursor: cur, Limit: limit + 1,
	})
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return s.catalogueList(rows, limit, catCursorScopeFavs), nil
}

func (s *catalogueService) AddFavorite(ctx context.Context, userPublicID, offerPublicID string) (*dto.FavoriteOfferResponse, error) {
	id, err := uuid.Parse(strings.TrimSpace(offerPublicID))
	if err != nil {
		return nil, exception.NewBadRequest("invalid offer id: must be a UUID", nil)
	}
	found, err := s.repo.AddFavorite(ctx, userPublicID, id.String())
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	if !found {
		return nil, exception.NewNotFound("offer not found")
	}
	return &dto.FavoriteOfferResponse{OfferID: id.String(), IsFavorite: true}, nil
}

func (s *catalogueService) RemoveFavorite(ctx context.Context, userPublicID, offerPublicID string) error {
	id, err := uuid.Parse(strings.TrimSpace(offerPublicID))
	if err != nil {
		return exception.NewBadRequest("invalid offer id: must be a UUID", nil)
	}
	if err := s.repo.RemoveFavorite(ctx, userPublicID, id.String()); err != nil {
		return exception.NewInternalServer(err)
	}
	return nil
}

func (s *catalogueService) UserExists(ctx context.Context, userID int64) (bool, error) {
	ok, err := s.repo.UserExists(ctx, userID)
	if err != nil {
		return false, exception.NewInternalServer(err)
	}
	return ok, nil
}

// ---------------------------------------------------------------- product details (TEAM-47)

func (s *catalogueService) OfferDetail(ctx context.Context, offerPublicID string, q dto.OfferDetailQuery) (*dto.OfferDetailResponse, error) {
	v := &catValidator{}
	id, parseErr := uuid.Parse(strings.TrimSpace(offerPublicID))
	if parseErr != nil {
		v.add("id", "must be a valid UUID")
	}
	lat, lng := v.latLng(q.Lat, q.Lng)
	if err := v.err(); err != nil {
		return nil, err
	}

	row, err := s.repo.OfferDetail(ctx, id.String(), lat, lng, q.UserID)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	if row == nil {
		return nil, exception.NewNotFound("offer not found")
	}

	allergens := make([]dto.FilterOption, 0, len(row.Allergens))
	for _, a := range row.Allergens {
		allergens = append(allergens, dto.FilterOption{Value: a.Code, Label: a.NameFA})
	}

	now := s.now()
	return &dto.OfferDetailResponse{
		ID:                   row.PublicID,
		Title:                row.Title,
		Description:          row.Description,
		ImageURL:             row.ImageURL,
		Price:                row.Price,
		OriginalPrice:        row.OriginalPrice,
		DiscountPercent:      row.DiscountPercent,
		Currency:             row.Currency,
		QuantityAvailable:    row.QuantityAvailable,
		AvailabilityBadge:    availabilityBadge(row.QuantityAvailable),
		PickupStart:          row.PickupStart,
		PickupEnd:            row.PickupEnd,
		PickupWindow:         pickupWindowText(row.PickupStart, row.PickupEnd, now),
		CancellationDeadline: resolveCancellationDeadline(row.CancellationDeadline, row.PickupStart),
		CategorySlug:         row.CategorySlug,
		CategoryName:         row.CategoryName,
		Allergens:            allergens,
		AllergensDeclared:    row.AllergensDeclared,
		DistanceM:            row.DistanceM,
		DistanceText:         distanceText(row.DistanceM),
		Store: dto.OfferDetailStore{
			ID:                 row.StorePublicID,
			Name:               row.StoreName,
			LogoURL:            row.StoreLogoURL,
			City:               row.StoreCity,
			District:           row.StoreDistrict,
			Address:            joinPersianAddress(row.StoreCity, row.StoreAddressLine),
			PickupInstructions: row.StorePickupInstructions,
			Location:           dto.StoreLocationResponse{Latitude: row.StoreLat, Longitude: row.StoreLng},
		},
		IsFavorite: row.IsFavorite,
	}, nil
}

func resolveCancellationDeadline(explicit *time.Time, pickupStart time.Time) time.Time {
	if explicit != nil {
		return explicit.UTC()
	}
	return pickupStart.UTC().Add(-defaultCancellationCutoff)
}

func joinPersianAddress(city, line string) string {
	city = strings.TrimSpace(city)
	line = strings.TrimSpace(line)
	switch {
	case city == "":
		return line
	case line == "":
		return city
	default:
		return city + "، " + line
	}
}

// ---------------------------------------------------------------- validation

type catValidator struct{ msgs []string }

func (v *catValidator) add(field, msg string) { v.msgs = append(v.msgs, field+": "+msg) }

// err returns one 400 whose message lists every invalid parameter, so the client can fix them in one go.
func (v *catValidator) err() error {
	if len(v.msgs) == 0 {
		return nil
	}
	return exception.NewBadRequest("invalid query parameters: "+strings.Join(v.msgs, "; "), nil)
}

func (v *catValidator) latLng(lat, lng *float64) (*float64, *float64) {
	if lat == nil && lng == nil {
		return nil, nil
	}
	ok := true
	if lat == nil || lng == nil {
		v.add("lat", "lat and lng must be sent together")
		return nil, nil
	}
	if *lat < -90 || *lat > 90 {
		v.add("lat", "must be between -90 and 90")
		ok = false
	}
	if *lng < -180 || *lng > 180 {
		v.add("lng", "must be between -180 and 180")
		ok = false
	}
	if !ok {
		return nil, nil
	}
	return lat, lng
}

func (v *catValidator) radius(r *float64, def float64) float64 {
	if r == nil {
		return def
	}
	if *r <= 0 || *r > catMaxRadiusKm || math.IsNaN(*r) {
		v.add("radius_km", fmt.Sprintf("must be > 0 and <= %.0f", catMaxRadiusKm))
		return def
	}
	return *r
}

func (v *catValidator) limit(l *int, def, max int) int {
	if l == nil {
		return def
	}
	if *l < 1 || *l > max {
		v.add("limit", fmt.Sprintf("must be between 1 and %d", max))
		return def
	}
	return *l
}

func (v *catValidator) categoryIDs(in []int) []int16 {
	if len(in) > catMaxListItems {
		v.add("category", fmt.Sprintf("at most %d values", catMaxListItems))
		return nil
	}
	out := make([]int16, 0, len(in))
	for _, id := range in {
		if id < 1 || id > catMaxCategoryID {
			v.add("category", fmt.Sprintf("invalid category id %d", id))
			continue
		}
		out = append(out, int16(id))
	}
	return out
}

func (v *catValidator) kind(k string) string {
	k = strings.ToLower(strings.TrimSpace(k))
	switch k {
	case "", catKindBakery, catKindReadyMeal, catKindGrocery:
		return k
	}
	v.add("kind", "must be one of bakery, ready_meal, grocery")
	return ""
}

func (v *catValidator) allergens(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		a := strings.ToLower(strings.TrimSpace(raw))
		if a == "" || seen[a] {
			continue
		}
		valid := false
		for _, code := range catAllergenCodes {
			if code == a {
				valid = true
				break
			}
		}
		if !valid {
			v.add("exclude_allergens", fmt.Sprintf("unknown allergen %q", raw))
			continue
		}
		seen[a] = true
		out = append(out, a)
	}
	return out
}

// ---------------------------------------------------------------- cursors

// A cursor is opaque to clients: base64url(JSON). It is bound to the list it came from
// (section / sort), so a cursor from price_asc is rejected for newest instead of silently skipping rows.
type catCursor struct {
	Scope string `json:"s"`
	K1    int64  `json:"a"`
	K2    int64  `json:"b"`
	ID    int64  `json:"i"`
}

func encodeCatCursor(scope string, k1, k2, id int64) *string {
	raw, _ := json.Marshal(catCursor{Scope: scope, K1: k1, K2: k2, ID: id})
	s := base64.RawURLEncoding.EncodeToString(raw)
	return &s
}

func (v *catValidator) cursor(raw, scope string) *model.CatalogueCursor {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if len(raw) > catCursorMaxEncoded {
		v.add("cursor", "invalid cursor")
		return nil
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	var c catCursor
	if err != nil || json.Unmarshal(b, &c) != nil || c.Scope != scope {
		v.add("cursor", "invalid cursor for this list (do not change filters or sort between pages)")
		return nil
	}
	return &model.CatalogueCursor{K1: c.K1, K2: c.K2, ID: c.ID}
}

// ---------------------------------------------------------------- presentation helpers

var catQueryReplacer = strings.NewReplacer("ي", "ی", "ك", "ک", "ـ", "", "\u200e", "", "\u200f", "")

// normalizeCatQuery unifies Arabic/Persian letter variants and collapses whitespace.
func normalizeCatQuery(s string) string {
	return strings.Join(strings.Fields(catQueryReplacer.Replace(s)), " ")
}

var tehranLoc = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Tehran"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Tehran", 3*3600+1800) // Iran has had no DST since 2022
}()

func availabilityBadge(qty int) string {
	return fmt.Sprintf("%s بسته موجود", toPersianDigits(fmt.Sprintf("%d", qty)))
}

func pickupWindowText(start, end, now time.Time) string {
	if start.IsZero() || end.IsZero() {
		return ""
	}
	s, e, n := start.In(tehranLoc), end.In(tehranLoc), now.In(tehranLoc)
	day := ""
	switch {
	case sameDay(s, n):
		day = "امروز، "
	case sameDay(s, n.AddDate(0, 0, 1)):
		day = "فردا، "
	}
	return fmt.Sprintf("%s%s-%s", day, toPersianDigits(s.Format("15:04")), toPersianDigits(e.Format("15:04")))
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func distanceText(m *int64) string {
	if m == nil {
		return ""
	}
	if *m < 1000 {
		return fmt.Sprintf("%s متر", toPersianDigits(fmt.Sprintf("%d", *m)))
	}
	return fmt.Sprintf("%s کیلومتر", toPersianDigits(fmt.Sprintf("%.1f", float64(*m)/1000)))
}

// parseTimeOfDay validates an optional "HH:MM" (24-hour) string and returns the
// normalized "HH:MM" value, minutes since midnight, and whether it is valid.
func parseTimeOfDay(raw string) (string, int, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0, true
	}
	t, err := time.Parse("15:04", s)
	if err != nil || len(s) != 5 {
		return "", 0, false
	}
	return t.Format("15:04"), t.Hour()*60 + t.Minute(), true
}
