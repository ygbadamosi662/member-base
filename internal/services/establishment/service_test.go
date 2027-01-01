package establishment_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"member-base/internal/models"
	"member-base/internal/services/audit"
	"member-base/internal/services/establishment"
	"member-base/internal/services/member"
	"member-base/internal/services/membership"
	"member-base/internal/storage/repositories"
	auditrepo "member-base/internal/storage/repositories/audit_event"
	authrepo "member-base/internal/storage/repositories/authenticator_enrollment"
	memberrepo "member-base/internal/storage/repositories/member"
	idrepo "member-base/internal/storage/repositories/member_identifier"
	membershiprepo "member-base/internal/storage/repositories/membership"
	reestrepo "member-base/internal/storage/repositories/reestablishment_token"
	termsrepo "member-base/internal/storage/repositories/terms_acceptance"
	taskrepo "member-base/internal/storage/repositories/validation_task"
)

type noopTx struct{}

func (n *noopTx) RunInTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type memAllStores struct {
	mu          sync.Mutex
	memberships map[string]models.Membership
	est         map[string]models.EstablishmentConfig
	auth        map[string]models.AuthenticationConfig
	cred        map[string]models.CredentialIssuanceConfig
	termsCfg    map[string][]models.TermsVersion
	members     map[string]models.Member
	ids         map[string]models.MemberIdentifier
	tasks       map[string]models.IdentifierValidationTask
	enrollments map[string]models.MemberAuthenticatorEnrollment
	acceptances map[string]models.MemberTermsAcceptance
	reestTokens map[string]models.MemberReestablishmentToken
	events      []models.AuditEvent
}

func newMemAllStores() *memAllStores {
	return &memAllStores{
		memberships: make(map[string]models.Membership),
		est:         make(map[string]models.EstablishmentConfig),
		auth:        make(map[string]models.AuthenticationConfig),
		cred:        make(map[string]models.CredentialIssuanceConfig),
		termsCfg:    make(map[string][]models.TermsVersion),
		members:     make(map[string]models.Member),
		ids:         make(map[string]models.MemberIdentifier),
		tasks:       make(map[string]models.IdentifierValidationTask),
		enrollments: make(map[string]models.MemberAuthenticatorEnrollment),
		acceptances: make(map[string]models.MemberTermsAcceptance),
		reestTokens: make(map[string]models.MemberReestablishmentToken),
	}
}

// MembershipStore adapter
type msAdapter struct{ *memAllStores }
func (a *msAdapter) Save(_ context.Context, dto membershiprepo.SaveMembershipDTO) (*models.Membership, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	m := models.Membership{ID: dto.ID, CreatorID: dto.CreatorID, Name: dto.Name, Description: dto.Description, ContactIdentifierKey: dto.ContactIdentifierKey, ContactNotificationChannel: dto.ContactNotificationChannel, ActiveTermsVersion: dto.ActiveTermsVersion, ConfigVersion: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	a.memberships[m.ID] = m; return &m, nil
}
func (a *msAdapter) FindByID(_ context.Context, id string) (*models.Membership, error) { return a.FindByIDIncludeDeleted(context.Background(), id, false) }
func (a *msAdapter) FindByIDIncludeDeleted(_ context.Context, id string, inc bool) (*models.Membership, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	m, ok := a.memberships[id]; if !ok || (!inc && m.DeletedAt != nil) { return nil, models.ErrNotFound }; return &m, nil
}
func (a *msAdapter) FindByFilter(_ context.Context, _ membershiprepo.MembershipFilter) (*repositories.PaginationDTO[*models.Membership], error) { return &repositories.PaginationDTO[*models.Membership]{}, nil }
func (a *msAdapter) ListByCreator(_ context.Context, cid string, _, _ int) ([]models.Membership, int, error) {
	a.mu.Lock(); defer a.mu.Unlock(); var out []models.Membership
	for _, m := range a.memberships { if m.CreatorID == cid && m.DeletedAt == nil { out = append(out, m) } }
	return out, len(out), nil
}
func (a *msAdapter) Update(_ context.Context, dto membershiprepo.SaveMembershipDTO) error {
	a.mu.Lock(); defer a.mu.Unlock()
	ex, ok := a.memberships[dto.ID]; if !ok { return models.ErrNotFound }
	ex.Name = dto.Name; ex.ActiveTermsVersion = dto.ActiveTermsVersion; ex.ConfigVersion++; a.memberships[dto.ID] = ex; return nil
}
func (a *msAdapter) Delete(_ context.Context, id string) error {
	a.mu.Lock(); defer a.mu.Unlock(); m := a.memberships[id]; now := time.Now().UTC(); m.DeletedAt = &now; a.memberships[id] = m; return nil
}
func (a *msAdapter) Restore(_ context.Context, id string) error {
	a.mu.Lock(); defer a.mu.Unlock(); m := a.memberships[id]; m.DeletedAt = nil; a.memberships[id] = m; return nil
}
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
	a.mu.Lock(); defer a.mu.Unlock(); a.cred[cfg.MembershipID] = cfg; return nil
}
func (a *msAdapter) DeleteCredentialIssuanceConfig(_ context.Context, id string) error {
	a.mu.Lock(); defer a.mu.Unlock(); delete(a.cred, id); return nil
}
func (a *msAdapter) GetCredentialIssuanceConfig(_ context.Context, id string) (*models.CredentialIssuanceConfig, error) {
	a.mu.Lock(); defer a.mu.Unlock(); c, ok := a.cred[id]; if !ok { return nil, nil }; return &c, nil
}
func (a *msAdapter) CreateTermsVersion(_ context.Context, tv models.TermsVersion) error {
	a.mu.Lock(); defer a.mu.Unlock(); a.termsCfg[tv.MembershipID] = append(a.termsCfg[tv.MembershipID], tv); return nil
}
func (a *msAdapter) ListTermsVersions(_ context.Context, id string) ([]models.TermsVersion, error) {
	a.mu.Lock(); defer a.mu.Unlock(); return a.termsCfg[id], nil
}

// MemberStore adapter
type memAdapter struct{ *memAllStores }
func (a *memAdapter) Save(_ context.Context, dto memberrepo.SaveMemberDTO) (*models.Member, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	m := models.Member{ID: dto.ID, MembershipID: dto.MembershipID, CreatorID: dto.CreatorID, EstablishmentState: dto.EstablishmentState, Status: dto.Status, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	a.members[m.ID] = m; return &m, nil
}
func (a *memAdapter) FindByID(_ context.Context, id string) (*models.Member, error) {
	a.mu.Lock(); defer a.mu.Unlock(); m, ok := a.members[id]; if !ok || m.DeletedAt != nil { return nil, models.ErrNotFound }; return &m, nil
}
func (a *memAdapter) FindByIDForUpdate(ctx context.Context, id string) (*models.Member, error) { return a.FindByID(ctx, id) }
func (a *memAdapter) FindByFilter(_ context.Context, f memberrepo.MemberFilter) (*repositories.PaginationDTO[*models.Member], error) {
	list, err := a.ListAllByMembership(context.Background(), f.MembershipID, f.Status, f.EstablishmentState)
	return &repositories.PaginationDTO[*models.Member]{Items: list, Meta: repositories.PaginationMeta{Total: int64(len(list))}}, err
}
func (a *memAdapter) ListAllByMembership(_ context.Context, mid string, st models.MemberStatus, es models.EstablishmentState) ([]*models.Member, error) {
	a.mu.Lock(); defer a.mu.Unlock(); var out []*models.Member
	for _, m := range a.members {
		if m.DeletedAt != nil || m.MembershipID != mid { continue }
		if st != "" && m.Status != st { continue }
		if es != "" && m.EstablishmentState != es { continue }
		cp := m; out = append(out, &cp)
	}
	return out, nil
}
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

// MemberIdentifierStore adapter
type idAdapter struct{ *memAllStores }
func (a *idAdapter) Save(_ context.Context, dto idrepo.SaveMemberIdentifierDTO) (*models.MemberIdentifier, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	for _, ex := range a.ids {
		if ex.MembershipID == dto.MembershipID && ex.IdentifierKey == dto.IdentifierKey && ex.NormalizedValue == dto.NormalizedValue {
			return nil, models.ErrConflict
		}
	}
	rec := models.MemberIdentifier{
		ID: dto.ID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, IdentifierKey: dto.IdentifierKey,
		Category: dto.Category, CountryCode: dto.CountryCode, NormalizedValue: dto.NormalizedValue, DisplayValue: dto.DisplayValue,
		State: dto.State, Version: dto.Version, SupersedesID: dto.SupersedesID, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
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
	for _, r := range a.ids {
		if r.MembershipID == msid && r.IdentifierKey == key && r.NormalizedValue == norm { cp := r; return &cp, nil }
	}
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
func (a *idAdapter) DiscardPending(_ context.Context, mid, key string) error {
	a.mu.Lock(); defer a.mu.Unlock()
	for id, r := range a.ids {
		if r.MemberID == mid && r.IdentifierKey == key && r.State == models.IdentifierStatePending { delete(a.ids, id); return nil }
	}
	return models.ErrNotFound
}
func (a *idAdapter) PromotePendingToCurrent(_ context.Context, mid, key, pendingID string) (*models.MemberIdentifier, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	var prevID *string
	for id, r := range a.ids {
		if r.MemberID == mid && r.IdentifierKey == key && r.State == models.IdentifierStateCurrent {
			now := time.Now().UTC(); r.State = models.IdentifierStateHistorical; r.ReplacedAt = &now; a.ids[id] = r; pid := id; prevID = &pid
		}
	}
	p, ok := a.ids[pendingID]
	if !ok { return nil, models.ErrNotFound }
	p.State = models.IdentifierStateCurrent
	if p.SupersedesID == nil { p.SupersedesID = prevID }
	a.ids[pendingID] = p
	return &p, nil
}
func (a *idAdapter) DiscoverEstablishedByValue(_ context.Context, _, _ string) ([]models.DiscoveryMembershipMatch, error) {
	return nil, nil
}

// ValidationTaskStore adapter
type taskAdapter struct{ *memAllStores }
func (a *taskAdapter) Save(ctx context.Context, dto taskrepo.SaveValidationTaskDTO) (*models.IdentifierValidationTask, error) { return a.UpsertTask(ctx, dto) }
func (a *taskAdapter) UpsertTask(_ context.Context, dto taskrepo.SaveValidationTaskDTO) (*models.IdentifierValidationTask, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	for id, ex := range a.tasks {
		if ex.MemberIdentifierID == dto.MemberIdentifierID && ex.ValidatorType == dto.ValidatorType {
			ex.BoundNormalizedValue = dto.BoundNormalizedValue; ex.Status = dto.Status; ex.AttemptCount = dto.AttemptCount
			ex.LastErrorCode = dto.LastErrorCode; ex.LastErrorMessage = dto.LastErrorMessage
			ex.ChallengeHash = dto.ChallengeHash; ex.ChallengeExpiresAt = dto.ChallengeExpiresAt
			if dto.Status == models.ValidationTaskSucceeded { now := time.Now().UTC(); ex.ValidatedAt = &now } else { ex.ValidatedAt = nil }
			a.tasks[id] = ex; return &ex, nil
		}
	}
	t := models.IdentifierValidationTask{
		ID: dto.ID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, MemberIdentifierID: dto.MemberIdentifierID,
		IdentifierKey: dto.IdentifierKey, BoundNormalizedValue: dto.BoundNormalizedValue, ValidatorType: dto.ValidatorType,
		Status: dto.Status, AttemptCount: dto.AttemptCount, LastErrorCode: dto.LastErrorCode, LastErrorMessage: dto.LastErrorMessage,
		ChallengeHash: dto.ChallengeHash, ChallengeExpiresAt: dto.ChallengeExpiresAt,
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if dto.Status == models.ValidationTaskSucceeded { now := time.Now().UTC(); t.ValidatedAt = &now }
	a.tasks[t.ID] = t; return &t, nil
}
func (a *taskAdapter) FindByID(_ context.Context, id string) (*models.IdentifierValidationTask, error) {
	a.mu.Lock(); defer a.mu.Unlock(); t, ok := a.tasks[id]; if !ok { return nil, models.ErrNotFound }; return &t, nil
}
func (a *taskAdapter) FindByFilter(_ context.Context, _ taskrepo.ValidationTaskFilter) (*repositories.PaginationDTO[*models.IdentifierValidationTask], error) { return &repositories.PaginationDTO[*models.IdentifierValidationTask]{}, nil }
func (a *taskAdapter) Update(ctx context.Context, dto taskrepo.SaveValidationTaskDTO) error { _, err := a.UpsertTask(ctx, dto); return err }
func (a *taskAdapter) Delete(_ context.Context, id string) error { a.mu.Lock(); defer a.mu.Unlock(); delete(a.tasks, id); return nil }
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
func (a *taskAdapter) DeleteByIdentifier(_ context.Context, id string) error {
	a.mu.Lock(); defer a.mu.Unlock()
	for tid, t := range a.tasks { if t.MemberIdentifierID == id { delete(a.tasks, tid) } }
	return nil
}

// AuthenticatorEnrollmentStore adapter
type authAdapter struct{ *memAllStores }
func (a *authAdapter) Save(_ context.Context, dto authrepo.SaveEnrollmentDTO) (*models.MemberAuthenticatorEnrollment, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	e := models.MemberAuthenticatorEnrollment{
		ID: dto.ID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, IdentifierKey: dto.IdentifierKey,
		AuthenticatorType: dto.AuthenticatorType, Status: dto.Status, SecretMaterial: dto.SecretMaterial,
		ExternalSubject: dto.ExternalSubject, Version: dto.Version, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	a.enrollments[e.ID] = e; return &e, nil
}
func (a *authAdapter) FindByID(_ context.Context, id string) (*models.MemberAuthenticatorEnrollment, error) {
	a.mu.Lock(); defer a.mu.Unlock(); e, ok := a.enrollments[id]; if !ok { return nil, models.ErrNotFound }; return &e, nil
}
func (a *authAdapter) FindByFilter(_ context.Context, _ authrepo.EnrollmentFilter) (*repositories.PaginationDTO[*models.MemberAuthenticatorEnrollment], error) { return &repositories.PaginationDTO[*models.MemberAuthenticatorEnrollment]{}, nil }
func (a *authAdapter) Update(_ context.Context, _ authrepo.SaveEnrollmentDTO) error { return nil }
func (a *authAdapter) Delete(_ context.Context, id string) error { a.mu.Lock(); defer a.mu.Unlock(); delete(a.enrollments, id); return nil }
func (a *authAdapter) ListByMember(_ context.Context, mid string) ([]*models.MemberAuthenticatorEnrollment, error) {
	a.mu.Lock(); defer a.mu.Unlock(); var out []*models.MemberAuthenticatorEnrollment
	for _, e := range a.enrollments { if e.MemberID == mid { cp := e; out = append(out, &cp) } }
	return out, nil
}
func (a *authAdapter) FindEnrolled(_ context.Context, mid, key string, at models.AuthenticatorType) (*models.MemberAuthenticatorEnrollment, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	for _, e := range a.enrollments {
		if e.MemberID == mid && e.IdentifierKey == key && e.AuthenticatorType == at && e.Status == models.EnrollmentStatusEnrolled { cp := e; return &cp, nil }
	}
	return nil, models.ErrNotFound
}
func (a *authAdapter) ReplaceEnrolled(_ context.Context, dto authrepo.SaveEnrollmentDTO) (*models.MemberAuthenticatorEnrollment, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	maxVer := 0
	for id, e := range a.enrollments {
		if e.MemberID == dto.MemberID && e.IdentifierKey == dto.IdentifierKey && e.AuthenticatorType == dto.AuthenticatorType {
			if e.Version > maxVer { maxVer = e.Version }
			if e.Status == models.EnrollmentStatusEnrolled { e.Status = models.EnrollmentStatusSuperseded; a.enrollments[id] = e }
		}
	}
	now := time.Now().UTC()
	e := models.MemberAuthenticatorEnrollment{
		ID: dto.ID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, IdentifierKey: dto.IdentifierKey,
		AuthenticatorType: dto.AuthenticatorType, Status: models.EnrollmentStatusEnrolled, SecretMaterial: dto.SecretMaterial,
		ExternalSubject: dto.ExternalSubject, Version: maxVer + 1, EnrolledAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	a.enrollments[e.ID] = e; return &e, nil
}

// TermsAcceptanceStore adapter
type termsAdapter struct{ *memAllStores }
func (a *termsAdapter) Save(_ context.Context, dto termsrepo.SaveTermsAcceptanceDTO) (*models.MemberTermsAcceptance, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	ta := models.MemberTermsAcceptance{ID: dto.ID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, TermsVersion: dto.TermsVersion, AcceptedAt: time.Now().UTC()}
	a.acceptances[dto.MemberID+"::"+dto.TermsVersion] = ta; return &ta, nil
}
func (a *termsAdapter) HasAcceptedVersion(_ context.Context, mid, ver string) (bool, error) {
	a.mu.Lock(); defer a.mu.Unlock(); _, ok := a.acceptances[mid+"::"+ver]; return ok, nil
}
func (a *termsAdapter) ListByMember(_ context.Context, mid string) ([]*models.MemberTermsAcceptance, error) {
	a.mu.Lock(); defer a.mu.Unlock(); var out []*models.MemberTermsAcceptance
	for _, ta := range a.acceptances { if ta.MemberID == mid { cp := ta; out = append(out, &cp) } }
	return out, nil
}

// ReestablishmentTokenStore adapter
type reestAdapter struct{ *memAllStores }
func (a *reestAdapter) RotateActiveToken(_ context.Context, dto reestrepo.SaveReestablishmentTokenDTO) (*models.MemberReestablishmentToken, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	for id, t := range a.reestTokens {
		if t.MemberID == dto.MemberID && t.Status == models.ReestablishmentTokenActive {
			now := time.Now().UTC(); t.Status = models.ReestablishmentTokenRevoked; t.RevokedAt = &now; a.reestTokens[id] = t
		}
	}
	tok := models.MemberReestablishmentToken{ID: dto.ID, MembershipID: dto.MembershipID, MemberID: dto.MemberID, TokenHash: dto.TokenHash, Status: models.ReestablishmentTokenActive, CreatedAt: time.Now().UTC()}
	a.reestTokens[tok.ID] = tok; return &tok, nil
}
func (a *reestAdapter) FindActiveByMember(_ context.Context, mid string) (*models.MemberReestablishmentToken, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	for _, t := range a.reestTokens { if t.MemberID == mid && t.Status == models.ReestablishmentTokenActive { cp := t; return &cp, nil } }
	return nil, models.ErrNotFound
}
func (a *reestAdapter) FindByTokenHash(_ context.Context, _ string) (*models.MemberReestablishmentToken, error) {
	return nil, models.ErrNotFound
}
func (a *reestAdapter) RevokeByMember(_ context.Context, mid string) error {
	a.mu.Lock(); defer a.mu.Unlock()
	for id, t := range a.reestTokens {
		if t.MemberID == mid && t.Status == models.ReestablishmentTokenActive {
			now := time.Now().UTC(); t.Status = models.ReestablishmentTokenRevoked; t.RevokedAt = &now; a.reestTokens[id] = t
		}
	}
	return nil
}

// AuditEventStore adapter
type auditAdapter struct{ *memAllStores }
func (a *auditAdapter) Save(_ context.Context, dto auditrepo.SaveAuditEventDTO) (*models.AuditEvent, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	ev := models.AuditEvent{ID: dto.ID, CreatorID: dto.CreatorID, MembershipID: dto.MembershipID, ResourceType: dto.ResourceType, ResourceID: dto.ResourceID, Operation: dto.Operation, ActorType: dto.ActorType, ActorID: dto.ActorID, Metadata: dto.Metadata, CreatedAt: time.Now().UTC()}
	a.events = append(a.events, ev); return &ev, nil
}
func (a *auditAdapter) FindByFilter(_ context.Context, _ auditrepo.AuditEventFilter) (*repositories.PaginationDTO[*models.AuditEvent], error) { return &repositories.PaginationDTO[*models.AuditEvent]{}, nil }
func (a *auditAdapter) ListByMembership(_ context.Context, cid, msid string, _, _ int) ([]models.AuditEvent, int, error) {
	a.mu.Lock(); defer a.mu.Unlock(); var out []models.AuditEvent
	for i := len(a.events) - 1; i >= 0; i-- {
		ev := a.events[i]
		if ev.CreatorID != nil && *ev.CreatorID == cid && ev.MembershipID != nil && *ev.MembershipID == msid { out = append(out, ev) }
	}
	return out, len(out), nil
}

func generateTestTOTPCode(secret string) string {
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

type memTestNotifier struct {
	lastCode map[string]string
}

func (n *memTestNotifier) SendChallenge(_ context.Context, _ models.NotificationChannel, dest string, _ models.AuthenticatorType, code string) error {
	if n.lastCode == nil {
		n.lastCode = map[string]string{}
	}
	n.lastCode[dest] = code
	return nil
}

type memTestGoogle struct {
	tokens map[string]establishment.GoogleIDTokenClaims
}

func (g *memTestGoogle) VerifyIDToken(_ context.Context, idToken, _ string) (establishment.GoogleIDTokenClaims, error) {
	c, ok := g.tokens[idToken]
	if !ok {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("invalid token")
	}
	return c, nil
}

func setupPhase2Services() (*membership.Service, *establishment.Service, *member.Service, *memAllStores) {
	st := newMemAllStores()
	tx := &noopTx{}
	auditSvc := audit.NewService(&auditAdapter{st})
	msSvc := membership.NewService(&msAdapter{st}, &auditAdapter{st}, tx, auditSvc)
	estSvc := establishment.NewService(&memAdapter{st}, &idAdapter{st}, &taskAdapter{st}, &authAdapter{st}, &termsAdapter{st}, &reestAdapter{st}, &msAdapter{st}, tx, auditSvc, nil)
	memSvc := member.NewService(&memAdapter{st}, &idAdapter{st}, &msAdapter{st}, &auditAdapter{st}, estSvc, tx, auditSvc)
	return msSvc, estSvc, memSvc, st
}

func TestProgressiveEstablishmentIdentifierChangeAndReplacement(t *testing.T) {
	ctx := context.Background()
	msSvc, estSvc, memSvc, _ := setupPhase2Services()
	notif := &memTestNotifier{lastCode: map[string]string{}}
	estSvc.SetProviders(notif, nil)
	creatorID := "creator-1"

	cfg, err := msSvc.CreateMembership(ctx, creatorID, membership.CreateInput{
		Name: "Club",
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
					Category:            models.IdentifierCategoryPhone,
					AllowedCountryCodes: []string{"NG", "GH"},
					Validators:          []models.ValidatorConfig{{Type: models.ValidatorPhoneSyntax}},
				},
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
		t.Fatalf("CreateMembership: %v", err)
	}
	if _, err := msSvc.PublishTermsVersion(ctx, creatorID, cfg.Membership.ID, "v1", "Terms v1", "", ""); err != nil {
		t.Fatalf("PublishTermsVersion: %v", err)
	}

	// 1. Initiate establishment (and verify idempotent repeat)
	m1, _, err := estSvc.InitiateEstablishment(ctx, creatorID, cfg.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: "Alice@Example.com"},
	})
	if err != nil {
		t.Fatalf("InitiateEstablishment: %v", err)
	}
	mDup, _, err := estSvc.InitiateEstablishment(ctx, creatorID, cfg.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: "alice@example.com"},
	})
	if err != nil || mDup.ID != m1.ID {
		t.Fatalf("expected idempotent initiation to return same member %s, got %v err=%v", m1.ID, mDup, err)
	}

	// 2. Submit Nigerian phone (no country code, with leading zeros stripped) and validate it, plus email syntax & ownership
	if _, err := estSvc.SubmitPendingIdentifier(ctx, creatorID, m1.ID, "phone", "NG", "+2348031234567", models.ActorTypeMember); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation when country code is included in phone submission, got %v", err)
	}
	if _, err := estSvc.SubmitPendingIdentifier(ctx, creatorID, m1.ID, "phone", "US", "5551234567", models.ActorTypeMember); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation for disallowed country code US, got %v", err)
	}
	if _, err := estSvc.SubmitPendingIdentifier(ctx, creatorID, m1.ID, "phone", "NG", "0803 123 4567", models.ActorTypeMember); err != nil {
		t.Fatalf("SubmitPendingIdentifier phone: %v", err)
	}
	if task, err := estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "phone", models.ValidatorPhoneSyntax, establishment.ValidatorInput{}, models.ActorTypeMember); err != nil || task.Status != models.ValidationTaskSucceeded || task.BoundNormalizedValue != "+2348031234567" {
		t.Fatalf("phone syntax failed: %+v err=%v", task, err)
	}
	if _, err := estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "email", models.ValidatorEmailSyntax, establishment.ValidatorInput{}, models.ActorTypeMember); err != nil {
		t.Fatalf("email syntax: %v", err)
	}
	// Temporary failure on email ownership, then issue challenge and verify real OTP
	if task, err := estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "email", models.ValidatorEmailOwnership, establishment.ValidatorInput{SimulateTempErr: true}, models.ActorTypeMember); err != nil || task.Status != models.ValidationTaskTemporaryFailure {
		t.Fatalf("expected temporary_failure, got %+v err=%v", task, err)
	}
	if _, err := estSvc.IssueValidatorChallenge(ctx, creatorID, m1.ID, "email", models.ValidatorEmailOwnership, models.ActorTypeMember); err != nil {
		t.Fatalf("IssueValidatorChallenge: %v", err)
	}
	if task, err := estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "email", models.ValidatorEmailOwnership, establishment.ValidatorInput{VerificationCode: "000000"}, models.ActorTypeMember); err != nil || task.Status != models.ValidationTaskFailed {
		t.Fatalf("expected invalid_otp failure, got %+v err=%v", task, err)
	}
	if task, err := estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "email", models.ValidatorEmailOwnership, establishment.ValidatorInput{VerificationCode: notif.lastCode["Alice@Example.com"]}, models.ActorTypeMember); err != nil || task.Status != models.ValidationTaskSucceeded {
		t.Fatalf("expected retry with issued OTP to succeed, got %+v err=%v", task, err)
	}

	// 3. Pending identifier change: changing email invalidates ONLY email tasks; phone stays succeeded!
	progAfterEmailChange, err := estSvc.SubmitPendingIdentifier(ctx, creatorID, m1.ID, "email", "", "alice.new@example.com", models.ActorTypeMember)
	if err != nil {
		t.Fatalf("SubmitPendingIdentifier new email: %v", err)
	}
	for _, ip := range progAfterEmailChange.Identifiers {
		if ip.IdentifierKey == "email" && ip.AllValidatorsOK {
			t.Fatal("expected new email to require revalidation")
		}
		if ip.IdentifierKey == "phone" && !ip.AllValidatorsOK {
			t.Fatal("expected phone validation to remain valid when email changed")
		}
	}

	// Re-validate new email
	_, _ = estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "email", models.ValidatorEmailSyntax, establishment.ValidatorInput{}, models.ActorTypeMember)
	_, _ = estSvc.IssueValidatorChallenge(ctx, creatorID, m1.ID, "email", models.ValidatorEmailOwnership, models.ActorTypeMember)
	_, _ = estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "email", models.ValidatorEmailOwnership, establishment.ValidatorInput{VerificationCode: notif.lastCode["alice.new@example.com"]}, models.ActorTypeMember)

	// 4. Enroll Password & TOTP
	if _, err := estSvc.EnrollAuthenticator(ctx, creatorID, m1.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey:     "email",
		AuthenticatorType: models.AuthenticatorPassword,
		Password:          "SuperSecret123!",
	}); err != nil {
		t.Fatalf("EnrollAuthenticator password: %v", err)
	}
	totpInit, err := estSvc.EnrollAuthenticator(ctx, creatorID, m1.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey:     "email",
		AuthenticatorType: models.AuthenticatorTOTP,
	})
	if err != nil || totpInit.TOTPProvisioning == "" || !strings.HasPrefix(totpInit.TOTPOTPAuthURI, "otpauth://totp/") || !strings.HasPrefix(totpInit.TOTPQRCodeDataURL, "data:image/png;base64,") {
		t.Fatalf("TOTP initiate failed: totpInit=%+v err=%v", totpInit, err)
	}
	if _, err := estSvc.EnrollAuthenticator(ctx, creatorID, m1.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey:     "email",
		AuthenticatorType: models.AuthenticatorTOTP,
		TOTPSecret:        totpInit.TOTPProvisioning,
		TOTPCode:          generateTestTOTPCode(totpInit.TOTPProvisioning),
	}); err != nil {
		t.Fatalf("TOTP complete failed: %v", err)
	}

	// Cannot complete before terms accepted
	if _, _, err := estSvc.CompleteEstablishment(ctx, creatorID, m1.ID); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation before terms acceptance, got %v", err)
	}
	if _, err := estSvc.AcceptTerms(ctx, creatorID, m1.ID, "v1"); err != nil {
		t.Fatalf("AcceptTerms: %v", err)
	}

	// Complete establishment
	estMember, finalProg, err := estSvc.CompleteEstablishment(ctx, creatorID, m1.ID)
	if err != nil || estMember.EstablishmentState != models.EstablishmentStateEstablished || !finalProg.AllSatisfied {
		t.Fatalf("CompleteEstablishment failed: state=%v err=%v", estMember, err)
	}

	// 5. Established identifier replacement: old email stays current while new email validates
	if _, err := estSvc.InitiateIdentifierReplacement(ctx, creatorID, m1.ID, "email", "", "alice.v2@example.com"); err != nil {
		t.Fatalf("InitiateIdentifierReplacement: %v", err)
	}
	// Cannot complete replacement before validators succeed
	if _, err := estSvc.CompleteIdentifierReplacement(ctx, creatorID, m1.ID, "email"); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation completing unvalidated replacement, got %v", err)
	}
	// Lookup by current still matches alice.new@example.com
	if res, err := memSvc.LookupByIdentifier(ctx, creatorID, cfg.Membership.ID, "email", "", "alice.new@example.com"); err != nil || res.IsHistoricalMatch {
		t.Fatalf("expected current match for old email during pending replacement, got %+v err=%v", res, err)
	}
	_, _ = estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "email", models.ValidatorEmailSyntax, establishment.ValidatorInput{}, models.ActorTypeMember)
	_, _ = estSvc.IssueValidatorChallenge(ctx, creatorID, m1.ID, "email", models.ValidatorEmailOwnership, models.ActorTypeMember)
	_, _ = estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "email", models.ValidatorEmailOwnership, establishment.ValidatorInput{VerificationCode: notif.lastCode["alice.v2@example.com"]}, models.ActorTypeMember)
	if _, err := estSvc.CompleteIdentifierReplacement(ctx, creatorID, m1.ID, "email"); err != nil {
		t.Fatalf("CompleteIdentifierReplacement: %v", err)
	}

	// Old email is now historical!
	histRes, err := memSvc.LookupByIdentifier(ctx, creatorID, cfg.Membership.ID, "email", "", "alice.new@example.com")
	if err != nil || !histRes.IsHistoricalMatch || histRes.Member.ID != m1.ID {
		t.Fatalf("expected historical match for old email, got %+v err=%v", histRes, err)
	}
	// Another member in the same membership cannot claim the historical email
	if _, _, err := estSvc.InitiateEstablishment(ctx, creatorID, cfg.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: "alice.new@example.com"},
	}); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected ErrConflict claiming historical identifier, got %v", err)
	}

	// 6. Lazy re-establishment when terms version updates to v2
	if _, err := msSvc.PublishTermsVersion(ctx, creatorID, cfg.Membership.ID, "v2", "Terms v2", "", ""); err != nil {
		t.Fatalf("PublishTermsVersion v2: %v", err)
	}
	reestProg, err := memSvc.GetProgress(ctx, creatorID, m1.ID)
	if err != nil || !reestProg.NeedsReestablishment || reestProg.Terms.Accepted {
		t.Fatalf("expected NeedsReestablishment=true after terms v2, got %+v err=%v", reestProg, err)
	}
	// Re-establishment URL works
	reestURL, err := estSvc.GetOrCreateReestablishmentURL(ctx, creatorID, m1.ID, "https://app.example.com/reestablish")
	if err != nil || !strings.Contains(reestURL, "token=mbr_") {
		t.Fatalf("expected reestablishment URL, got %q err=%v", reestURL, err)
	}

	// 7. Suspend -> cannot restore while non-compliant -> accept v2 -> restore succeeds!
	if _, err := memSvc.SuspendMember(ctx, creatorID, m1.ID); err != nil {
		t.Fatalf("SuspendMember: %v", err)
	}
	if _, err := memSvc.RestoreMember(ctx, creatorID, m1.ID); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation restoring non-compliant member, got %v", err)
	}
	if _, err := estSvc.AcceptTerms(ctx, creatorID, m1.ID, "v2"); err != nil {
		t.Fatalf("AcceptTerms v2: %v", err)
	}
	restored, err := memSvc.RestoreMember(ctx, creatorID, m1.ID)
	if err != nil || restored.Status != models.MemberStatusActive || restored.ID != m1.ID {
		t.Fatalf("RestoreMember failed: %+v err=%v", restored, err)
	}

	// 8. Revoke is permanent
	if _, err := memSvc.RevokeMember(ctx, creatorID, m1.ID); err != nil {
		t.Fatalf("RevokeMember: %v", err)
	}
	if _, err := memSvc.RestoreMember(ctx, creatorID, m1.ID); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation restoring revoked member, got %v", err)
	}
}

func TestEstablishmentEdgeCasesAndIdentifiers(t *testing.T) {
	ctx := context.Background()
	msSvc, estSvc, memSvc, _ := setupPhase2Services()
	creatorA := "creator-a"
	creatorB := "creator-b"

	cfgA, err := msSvc.CreateMembership(ctx, creatorA, membership.CreateInput{
		Name: "Membership A",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{
					Category: models.IdentifierCategoryEmail,
					Validators: []models.ValidatorConfig{
						{Type: models.ValidatorEmailSyntax},
						{Type: models.ValidatorEmailOwnership},
					},
				},
			},
		},
		Authentication: &models.AuthenticationConfig{
			Authenticators: []models.AuthenticatorRequirement{
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorPassword},
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership A: %v", err)
	}
	cfgB, err := msSvc.CreateMembership(ctx, creatorB, membership.CreateInput{
		Name: "Membership B",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryEmail, Validators: []models.ValidatorConfig{{Type: models.ValidatorEmailSyntax}}},
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership B: %v", err)
	}

	// Cross-creator initiation rejected
	if _, _, err := estSvc.InitiateEstablishment(ctx, creatorB, cfgA.Membership.ID, nil); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-creator initiate, got %v", err)
	}

	// Unconfigured identifier rejected
	if _, _, err := estSvc.InitiateEstablishment(ctx, creatorA, cfgA.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "phone", Value: "+15551234567"},
	}); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation for unconfigured identifier, got %v", err)
	}

	// Same email allowed in Membership A and Membership B independently
	mA, _, err := estSvc.InitiateEstablishment(ctx, creatorA, cfgA.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: "shared@example.com"},
	})
	if err != nil {
		t.Fatalf("Initiate A: %v", err)
	}
	mB, _, err := estSvc.InitiateEstablishment(ctx, creatorB, cfgB.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: "shared@example.com"},
	})
	if err != nil || mB.ID == mA.ID {
		t.Fatalf("expected independent member in Membership B, got %v err=%v", mB, err)
	}

	// Definitive validation failure & retry
	notif2 := &memTestNotifier{lastCode: map[string]string{}}
	estSvc.SetProviders(notif2, nil)
	_, _ = estSvc.IssueValidatorChallenge(ctx, creatorA, mA.ID, "email", models.ValidatorEmailOwnership, models.ActorTypeMember)
	task, err := estSvc.ExecuteValidator(ctx, creatorA, mA.ID, "email", models.ValidatorEmailOwnership, establishment.ValidatorInput{VerificationCode: "wrong"}, models.ActorTypeMember)
	if err != nil || task.Status != models.ValidationTaskFailed {
		t.Fatalf("expected definitive failed status, got %+v err=%v", task, err)
	}
	task, err = estSvc.ExecuteValidator(ctx, creatorA, mA.ID, "email", models.ValidatorEmailOwnership, establishment.ValidatorInput{VerificationCode: notif2.lastCode["shared@example.com"]}, models.ActorTypeMember)
	if err != nil || task.Status != models.ValidationTaskSucceeded {
		t.Fatalf("expected retry to succeed, got %+v err=%v", task, err)
	}

	// Cannot complete establishment while syntax validator or password authenticator is missing
	if _, _, err := estSvc.CompleteEstablishment(ctx, creatorA, mA.ID); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation when requirements incomplete, got %v", err)
	}

	// Discard pending identifier releases reservation for another member in Membership A
	if err := estSvc.DiscardPendingIdentifier(ctx, creatorA, mA.ID, "email", models.ActorTypeMember); err != nil {
		t.Fatalf("DiscardPendingIdentifier: %v", err)
	}
	mA2, _, err := estSvc.InitiateEstablishment(ctx, creatorA, cfgA.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: "shared@example.com"},
	})
	if err != nil || mA2.ID == mA.ID {
		t.Fatalf("expected another member to claim discarded pending identifier, got %v err=%v", mA2, err)
	}

	// Complete mA2, then test failed replacement preserves old current identifier
	_, _ = estSvc.ExecuteValidator(ctx, creatorA, mA2.ID, "email", models.ValidatorEmailSyntax, establishment.ValidatorInput{}, models.ActorTypeMember)
	_, _ = estSvc.IssueValidatorChallenge(ctx, creatorA, mA2.ID, "email", models.ValidatorEmailOwnership, models.ActorTypeMember)
	_, _ = estSvc.ExecuteValidator(ctx, creatorA, mA2.ID, "email", models.ValidatorEmailOwnership, establishment.ValidatorInput{VerificationCode: notif2.lastCode["shared@example.com"]}, models.ActorTypeMember)
	_, _ = estSvc.EnrollAuthenticator(ctx, creatorA, mA2.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "email", AuthenticatorType: models.AuthenticatorPassword, Password: "Password123!",
	})
	if _, _, err := estSvc.CompleteEstablishment(ctx, creatorA, mA2.ID); err != nil {
		t.Fatalf("CompleteEstablishment mA2: %v", err)
	}
	if _, err := estSvc.InitiateIdentifierReplacement(ctx, creatorA, mA2.ID, "email", "", "not-an-email"); err != nil {
		t.Fatalf("InitiateIdentifierReplacement: %v", err)
	}
	failTask, _ := estSvc.ExecuteValidator(ctx, creatorA, mA2.ID, "email", models.ValidatorEmailSyntax, establishment.ValidatorInput{}, models.ActorTypeMember)
	if failTask.Status != models.ValidationTaskFailed {
		t.Fatalf("expected replacement syntax validation to fail, got %s", failTask.Status)
	}
	if res, err := memSvc.LookupByIdentifier(ctx, creatorA, cfgA.Membership.ID, "email", "", "shared@example.com"); err != nil || res.IsHistoricalMatch {
		t.Fatalf("expected old current identifier to remain current on failed replacement, got %+v err=%v", res, err)
	}
}

func TestAuthenticatorsDependenciesAndLazyReestablishment(t *testing.T) {
	ctx := context.Background()
	msSvc, estSvc, memSvc, st := setupPhase2Services()
	creatorID := "creator-1"

	// Dependency Membership A
	depCfg, err := msSvc.CreateMembership(ctx, creatorID, membership.CreateInput{
		Name: "Base Identity",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryEmail, Validators: []models.ValidatorConfig{{Type: models.ValidatorEmailSyntax}}},
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership dep: %v", err)
	}
	depMember, _, _ := estSvc.InitiateEstablishment(ctx, creatorID, depCfg.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: "bob@example.com"},
	})
	_, _ = estSvc.ExecuteValidator(ctx, creatorID, depMember.ID, "email", models.ValidatorEmailSyntax, establishment.ValidatorInput{}, models.ActorTypeMember)
	if _, _, err := estSvc.CompleteEstablishment(ctx, creatorID, depMember.ID); err != nil {
		t.Fatalf("complete depMember: %v", err)
	}

	// Consuming Membership B with Google Login, Email OTP, Custom External, and dependency on A
	cfg, err := msSvc.CreateMembership(ctx, creatorID, membership.CreateInput{
		Name: "Advanced Membership",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryEmail, Validators: []models.ValidatorConfig{{Type: models.ValidatorEmailSyntax}}},
				{Category: models.IdentifierCategoryGoogleAccount, Validators: []models.ValidatorConfig{{Type: models.ValidatorGoogleOIDC}}},
			},
			Dependencies: []models.MembershipDependency{
				{DependencyMembershipID: depCfg.Membership.ID, SelectedAuthenticators: []models.AuthenticatorType{}},
			},
		},
		Authentication: &models.AuthenticationConfig{
			Authenticators: []models.AuthenticatorRequirement{
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorEmailOTP},
				{IdentifierKey: "google_account", AuthenticatorType: models.AuthenticatorGoogleLogin},
				{IdentifierKey: "google_account", AuthenticatorType: models.AuthenticatorCustomExternal},
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership B: %v", err)
	}

	m, _, err := estSvc.InitiateEstablishment(ctx, creatorID, cfg.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: "bob@example.com"},
		{IdentifierKey: "google_account", Value: "google-sub-123"},
	})
	if err != nil {
		t.Fatalf("Initiate B: %v", err)
	}
	estSvc.SetProviders(nil, &memTestGoogle{tokens: map[string]establishment.GoogleIDTokenClaims{
		"google-tok-123": {Subject: "google-sub-123", ExpiresAt: time.Now().UTC().Add(5 * time.Minute)},
	}})
	_, _ = estSvc.ExecuteValidator(ctx, creatorID, m.ID, "email", models.ValidatorEmailSyntax, establishment.ValidatorInput{}, models.ActorTypeMember)
	if gTask, err := estSvc.ExecuteValidator(ctx, creatorID, m.ID, "google_account", models.ValidatorGoogleOIDC, establishment.ValidatorInput{GoogleIDToken: "bad"}, models.ActorTypeMember); err != nil || gTask.Status != models.ValidationTaskFailed {
		t.Fatalf("expected invalid google token to fail, got %+v err=%v", gTask, err)
	}
	if gTask, err := estSvc.ExecuteValidator(ctx, creatorID, m.ID, "google_account", models.ValidatorGoogleOIDC, establishment.ValidatorInput{GoogleIDToken: "google-tok-123"}, models.ActorTypeMember); err != nil || gTask.Status != models.ValidationTaskSucceeded {
		t.Fatalf("expected valid google token to succeed, got %+v err=%v", gTask, err)
	}

	// Enroll Email OTP, Google Login, Custom External
	if _, err := estSvc.EnrollAuthenticator(ctx, creatorID, m.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "email", AuthenticatorType: models.AuthenticatorEmailOTP, VerificationCode: "654321",
	}); err != nil {
		t.Fatalf("Enroll EmailOTP: %v", err)
	}
	gRes, err := estSvc.EnrollAuthenticator(ctx, creatorID, m.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "google_account", AuthenticatorType: models.AuthenticatorGoogleLogin, GoogleSubject: "google-sub-123",
	})
	if err != nil {
		t.Fatalf("Enroll GoogleLogin: %v", err)
	}
	if _, err := estSvc.EnrollAuthenticator(ctx, creatorID, m.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "google_account", AuthenticatorType: models.AuthenticatorCustomExternal, ExternalOutcome: "succeeded",
	}); err != nil {
		t.Fatalf("Enroll CustomExternal: %v", err)
	}

	// Failed authenticator replacement preserves existing enrolled authenticator
	if _, err := estSvc.EnrollAuthenticator(ctx, creatorID, m.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "google_account", AuthenticatorType: models.AuthenticatorGoogleLogin, GoogleSubject: "", IsReplacement: true,
	}); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation on failed replacement, got %v", err)
	}
	if gRes.Enrollment.Status != models.EnrollmentStatusEnrolled {
		t.Fatal("existing enrollment must remain enrolled")
	}

	// Complete establishment
	if _, _, err := estSvc.CompleteEstablishment(ctx, creatorID, m.ID); err != nil {
		t.Fatalf("CompleteEstablishment B: %v", err)
	}

	// Dependency suspension triggers NeedsReestablishment on B without mutating B's operational status
	if _, err := memSvc.SuspendMember(ctx, creatorID, depMember.ID); err != nil {
		t.Fatalf("Suspend depMember: %v", err)
	}
	prog, err := memSvc.GetProgress(ctx, creatorID, m.ID)
	if err != nil || !prog.NeedsReestablishment || prog.Status != models.MemberStatusActive {
		t.Fatalf("expected NeedsReestablishment=true and Status=active, got %+v err=%v", prog, err)
	}
	// Restore depMember -> B is compliant again!
	if _, err := memSvc.RestoreMember(ctx, creatorID, depMember.ID); err != nil {
		t.Fatalf("Restore depMember: %v", err)
	}
	prog, _ = memSvc.GetProgress(ctx, creatorID, m.ID)
	if prog.NeedsReestablishment {
		t.Fatal("expected NeedsReestablishment=false after dependency restored")
	}

	// Lazy re-establishment: add validator -> NeedsReestablishment=true; remove validator -> NeedsReestablishment=false
	if _, err := msSvc.UpdateEstablishmentConfig(ctx, creatorID, cfg.Membership.ID, models.EstablishmentConfig{
		Identifiers: []models.IdentifierRequirement{
			{
				Category: models.IdentifierCategoryEmail,
				Validators: []models.ValidatorConfig{
					{Type: models.ValidatorEmailSyntax},
					{Type: models.ValidatorEmailGmailOnly},
				},
			},
			{Category: models.IdentifierCategoryGoogleAccount, Validators: []models.ValidatorConfig{{Type: models.ValidatorGoogleOIDC}}},
		},
		Dependencies: cfg.Establishment.Dependencies,
	}); err != nil {
		t.Fatalf("UpdateEstablishmentConfig add gmail_only: %v", err)
	}
	prog, _ = memSvc.GetProgress(ctx, creatorID, m.ID)
	if !prog.NeedsReestablishment {
		t.Fatal("expected NeedsReestablishment=true after adding gmail_only validator")
	}

	// Lazy filter in ListMembers
	needsTrue := true
	listPage, err := memSvc.ListMembers(ctx, creatorID, member.ListMembersFilter{
		MembershipID:         cfg.Membership.ID,
		NeedsReestablishment: &needsTrue,
	})
	if err != nil || listPage.Meta.Total != 1 {
		t.Fatalf("expected 1 member needing re-establishment, got total=%d err=%v", listPage.Meta.Total, err)
	}

	// Removing gmail_only immediately removes the block
	if _, err := msSvc.UpdateEstablishmentConfig(ctx, creatorID, cfg.Membership.ID, cfg.Establishment); err != nil {
		t.Fatalf("UpdateEstablishmentConfig revert: %v", err)
	}
	prog, _ = memSvc.GetProgress(ctx, creatorID, m.ID)
	if prog.NeedsReestablishment {
		t.Fatal("expected NeedsReestablishment=false after removing gmail_only validator")
	}

	// Audit & secret exclusion check
	if len(st.events) == 0 {
		t.Fatal("expected audit events recorded")
	}
	for _, ev := range st.events {
		for k := range ev.Metadata {
			if strings.Contains(strings.ToLower(k), "secret") || strings.Contains(strings.ToLower(k), "password") {
				t.Fatalf("audit event %s leaked sensitive key %s", ev.Operation, k)
			}
		}
	}

	// Soft delete makes member inaccessible
	if err := memSvc.SoftDeleteMember(ctx, creatorID, m.ID); err != nil {
		t.Fatalf("SoftDeleteMember: %v", err)
	}
	if _, err := memSvc.GetMember(ctx, creatorID, m.ID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for soft-deleted member, got %v", err)
	}
}

type errTestNotifier struct{}

func (errTestNotifier) SendChallenge(_ context.Context, _ models.NotificationChannel, _ string, _ models.AuthenticatorType, _ string) error {
	return fmt.Errorf("smtp unavailable")
}

func TestPhoneCountryRegionsAndValidatorEdgeCases(t *testing.T) {
	ctx := context.Background()
	msSvc, estSvc, memSvc, st := setupPhase2Services()
	creatorID := "creator-edge"

	cfg, err := msSvc.CreateMembership(ctx, creatorID, membership.CreateInput{
		Name: "Regional Phone + Validators",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryPhone, AllowedCountryCodes: []string{"NG", "GH"}, Validators: []models.ValidatorConfig{{Type: models.ValidatorPhoneSyntax}}},
				{Category: models.IdentifierCategoryEmail, Validators: []models.ValidatorConfig{{Type: models.ValidatorEmailOwnership}}},
				{Category: models.IdentifierCategoryGoogleAccount, Validators: []models.ValidatorConfig{{Type: models.ValidatorGoogleOIDC}}},
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership: %v", err)
	}

	// Multiple leading zeros stripped for NG; member 2 picks GH under the same phone identifier
	m1, _, err := estSvc.InitiateEstablishment(ctx, creatorID, cfg.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "phone", CountryCode: "NG", Value: "008031234567"},
		{IdentifierKey: "email", Value: "edge@example.com"},
		{IdentifierKey: "google_account", Value: "sub-expected"},
	})
	if err != nil {
		t.Fatalf("InitiateEstablishment m1: %v", err)
	}
	m2, _, err := estSvc.InitiateEstablishment(ctx, creatorID, cfg.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "phone", CountryCode: "GH", Value: "0241234567"},
		{IdentifierKey: "email", Value: "edge2@example.com"},
		{IdentifierKey: "google_account", Value: "sub-expected-2"},
	})
	if err != nil {
		t.Fatalf("InitiateEstablishment m2: %v", err)
	}
	if task, err := estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "phone", models.ValidatorPhoneSyntax, establishment.ValidatorInput{}, models.ActorTypeMember); err != nil || task.Status != models.ValidationTaskSucceeded || task.BoundNormalizedValue != "+2348031234567" {
		t.Fatalf("expected +2348031234567 to succeed, got %+v err=%v", task, err)
	}
	if task, err := estSvc.ExecuteValidator(ctx, creatorID, m2.ID, "phone", models.ValidatorPhoneSyntax, establishment.ValidatorInput{}, models.ActorTypeMember); err != nil || task.Status != models.ValidationTaskSucceeded || task.BoundNormalizedValue != "+233241234567" {
		t.Fatalf("expected +233241234567 to succeed, got %+v err=%v", task, err)
	}

	// Verify persisted CountryCode on MemberIdentifier
	if lookupNG, err := memSvc.LookupByIdentifier(ctx, creatorID, cfg.Membership.ID, "phone", "NG", "008031234567"); err != nil || lookupNG.MatchedIdentifier.CountryCode != "NG" {
		t.Fatalf("expected CountryCode NG to be persisted on MemberIdentifier, got %+v err=%v", lookupNG, err)
	}

	// Invalid national number fails phone_syntax
	if _, err := estSvc.SubmitPendingIdentifier(ctx, creatorID, m1.ID, "phone", "NG", "0803123", models.ActorTypeMember); err != nil {
		t.Fatalf("SubmitPendingIdentifier short phone: %v", err)
	}
	if task, err := estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "phone", models.ValidatorPhoneSyntax, establishment.ValidatorInput{}, models.ActorTypeMember); err != nil || task.Status != models.ValidationTaskFailed || task.LastErrorCode != "invalid_phone_syntax" {
		t.Fatalf("expected invalid_phone_syntax, got %+v err=%v", task, err)
	}

	// Notifier failure on IssueValidatorChallenge does not persist challenge hash
	estSvc.SetProviders(errTestNotifier{}, nil)
	if _, err := estSvc.IssueValidatorChallenge(ctx, creatorID, m1.ID, "email", models.ValidatorEmailOwnership, models.ActorTypeMember); err == nil {
		t.Fatal("expected IssueValidatorChallenge to fail when notifier returns error")
	}
	st.mu.Lock()
	for _, tk := range st.tasks {
		if tk.MemberID == m1.ID && tk.ValidatorType == models.ValidatorEmailOwnership && tk.ChallengeHash != "" {
			st.mu.Unlock()
			t.Fatal("expected no challenge hash persisted after notifier failure")
		}
	}
	st.mu.Unlock()

	// Expired OTP returns expired_otp
	notif := &memTestNotifier{lastCode: map[string]string{}}
	estSvc.SetProviders(notif, nil)
	if _, err := estSvc.IssueValidatorChallenge(ctx, creatorID, m1.ID, "email", models.ValidatorEmailOwnership, models.ActorTypeMember); err != nil {
		t.Fatalf("IssueValidatorChallenge: %v", err)
	}
	past := time.Now().UTC().Add(-1 * time.Minute)
	st.mu.Lock()
	for id, tk := range st.tasks {
		if tk.MemberID == m1.ID && tk.ValidatorType == models.ValidatorEmailOwnership {
			tk.ChallengeExpiresAt = &past
			st.tasks[id] = tk
		}
	}
	st.mu.Unlock()
	if task, err := estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "email", models.ValidatorEmailOwnership, establishment.ValidatorInput{VerificationCode: notif.lastCode["edge@example.com"]}, models.ActorTypeMember); err != nil || task.Status != models.ValidationTaskFailed || task.LastErrorCode != "expired_otp" {
		t.Fatalf("expected expired_otp, got %+v err=%v", task, err)
	}

	// Google OIDC with nil verifier -> google_verifier_not_configured
	if task, err := estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "google_account", models.ValidatorGoogleOIDC, establishment.ValidatorInput{GoogleIDToken: "tok"}, models.ActorTypeMember); err != nil || task.Status != models.ValidationTaskFailed || task.LastErrorCode != "google_verifier_not_configured" {
		t.Fatalf("expected google_verifier_not_configured, got %+v err=%v", task, err)
	}

	// Google OIDC subject mismatch -> verification_failed
	estSvc.SetProviders(notif, &memTestGoogle{tokens: map[string]establishment.GoogleIDTokenClaims{
		"other-sub-tok": {Subject: "sub-different", ExpiresAt: time.Now().UTC().Add(5 * time.Minute)},
	}})
	if task, err := estSvc.ExecuteValidator(ctx, creatorID, m1.ID, "google_account", models.ValidatorGoogleOIDC, establishment.ValidatorInput{GoogleIDToken: "other-sub-tok"}, models.ActorTypeMember); err != nil || task.Status != models.ValidationTaskFailed || task.LastErrorCode != "verification_failed" {
		t.Fatalf("expected verification_failed for subject mismatch, got %+v err=%v", task, err)
	}
}

func TestCustomIdentifiersEstablishmentAndCasePreservation(t *testing.T) {
	ctx := context.Background()
	msSvc, estSvc, memSvc, _ := setupPhase2Services()
	creatorID := "creator-custom"

	cfg, err := msSvc.CreateMembership(ctx, creatorID, membership.CreateInput{
		Name: "Custom External IDs",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryCustom, CustomKey: "vecs_participant_id", Validators: []models.ValidatorConfig{{Type: models.ValidatorCustomExternal}}},
				{Category: models.IdentifierCategoryCustom, CustomKey: "stripe_customer_id", Validators: []models.ValidatorConfig{{Type: models.ValidatorCustomExternal}}},
			},
		},
		Authentication: &models.AuthenticationConfig{
			Authenticators: []models.AuthenticatorRequirement{
				{IdentifierKey: "custom:vecs_participant_id", AuthenticatorType: models.AuthenticatorCustomExternal},
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership custom: %v", err)
	}

	m, _, err := estSvc.InitiateEstablishment(ctx, creatorID, cfg.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "custom:vecs_participant_id", Value: "VECS-Part-001"},
		{IdentifierKey: "custom:stripe_customer_id", Value: "cus_ABC123"},
	})
	if err != nil {
		t.Fatalf("InitiateEstablishment custom: %v", err)
	}
	if task, err := estSvc.ExecuteValidator(ctx, creatorID, m.ID, "custom:vecs_participant_id", models.ValidatorCustomExternal, establishment.ValidatorInput{ExternalOutcome: "succeeded"}, models.ActorTypeMember); err != nil || task.Status != models.ValidationTaskSucceeded {
		t.Fatalf("custom validator 1 failed: %+v err=%v", task, err)
	}
	if task, err := estSvc.ExecuteValidator(ctx, creatorID, m.ID, "custom:stripe_customer_id", models.ValidatorCustomExternal, establishment.ValidatorInput{ExternalOutcome: "succeeded"}, models.ActorTypeMember); err != nil || task.Status != models.ValidationTaskSucceeded {
		t.Fatalf("custom validator 2 failed: %+v err=%v", task, err)
	}
	if _, err := estSvc.EnrollAuthenticator(ctx, creatorID, m.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "custom:vecs_participant_id", AuthenticatorType: models.AuthenticatorCustomExternal, ExternalOutcome: "succeeded",
	}); err != nil {
		t.Fatalf("EnrollAuthenticator custom_external: %v", err)
	}
	if _, _, err := estSvc.CompleteEstablishment(ctx, creatorID, m.ID); err != nil {
		t.Fatalf("CompleteEstablishment custom: %v", err)
	}
	// Lookup is case-sensitive for custom identifiers
	if _, err := memSvc.LookupByIdentifier(ctx, creatorID, cfg.Membership.ID, "custom:vecs_participant_id", "", "vecs-part-001"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("expected case-sensitive ErrNotFound for lowercase custom value, got %v", err)
	}
	if res, err := memSvc.LookupByIdentifier(ctx, creatorID, cfg.Membership.ID, "custom:vecs_participant_id", "", "VECS-Part-001"); err != nil || res.Member.ID != m.ID {
		t.Fatalf("expected exact-case custom lookup match, got %+v err=%v", res, err)
	}
}
