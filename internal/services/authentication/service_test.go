package authentication_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"member-base/internal/models"
	"member-base/internal/services/audit"
	"member-base/internal/services/authentication"
	"member-base/internal/services/credential"
	"member-base/internal/services/establishment"
	"member-base/internal/services/member"
	"member-base/internal/services/membership"
	"member-base/internal/storage/repositories"
	auditrepo "member-base/internal/storage/repositories/audit_event"
	attemptrepo "member-base/internal/storage/repositories/auth_attempt"
	enrollrepo "member-base/internal/storage/repositories/authenticator_enrollment"
	memberrepo "member-base/internal/storage/repositories/member"
	credrepo "member-base/internal/storage/repositories/member_credential"
	idrepo "member-base/internal/storage/repositories/member_identifier"
	membershiprepo "member-base/internal/storage/repositories/membership"
	reestrepo "member-base/internal/storage/repositories/reestablishment_token"
	termsrepo "member-base/internal/storage/repositories/terms_acceptance"
	taskrepo "member-base/internal/storage/repositories/validation_task"
)

type noopTx struct{}

func (n *noopTx) RunInTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type memStores struct {
	mu          sync.Mutex
	memberships map[string]models.Membership
	est         map[string]models.EstablishmentConfig
	auth        map[string]models.AuthenticationConfig
	credCfg     map[string]models.CredentialIssuanceConfig
	termsCfg    map[string][]models.TermsVersion
	members     map[string]models.Member
	ids         map[string]models.MemberIdentifier
	tasks       map[string]models.IdentifierValidationTask
	enrollments map[string]models.MemberAuthenticatorEnrollment
	acceptances map[string]models.MemberTermsAcceptance
	reestTokens map[string]models.MemberReestablishmentToken
	attempts    map[string]models.AuthenticationAttempt
	authTasks   map[string]models.AuthenticationTask
	memberCreds map[string]models.MemberAccessCredential
	events      []models.AuditEvent
}

func newMemStores() *memStores {
	return &memStores{
		memberships: make(map[string]models.Membership),
		est:         make(map[string]models.EstablishmentConfig),
		auth:        make(map[string]models.AuthenticationConfig),
		credCfg:     make(map[string]models.CredentialIssuanceConfig),
		termsCfg:    make(map[string][]models.TermsVersion),
		members:     make(map[string]models.Member),
		ids:         make(map[string]models.MemberIdentifier),
		tasks:       make(map[string]models.IdentifierValidationTask),
		enrollments: make(map[string]models.MemberAuthenticatorEnrollment),
		acceptances: make(map[string]models.MemberTermsAcceptance),
		reestTokens: make(map[string]models.MemberReestablishmentToken),
		attempts:    make(map[string]models.AuthenticationAttempt),
		authTasks:   make(map[string]models.AuthenticationTask),
		memberCreds: make(map[string]models.MemberAccessCredential),
	}
}

// Adapters
type msAdapter struct{ *memStores }
func (a *msAdapter) Save(_ context.Context, dto membershiprepo.SaveMembershipDTO) (*models.Membership, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	m := models.Membership{ID: dto.ID, CreatorID: dto.CreatorID, Name: dto.Name, ConfigVersion: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	a.memberships[m.ID] = m; return &m, nil
}
func (a *msAdapter) FindByID(_ context.Context, id string) (*models.Membership, error) { return a.FindByIDIncludeDeleted(context.Background(), id, false) }
func (a *msAdapter) FindByIDIncludeDeleted(_ context.Context, id string, inc bool) (*models.Membership, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	m, ok := a.memberships[id]; if !ok || (!inc && m.DeletedAt != nil) { return nil, models.ErrNotFound }; return &m, nil
}
func (a *msAdapter) FindByFilter(_ context.Context, _ membershiprepo.MembershipFilter) (*repositories.PaginationDTO[*models.Membership], error) { return &repositories.PaginationDTO[*models.Membership]{}, nil }
func (a *msAdapter) ListByCreator(_ context.Context, cid string, _, _ int) ([]models.Membership, int, error) { return nil, 0, nil }
func (a *msAdapter) Update(_ context.Context, dto membershiprepo.SaveMembershipDTO) error {
	a.mu.Lock(); defer a.mu.Unlock()
	ex := a.memberships[dto.ID]; ex.Name = dto.Name; ex.ActiveTermsVersion = dto.ActiveTermsVersion; ex.ConfigVersion++; a.memberships[dto.ID] = ex; return nil
}
func (a *msAdapter) Delete(_ context.Context, id string) error { return nil }
func (a *msAdapter) Restore(_ context.Context, id string) error { return nil }
func (a *msAdapter) ReplaceEstablishmentConfig(_ context.Context, id string, ids []models.IdentifierRequirement, deps []models.MembershipDependency) error {
	a.mu.Lock(); defer a.mu.Unlock(); a.est[id] = models.EstablishmentConfig{Identifiers: ids, Dependencies: deps}; return nil
}
func (a *msAdapter) GetEstablishmentConfig(_ context.Context, id string) (models.EstablishmentConfig, error) {
	a.mu.Lock(); defer a.mu.Unlock(); return a.est[id], nil
}
func (a *msAdapter) ReplaceAuthenticationConfig(_ context.Context, id string, auths []models.AuthenticatorRequirement) error {
	a.mu.Lock(); defer a.mu.Unlock(); a.auth[id] = models.AuthenticationConfig{Authenticators: auths}; return nil
}
func (a *msAdapter) GetAuthenticationConfig(_ context.Context, id string) (models.AuthenticationConfig, error) {
	a.mu.Lock(); defer a.mu.Unlock(); return a.auth[id], nil
}
func (a *msAdapter) UpsertCredentialIssuanceConfig(_ context.Context, cfg models.CredentialIssuanceConfig) error {
	a.mu.Lock(); defer a.mu.Unlock(); a.credCfg[cfg.MembershipID] = cfg; return nil
}
func (a *msAdapter) DeleteCredentialIssuanceConfig(_ context.Context, id string) error {
	a.mu.Lock(); defer a.mu.Unlock(); delete(a.credCfg, id); return nil
}
func (a *msAdapter) GetCredentialIssuanceConfig(_ context.Context, id string) (*models.CredentialIssuanceConfig, error) {
	a.mu.Lock(); defer a.mu.Unlock(); c, ok := a.credCfg[id]; if !ok { return nil, nil }; return &c, nil
}
func (a *msAdapter) CreateTermsVersion(_ context.Context, tv models.TermsVersion) error {
	a.mu.Lock(); defer a.mu.Unlock(); a.termsCfg[tv.MembershipID] = append(a.termsCfg[tv.MembershipID], tv); return nil
}
func (a *msAdapter) ListTermsVersions(_ context.Context, id string) ([]models.TermsVersion, error) {
	a.mu.Lock(); defer a.mu.Unlock(); return a.termsCfg[id], nil
}

type memAdapter struct{ *memStores }
func (a *memAdapter) Save(_ context.Context, dto memberrepo.SaveMemberDTO) (*models.Member, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	m := models.Member{ID: dto.ID, MembershipID: dto.MembershipID, CreatorID: dto.CreatorID, EstablishmentState: dto.EstablishmentState, Status: dto.Status, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	a.members[m.ID] = m; return &m, nil
}
func (a *memAdapter) FindByID(_ context.Context, id string) (*models.Member, error) {
	a.mu.Lock(); defer a.mu.Unlock(); m, ok := a.members[id]; if !ok || m.DeletedAt != nil { return nil, models.ErrNotFound }; return &m, nil
}
func (a *memAdapter) FindByIDForUpdate(ctx context.Context, id string) (*models.Member, error) { return a.FindByID(ctx, id) }
func (a *memAdapter) FindByFilter(_ context.Context, _ memberrepo.MemberFilter) (*repositories.PaginationDTO[*models.Member], error) { return &repositories.PaginationDTO[*models.Member]{}, nil }
func (a *memAdapter) ListAllByMembership(_ context.Context, _ string, _ models.MemberStatus, _ models.EstablishmentState) ([]*models.Member, error) { return nil, nil }
func (a *memAdapter) Update(_ context.Context, _ memberrepo.SaveMemberDTO) error { return nil }
func (a *memAdapter) Delete(_ context.Context, id string) error {
	a.mu.Lock(); defer a.mu.Unlock(); m := a.members[id]; now := time.Now().UTC(); m.DeletedAt = &now; a.members[id] = m; return nil
}
func (a *memAdapter) MarkEstablished(_ context.Context, id string) (*models.Member, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	m := a.members[id]; now := time.Now().UTC(); m.EstablishmentState = models.EstablishmentStateEstablished; m.EstablishedAt = &now; a.members[id] = m; return &m, nil
}
func (a *memAdapter) UpdateStatus(_ context.Context, id string, st models.MemberStatus) (*models.Member, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	m := a.members[id]; m.Status = st; a.members[id] = m; return &m, nil
}

type idAdapter struct{ *memStores }
func (a *idAdapter) Save(_ context.Context, dto idrepo.SaveMemberIdentifierDTO) (*models.MemberIdentifier, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	rec := models.MemberIdentifier{ID: dto.ID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, IdentifierKey: dto.IdentifierKey, Category: dto.Category, CountryCode: dto.CountryCode, NormalizedValue: dto.NormalizedValue, DisplayValue: dto.DisplayValue, State: dto.State, Version: dto.Version, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	a.ids[rec.ID] = rec; return &rec, nil
}
func (a *idAdapter) FindByID(_ context.Context, id string) (*models.MemberIdentifier, error) {
	a.mu.Lock(); defer a.mu.Unlock(); r, ok := a.ids[id]; if !ok { return nil, models.ErrNotFound }; return &r, nil
}
func (a *idAdapter) FindByFilter(_ context.Context, _ idrepo.MemberIdentifierFilter) (*repositories.PaginationDTO[*models.MemberIdentifier], error) { return &repositories.PaginationDTO[*models.MemberIdentifier]{}, nil }
func (a *idAdapter) Update(_ context.Context, _ idrepo.SaveMemberIdentifierDTO) error { return nil }
func (a *idAdapter) Delete(_ context.Context, id string) error { a.mu.Lock(); defer a.mu.Unlock(); delete(a.ids, id); return nil }
func (a *idAdapter) ListByMember(_ context.Context, mid string) ([]*models.MemberIdentifier, error) {
	a.mu.Lock(); defer a.mu.Unlock(); var out []*models.MemberIdentifier
	for _, r := range a.ids { if r.MemberID == mid { cp := r; out = append(out, &cp) } }
	return out, nil
}
func (a *idAdapter) FindByMembershipAndValue(_ context.Context, msid, key, norm string) (*models.MemberIdentifier, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	for _, r := range a.ids { if r.MembershipID == msid && r.IdentifierKey == key && r.NormalizedValue == norm { cp := r; return &cp, nil } }
	return nil, models.ErrNotFound
}
func (a *idAdapter) FindPendingByMemberAndKey(_ context.Context, mid, key string) (*models.MemberIdentifier, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	for _, r := range a.ids { if r.MemberID == mid && r.IdentifierKey == key && r.State == models.IdentifierStatePending { cp := r; return &cp, nil } }
	return nil, models.ErrNotFound
}
func (a *idAdapter) FindCurrentByMemberAndKey(_ context.Context, mid, key string) (*models.MemberIdentifier, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	for _, r := range a.ids { if r.MemberID == mid && r.IdentifierKey == key && r.State == models.IdentifierStateCurrent { cp := r; return &cp, nil } }
	return nil, models.ErrNotFound
}
func (a *idAdapter) DiscardPending(_ context.Context, mid, key string) error { return nil }
func (a *idAdapter) PromotePendingToCurrent(_ context.Context, mid, key, pendingID string) (*models.MemberIdentifier, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	for id, r := range a.ids {
		if r.MemberID == mid && r.IdentifierKey == key && r.State == models.IdentifierStateCurrent {
			now := time.Now().UTC(); r.State = models.IdentifierStateHistorical; r.ReplacedAt = &now; a.ids[id] = r
		}
	}
	p := a.ids[pendingID]; p.State = models.IdentifierStateCurrent; a.ids[pendingID] = p; return &p, nil
}
func (a *idAdapter) DiscoverEstablishedByValue(_ context.Context, _, _ string) ([]models.DiscoveryMembershipMatch, error) {
	return nil, nil
}

type taskAdapter struct{ *memStores }
func (a *taskAdapter) Save(ctx context.Context, dto taskrepo.SaveValidationTaskDTO) (*models.IdentifierValidationTask, error) { return a.UpsertTask(ctx, dto) }
func (a *taskAdapter) UpsertTask(_ context.Context, dto taskrepo.SaveValidationTaskDTO) (*models.IdentifierValidationTask, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	for id, ex := range a.tasks {
		if ex.MemberIdentifierID == dto.MemberIdentifierID && ex.ValidatorType == dto.ValidatorType {
			ex.BoundNormalizedValue = dto.BoundNormalizedValue; ex.Status = dto.Status; a.tasks[id] = ex; return &ex, nil
		}
	}
	t := models.IdentifierValidationTask{ID: dto.ID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, MemberIdentifierID: dto.MemberIdentifierID, IdentifierKey: dto.IdentifierKey, BoundNormalizedValue: dto.BoundNormalizedValue, ValidatorType: dto.ValidatorType, Status: dto.Status}
	a.tasks[t.ID] = t; return &t, nil
}
func (a *taskAdapter) FindByID(_ context.Context, id string) (*models.IdentifierValidationTask, error) { return nil, models.ErrNotFound }
func (a *taskAdapter) FindByFilter(_ context.Context, _ taskrepo.ValidationTaskFilter) (*repositories.PaginationDTO[*models.IdentifierValidationTask], error) { return &repositories.PaginationDTO[*models.IdentifierValidationTask]{}, nil }
func (a *taskAdapter) Update(_ context.Context, _ taskrepo.SaveValidationTaskDTO) error { return nil }
func (a *taskAdapter) Delete(_ context.Context, _ string) error { return nil }
func (a *taskAdapter) ListByMember(_ context.Context, mid string) ([]*models.IdentifierValidationTask, error) {
	a.mu.Lock(); defer a.mu.Unlock(); var out []*models.IdentifierValidationTask
	for _, t := range a.tasks { if t.MemberID == mid { cp := t; out = append(out, &cp) } }
	return out, nil
}
func (a *taskAdapter) ListByIdentifier(_ context.Context, id string) ([]*models.IdentifierValidationTask, error) {
	a.mu.Lock(); defer a.mu.Unlock(); var out []*models.IdentifierValidationTask
	for _, t := range a.tasks { if t.MemberIdentifierID == id { cp := t; out = append(out, &cp) } }
	return out, nil
}
func (a *taskAdapter) DeleteByIdentifier(_ context.Context, _ string) error { return nil }

type enrollAdapter struct{ *memStores }
func (a *enrollAdapter) Save(_ context.Context, dto enrollrepo.SaveEnrollmentDTO) (*models.MemberAuthenticatorEnrollment, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	e := models.MemberAuthenticatorEnrollment{ID: dto.ID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, IdentifierKey: dto.IdentifierKey, AuthenticatorType: dto.AuthenticatorType, Status: dto.Status, SecretMaterial: dto.SecretMaterial, ExternalSubject: dto.ExternalSubject, Version: dto.Version}
	a.enrollments[e.ID] = e; return &e, nil
}
func (a *enrollAdapter) FindByID(_ context.Context, id string) (*models.MemberAuthenticatorEnrollment, error) { return nil, models.ErrNotFound }
func (a *enrollAdapter) FindByFilter(_ context.Context, _ enrollrepo.EnrollmentFilter) (*repositories.PaginationDTO[*models.MemberAuthenticatorEnrollment], error) { return &repositories.PaginationDTO[*models.MemberAuthenticatorEnrollment]{}, nil }
func (a *enrollAdapter) Update(_ context.Context, _ enrollrepo.SaveEnrollmentDTO) error { return nil }
func (a *enrollAdapter) Delete(_ context.Context, _ string) error { return nil }
func (a *enrollAdapter) ListByMember(_ context.Context, mid string) ([]*models.MemberAuthenticatorEnrollment, error) {
	a.mu.Lock(); defer a.mu.Unlock(); var out []*models.MemberAuthenticatorEnrollment
	for _, e := range a.enrollments { if e.MemberID == mid { cp := e; out = append(out, &cp) } }
	return out, nil
}
func (a *enrollAdapter) FindEnrolled(_ context.Context, mid, key string, at models.AuthenticatorType) (*models.MemberAuthenticatorEnrollment, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	for _, e := range a.enrollments { if e.MemberID == mid && e.IdentifierKey == key && e.AuthenticatorType == at && e.Status == models.EnrollmentStatusEnrolled { cp := e; return &cp, nil } }
	return nil, models.ErrNotFound
}
func (a *enrollAdapter) ReplaceEnrolled(_ context.Context, dto enrollrepo.SaveEnrollmentDTO) (*models.MemberAuthenticatorEnrollment, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	e := models.MemberAuthenticatorEnrollment{ID: dto.ID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, IdentifierKey: dto.IdentifierKey, AuthenticatorType: dto.AuthenticatorType, Status: models.EnrollmentStatusEnrolled, SecretMaterial: dto.SecretMaterial, ExternalSubject: dto.ExternalSubject, Version: 1}
	a.enrollments[e.ID] = e; return &e, nil
}

type termsAdapter struct{ *memStores }
func (a *termsAdapter) Save(_ context.Context, dto termsrepo.SaveTermsAcceptanceDTO) (*models.MemberTermsAcceptance, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	ta := models.MemberTermsAcceptance{ID: dto.ID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, TermsVersion: dto.TermsVersion, AcceptedAt: time.Now().UTC()}
	a.acceptances[dto.MemberID+"::"+dto.TermsVersion] = ta; return &ta, nil
}
func (a *termsAdapter) HasAcceptedVersion(_ context.Context, mid, ver string) (bool, error) {
	a.mu.Lock(); defer a.mu.Unlock(); _, ok := a.acceptances[mid+"::"+ver]; return ok, nil
}
func (a *termsAdapter) ListByMember(_ context.Context, _ string) ([]*models.MemberTermsAcceptance, error) { return nil, nil }

type reestAdapter struct{ *memStores }
func (a *reestAdapter) RotateActiveToken(_ context.Context, _ reestrepo.SaveReestablishmentTokenDTO) (*models.MemberReestablishmentToken, error) { return &models.MemberReestablishmentToken{}, nil }
func (a *reestAdapter) FindActiveByMember(_ context.Context, _ string) (*models.MemberReestablishmentToken, error) { return nil, models.ErrNotFound }
func (a *reestAdapter) FindByTokenHash(_ context.Context, _ string) (*models.MemberReestablishmentToken, error) { return nil, models.ErrNotFound }
func (a *reestAdapter) RevokeByMember(_ context.Context, _ string) error { return nil }

type attemptAdapter struct{ *memStores }
func (a *attemptAdapter) Save(_ context.Context, dto attemptrepo.SaveAttemptDTO) (*models.AuthenticationAttempt, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	att := models.AuthenticationAttempt{ID: dto.ID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, IdentifierKey: dto.IdentifierKey, Status: dto.Status, ExpiresAt: dto.ExpiresAt, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	a.attempts[att.ID] = att; return &att, nil
}
func (a *attemptAdapter) FindByID(_ context.Context, id string) (*models.AuthenticationAttempt, error) {
	a.mu.Lock(); defer a.mu.Unlock(); att, ok := a.attempts[id]; if !ok { return nil, models.ErrNotFound }; return &att, nil
}
func (a *attemptAdapter) FindByIDForUpdate(ctx context.Context, id string) (*models.AuthenticationAttempt, error) { return a.FindByID(ctx, id) }
func (a *attemptAdapter) FindByFilter(_ context.Context, _ attemptrepo.AttemptFilter) (*repositories.PaginationDTO[*models.AuthenticationAttempt], error) { return &repositories.PaginationDTO[*models.AuthenticationAttempt]{}, nil }
func (a *attemptAdapter) Update(_ context.Context, _ attemptrepo.SaveAttemptDTO) error { return nil }
func (a *attemptAdapter) Delete(_ context.Context, _ string) error { return nil }
func (a *attemptAdapter) UpdateAttemptStatus(_ context.Context, id string, st models.AuthAttemptStatus) (*models.AuthenticationAttempt, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	att := a.attempts[id]; att.Status = st; a.attempts[id] = att; return &att, nil
}
func (a *attemptAdapter) UpsertTask(_ context.Context, dto attemptrepo.SaveTaskDTO) (*models.AuthenticationTask, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	t := models.AuthenticationTask{ID: dto.ID, AttemptID: dto.AttemptID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, DependencyMembershipID: dto.DependencyMembershipID, IdentifierKey: dto.IdentifierKey, AuthenticatorType: dto.AuthenticatorType, Status: dto.Status, ChallengeHash: dto.ChallengeHash, ChallengeExpiresAt: dto.ChallengeExpiresAt, AttemptCount: dto.AttemptCount, LastErrorCode: dto.LastErrorCode}
	a.authTasks[t.ID] = t; return &t, nil
}
func (a *attemptAdapter) FindTaskByID(_ context.Context, id string) (*models.AuthenticationTask, error) {
	a.mu.Lock(); defer a.mu.Unlock(); t, ok := a.authTasks[id]; if !ok { return nil, models.ErrNotFound }; return &t, nil
}
func (a *attemptAdapter) ListTasksByAttempt(_ context.Context, aid string) ([]models.AuthenticationTask, error) {
	a.mu.Lock(); defer a.mu.Unlock(); var out []models.AuthenticationTask
	for _, t := range a.authTasks { if t.AttemptID == aid { out = append(out, t) } }
	return out, nil
}
func (a *attemptAdapter) DeleteObsoletePendingTasks(_ context.Context, aid string, keepIDs []string) error {
	a.mu.Lock(); defer a.mu.Unlock()
	keep := make(map[string]struct{}, len(keepIDs))
	for _, id := range keepIDs { keep[id] = struct{}{} }
	for id, t := range a.authTasks {
		if t.AttemptID == aid {
			if _, ok := keep[id]; !ok { delete(a.authTasks, id) }
		}
	}
	return nil
}

type credAdapter struct{ *memStores }
func (a *credAdapter) Save(_ context.Context, dto credrepo.SaveCredentialDTO) (*models.MemberAccessCredential, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	c := models.MemberAccessCredential{ID: dto.ID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, CredentialType: dto.CredentialType, TokenHash: dto.TokenHash, IssuedConfigVersion: dto.IssuedConfigVersion, ExpiresAt: dto.ExpiresAt, CreatedAt: time.Now().UTC()}
	a.memberCreds[c.ID] = c; return &c, nil
}
func (a *credAdapter) FindByID(_ context.Context, id string) (*models.MemberAccessCredential, error) {
	a.mu.Lock(); defer a.mu.Unlock(); c, ok := a.memberCreds[id]; if !ok { return nil, models.ErrNotFound }; return &c, nil
}
func (a *credAdapter) FindByTokenHash(_ context.Context, h string) (*models.MemberAccessCredential, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	for _, c := range a.memberCreds { if c.TokenHash == h { cp := c; return &cp, nil } }
	return nil, models.ErrNotFound
}
func (a *credAdapter) FindByFilter(_ context.Context, _ credrepo.CredentialFilter) (*repositories.PaginationDTO[*models.MemberAccessCredential], error) { return &repositories.PaginationDTO[*models.MemberAccessCredential]{}, nil }
func (a *credAdapter) Update(_ context.Context, _ credrepo.SaveCredentialDTO) error { return nil }
func (a *credAdapter) Delete(_ context.Context, _ string) error { return nil }
func (a *credAdapter) Revoke(_ context.Context, id string) error {
	a.mu.Lock(); defer a.mu.Unlock()
	c := a.memberCreds[id]; now := time.Now().UTC(); c.RevokedAt = &now; a.memberCreds[id] = c; return nil
}

type auditAdapter struct{ *memStores }
func (a *auditAdapter) Save(_ context.Context, dto auditrepo.SaveAuditEventDTO) (*models.AuditEvent, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	ev := models.AuditEvent{ID: dto.ID, CreatorID: dto.CreatorID, MembershipID: dto.MembershipID, ResourceType: dto.ResourceType, ResourceID: dto.ResourceID, Operation: dto.Operation, ActorType: dto.ActorType, ActorID: dto.ActorID, Metadata: dto.Metadata, CreatedAt: time.Now().UTC()}
	a.events = append(a.events, ev); return &ev, nil
}
func (a *auditAdapter) FindByFilter(_ context.Context, _ auditrepo.AuditEventFilter) (*repositories.PaginationDTO[*models.AuditEvent], error) { return &repositories.PaginationDTO[*models.AuditEvent]{}, nil }
func (a *auditAdapter) ListByMembership(_ context.Context, cid, msid string, _, _ int) ([]models.AuditEvent, int, error) { return nil, 0, nil }

type mockNotifier struct {
	mu       sync.Mutex
	lastCode string
}

func (n *mockNotifier) SendChallenge(_ context.Context, _ models.NotificationChannel, _ string, _ models.AuthenticatorType, code string) error {
	n.mu.Lock(); defer n.mu.Unlock(); n.lastCode = code; return nil
}

type mockGoogle struct{}

func (g *mockGoogle) VerifyIDToken(_ context.Context, idToken, expectedNonce string) (authentication.GoogleIDTokenClaims, error) {
	if idToken != "valid-google-token" {
		return authentication.GoogleIDTokenClaims{}, fmt.Errorf("invalid token")
	}
	return authentication.GoogleIDTokenClaims{
		Subject:   "google-sub-abc",
		Issuer:    "https://accounts.google.com",
		Audience:  "memberbase",
		Nonce:     expectedNonce,
		ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
	}, nil
}

func totpCode(secret string) string {
	raw, _ := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(secret))
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(time.Now().UTC().Unix()/30))
	h := hmac.New(sha1.New, raw)
	_, _ = h.Write(msg[:])
	sum := h.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	bin := (uint32(sum[off]&0x7f) << 24) | (uint32(sum[off+1]) << 16) | (uint32(sum[off+2]) << 8) | uint32(sum[off+3])
	return fmt.Sprintf("%06d", bin%1000000)
}

func TestAuthenticationAndCredentialLifecycle(t *testing.T) {
	ctx := context.Background()
	st := newMemStores()
	tx := &noopTx{}
	auditSvc := audit.NewService(&auditAdapter{st})
	msSvc := membership.NewService(&msAdapter{st}, &auditAdapter{st}, tx, auditSvc)
	estSvc := establishment.NewService(&memAdapter{st}, &idAdapter{st}, &taskAdapter{st}, &enrollAdapter{st}, &termsAdapter{st}, &reestAdapter{st}, &msAdapter{st}, tx, auditSvc, nil)
	memSvc := member.NewService(&memAdapter{st}, &idAdapter{st}, &msAdapter{st}, &auditAdapter{st}, estSvc, tx, auditSvc)
	credSvc := credential.NewService(&credAdapter{st}, &memAdapter{st}, &msAdapter{st}, estSvc, tx, auditSvc)
	notifier := &mockNotifier{}
	estSvc.SetProviders(notifier, &mockGoogle{})
	authSvc := authentication.NewService(&attemptAdapter{st}, &memAdapter{st}, &idAdapter{st}, &enrollAdapter{st}, &msAdapter{st}, estSvc, credSvc, tx, auditSvc, notifier, &mockGoogle{}, nil)

	creatorID := "creator-1"
	cfg, err := msSvc.CreateMembership(ctx, creatorID, membership.CreateInput{
		Name: "Secure Membership",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryEmail, Validators: []models.ValidatorConfig{{Type: models.ValidatorEmailSyntax}}},
			},
		},
		Authentication: &models.AuthenticationConfig{
			Authenticators: []models.AuthenticatorRequirement{
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorPassword},
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorTOTP},
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorEmailOTP},
			},
		},
		CredentialIssuance: &models.CredentialIssuanceConfig{
			CredentialType:    models.CredentialTypeOpaqueAccessToken,
			ExpirationSeconds: 3600,
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership: %v", err)
	}

	// 1. Pending member cannot authenticate
	m, _, _ := estSvc.InitiateEstablishment(ctx, creatorID, cfg.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: "user@example.com"},
	})
	if res, err := authSvc.InitiateAuthentication(ctx, cfg.Membership.ID, "email", "", "user@example.com"); err != nil || res.ResultCode != models.AuthCodeMemberNotEstablished {
		t.Fatalf("expected member_not_established for pending member, got %+v err=%v", res, err)
	}

	// Complete establishment
	_, _ = estSvc.ExecuteValidator(ctx, creatorID, m.ID, "email", models.ValidatorEmailSyntax, establishment.ValidatorInput{}, models.ActorTypeMember)
	_, _ = estSvc.EnrollAuthenticator(ctx, creatorID, m.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "email", AuthenticatorType: models.AuthenticatorPassword, Password: "MyPassword123!",
	})
	totpInit, _ := estSvc.EnrollAuthenticator(ctx, creatorID, m.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "email", AuthenticatorType: models.AuthenticatorTOTP,
	})
	_, _ = estSvc.EnrollAuthenticator(ctx, creatorID, m.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "email", AuthenticatorType: models.AuthenticatorTOTP, TOTPSecret: totpInit.TOTPProvisioning, TOTPCode: totpCode(totpInit.TOTPProvisioning),
	})
	_, _ = estSvc.EnrollAuthenticator(ctx, creatorID, m.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "email", AuthenticatorType: models.AuthenticatorEmailOTP, VerificationCode: "init",
	})
	if _, _, err := estSvc.CompleteEstablishment(ctx, creatorID, m.ID); err != nil {
		t.Fatalf("CompleteEstablishment: %v", err)
	}

	// 2. Progressive AND authentication (Password + TOTP + Email OTP)
	initRes, err := authSvc.InitiateAuthentication(ctx, cfg.Membership.ID, "email", "", "user@example.com")
	if err != nil || initRes.ResultCode != models.AuthCodeRequired || len(initRes.Tasks) != 3 {
		t.Fatalf("InitiateAuthentication failed: %+v err=%v", initRes, err)
	}
	taskByType := make(map[models.AuthenticatorType]models.AuthenticationTask)
	for _, tk := range initRes.Tasks {
		taskByType[tk.AuthenticatorType] = tk
	}

	// Wrong password fails, then right password succeeds (still authentication_required!)
	if res, _ := authSvc.SubmitEvidence(ctx, initRes.Attempt.ID, taskByType[models.AuthenticatorPassword].ID, authentication.EvidenceInput{Password: "wrong"}); res.ResultCode != models.AuthCodeInvalidAuthenticator {
		t.Fatalf("expected invalid_authenticator, got %+v", res)
	}
	if res, _ := authSvc.SubmitEvidence(ctx, initRes.Attempt.ID, taskByType[models.AuthenticatorPassword].ID, authentication.EvidenceInput{Password: "MyPassword123!"}); res.ResultCode != models.AuthCodeRequired {
		t.Fatalf("expected authentication_required after 1 of 3 tasks, got %+v", res)
	}

	// TOTP succeeds (still authentication_required!)
	if res, _ := authSvc.SubmitEvidence(ctx, initRes.Attempt.ID, taskByType[models.AuthenticatorTOTP].ID, authentication.EvidenceInput{Code: totpCode(totpInit.TOTPProvisioning)}); res.ResultCode != models.AuthCodeRequired {
		t.Fatalf("expected authentication_required after 2 of 3 tasks, got %+v", res)
	}

	// Email OTP: issue, expire, reissue (invalidating old OTP), succeed -> issues token!
	if _, err := authSvc.IssueChallenge(ctx, initRes.Attempt.ID, taskByType[models.AuthenticatorEmailOTP].ID); err != nil {
		t.Fatalf("IssueChallenge: %v", err)
	}
	oldOTP := notifier.lastCode
	// Force OTP expiration on the task without expiring overall attempt
	st.mu.Lock()
	tk := st.authTasks[taskByType[models.AuthenticatorEmailOTP].ID]
	past := time.Now().UTC().Add(-1 * time.Minute)
	tk.ChallengeExpiresAt = &past
	st.authTasks[tk.ID] = tk
	st.mu.Unlock()
	if res, _ := authSvc.SubmitEvidence(ctx, initRes.Attempt.ID, tk.ID, authentication.EvidenceInput{Code: oldOTP}); res.ResultCode != models.AuthCodeExpiredOTP {
		t.Fatalf("expected expired_otp, got %+v", res)
	}
	// Reissue OTP -> oldOTP no longer works, newOTP completes authentication and issues credential!
	if _, err := authSvc.IssueChallenge(ctx, initRes.Attempt.ID, tk.ID); err != nil {
		t.Fatalf("reissue IssueChallenge: %v", err)
	}
	newOTP := notifier.lastCode
	if res, _ := authSvc.SubmitEvidence(ctx, initRes.Attempt.ID, tk.ID, authentication.EvidenceInput{Code: oldOTP}); res.ResultCode != models.AuthCodeInvalidOTP {
		t.Fatalf("expected old OTP to be invalidated on reissue, got %+v", res)
	}
	finalRes, err := authSvc.SubmitEvidence(ctx, initRes.Attempt.ID, tk.ID, authentication.EvidenceInput{Code: newOTP})
	if err != nil || finalRes.ResultCode != models.AuthCodeSuccessful || !finalRes.CredentialIssued || finalRes.Credential == nil {
		t.Fatalf("expected successful auth with credential, got %+v err=%v", finalRes, err)
	}
	token1 := finalRes.Credential.AccessToken
	cred1ID := finalRes.Credential.Credential.ID

	// 3. Validate token1
	val1, err := credSvc.ValidateToken(ctx, token1)
	if err != nil || !val1.Valid || val1.MemberID != m.ID {
		t.Fatalf("expected valid token1, got %+v err=%v", val1, err)
	}

	// 4. Issue second active token (multiple active credentials per member) & revoke only token1
	init2, _ := authSvc.InitiateAuthentication(ctx, cfg.Membership.ID, "email", "", "user@example.com")
	t2 := make(map[models.AuthenticatorType]models.AuthenticationTask)
	for _, x := range init2.Tasks {
		t2[x.AuthenticatorType] = x
	}
	_, _ = authSvc.SubmitEvidence(ctx, init2.Attempt.ID, t2[models.AuthenticatorPassword].ID, authentication.EvidenceInput{Password: "MyPassword123!"})
	_, _ = authSvc.SubmitEvidence(ctx, init2.Attempt.ID, t2[models.AuthenticatorTOTP].ID, authentication.EvidenceInput{Code: totpCode(totpInit.TOTPProvisioning)})
	_, _ = authSvc.IssueChallenge(ctx, init2.Attempt.ID, t2[models.AuthenticatorEmailOTP].ID)
	res2, _ := authSvc.SubmitEvidence(ctx, init2.Attempt.ID, t2[models.AuthenticatorEmailOTP].ID, authentication.EvidenceInput{Code: notifier.lastCode})
	token2 := res2.Credential.AccessToken

	if err := credSvc.RevokeCredential(ctx, creatorID, cred1ID); err != nil {
		t.Fatalf("RevokeCredential: %v", err)
	}
	if v, _ := credSvc.ValidateToken(ctx, token1); v.Valid || v.ResultCode != models.AuthCodeCredentialRevoked {
		t.Fatalf("expected token1 revoked, got %+v", v)
	}
	if v, _ := credSvc.ValidateToken(ctx, token2); !v.Valid {
		t.Fatalf("expected token2 to remain valid after revoking token1, got %+v", v)
	}

	// 5. Suspending member blocks both authentication and existing token2
	if _, err := memSvc.SuspendMember(ctx, creatorID, m.ID); err != nil {
		t.Fatalf("SuspendMember: %v", err)
	}
	if res, _ := authSvc.InitiateAuthentication(ctx, cfg.Membership.ID, "email", "", "user@example.com"); res.ResultCode != models.AuthCodeMemberSuspended {
		t.Fatalf("expected member_suspended, got %+v", res)
	}
	if v, _ := credSvc.ValidateToken(ctx, token2); v.Valid || v.ResultCode != models.AuthCodeMemberSuspended {
		t.Fatalf("expected token2 rejected while suspended, got %+v", v)
	}

	// 6. Revoking member permanently blocks authentication & tokens
	if _, err := memSvc.RevokeMember(ctx, creatorID, m.ID); err != nil {
		t.Fatalf("RevokeMember: %v", err)
	}
	if res, _ := authSvc.InitiateAuthentication(ctx, cfg.Membership.ID, "email", "", "user@example.com"); res.ResultCode != models.AuthCodeMemberRevoked {
		t.Fatalf("expected member_revoked, got %+v", res)
	}

	// 7. Historical identifier returns outdated_identifier
	st.mu.Lock()
	for id, rec := range st.ids {
		if rec.MemberID == m.ID {
			rec.State = models.IdentifierStateHistorical
			st.ids[id] = rec
		}
	}
	st.mu.Unlock()
	if res, _ := authSvc.InitiateAuthentication(ctx, cfg.Membership.ID, "email", "", "user@example.com"); res.ResultCode != models.AuthCodeOutdatedIdentifier {
		t.Fatalf("expected outdated_identifier, got %+v", res)
	}
}

func TestAuthenticationGapsAndDependencyInheritance(t *testing.T) {
	ctx := context.Background()
	st := newMemStores()
	tx := &noopTx{}
	auditSvc := audit.NewService(&auditAdapter{st})
	msSvc := membership.NewService(&msAdapter{st}, &auditAdapter{st}, tx, auditSvc)
	estSvc := establishment.NewService(&memAdapter{st}, &idAdapter{st}, &taskAdapter{st}, &enrollAdapter{st}, &termsAdapter{st}, &reestAdapter{st}, &msAdapter{st}, tx, auditSvc, nil)
	memSvc := member.NewService(&memAdapter{st}, &idAdapter{st}, &msAdapter{st}, &auditAdapter{st}, estSvc, tx, auditSvc)
	credSvc := credential.NewService(&credAdapter{st}, &memAdapter{st}, &msAdapter{st}, estSvc, tx, auditSvc)
	notifier := &mockNotifier{}
	estSvc.SetProviders(notifier, &mockGoogle{})
	authSvc := authentication.NewService(&attemptAdapter{st}, &memAdapter{st}, &idAdapter{st}, &enrollAdapter{st}, &msAdapter{st}, estSvc, credSvc, tx, auditSvc, notifier, &mockGoogle{}, nil)

	creatorID := "creator-1"

	// 1. Dependency Membership A (Password + TOTP)
	cfgA, err := msSvc.CreateMembership(ctx, creatorID, membership.CreateInput{
		Name: "Membership A",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryEmail, Validators: []models.ValidatorConfig{{Type: models.ValidatorEmailSyntax}}},
			},
		},
		Authentication: &models.AuthenticationConfig{
			Authenticators: []models.AuthenticatorRequirement{
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorPassword},
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorTOTP},
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership A: %v", err)
	}
	mA, _, _ := estSvc.InitiateEstablishment(ctx, creatorID, cfgA.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: "dep@example.com"},
	})
	_, _ = estSvc.ExecuteValidator(ctx, creatorID, mA.ID, "email", models.ValidatorEmailSyntax, establishment.ValidatorInput{}, models.ActorTypeMember)
	_, _ = estSvc.EnrollAuthenticator(ctx, creatorID, mA.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "email", AuthenticatorType: models.AuthenticatorPassword, Password: "DepPassword123!",
	})
	totpInitA, _ := estSvc.EnrollAuthenticator(ctx, creatorID, mA.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "email", AuthenticatorType: models.AuthenticatorTOTP,
	})
	_, _ = estSvc.EnrollAuthenticator(ctx, creatorID, mA.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "email", AuthenticatorType: models.AuthenticatorTOTP, TOTPSecret: totpInitA.TOTPProvisioning, TOTPCode: totpCode(totpInitA.TOTPProvisioning),
	})
	if _, _, err := estSvc.CompleteEstablishment(ctx, creatorID, mA.ID); err != nil {
		t.Fatalf("CompleteEstablishment A: %v", err)
	}

	// 2. Consuming Membership B selects ONLY TOTP from A (does NOT inherit A's Password!),
	//    plus its own EmailVerificationLink + GoogleLogin + CustomExternal, and NO credential config.
	cfgB, err := msSvc.CreateMembership(ctx, creatorID, membership.CreateInput{
		Name: "Membership B",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryEmail, Validators: []models.ValidatorConfig{{Type: models.ValidatorEmailSyntax}}},
				{Category: models.IdentifierCategoryGoogleAccount, Validators: []models.ValidatorConfig{{Type: models.ValidatorGoogleOIDC}}},
			},
			Dependencies: []models.MembershipDependency{
				{DependencyMembershipID: cfgA.Membership.ID, SelectedAuthenticators: []models.AuthenticatorType{models.AuthenticatorTOTP}},
			},
		},
		Authentication: &models.AuthenticationConfig{
			Authenticators: []models.AuthenticatorRequirement{
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorEmailVerificationLink},
				{IdentifierKey: "google_account", AuthenticatorType: models.AuthenticatorGoogleLogin},
				{IdentifierKey: "google_account", AuthenticatorType: models.AuthenticatorCustomExternal},
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership B: %v", err)
	}

	mB, _, _ := estSvc.InitiateEstablishment(ctx, creatorID, cfgB.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: "dep@example.com"},
		{IdentifierKey: "google_account", Value: "google-sub-abc"},
	})
	_, _ = estSvc.ExecuteValidator(ctx, creatorID, mB.ID, "email", models.ValidatorEmailSyntax, establishment.ValidatorInput{}, models.ActorTypeMember)
	_, _ = estSvc.ExecuteValidator(ctx, creatorID, mB.ID, "google_account", models.ValidatorGoogleOIDC, establishment.ValidatorInput{GoogleIDToken: "valid-google-token"}, models.ActorTypeMember)
	_, _ = estSvc.EnrollAuthenticator(ctx, creatorID, mB.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "email", AuthenticatorType: models.AuthenticatorEmailVerificationLink, VerificationCode: "ok",
	})
	_, _ = estSvc.EnrollAuthenticator(ctx, creatorID, mB.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "google_account", AuthenticatorType: models.AuthenticatorGoogleLogin, GoogleSubject: "google-sub-abc",
	})
	_, _ = estSvc.EnrollAuthenticator(ctx, creatorID, mB.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "google_account", AuthenticatorType: models.AuthenticatorCustomExternal, ExternalOutcome: "succeeded",
	})
	if _, _, err := estSvc.CompleteEstablishment(ctx, creatorID, mB.ID); err != nil {
		t.Fatalf("CompleteEstablishment B: %v", err)
	}

	// Authenticate into B: expects 4 tasks (3 of B + 1 selected TOTP from A, NOT A's Password)
	initB, err := authSvc.InitiateAuthentication(ctx, cfgB.Membership.ID, "email", "", "dep@example.com")
	if err != nil || initB.ResultCode != models.AuthCodeRequired || len(initB.Tasks) != 4 {
		t.Fatalf("expected 4 tasks (3 B + 1 A TOTP), got %+v err=%v", initB, err)
	}
	var linkTask, googleTask, customTask, depTOTPTask models.AuthenticationTask
	for _, tk := range initB.Tasks {
		switch {
		case tk.DependencyMembershipID == cfgA.Membership.ID && tk.AuthenticatorType == models.AuthenticatorTOTP:
			depTOTPTask = tk
		case tk.AuthenticatorType == models.AuthenticatorEmailVerificationLink:
			linkTask = tk
		case tk.AuthenticatorType == models.AuthenticatorGoogleLogin:
			googleTask = tk
		case tk.AuthenticatorType == models.AuthenticatorCustomExternal:
			customTask = tk
		}
	}

	// GoogleLogin wrong token rejected, valid token succeeds
	if res, _ := authSvc.SubmitEvidence(ctx, initB.Attempt.ID, googleTask.ID, authentication.EvidenceInput{GoogleIDToken: "bad"}); res.ResultCode != models.AuthCodeInvalidAuthenticator {
		t.Fatalf("expected invalid_authenticator for bad google token, got %+v", res)
	}
	if res, _ := authSvc.SubmitEvidence(ctx, initB.Attempt.ID, googleTask.ID, authentication.EvidenceInput{GoogleIDToken: "valid-google-token"}); res.ResultCode != models.AuthCodeRequired {
		t.Fatalf("expected authentication_required, got %+v", res)
	}

	// CustomExternal failed then succeeded
	if res, _ := authSvc.SubmitEvidence(ctx, initB.Attempt.ID, customTask.ID, authentication.EvidenceInput{ExternalOutcome: "failed"}); res.ResultCode != models.AuthCodeInvalidAuthenticator {
		t.Fatalf("expected invalid_authenticator for failed custom external, got %+v", res)
	}
	if res, _ := authSvc.SubmitEvidence(ctx, initB.Attempt.ID, customTask.ID, authentication.EvidenceInput{ExternalOutcome: "succeeded"}); res.ResultCode != models.AuthCodeRequired {
		t.Fatalf("expected authentication_required, got %+v", res)
	}

	// EmailVerificationLink issue & verify
	if _, err := authSvc.IssueChallenge(ctx, initB.Attempt.ID, linkTask.ID); err != nil {
		t.Fatalf("IssueChallenge link: %v", err)
	}
	if res, _ := authSvc.SubmitEvidence(ctx, initB.Attempt.ID, linkTask.ID, authentication.EvidenceInput{Token: notifier.lastCode}); res.ResultCode != models.AuthCodeRequired {
		t.Fatalf("expected authentication_required, got %+v", res)
	}

	// Dependency TOTP completes auth; NO credential config -> CredentialIssued == false
	doneB, err := authSvc.SubmitEvidence(ctx, initB.Attempt.ID, depTOTPTask.ID, authentication.EvidenceInput{Code: totpCode(totpInitA.TOTPProvisioning)})
	if err != nil || doneB.ResultCode != models.AuthCodeSuccessful || doneB.CredentialIssued {
		t.Fatalf("expected successful auth without credential, got %+v err=%v", doneB, err)
	}

	// 3. Re-establishment required returns ReestablishmentURL
	if _, err := msSvc.PublishTermsVersion(ctx, creatorID, cfgB.Membership.ID, "v2", "New Terms", "", ""); err != nil {
		t.Fatalf("PublishTermsVersion: %v", err)
	}
	reestRes, err := authSvc.InitiateAuthentication(ctx, cfgB.Membership.ID, "email", "", "dep@example.com")
	if err != nil || reestRes.ResultCode != models.AuthCodeReestablishmentRequired || !strings.Contains(reestRes.ReestablishmentURL, "token=mbr_") {
		t.Fatalf("expected reestablishment_required with URL, got %+v err=%v", reestRes, err)
	}
	// Accept v2 -> auth works again
	_, _ = estSvc.AcceptTerms(ctx, creatorID, mB.ID, "v2")

	// 4. Overall attempt expiration & CancelAttempt & MaxAuthenticatorAttempts
	att3, _ := authSvc.InitiateAuthentication(ctx, cfgB.Membership.ID, "email", "", "dep@example.com")
	for i := 0; i < authentication.MaxAuthenticatorAttempts; i++ {
		_, _ = authSvc.SubmitEvidence(ctx, att3.Attempt.ID, att3.Tasks[0].ID, authentication.EvidenceInput{ExternalOutcome: "failed", GoogleIDToken: "bad", Token: "bad", Code: "000000"})
	}
	if res, _ := authSvc.SubmitEvidence(ctx, att3.Attempt.ID, att3.Tasks[0].ID, authentication.EvidenceInput{ExternalOutcome: "succeeded"}); res.ResultCode != models.AuthCodeAttemptLimitExceeded {
		t.Fatalf("expected attempt_limit_exceeded, got %+v", res)
	}

	// Force overall attempt expiration
	st.mu.Lock()
	aRec := st.attempts[att3.Attempt.ID]
	aRec.ExpiresAt = time.Now().UTC().Add(-1 * time.Minute)
	st.attempts[aRec.ID] = aRec
	st.mu.Unlock()
	if res, _ := authSvc.SubmitEvidence(ctx, att3.Attempt.ID, att3.Tasks[1].ID, authentication.EvidenceInput{}); res.ResultCode != models.AuthCodeExpiredAttempt {
		t.Fatalf("expected expired_authentication_attempt, got %+v", res)
	}

	// CancelAttempt
	att4, _ := authSvc.InitiateAuthentication(ctx, cfgB.Membership.ID, "email", "", "dep@example.com")
	if err := authSvc.CancelAttempt(ctx, att4.Attempt.ID); err != nil {
		t.Fatalf("CancelAttempt: %v", err)
	}
	if res, _ := authSvc.SubmitEvidence(ctx, att4.Attempt.ID, att4.Tasks[0].ID, authentication.EvidenceInput{}); res.ResultCode != models.AuthCodeExpiredAttempt {
		t.Fatalf("expected cancelled attempt to reject evidence, got %+v", res)
	}

	// Dependency suspension blocks B without mutating B's status
	if _, err := memSvc.SuspendMember(ctx, creatorID, mA.ID); err != nil {
		t.Fatalf("SuspendMember A: %v", err)
	}
	if res, _ := authSvc.InitiateAuthentication(ctx, cfgB.Membership.ID, "email", "", "dep@example.com"); res.ResultCode != models.AuthCodeDependencyUnsatisfied {
		t.Fatalf("expected dependency_unsatisfied, got %+v", res)
	}
	mBAfter, _ := memSvc.GetMember(ctx, creatorID, mB.ID)
	if mBAfter.Status != models.MemberStatusActive {
		t.Fatalf("expected consuming member B status to remain active, got %s", mBAfter.Status)
	}
}

func TestCountryScopedPhoneLookupAndAuthentication(t *testing.T) {
	ctx := context.Background()
	st := newMemStores()
	tx := &noopTx{}
	auditSvc := audit.NewService(&auditAdapter{st})
	msSvc := membership.NewService(&msAdapter{st}, &auditAdapter{st}, tx, auditSvc)
	estSvc := establishment.NewService(&memAdapter{st}, &idAdapter{st}, &taskAdapter{st}, &enrollAdapter{st}, &termsAdapter{st}, &reestAdapter{st}, &msAdapter{st}, tx, auditSvc, nil)
	memSvc := member.NewService(&memAdapter{st}, &idAdapter{st}, &msAdapter{st}, &auditAdapter{st}, estSvc, tx, auditSvc)
	credSvc := credential.NewService(&credAdapter{st}, &memAdapter{st}, &msAdapter{st}, estSvc, tx, auditSvc)
	authSvc := authentication.NewService(&attemptAdapter{st}, &memAdapter{st}, &idAdapter{st}, &enrollAdapter{st}, &msAdapter{st}, estSvc, credSvc, tx, auditSvc, nil, nil, nil)

	creatorID := "creator-ng"
	cfg, err := msSvc.CreateMembership(ctx, creatorID, membership.CreateInput{
		Name: "NG Phone Auth",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryPhone, AllowedCountryCodes: []string{"NG", "GH"}, Validators: []models.ValidatorConfig{{Type: models.ValidatorPhoneSyntax}}},
			},
		},
		Authentication: &models.AuthenticationConfig{
			Authenticators: []models.AuthenticatorRequirement{
				{IdentifierKey: "phone", AuthenticatorType: models.AuthenticatorPassword},
			},
		},
		CredentialIssuance: &models.CredentialIssuanceConfig{
			CredentialType: models.CredentialTypeOpaqueAccessToken, ExpirationSeconds: 600,
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership: %v", err)
	}

	m, _, err := estSvc.InitiateEstablishment(ctx, creatorID, cfg.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "phone", CountryCode: "NG", Value: "0803 123 4567"},
	})
	if err != nil {
		t.Fatalf("InitiateEstablishment: %v", err)
	}
	if _, err := estSvc.ExecuteValidator(ctx, creatorID, m.ID, "phone", models.ValidatorPhoneSyntax, establishment.ValidatorInput{}, models.ActorTypeMember); err != nil {
		t.Fatalf("ExecuteValidator: %v", err)
	}
	if _, err := estSvc.EnrollAuthenticator(ctx, creatorID, m.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "phone", AuthenticatorType: models.AuthenticatorPassword, Password: "PhonePassword123!",
	}); err != nil {
		t.Fatalf("EnrollAuthenticator: %v", err)
	}
	if _, _, err := estSvc.CompleteEstablishment(ctx, creatorID, m.ID); err != nil {
		t.Fatalf("CompleteEstablishment: %v", err)
	}

	// Lookup using different national formatting ("08031234567")
	lookup, err := memSvc.LookupByIdentifier(ctx, creatorID, cfg.Membership.ID, "phone", "NG", "08031234567")
	if err != nil || lookup.Member.ID != m.ID || lookup.MatchedIdentifier.CountryCode != "NG" {
		t.Fatalf("LookupByIdentifier failed: %+v err=%v", lookup, err)
	}

	// Authenticate using national phone ("08031234567")
	initRes, err := authSvc.InitiateAuthentication(ctx, cfg.Membership.ID, "phone", "NG", "08031234567")
	if err != nil || initRes.ResultCode != models.AuthCodeRequired || len(initRes.Tasks) != 1 {
		t.Fatalf("InitiateAuthentication failed: %+v err=%v", initRes, err)
	}
	subRes, err := authSvc.SubmitEvidence(ctx, initRes.Attempt.ID, initRes.Tasks[0].ID, authentication.EvidenceInput{Password: "PhonePassword123!"})
	if err != nil || subRes.ResultCode != models.AuthCodeSuccessful || subRes.Credential == nil {
		t.Fatalf("SubmitEvidence failed: %+v err=%v", subRes, err)
	}
}
