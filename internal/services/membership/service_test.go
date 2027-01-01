package membership_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"member-base/internal/models"
	"member-base/internal/services/audit"
	"member-base/internal/services/membership"
	"member-base/internal/storage/repositories"
	auditrepo "member-base/internal/storage/repositories/audit_event"
	membershiprepo "member-base/internal/storage/repositories/membership"
)

type noopTx struct{}

func (n *noopTx) RunInTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type memMembershipStore struct {
	mu          sync.Mutex
	memberships map[string]models.Membership
	est         map[string]models.EstablishmentConfig
	auth        map[string]models.AuthenticationConfig
	cred        map[string]models.CredentialIssuanceConfig
	terms       map[string][]models.TermsVersion
}

func newMemMembershipStore() *memMembershipStore {
	return &memMembershipStore{
		memberships: make(map[string]models.Membership),
		est:         make(map[string]models.EstablishmentConfig),
		auth:        make(map[string]models.AuthenticationConfig),
		cred:        make(map[string]models.CredentialIssuanceConfig),
		terms:       make(map[string][]models.TermsVersion),
	}
}

func (s *memMembershipStore) Save(_ context.Context, dto membershiprepo.SaveMembershipDTO) (*models.Membership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	m := models.Membership{
		ID: dto.ID, CreatorID: dto.CreatorID, Name: dto.Name, Description: dto.Description,
		ContactIdentifierKey: dto.ContactIdentifierKey, ContactNotificationChannel: dto.ContactNotificationChannel,
		ActiveTermsVersion: dto.ActiveTermsVersion, ConfigVersion: 1, CreatedAt: now, UpdatedAt: now,
	}
	s.memberships[m.ID] = m
	return &m, nil
}
func (s *memMembershipStore) FindByID(_ context.Context, id string) (*models.Membership, error) {
	return s.FindByIDIncludeDeleted(context.Background(), id, false)
}
func (s *memMembershipStore) FindByIDIncludeDeleted(_ context.Context, id string, includeDeleted bool) (*models.Membership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.memberships[id]
	if !ok || (!includeDeleted && m.DeletedAt != nil) {
		return nil, models.ErrNotFound
	}
	return &m, nil
}
func (s *memMembershipStore) FindByFilter(_ context.Context, _ membershiprepo.MembershipFilter) (*repositories.PaginationDTO[*models.Membership], error) {
	return &repositories.PaginationDTO[*models.Membership]{}, nil
}
func (s *memMembershipStore) ListByCreator(_ context.Context, creatorID string, limit, offset int) ([]models.Membership, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var all []models.Membership
	for _, m := range s.memberships {
		if m.CreatorID == creatorID && m.DeletedAt == nil {
			all = append(all, m)
		}
	}
	total := len(all)
	if offset >= total {
		return nil, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return all[offset:end], total, nil
}
func (s *memMembershipStore) Update(_ context.Context, dto membershiprepo.SaveMembershipDTO) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ex, ok := s.memberships[dto.ID]
	if !ok || ex.DeletedAt != nil {
		return models.ErrNotFound
	}
	ex.Name = dto.Name
	ex.Description = dto.Description
	ex.ContactIdentifierKey = dto.ContactIdentifierKey
	ex.ContactNotificationChannel = dto.ContactNotificationChannel
	ex.ActiveTermsVersion = dto.ActiveTermsVersion
	ex.ConfigVersion++
	ex.UpdatedAt = time.Now().UTC()
	s.memberships[dto.ID] = ex
	return nil
}
func (s *memMembershipStore) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.memberships[id]
	if !ok || m.DeletedAt != nil {
		return models.ErrNotFound
	}
	now := time.Now().UTC()
	m.DeletedAt = &now
	s.memberships[id] = m
	return nil
}
func (s *memMembershipStore) Restore(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.memberships[id]
	if !ok || m.DeletedAt == nil {
		return models.ErrNotFound
	}
	m.DeletedAt = nil
	s.memberships[id] = m
	return nil
}
func (s *memMembershipStore) ReplaceEstablishmentConfig(_ context.Context, id string, ids []models.IdentifierRequirement, deps []models.MembershipDependency) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.est[id] = models.EstablishmentConfig{Identifiers: ids, Dependencies: deps}
	return nil
}
func (s *memMembershipStore) GetEstablishmentConfig(_ context.Context, id string) (models.EstablishmentConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.est[id], nil
}
func (s *memMembershipStore) ReplaceAuthenticationConfig(_ context.Context, id string, auths []models.AuthenticatorRequirement) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.auth[id] = models.AuthenticationConfig{Authenticators: auths}
	return nil
}
func (s *memMembershipStore) GetAuthenticationConfig(_ context.Context, id string) (models.AuthenticationConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.auth[id], nil
}
func (s *memMembershipStore) UpsertCredentialIssuanceConfig(_ context.Context, cfg models.CredentialIssuanceConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cred[cfg.MembershipID] = cfg
	return nil
}
func (s *memMembershipStore) DeleteCredentialIssuanceConfig(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cred, id)
	return nil
}
func (s *memMembershipStore) GetCredentialIssuanceConfig(_ context.Context, id string) (*models.CredentialIssuanceConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.cred[id]
	if !ok {
		return nil, nil
	}
	return &c, nil
}
func (s *memMembershipStore) CreateTermsVersion(_ context.Context, tv models.TermsVersion) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ex := range s.terms[tv.MembershipID] {
		if ex.Version == tv.Version {
			return models.ErrConflict
		}
	}
	s.terms[tv.MembershipID] = append([]models.TermsVersion{tv}, s.terms[tv.MembershipID]...)
	return nil
}
func (s *memMembershipStore) ListTermsVersions(_ context.Context, id string) ([]models.TermsVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]models.TermsVersion(nil), s.terms[id]...), nil
}

type memAuditStore struct {
	mu     sync.Mutex
	events []models.AuditEvent
}

func (s *memAuditStore) Save(_ context.Context, dto auditrepo.SaveAuditEventDTO) (*models.AuditEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ev := models.AuditEvent{
		ID: dto.ID, CreatorID: dto.CreatorID, MembershipID: dto.MembershipID,
		ResourceType: dto.ResourceType, ResourceID: dto.ResourceID,
		Operation: dto.Operation, ActorType: dto.ActorType, ActorID: dto.ActorID,
		Metadata: dto.Metadata, CreatedAt: time.Now().UTC(),
	}
	s.events = append(s.events, ev)
	return &ev, nil
}
func (s *memAuditStore) FindByFilter(_ context.Context, _ auditrepo.AuditEventFilter) (*repositories.PaginationDTO[*models.AuditEvent], error) {
	return &repositories.PaginationDTO[*models.AuditEvent]{}, nil
}
func (s *memAuditStore) ListByMembership(_ context.Context, creatorID, membershipID string, limit, offset int) ([]models.AuditEvent, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var matched []models.AuditEvent
	for i := len(s.events) - 1; i >= 0; i-- {
		ev := s.events[i]
		if ev.CreatorID != nil && *ev.CreatorID == creatorID && ev.MembershipID != nil && *ev.MembershipID == membershipID {
			matched = append(matched, ev)
		}
	}
	total := len(matched)
	if offset >= total {
		return nil, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return matched[offset:end], total, nil
}

func TestMembershipComprehensiveValidationAndRules(t *testing.T) {
	ctx := context.Background()
	auditStore := &memAuditStore{}
	svc := membership.NewService(newMemMembershipStore(), auditStore, &noopTx{}, audit.NewService(auditStore))

	// 1. Validation failures on create
	badInputs := []struct {
		name string
		in   membership.CreateInput
	}{
		{"empty name", membership.CreateInput{Name: "  ", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryEmail}}}}},
		{"no identifiers", membership.CreateInput{Name: "Test"}},
		{"arbitrary identifier", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: "twitter_handle"}}}}},
		{"duplicate identifier", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryEmail}, {Category: models.IdentifierCategoryEmail}}}}},
		{"incompatible validator", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryEmail, Validators: []models.ValidatorConfig{{Type: models.ValidatorPhoneOTP}}}}}}},
		{"duplicate validator", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryEmail, Validators: []models.ValidatorConfig{{Type: models.ValidatorEmailSyntax}, {Type: models.ValidatorEmailSyntax}}}}}}},
		{"auth on unconfigured id", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryEmail}}}, Authentication: &models.AuthenticationConfig{Authenticators: []models.AuthenticatorRequirement{{IdentifierKey: "phone", AuthenticatorType: models.AuthenticatorPassword}}}}},
		{"incompatible auth", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryPhone, AllowedCountryCodes: []string{"US"}}}}, Authentication: &models.AuthenticationConfig{Authenticators: []models.AuthenticatorRequirement{{IdentifierKey: "phone", AuthenticatorType: models.AuthenticatorEmailOTP}}}}},
		{"phone missing allowed_country_codes", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryPhone}}}}},
		{"phone invalid allowed_country_codes", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryPhone, AllowedCountryCodes: []string{"ZZ"}}}}}},
		{"custom missing custom_key", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryCustom, Validators: []models.ValidatorConfig{{Type: models.ValidatorCustomExternal}}}}}}},
		{"custom missing custom_external validator", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryCustom, CustomKey: "vecs_id"}}}}},
		{"custom native auth rejected", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryCustom, CustomKey: "vecs_id", Validators: []models.ValidatorConfig{{Type: models.ValidatorCustomExternal}}}}}, Authentication: &models.AuthenticationConfig{Authenticators: []models.AuthenticatorRequirement{{IdentifierKey: "custom:vecs_id", AuthenticatorType: models.AuthenticatorPassword}}}}},
		{"credential expiration too low", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryEmail}}}, CredentialIssuance: &models.CredentialIssuanceConfig{CredentialType: models.CredentialTypeOpaqueAccessToken, ExpirationSeconds: 10}}},
		{"credential expiration too high", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryEmail}}}, CredentialIssuance: &models.CredentialIssuanceConfig{CredentialType: models.CredentialTypeOpaqueAccessToken, ExpirationSeconds: 99999999}}},
		{"nonexistent dependency", membership.CreateInput{Name: "Test", Establishment: models.EstablishmentConfig{Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryEmail}}, Dependencies: []models.MembershipDependency{{DependencyMembershipID: "missing-id"}}}}},
	}
	for _, tc := range badInputs {
		if _, err := svc.CreateMembership(ctx, "creator-a", tc.in); !errors.Is(err, models.ErrValidation) {
			t.Fatalf("%s: expected ErrValidation, got %v", tc.name, err)
		}
	}

	// 2. Create base membership A (with multiple identifiers, validators, authenticators, contact, credential)
	emailKey := "email"
	baseCfg, err := svc.CreateMembership(ctx, "creator-a", membership.CreateInput{
		Name:        "Base Membership",
		Description: "Foundation tier",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{
					Category: models.IdentifierCategoryEmail,
					Validators: []models.ValidatorConfig{
						{Type: models.ValidatorEmailSyntax},
						{Type: models.ValidatorEmailOwnership},
					},
				},
				{
					Category:     models.IdentifierCategoryIdentityDocument,
					CountryCode:  "ng",
					DocumentType: "bvn",
					Validators:   []models.ValidatorConfig{{Type: models.ValidatorDocumentSyntax}},
				},
			},
		},
		Authentication: &models.AuthenticationConfig{
			Authenticators: []models.AuthenticatorRequirement{
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorPassword},
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorTOTP},
			},
		},
		CredentialIssuance: &models.CredentialIssuanceConfig{
			CredentialType:    models.CredentialTypeOpaqueAccessToken,
			ExpirationSeconds: 3600,
		},
		ContactIdentifier: &emailKey,
	})
	if err != nil {
		t.Fatalf("CreateMembership base: %v", err)
	}

	// 3. Create dependent membership B selecting only TOTP from A (and reject selecting unconfigured authenticator)
	if _, err := svc.CreateMembership(ctx, "creator-a", membership.CreateInput{
		Name: "Bad Dependent Membership",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryPhone, AllowedCountryCodes: []string{"NG", "GH"}}},
			Dependencies: []models.MembershipDependency{
				{
					DependencyMembershipID: baseCfg.Membership.ID,
					SelectedAuthenticators: []models.AuthenticatorType{models.AuthenticatorEmailOTP}, // not configured on baseCfg!
				},
			},
		},
	}); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation selecting unconfigured dependency authenticator, got %v", err)
	}

	// Reject redundantly inheriting an authenticator that is already configured directly on the dependent membership
	if _, err := svc.CreateMembership(ctx, "creator-a", membership.CreateInput{
		Name: "Redundant Dependent Membership",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryEmail}},
			Dependencies: []models.MembershipDependency{
				{
					DependencyMembershipID: baseCfg.Membership.ID,
					SelectedAuthenticators: []models.AuthenticatorType{models.AuthenticatorTOTP},
				},
			},
		},
		Authentication: &models.AuthenticationConfig{
			Authenticators: []models.AuthenticatorRequirement{
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorTOTP},
			},
		},
	}); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation for redundant inherited authenticator, got %v", err)
	}

	depCfg, err := svc.CreateMembership(ctx, "creator-a", membership.CreateInput{
		Name: "Dependent Membership",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryPhone, AllowedCountryCodes: []string{"NG", "GH"}, Validators: []models.ValidatorConfig{{Type: models.ValidatorPhoneSyntax}}},
			},
			Dependencies: []models.MembershipDependency{
				{
					DependencyMembershipID: baseCfg.Membership.ID,
					SelectedAuthenticators: []models.AuthenticatorType{models.AuthenticatorTOTP},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership dependent: %v", err)
	}
	if len(depCfg.Establishment.Dependencies) != 1 || len(depCfg.Establishment.Dependencies[0].SelectedAuthenticators) != 1 {
		t.Fatalf("expected 1 dependency with 1 selected authenticator")
	}

	// 4. Cannot remove email from baseCfg while contact identifier or authenticator depends on it
	if _, err := svc.UpdateEstablishmentConfig(ctx, "creator-a", baseCfg.Membership.ID, models.EstablishmentConfig{
		Identifiers: []models.IdentifierRequirement{{Category: models.IdentifierCategoryPhone}},
	}); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected error removing identifier referenced by contact/authenticator, got %v", err)
	}

	// 5. Contact identifier cannot be set to identity_document (no notification support)
	docKey := "identity_document:NG:bvn"
	if _, err := svc.UpdateContactIdentifier(ctx, "creator-a", baseCfg.Membership.ID, &docKey); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected error setting non-notifiable contact identifier, got %v", err)
	}
	// Clearing contact identifier works
	if res, err := svc.UpdateContactIdentifier(ctx, "creator-a", baseCfg.Membership.ID, nil); err != nil || res != nil {
		t.Fatalf("expected clearing contact identifier to succeed, got res=%v err=%v", res, err)
	}

	// 6. Remove optional credential issuance config
	if err := svc.RemoveCredentialIssuanceConfig(ctx, "creator-a", baseCfg.Membership.ID); err != nil {
		t.Fatalf("RemoveCredentialIssuanceConfig: %v", err)
	}
	full, err := svc.GetMembershipConfiguration(ctx, "creator-a", baseCfg.Membership.ID)
	if err != nil || full.CredentialIssuance != nil {
		t.Fatalf("expected nil credential issuance after removal, got %v err=%v", full.CredentialIssuance, err)
	}

	// 7. Pagination test
	items, total, err := svc.ListMemberships(ctx, "creator-a", 1, 0)
	if err != nil || total != 2 || len(items) != 1 {
		t.Fatalf("expected total=2 len=1, got total=%d len=%d err=%v", total, len(items), err)
	}

	// 8. Cross-creator isolation across all configuration & lifecycle operations
	other := "creator-b"
	mID := baseCfg.Membership.ID
	if _, err := svc.GetMembershipConfiguration(ctx, other, mID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("cross-creator GetMembershipConfiguration: expected ErrNotFound, got %v", err)
	}
	if _, err := svc.UpdateEstablishmentConfig(ctx, other, mID, baseCfg.Establishment); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("cross-creator UpdateEstablishmentConfig: expected ErrNotFound, got %v", err)
	}
	if _, err := svc.UpdateAuthenticationConfig(ctx, other, mID, baseCfg.Authentication); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("cross-creator UpdateAuthenticationConfig: expected ErrNotFound, got %v", err)
	}
	if _, err := svc.UpdateCredentialIssuanceConfig(ctx, other, mID, models.CredentialIssuanceConfig{CredentialType: models.CredentialTypeOpaqueAccessToken, ExpirationSeconds: 3600}); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("cross-creator UpdateCredentialIssuanceConfig: expected ErrNotFound, got %v", err)
	}
	if err := svc.RemoveCredentialIssuanceConfig(ctx, other, mID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("cross-creator RemoveCredentialIssuanceConfig: expected ErrNotFound, got %v", err)
	}
	if _, err := svc.UpdateContactIdentifier(ctx, other, mID, nil); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("cross-creator UpdateContactIdentifier: expected ErrNotFound, got %v", err)
	}
	if _, err := svc.PublishTermsVersion(ctx, other, mID, "v99", "Hack", "", ""); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("cross-creator PublishTermsVersion: expected ErrNotFound, got %v", err)
	}
	if _, err := svc.ListTermsVersions(ctx, other, mID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("cross-creator ListTermsVersions: expected ErrNotFound, got %v", err)
	}
	if err := svc.SoftDeleteMembership(ctx, other, mID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("cross-creator SoftDeleteMembership: expected ErrNotFound, got %v", err)
	}
	if _, err := svc.RestoreMembership(ctx, other, mID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("cross-creator RestoreMembership: expected ErrNotFound, got %v", err)
	}
	if _, _, err := svc.ListAuditEvents(ctx, other, mID, 10, 0); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("cross-creator ListAuditEvents: expected ErrNotFound, got %v", err)
	}

	// 9. Soft delete blocks active operations, preserves audit history, and allows restore
	if err := svc.SoftDeleteMembership(ctx, "creator-a", mID); err != nil {
		t.Fatalf("SoftDeleteMembership: %v", err)
	}
	if _, err := svc.GetMembership(ctx, "creator-a", mID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("expected ErrNotFound on deleted membership, got %v", err)
	}
	if _, err := svc.UpdateMembership(ctx, "creator-a", mID, "New", ""); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("expected ErrNotFound updating deleted membership, got %v", err)
	}
	if _, totalAudit, err := svc.ListAuditEvents(ctx, "creator-a", mID, 50, 0); err != nil || totalAudit == 0 {
		t.Fatalf("expected audit events to remain queryable after soft delete, total=%d err=%v", totalAudit, err)
	}
	if _, err := svc.RestoreMembership(ctx, "creator-a", mID); err != nil {
		t.Fatalf("RestoreMembership: %v", err)
	}
}
