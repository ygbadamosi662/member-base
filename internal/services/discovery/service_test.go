package discovery_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"member-base/internal/models"
	"member-base/internal/services/audit"
	"member-base/internal/services/discovery"
	"member-base/internal/storage/repositories"
	auditrepo "member-base/internal/storage/repositories/audit_event"
	idrepo "member-base/internal/storage/repositories/member_identifier"
)

type mockIDStore struct {
	matches []models.DiscoveryMembershipMatch
}

func (m *mockIDStore) Save(_ context.Context, _ idrepo.SaveMemberIdentifierDTO) (*models.MemberIdentifier, error) {
	return nil, nil
}
func (m *mockIDStore) FindByID(_ context.Context, _ string) (*models.MemberIdentifier, error) {
	return nil, nil
}
func (m *mockIDStore) FindByFilter(_ context.Context, _ idrepo.MemberIdentifierFilter) (*repositories.PaginationDTO[*models.MemberIdentifier], error) {
	return nil, nil
}
func (m *mockIDStore) Update(_ context.Context, _ idrepo.SaveMemberIdentifierDTO) error { return nil }
func (m *mockIDStore) Delete(_ context.Context, _ string) error                       { return nil }
func (m *mockIDStore) ListByMember(_ context.Context, _ string) ([]*models.MemberIdentifier, error) {
	return nil, nil
}
func (m *mockIDStore) FindByMembershipAndValue(_ context.Context, _, _, _ string) (*models.MemberIdentifier, error) {
	return nil, nil
}
func (m *mockIDStore) FindPendingByMemberAndKey(_ context.Context, _, _ string) (*models.MemberIdentifier, error) {
	return nil, nil
}
func (m *mockIDStore) FindCurrentByMemberAndKey(_ context.Context, _, _ string) (*models.MemberIdentifier, error) {
	return nil, nil
}
func (m *mockIDStore) DiscardPending(_ context.Context, _, _ string) error { return nil }
func (m *mockIDStore) PromotePendingToCurrent(_ context.Context, _, _, _ string) (*models.MemberIdentifier, error) {
	return nil, nil
}
func (m *mockIDStore) DiscoverEstablishedByValue(_ context.Context, _, _ string) ([]models.DiscoveryMembershipMatch, error) {
	return m.matches, nil
}

type mockAuditStore struct {
	mu     sync.Mutex
	events []models.AuditEvent
}

func (a *mockAuditStore) Save(_ context.Context, dto auditrepo.SaveAuditEventDTO) (*models.AuditEvent, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	ev := models.AuditEvent{
		ID: dto.ID, Operation: dto.Operation, Metadata: dto.Metadata, CreatedAt: time.Now().UTC(),
	}
	a.events = append(a.events, ev)
	return &ev, nil
}
func (a *mockAuditStore) FindByFilter(_ context.Context, _ auditrepo.AuditEventFilter) (*repositories.PaginationDTO[*models.AuditEvent], error) {
	return nil, nil
}
func (a *mockAuditStore) ListByMembership(_ context.Context, _, _ string, _, _ int) ([]models.AuditEvent, int, error) {
	return nil, 0, nil
}

func TestDiscoveryServiceResponsesAndAuditPrivacy(t *testing.T) {
	ctx := context.Background()
	auditStore := &mockAuditStore{}
	idStore := &mockIDStore{}
	svc := discovery.NewService(idStore, audit.NewService(auditStore))

	if len(svc.SupportedIdentifierTypes()) == 0 {
		t.Fatal("expected supported identifier types")
	}

	// No match
	noMatch, err := svc.DiscoverMemberships(ctx, models.IdentifierCategoryEmail, "", "", "nobody@example.com")
	if err != nil || noMatch.Matched || len(noMatch.Matches) != 0 {
		t.Fatalf("expected clean no-match, got %+v err=%v", noMatch, err)
	}

	// Multiple matches (one current, one historical)
	idStore.matches = []models.DiscoveryMembershipMatch{
		{MembershipID: "ms-1", MembershipName: "Alpha Club", MatchType: models.DiscoveryMatchCurrent},
		{MembershipID: "ms-2", MembershipName: "Beta Guild", MatchType: models.DiscoveryMatchHistorical, ResultCode: models.AuthCodeOutdatedIdentifier},
	}
	multi, err := svc.DiscoverMemberships(ctx, models.IdentifierCategoryEmail, "", "", "Alice@Example.com")
	if err != nil || !multi.Matched || len(multi.Matches) != 2 {
		t.Fatalf("expected 2 separate matches, got %+v err=%v", multi, err)
	}

	// Phone discovery: both national (with country_code) and E.164 (without country_code)
	idStore.matches = []models.DiscoveryMembershipMatch{
		{MembershipID: "ms-ng", MembershipName: "NG Club", MatchType: models.DiscoveryMatchCurrent},
	}
	phoneDisc, err := svc.DiscoverMemberships(ctx, models.IdentifierCategoryPhone, "NG", "", "0803 123 4567")
	if err != nil || !phoneDisc.Matched || len(phoneDisc.Matches) != 1 {
		t.Fatalf("expected 1 phone discovery match (national+country), got %+v err=%v", phoneDisc, err)
	}
	phoneDiscE164, err := svc.DiscoverMemberships(ctx, models.IdentifierCategoryPhone, "", "", "+234 803-123-4567")
	if err != nil || !phoneDiscE164.Matched || len(phoneDiscE164.Matches) != 1 {
		t.Fatalf("expected 1 phone discovery match (E.164), got %+v err=%v", phoneDiscE164, err)
	}

	// Custom identifier discovery (case-preserving)
	customDisc, err := svc.DiscoverMembershipsWithCustom(ctx, models.IdentifierCategoryCustom, "", "", "vecs_participant_id", "VECS-Part-001")
	if err != nil || !customDisc.Matched || len(customDisc.Matches) != 1 {
		t.Fatalf("expected 1 custom discovery match, got %+v err=%v", customDisc, err)
	}

	// Verify discovery audit never stores plaintext email, phone, or custom value
	for _, ev := range auditStore.events {
		for _, v := range ev.Metadata {
			if s, ok := v.(string); ok && (s == "nobody@example.com" || s == "alice@example.com" || s == "+2348031234567" || s == "VECS-Part-001") {
				t.Fatalf("discovery audit leaked personal identifier value %q", s)
			}
		}
	}
}
