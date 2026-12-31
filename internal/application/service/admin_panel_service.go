package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	serviceinterface "github.com/tahedig/too-good-to-go/backend/internal/application/service/interface"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/repository"
	"github.com/tahedig/too-good-to-go/backend/pkg/validation"
)

type adminPanelService struct {
	repo repository.AdminPanelRepository
}

func NewAdminPanelService(repo repository.AdminPanelRepository) serviceinterface.AdminPanelService {
	return &adminPanelService{repo: repo}
}

func requireAdminPublicID(audit model.AdminAudit) error {
	if strings.TrimSpace(audit.AdminPublicID) == "" {
		return exception.NewUnauthorized("احراز هویت مدیر الزامی است")
	}
	return nil
}

func generatePlanCode(name string) string {
	slug := strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	lastHyphen := false
	for _, r := range slug {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			lastHyphen = false
		} else if !lastHyphen && b.Len() > 0 {
			b.WriteByte('-')
			lastHyphen = true
		}
	}
	code := strings.Trim(b.String(), "-")
	if code == "" {
		code = "plan"
	}
	suffix := strings.ToLower(strings.ReplaceAll(uuid.New().String(), "-", ""))[:8]
	return code + "-" + suffix
}

func adminPanelPage[T any](items []T, total, page, limit int) *serviceinterface.AdminPage[T] {
	return &serviceinterface.AdminPage[T]{Items: items, Total: total, Page: page, Limit: limit}
}

func parsePanelPage(page, limit int) (int, int, error) {
	page, limit, fields := ParseAdminPagination(page, limit)
	if page > 1_000_000 {
		fields = append(fields, exception.FieldError{Field: "page", Message: "must not exceed 1000000"})
	}
	if len(fields) != 0 {
		return page, limit, exception.NewBadRequest("invalid pagination", fields)
	}
	return page, limit, nil
}

func (s *adminPanelService) ListPlans(ctx context.Context, page, limit int) (*serviceinterface.AdminPage[model.AdminPlan], error) {
	page, limit, err := parsePanelPage(page, limit)
	if err != nil {
		return nil, err
	}
	items, total, err := s.repo.ListPlans(ctx, page, limit)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return adminPanelPage(items, total, page, limit), nil
}

func (s *adminPanelService) SavePlan(ctx context.Context, plan model.AdminPlan, audit model.AdminAudit) (*model.AdminPlan, error) {
	if err := requireAdminPublicID(audit); err != nil {
		return nil, err
	}
	var fields []exception.FieldError
	if strings.TrimSpace(plan.NameFa) == "" {
		fields = append(fields, exception.FieldError{Field: "name", Message: "نام طرح الزامی است"})
	}
	if plan.Code == "" {
		plan.Code = generatePlanCode(plan.NameFa)
	}
	if len(plan.Code) > 80 {
		fields = append(fields, exception.FieldError{Field: "code", Message: "کد طرح حداکثر ۸۰ کاراکتر باشد"})
	}
	if plan.MonthlyPrice < 0 {
		fields = append(fields, exception.FieldError{Field: "monthly_price", Message: "قیمت ماهانه نباید منفی باشد"})
	}
	if plan.CommissionRate < 0 || plan.CommissionRate > 100 {
		fields = append(fields, exception.FieldError{Field: "commission_percent", Message: "درصد کمیسیون باید بین ۰ تا ۱۰۰ باشد"})
	}
	if plan.MaxStores < 1 {
		plan.MaxStores = 1
	}
	if plan.MaxActiveOffers < 1 {
		fields = append(fields, exception.FieldError{Field: "max_products", Message: "تعداد محصولات باید بزرگ‌تر از صفر باشد"})
	}
	if plan.DurationDays < 1 {
		plan.DurationDays = 30
	}
	if len(fields) > 0 {
		return nil, exception.NewBadRequest("invalid plan", fields)
	}
	plan.Code = strings.TrimSpace(plan.Code)
	plan.NameFa = strings.TrimSpace(plan.NameFa)
	if plan.ID == 0 {
		audit.Action = "plan.create"
	} else {
		audit.Action = "plan.update"
	}
	audit.EntityType = "subscription_plan"
	audit.EntityID = fmt.Sprint(plan.ID)
	audit.Details = map[string]any{"code": plan.Code}
	updated, err := s.repo.SavePlan(ctx, plan, audit)
	if err != nil {
		return nil, panelRepoError(err)
	}
	return updated, nil
}

func (s *adminPanelService) UpdatePlan(ctx context.Context, id int16, update model.AdminPlanUpdate, audit model.AdminAudit) (*model.AdminPlan, error) {
	if err := requireAdminPublicID(audit); err != nil {
		return nil, err
	}
	if id < 1 {
		return nil, exception.NewBadRequest("شناسه طرح نامعتبر است", []exception.FieldError{{Field: "id", Message: "شناسه طرح باید مثبت باشد"}})
	}
	if update.NameFa != nil {
		name := strings.TrimSpace(*update.NameFa)
		if name == "" {
			return nil, exception.NewBadRequest("نام طرح نامعتبر است", []exception.FieldError{{Field: "name", Message: "نام طرح نباید خالی باشد"}})
		}
		*update.NameFa = name
	}
	if update.MonthlyPrice != nil && *update.MonthlyPrice < 0 {
		return nil, exception.NewBadRequest("قیمت نامعتبر است", []exception.FieldError{{Field: "monthly_price", Message: "قیمت ماهانه نباید منفی باشد"}})
	}
	if update.CommissionRate != nil && (*update.CommissionRate < 0 || *update.CommissionRate > 100) {
		return nil, exception.NewBadRequest("کمیسیون نامعتبر است", []exception.FieldError{{Field: "commission_percent", Message: "درصد کمیسیون باید بین ۰ تا ۱۰۰ باشد"}})
	}
	if update.MaxActiveOffers != nil && *update.MaxActiveOffers < 1 {
		return nil, exception.NewBadRequest("تعداد محصولات نامعتبر است", []exception.FieldError{{Field: "max_products", Message: "تعداد محصولات باید بزرگ‌تر از صفر باشد"}})
	}
	if update.MaxStores != nil && *update.MaxStores < 1 {
		return nil, exception.NewBadRequest("تعداد فروشگاه نامعتبر است", []exception.FieldError{{Field: "max_stores", Message: "تعداد فروشگاه باید بزرگ‌تر از صفر باشد"}})
	}
	if update.DurationDays != nil && *update.DurationDays < 1 {
		return nil, exception.NewBadRequest("مدت نامعتبر است", []exception.FieldError{{Field: "duration_days", Message: "مدت اشتراک باید بزرگ‌تر از صفر باشد"}})
	}
	audit.Action = "plan.update"
	audit.EntityType = "subscription_plan"
	audit.EntityID = fmt.Sprint(id)
	row, err := s.repo.UpdatePlan(ctx, id, update, audit)
	return row, panelRepoError(err)
}

func (s *adminPanelService) ListSubscriptions(ctx context.Context, status, search string, page, limit int) (*serviceinterface.AdminPage[model.AdminSubscription], error) {
	page, limit, err := parsePanelPage(page, limit)
	if err != nil {
		return nil, err
	}
	if status != "" && !oneOf(status, "pending_review", "active", "expired", "rejected", "cancelled") {
		return nil, exception.NewBadRequest("invalid subscription status", []exception.FieldError{{Field: "status", Message: "must be a valid subscription status"}})
	}
	searchFields := func() []exception.FieldError {
		normalized, fields := NormalizeAdminSearch(search)
		search = normalized
		return fields
	}()
	if len(searchFields) > 0 {
		return nil, exception.NewBadRequest("عبارت جستجوی نامعتبر است", searchFields)
	}
	search = EscapeAdminSearch(search)
	items, total, err := s.repo.ListSubscriptions(ctx, status, search, page, limit)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return adminPanelPage(items, total, page, limit), nil
}

func (s *adminPanelService) ReviewSubscription(ctx context.Context, id, status, note string, audit model.AdminAudit) (*model.AdminSubscription, error) {
	if err := requireAdminPublicID(audit); err != nil {
		return nil, err
	}
	if !validPublicID(id) {
		return nil, badPublicID("id")
	}
	if !oneOf(status, "active", "rejected", "cancelled") {
		return nil, exception.NewBadRequest("invalid subscription status", []exception.FieldError{{Field: "status", Message: "must be active, rejected, or cancelled"}})
	}
	audit.Action, audit.EntityType, audit.EntityID = "subscription.review", "vendor_subscription", id
	audit.Details = map[string]any{"status": status, "note": note}
	row, err := s.repo.ReviewSubscription(ctx, id, status, strings.TrimSpace(note), audit)
	return row, panelRepoError(err)
}

func (s *adminPanelService) GetFinanceOverview(ctx context.Context, period string) (*model.AdminFinanceOverview, error) {
	period = strings.TrimSpace(period)
	if period == "" {
		period = "month"
	}
	if !oneOf(period, "week", "month", "quarter") {
		return nil, exception.NewBadRequest("invalid period", []exception.FieldError{{Field: "period", Message: "must be week, month, or quarter"}})
	}
	row, err := s.repo.GetFinanceOverview(ctx, period)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return row, nil
}

func (s *adminPanelService) GetFinanceReport(ctx context.Context, period string) (*model.AdminFinanceReport, error) {
	period = strings.TrimSpace(period)
	if period == "" {
		period = "month"
	}
	if !oneOf(period, "week", "month", "quarter") {
		return nil, exception.NewBadRequest("invalid report period", []exception.FieldError{{Field: "period", Message: "must be week, month, or quarter"}})
	}
	row, err := s.repo.GetFinanceReport(ctx, period)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return row, nil
}

func (s *adminPanelService) ListTransactions(ctx context.Context, search string, page, limit int) (*serviceinterface.AdminPage[model.AdminTransaction], error) {
	page, limit, err := parsePanelPage(page, limit)
	if err != nil {
		return nil, err
	}
	search, fields := NormalizeAdminSearch(search)
	if len(fields) > 0 {
		return nil, exception.NewBadRequest("invalid transaction search", fields)
	}
	items, total, err := s.repo.ListTransactions(ctx, EscapeAdminSearch(search), page, limit)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return adminPanelPage(items, total, page, limit), nil
}

func (s *adminPanelService) ListSettlements(ctx context.Context, status, search string, page, limit int) (*serviceinterface.AdminPage[model.AdminSettlement], error) {
	page, limit, err := parsePanelPage(page, limit)
	if err != nil {
		return nil, err
	}
	if status != "" && !oneOf(status, "pending", "approved", "paid", "rejected") {
		return nil, exception.NewBadRequest("invalid settlement status", []exception.FieldError{{Field: "status", Message: "must be pending, approved, paid, or rejected"}})
	}
	searchFields := func() []exception.FieldError {
		normalized, fields := NormalizeAdminSearch(search)
		search = normalized
		return fields
	}()
	if len(searchFields) > 0 {
		return nil, exception.NewBadRequest("عبارت جستجوی نامعتبر است", searchFields)
	}
	search = EscapeAdminSearch(search)
	items, total, err := s.repo.ListSettlements(ctx, status, search, page, limit)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return adminPanelPage(items, total, page, limit), nil
}

func (s *adminPanelService) ReviewSettlement(ctx context.Context, id, status, bankReference, reason string, audit model.AdminAudit) (*model.AdminSettlement, error) {
	if err := requireAdminPublicID(audit); err != nil {
		return nil, err
	}
	if !validPublicID(id) {
		return nil, badPublicID("id")
	}
	if !oneOf(status, "approved", "paid", "rejected") {
		return nil, exception.NewBadRequest("invalid settlement status", []exception.FieldError{{Field: "status", Message: "must be approved, paid, or rejected"}})
	}
	if status == "rejected" {
		reason = strings.TrimSpace(reason)
		if reason == "" {
			return nil, exception.NewBadRequest("دلیل رد الزامی است", []exception.FieldError{{Field: "reason", Message: "دلیل رد الزامی است"}})
		}
		if len([]rune(reason)) > 500 {
			return nil, exception.NewBadRequest("دلیل رد بیش از حد مجاز است", []exception.FieldError{{Field: "reason", Message: "دلیل رد حداکثر ۵۰۰ کاراکتر باشد"}})
		}
	}
	if status == "paid" {
		bankReference = strings.TrimSpace(bankReference)
		if bankReference == "" {
			return nil, exception.NewBadRequest("کد ارجاع الزامی است", []exception.FieldError{{Field: "reference_code", Message: "کد ارجاع الزامی است"}})
		}
		if len([]rune(bankReference)) > 100 {
			return nil, exception.NewBadRequest("کد ارجاع بیش از حد مجاز است", []exception.FieldError{{Field: "reference_code", Message: "کد ارجاع حداکثر ۱۰۰ کاراکتر باشد"}})
		}
	}
	audit.Action, audit.EntityType, audit.EntityID = "settlement.review", "payout_request", id
	audit.Details = map[string]any{"status": status, "bank_reference": bankReference, "rejection_reason": reason}
	row, err := s.repo.ReviewSettlement(ctx, id, status, strings.TrimSpace(bankReference), strings.TrimSpace(reason), audit)
	return row, panelRepoError(err)
}

func (s *adminPanelService) GetCommission(ctx context.Context) (*model.AdminCommission, error) {
	row, err := s.repo.GetCommission(ctx)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return row, nil
}

func (s *adminPanelService) SetCommission(ctx context.Context, defaultRate *float64, overrides []model.AdminCommissionOverride, audit model.AdminAudit) (*model.AdminCommission, error) {
	if err := requireAdminPublicID(audit); err != nil {
		return nil, err
	}
	if defaultRate == nil && len(overrides) == 0 {
		return nil, exception.NewBadRequest("هیچ تنظیم کمیسیونی ارسال نشده است", nil)
	}
	if defaultRate != nil && (*defaultRate < 0 || *defaultRate > 100) {
		return nil, exception.NewBadRequest("درصد پیش‌فرض نامعتبر است", []exception.FieldError{{Field: "default_percent", Message: "باید بین ۰ تا ۱۰۰ باشد"}})
	}
	for _, override := range overrides {
		if override.CategoryID < 1 {
			return nil, exception.NewBadRequest("شناسه دسته نامعتبر است", []exception.FieldError{{Field: "category_id", Message: "شناسه دسته باید مثبت باشد"}})
		}
		if override.Percent != nil && (*override.Percent < 0 || *override.Percent > 100) {
			return nil, exception.NewBadRequest("درصد کمیسیون دسته نامعتبر است", []exception.FieldError{{Field: "percent", Message: "باید بین ۰ تا ۱۰۰ باشد"}})
		}
	}
	audit.Action, audit.EntityType = "commission.update", "commission"
	audit.EntityID = "commission"
	details := map[string]any{"category_overrides": len(overrides)}
	if defaultRate != nil {
		details["default_percent"] = *defaultRate
	}
	audit.Details = details
	row, err := s.repo.SetCommission(ctx, defaultRate, overrides, audit)
	if errors.Is(err, repository.ErrAdminCategoryNotFound) {
		return nil, exception.NewBadRequest("دسته‌بندی نامعتبر است", []exception.FieldError{{Field: "category_id", Message: "شناسه دسته‌بندی وجود ندارد"}})
	}
	return row, panelRepoError(err)
}

func (s *adminPanelService) ListTickets(ctx context.Context, status, search string, page, limit int) (*serviceinterface.AdminTicketPage, error) {
	page, limit, err := parsePanelPage(page, limit)
	if err != nil {
		return nil, err
	}
	if status != "" && !oneOf(status, "open", "in_progress", "resolved") {
		return nil, exception.NewBadRequest("invalid ticket status", []exception.FieldError{{Field: "status", Message: "must be open, in_progress, or resolved"}})
	}
	searchFields := func() []exception.FieldError {
		normalized, fields := NormalizeAdminSearch(search)
		search = normalized
		return fields
	}()
	if len(searchFields) > 0 {
		return nil, exception.NewBadRequest("عبارت جستجوی نامعتبر است", searchFields)
	}
	search = EscapeAdminSearch(search)
	items, total, summary, err := s.repo.ListTickets(ctx, status, search, page, limit)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return &serviceinterface.AdminTicketPage{
		Items:   items,
		Total:   total,
		Page:    page,
		Limit:   limit,
		Summary: summary,
	}, nil
}

func (s *adminPanelService) GetTicket(ctx context.Context, id string) (*model.AdminTicket, error) {
	if !validPublicID(id) {
		return nil, badPublicID("id")
	}
	row, err := s.repo.GetTicket(ctx, id)
	return row, panelRepoError(err)
}

func (s *adminPanelService) UpdateTicket(ctx context.Context, id, status, message string, audit model.AdminAudit) (*model.AdminTicket, error) {
	if err := requireAdminPublicID(audit); err != nil {
		return nil, err
	}
	if !validPublicID(id) {
		return nil, badPublicID("id")
	}
	if status != "" && !oneOf(status, "open", "in_progress", "resolved") {
		return nil, exception.NewBadRequest("invalid ticket status", []exception.FieldError{{Field: "status", Message: "must be open, in_progress, or resolved"}})
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return nil, exception.NewBadRequest("پاسخ پیام الزامی است", []exception.FieldError{{Field: "reply", Message: "متن پاسخ نباید خالی باشد"}})
	}
	audit.Action, audit.EntityType, audit.EntityID = "ticket.update", "support_ticket", id
	audit.Details = map[string]any{"status": status, "message_added": strings.TrimSpace(message) != ""}
	row, err := s.repo.UpdateTicket(ctx, id, status, strings.TrimSpace(message), audit)
	return row, panelRepoError(err)
}

func (s *adminPanelService) ListSettings(ctx context.Context) (*model.AdminSettings, error) {
	rows, err := s.repo.ListSettings(ctx)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return rows, nil
}

func (s *adminPanelService) UpdateSetting(ctx context.Context, key string, value json.RawMessage, audit model.AdminAudit) (*model.AdminSetting, error) {
	if err := requireAdminPublicID(audit); err != nil {
		return nil, err
	}
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 100 {
		return nil, exception.NewBadRequest("invalid setting key", []exception.FieldError{{Field: "key", Message: "must contain 1 to 100 characters"}})
	}
	if len(value) == 0 || !json.Valid(value) {
		return nil, exception.NewBadRequest("invalid setting value", []exception.FieldError{{Field: "value", Message: "must be a valid JSON value"}})
	}
	switch key {
	case "support_phone":
		var phone string
		if err := json.Unmarshal(value, &phone); err != nil {
			return nil, exception.NewBadRequest("invalid support phone", []exception.FieldError{{Field: "support_phone", Message: "must be a string"}})
		}
		if _, err := validation.NormalizePhone(phone); err != nil {
			return nil, exception.NewBadRequest("invalid support phone", []exception.FieldError{{Field: "support_phone", Message: "must be a valid phone number"}})
		}
	case "cancel_window_hours":
		var hours int
		if err := json.Unmarshal(value, &hours); err != nil || hours < 0 || hours > 72 {
			return nil, exception.NewBadRequest("invalid cancellation window", []exception.FieldError{{Field: "cancel_window_hours", Message: "must be an integer between 0 and 72"}})
		}
	case "maintenance_mode":
		var enabled bool
		if err := json.Unmarshal(value, &enabled); err != nil {
			return nil, exception.NewBadRequest("invalid maintenance mode", []exception.FieldError{{Field: "maintenance_mode", Message: "must be a boolean"}})
		}
	default:
		return nil, exception.NewBadRequest("unknown setting", []exception.FieldError{{Field: "key", Message: "must be a supported platform setting"}})
	}
	audit.Action, audit.EntityType, audit.EntityID = "setting.update", "platform_setting", key
	var decoded any
	_ = json.Unmarshal(value, &decoded)
	audit.Details = map[string]any{"value": decoded}
	row, err := s.repo.UpdateSetting(ctx, key, value, audit)
	return row, panelRepoError(err)
}

func (s *adminPanelService) UpdateSettings(ctx context.Context, values map[string]json.RawMessage, audit model.AdminAudit) (*model.AdminSettings, error) {
	if err := requireAdminPublicID(audit); err != nil {
		return nil, err
	}
	if len(values) == 0 {
		return nil, exception.NewBadRequest("هیچ تنظیماتی ارسال نشده است", nil)
	}
	normalized := make(map[string]json.RawMessage, len(values))
	for key, value := range values {
		switch key {
		case "support_phone":
			var phone string
			if err := json.Unmarshal(value, &phone); err != nil {
				return nil, exception.NewBadRequest("شماره پشتیبانی نامعتبر است", []exception.FieldError{{Field: "support_phone", Message: "شماره پشتیبانی باید رشته باشد"}})
			}
			phone, err := validation.NormalizePhone(phone)
			if err != nil {
				return nil, exception.NewBadRequest("شماره پشتیبانی نامعتبر است", []exception.FieldError{{Field: "support_phone", Message: "شماره پشتیبانی معتبر نیست"}})
			}
			normalized[key], _ = json.Marshal(phone)
		case "cancel_window_hours":
			var hours int
			if err := json.Unmarshal(value, &hours); err != nil || hours < 0 || hours > 72 {
				return nil, exception.NewBadRequest("پنجره لغو نامعتبر است", []exception.FieldError{{Field: "cancel_window_hours", Message: "باید عددی بین ۰ تا ۷۲ باشد"}})
			}
			normalized[key] = value
		case "maintenance_mode":
			var enabled bool
			if err := json.Unmarshal(value, &enabled); err != nil {
				return nil, exception.NewBadRequest("حالت نگهداری نامعتبر است", []exception.FieldError{{Field: "maintenance_mode", Message: "باید مقدار بولی باشد"}})
			}
			normalized[key] = value
		default:
			return nil, exception.NewBadRequest("تنظیم ناشناخته است", []exception.FieldError{{Field: "key", Message: "این تنظیم پشتیبانی نمی‌شود"}})
		}
	}
	audit.Action = "settings.update"
	audit.EntityType = "platform_settings"
	audit.EntityID = "platform"
	details := make(map[string]any, len(normalized))
	for key, value := range normalized {
		var decoded any
		_ = json.Unmarshal(value, &decoded)
		details[key] = decoded
	}
	audit.Details = details
	row, err := s.repo.UpdateSettings(ctx, normalized, audit)
	return row, panelRepoError(err)
}

func (s *adminPanelService) ListActivity(ctx context.Context, search string, page, limit int) (*serviceinterface.AdminPage[model.AdminActivity], error) {
	page, limit, err := parsePanelPage(page, limit)
	if err != nil {
		return nil, err
	}
	search, fields := NormalizeAdminSearch(search)
	if len(fields) > 0 {
		return nil, exception.NewBadRequest("عبارت جستجوی نامعتبر است", fields)
	}
	search = EscapeAdminSearch(search)
	items, total, err := s.repo.ListActivity(ctx, search, page, limit)
	if err != nil {
		return nil, exception.NewInternalServer(err)
	}
	return adminPanelPage(items, total, page, limit), nil
}

func panelRepoError(err error) error {
	if errors.Is(err, repository.ErrAdminPublicUserNotFound) {
		return exception.NewUnauthorized("احراز هویت مدیر معتبر نیست")
	}
	if errors.Is(err, repository.ErrAdminPanelConflict) {
		return exception.NewConflict("این درخواست قبلاً بررسی شده است")
	}
	if errors.Is(err, repository.ErrAdminPanelNotFound) {
		return exception.NewNotFound("admin resource not found")
	}
	if err != nil {
		return exception.NewInternalServer(err)
	}
	return nil
}

func validPublicID(id string) bool { _, err := uuid.Parse(id); return err == nil }
func badPublicID(field string) error {
	return exception.NewBadRequest("invalid public ID", []exception.FieldError{{Field: field, Message: "must be a UUID"}})
}
func oneOf(value string, choices ...string) bool {
	for _, choice := range choices {
		if value == choice {
			return true
		}
	}
	return false
}
