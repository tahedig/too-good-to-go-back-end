package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
	"github.com/tahedig/too-good-to-go/backend/internal/domain/model"
	"github.com/tahedig/too-good-to-go/backend/internal/infrastructure/repository/memory"
)

func TestAdminPanelPlanMutationPaginationAndAudit(t *testing.T) {
	repo := memory.NewAdminPanelRepository()
	svc := NewAdminPanelService(repo)
	ctx := context.Background()
	audit := model.AdminAudit{AdminPublicID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", IP: "127.0.0.1", RequestID: "req-1"}
	created, err := svc.SavePlan(ctx, model.AdminPlan{
		Code: "starter", NameFa: "Starter", MonthlyPrice: 100, CommissionRate: 12.5,
		MaxStores: 1, MaxActiveOffers: 5, DurationDays: 30, IsActive: true,
	}, audit)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 {
		t.Fatal("expected assigned plan id")
	}
	page, err := svc.ListPlans(ctx, 1, 1)
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].Code != "starter" {
		t.Fatalf("unexpected plan page: page=%+v err=%v", page, err)
	}
	activity, err := svc.ListActivity(ctx, "", 1, 20)
	if err != nil || activity.Total != 1 || len(activity.Items) != 1 {
		t.Fatalf("expected mutation audit entry, page=%+v err=%v", activity, err)
	}
	if _, err := uuid.Parse(activity.Items[0].ID); err != nil {
		t.Fatalf("activity id is not public UUID: %q", activity.Items[0].ID)
	}
	if activity.Items[0].Action != "plan.create" || activity.Items[0].EntityID != "1" {
		t.Fatalf("unexpected audit entry: %+v", activity.Items[0])
	}
}

func TestAdminPanelRejectsInvalidPageAndPublicID(t *testing.T) {
	svc := NewAdminPanelService(memory.NewAdminPanelRepository())
	if _, err := svc.ListPlans(context.Background(), 1, 101); err == nil {
		t.Fatal("expected out-of-range limit to fail")
	} else if appErr, ok := err.(exception.AppError); !ok || appErr.Code() != exception.CodeBadRequest {
		t.Fatalf("expected BAD_REQUEST, got %v", err)
	}
	if _, err := svc.GetTicket(context.Background(), "not-a-uuid"); err == nil {
		t.Fatal("expected malformed public ID to fail")
	} else if appErr, ok := err.(exception.AppError); !ok || appErr.Code() != exception.CodeBadRequest {
		t.Fatalf("expected BAD_REQUEST, got %v", err)
	}
}

func TestAdminPanelRejectsMissingAdminPublicID(t *testing.T) {
	svc := NewAdminPanelService(memory.NewAdminPanelRepository())
	_, err := svc.SavePlan(context.Background(), model.AdminPlan{
		Code: "starter", NameFa: "Starter", MonthlyPrice: 100, CommissionRate: 10,
		MaxStores: 1, MaxActiveOffers: 5, DurationDays: 30, IsActive: true,
	}, model.AdminAudit{})
	if appErr, ok := err.(exception.AppError); !ok || appErr.Code() != exception.CodeUnauthorized {
		t.Fatalf("expected UNAUTHORIZED for missing admin public id, got %v", err)
	}
}
