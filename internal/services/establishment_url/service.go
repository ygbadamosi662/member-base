package establishment_url

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"member-base/internal/models"
	"member-base/internal/services/audit"
	"member-base/internal/services/establishment"
	"member-base/internal/storage/repositories"
	urlrepo "member-base/internal/storage/repositories/establishment_url"
	memberrepo "member-base/internal/storage/repositories/member"
	idrepo "member-base/internal/storage/repositories/member_identifier"
	membershiprepo "member-base/internal/storage/repositories/membership"
	reestrepo "member-base/internal/storage/repositories/reestablishment_token"
)

// Service manages membership-specific establishment URLs and public self-service establishment.
type Service struct {
	urls        urlrepo.EstablishmentURLStore
	memberships membershiprepo.MembershipStore
	members     memberrepo.MemberStore
	identifiers idrepo.MemberIdentifierStore
	reestTokens reestrepo.ReestablishmentTokenStore
	estSvc      *establishment.Service
	txMgr       repositories.TxManager
	audit       *audit.Service
}

// NewService creates a new establishment_url Service.
func NewService(
	urls urlrepo.EstablishmentURLStore,
	memberships membershiprepo.MembershipStore,
	members memberrepo.MemberStore,
	identifiers idrepo.MemberIdentifierStore,
	reestTokens reestrepo.ReestablishmentTokenStore,
	estSvc *establishment.Service,
	txMgr repositories.TxManager,
	auditSvc *audit.Service,
) *Service {
	return &Service{
		urls:        urls,
		memberships: memberships,
		members:     members,
		identifiers: identifiers,
		reestTokens: reestTokens,
		estSvc:      estSvc,
		txMgr:       txMgr,
		audit:       auditSvc,
	}
}

// --- Creator URL Lifecycle Operations ---

// GetOrCreateURL idempotently returns the current establishment URL record or generates a new one on demand.
func (s *Service) GetOrCreateURL(ctx context.Context, creatorID, membershipID, baseURL string) (models.EstablishmentURLResponse, error) {
	ms, err := s.loadOwnedMembership(ctx, creatorID, membershipID)
	if err != nil {
		return models.EstablishmentURLResponse{}, err
	}

	existing, err := s.urls.FindCurrentByMembership(ctx, ms.ID)
	if err == nil {
		return models.EstablishmentURLResponse{
			URLRecord:     *existing,
			AlreadyIssued: true,
		}, nil
	}
	if !errors.Is(err, models.ErrNotFound) {
		return models.EstablishmentURLResponse{}, err
	}

	plaintext, hashHex, err := establishment.GenerateOpaqueToken("mbe_")
	if err != nil {
		return models.EstablishmentURLResponse{}, err
	}

	var saved *models.MembershipEstablishmentURL
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		rec, err := s.urls.Save(txCtx, urlrepo.SaveEstablishmentURLDTO{
			ID:           uuid.NewString(),
			MembershipID: ms.ID,
			CreatorID:    creatorID,
			TokenHash:    hashHex,
			Status:       models.EstablishmentURLActive,
		})
		if err != nil {
			return err
		}
		saved = rec
		return s.audit.Record(txCtx, &creatorID, &ms.ID, "membership_establishment_url", &rec.ID, models.AuditOpEstablishmentURLGenerated, models.ActorTypeCreator, creatorID, nil)
	})
	if err != nil {
		return models.EstablishmentURLResponse{}, err
	}

	return models.EstablishmentURLResponse{
		URLRecord:        *saved,
		EstablishmentURL: formatEstablishmentURL(baseURL, plaintext),
	}, nil
}

// RegenerateURL supersedes any current URL and issues a new active URL without affecting existing members.
func (s *Service) RegenerateURL(ctx context.Context, creatorID, membershipID, baseURL string) (models.EstablishmentURLResponse, error) {
	ms, err := s.loadOwnedMembership(ctx, creatorID, membershipID)
	if err != nil {
		return models.EstablishmentURLResponse{}, err
	}

	plaintext, hashHex, err := establishment.GenerateOpaqueToken("mbe_")
	if err != nil {
		return models.EstablishmentURLResponse{}, err
	}

	var saved *models.MembershipEstablishmentURL
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		rec, err := s.urls.SupersedeAndCreate(txCtx, urlrepo.SaveEstablishmentURLDTO{
			ID:           uuid.NewString(),
			MembershipID: ms.ID,
			CreatorID:    creatorID,
			TokenHash:    hashHex,
			Status:       models.EstablishmentURLActive,
		})
		if err != nil {
			return err
		}
		saved = rec
		return s.audit.Record(txCtx, &creatorID, &ms.ID, "membership_establishment_url", &rec.ID, models.AuditOpEstablishmentURLRegenerated, models.ActorTypeCreator, creatorID, nil)
	})
	if err != nil {
		return models.EstablishmentURLResponse{}, err
	}

	return models.EstablishmentURLResponse{
		URLRecord:        *saved,
		EstablishmentURL: formatEstablishmentURL(baseURL, plaintext),
	}, nil
}

// DisableURL temporarily disables the current establishment URL.
func (s *Service) DisableURL(ctx context.Context, creatorID, membershipID string) (models.MembershipEstablishmentURL, error) {
	ms, err := s.loadOwnedMembership(ctx, creatorID, membershipID)
	if err != nil {
		return models.MembershipEstablishmentURL{}, err
	}
	cur, err := s.urls.FindCurrentByMembership(ctx, ms.ID)
	if err != nil {
		return models.MembershipEstablishmentURL{}, err
	}
	if cur.Status == models.EstablishmentURLDisabled {
		return *cur, nil
	}

	var updated *models.MembershipEstablishmentURL
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		u, err := s.urls.UpdateStatus(txCtx, cur.ID, models.EstablishmentURLDisabled)
		if err != nil {
			return err
		}
		updated = u
		return s.audit.Record(txCtx, &creatorID, &ms.ID, "membership_establishment_url", &u.ID, models.AuditOpEstablishmentURLDisabled, models.ActorTypeCreator, creatorID, nil)
	})
	if err != nil {
		return models.MembershipEstablishmentURL{}, err
	}
	return *updated, nil
}

// EnableURL re-enables a disabled current establishment URL without generating a new token.
func (s *Service) EnableURL(ctx context.Context, creatorID, membershipID string) (models.MembershipEstablishmentURL, error) {
	ms, err := s.loadOwnedMembership(ctx, creatorID, membershipID)
	if err != nil {
		return models.MembershipEstablishmentURL{}, err
	}
	cur, err := s.urls.FindCurrentByMembership(ctx, ms.ID)
	if err != nil {
		return models.MembershipEstablishmentURL{}, err
	}
	if cur.Status == models.EstablishmentURLActive {
		return *cur, nil
	}
	if cur.Status != models.EstablishmentURLDisabled {
		return models.MembershipEstablishmentURL{}, fmt.Errorf("%w: only disabled URLs can be re-enabled", models.ErrValidation)
	}

	var updated *models.MembershipEstablishmentURL
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		u, err := s.urls.UpdateStatus(txCtx, cur.ID, models.EstablishmentURLActive)
		if err != nil {
			return err
		}
		updated = u
		return s.audit.Record(txCtx, &creatorID, &ms.ID, "membership_establishment_url", &u.ID, models.AuditOpEstablishmentURLEnabled, models.ActorTypeCreator, creatorID, nil)
	})
	if err != nil {
		return models.MembershipEstablishmentURL{}, err
	}
	return *updated, nil
}

// RevokeURL permanently invalidates the current establishment URL.
func (s *Service) RevokeURL(ctx context.Context, creatorID, membershipID string) (models.MembershipEstablishmentURL, error) {
	ms, err := s.loadOwnedMembership(ctx, creatorID, membershipID)
	if err != nil {
		return models.MembershipEstablishmentURL{}, err
	}
	cur, err := s.urls.FindCurrentByMembership(ctx, ms.ID)
	if err != nil {
		return models.MembershipEstablishmentURL{}, err
	}

	var updated *models.MembershipEstablishmentURL
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		u, err := s.urls.UpdateStatus(txCtx, cur.ID, models.EstablishmentURLRevoked)
		if err != nil {
			return err
		}
		updated = u
		return s.audit.Record(txCtx, &creatorID, &ms.ID, "membership_establishment_url", &u.ID, models.AuditOpEstablishmentURLRevoked, models.ActorTypeCreator, creatorID, nil)
	})
	if err != nil {
		return models.MembershipEstablishmentURL{}, err
	}
	return *updated, nil
}

// --- Public Self-Service Establishment Entry Points (no creator auth) ---

// ResolvePublicURL validates an establishment URL token and returns current membership context.
func (s *Service) ResolvePublicURL(ctx context.Context, rawToken string) (models.PublicEstablishmentContext, error) {
	rec, ms, err := s.validatePublicToken(ctx, rawToken)
	if err != nil {
		return models.PublicEstablishmentContext{}, err
	}
	estCfg, err := s.memberships.GetEstablishmentConfig(ctx, ms.ID)
	if err != nil {
		return models.PublicEstablishmentContext{}, err
	}
	authCfg, err := s.memberships.GetAuthenticationConfig(ctx, ms.ID)
	if err != nil {
		return models.PublicEstablishmentContext{}, err
	}

	_ = s.audit.Record(ctx, &ms.CreatorID, &ms.ID, "membership_establishment_url", &rec.ID, models.AuditOpPublicEstablishmentAccessed, models.ActorTypeSystem, "public_url", nil)

	return models.PublicEstablishmentContext{
		MembershipID:       ms.ID,
		MembershipName:     ms.Name,
		Description:        ms.Description,
		ActiveTermsVersion: ms.ActiveTermsVersion,
		Establishment:      estCfg,
		Authentication:     authCfg,
	}, nil
}

// StartOrContinueByURL begins a new establishment or continues an existing pending establishment.
func (s *Service) StartOrContinueByURL(ctx context.Context, rawToken string, initialIDs []establishment.InitialIdentifierInput) (models.PublicEstablishmentStartResult, error) {
	rec, ms, err := s.validatePublicToken(ctx, rawToken)
	if err != nil {
		return models.PublicEstablishmentStartResult{}, err
	}

	estCfg, err := s.memberships.GetEstablishmentConfig(ctx, ms.ID)
	if err != nil {
		return models.PublicEstablishmentStartResult{}, err
	}
	reqByKey := make(map[string]models.IdentifierRequirement, len(estCfg.Identifiers))
	for _, r := range estCfg.Identifiers {
		reqByKey[r.IdentifierKey] = r
	}

	for _, item := range initialIDs {
		req, ok := reqByKey[strings.TrimSpace(item.IdentifierKey)]
		if !ok {
			return models.PublicEstablishmentStartResult{}, fmt.Errorf("%w: identifier %q is not configured for this membership", models.ErrValidation, item.IdentifierKey)
		}
		_, norm, _, err := establishment.NormalizeForRequirement(req, item.CountryCode, item.Value)
		if err != nil {
			return models.PublicEstablishmentStartResult{}, err
		}
		existingID, err := s.identifiers.FindByMembershipAndValue(ctx, ms.ID, req.IdentifierKey, norm)
		if err == nil {
			m, mErr := s.members.FindByID(ctx, existingID.MemberID)
			if mErr == nil {
				prog, pErr := s.estSvc.EvaluateCompliance(ctx, m)
				if pErr != nil {
					return models.PublicEstablishmentStartResult{}, pErr
				}
				if m.EstablishmentState == models.EstablishmentStateEstablished {
					var reestURL string
					if prog.NeedsReestablishment && m.Status == models.MemberStatusActive {
						reestURL, _ = s.estSvc.GetOrCreateReestablishmentURL(ctx, ms.CreatorID, m.ID, "")
					}
					return models.PublicEstablishmentStartResult{
						Outcome:            "already_established",
						Member:             m,
						Progress:           &prog,
						ReestablishmentURL: reestURL,
					}, nil
				}
				_ = s.audit.Record(ctx, &ms.CreatorID, &ms.ID, "member", &m.ID, models.AuditOpPublicEstablishmentContinued, models.ActorTypeMember, m.ID, map[string]any{
					"url_id": rec.ID,
				})
				return models.PublicEstablishmentStartResult{
					Outcome:  "continued_pending",
					Member:   m,
					Progress: &prog,
				}, nil
			}
		} else if !errors.Is(err, models.ErrNotFound) {
			return models.PublicEstablishmentStartResult{}, err
		}
	}

	m, prog, err := s.estSvc.InitiateEstablishment(ctx, ms.CreatorID, ms.ID, initialIDs)
	if err != nil {
		return models.PublicEstablishmentStartResult{}, err
	}
	return models.PublicEstablishmentStartResult{
		Outcome:  "new_pending",
		Member:   m,
		Progress: &prog,
	}, nil
}

// GetProgressByURL retrieves establishment progress for a member scoped to the URL's membership.
func (s *Service) GetProgressByURL(ctx context.Context, rawToken, memberID string) (models.EstablishmentProgress, error) {
	_, ms, m, err := s.validatePublicURLAndMember(ctx, rawToken, memberID)
	if err != nil {
		return models.EstablishmentProgress{}, err
	}
	_ = ms
	return s.estSvc.EvaluateCompliance(ctx, m)
}

// SubmitIdentifierByURL submits/updates a pending identifier for a member scoped to the URL's membership.
func (s *Service) SubmitIdentifierByURL(ctx context.Context, rawToken, memberID, identifierKey, countryCode, value string) (models.EstablishmentProgress, error) {
	_, ms, _, err := s.validatePublicURLAndMember(ctx, rawToken, memberID)
	if err != nil {
		return models.EstablishmentProgress{}, err
	}
	return s.estSvc.SubmitPendingIdentifier(ctx, ms.CreatorID, memberID, identifierKey, countryCode, value, models.ActorTypeMember)
}

// IssueValidatorChallengeByURL issues a validator challenge (e.g. email_ownership OTP) scoped to the URL's membership.
func (s *Service) IssueValidatorChallengeByURL(ctx context.Context, rawToken, memberID, identifierKey string, vType models.ValidatorType) (models.IdentifierValidationTask, error) {
	_, ms, _, err := s.validatePublicURLAndMember(ctx, rawToken, memberID)
	if err != nil {
		return models.IdentifierValidationTask{}, err
	}
	return s.estSvc.IssueValidatorChallenge(ctx, ms.CreatorID, memberID, identifierKey, vType, models.ActorTypeMember)
}

// ExecuteValidatorByURL executes a validator for a member scoped to the URL's membership.
func (s *Service) ExecuteValidatorByURL(ctx context.Context, rawToken, memberID, identifierKey string, vType models.ValidatorType, in establishment.ValidatorInput) (models.IdentifierValidationTask, error) {
	_, ms, _, err := s.validatePublicURLAndMember(ctx, rawToken, memberID)
	if err != nil {
		return models.IdentifierValidationTask{}, err
	}
	return s.estSvc.ExecuteValidator(ctx, ms.CreatorID, memberID, identifierKey, vType, in, models.ActorTypeMember)
}

// EnrollAuthenticatorByURL enrolls an authenticator for a member scoped to the URL's membership.
func (s *Service) EnrollAuthenticatorByURL(ctx context.Context, rawToken, memberID string, in establishment.EnrollAuthenticatorInput) (establishment.EnrollAuthenticatorResult, error) {
	_, ms, _, err := s.validatePublicURLAndMember(ctx, rawToken, memberID)
	if err != nil {
		return establishment.EnrollAuthenticatorResult{}, err
	}
	return s.estSvc.EnrollAuthenticator(ctx, ms.CreatorID, memberID, in)
}

// AcceptTermsByURL accepts active terms for a member scoped to the URL's membership.
func (s *Service) AcceptTermsByURL(ctx context.Context, rawToken, memberID, version string) (models.MemberTermsAcceptance, error) {
	_, ms, _, err := s.validatePublicURLAndMember(ctx, rawToken, memberID)
	if err != nil {
		return models.MemberTermsAcceptance{}, err
	}
	return s.estSvc.AcceptTerms(ctx, ms.CreatorID, memberID, version)
}

// CompleteByURL completes establishment for a member scoped to the URL's membership.
func (s *Service) CompleteByURL(ctx context.Context, rawToken, memberID string) (*models.Member, models.EstablishmentProgress, error) {
	_, ms, _, err := s.validatePublicURLAndMember(ctx, rawToken, memberID)
	if err != nil {
		return nil, models.EstablishmentProgress{}, err
	}
	return s.estSvc.CompleteEstablishment(ctx, ms.CreatorID, memberID)
}

// ResolveReestablishmentToken resolves a public re-establishment token to the member's current outstanding progress.
func (s *Service) ResolveReestablishmentToken(ctx context.Context, rawToken string) (models.EstablishmentProgress, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return models.EstablishmentProgress{}, fmt.Errorf("invalid re-establishment token: %w", models.ErrUnauthorized)
	}
	sum := sha256.Sum256([]byte(rawToken))
	tok, err := s.reestTokens.FindByTokenHash(ctx, hex.EncodeToString(sum[:]))
	if err != nil {
		return models.EstablishmentProgress{}, fmt.Errorf("invalid re-establishment token: %w", models.ErrUnauthorized)
	}
	if tok.Status != models.ReestablishmentTokenActive {
		return models.EstablishmentProgress{}, fmt.Errorf("re-establishment token has been revoked: %w", models.ErrUnauthorized)
	}
	m, err := s.members.FindByID(ctx, tok.MemberID)
	if err != nil {
		return models.EstablishmentProgress{}, err
	}
	if m.Status != models.MemberStatusActive {
		return models.EstablishmentProgress{}, fmt.Errorf("%w: %s member cannot re-establish", models.ErrForbidden, m.Status)
	}
	return s.estSvc.EvaluateCompliance(ctx, m)
}

func (s *Service) loadOwnedMembership(ctx context.Context, creatorID, membershipID string) (*models.Membership, error) {
	ms, err := s.memberships.FindByIDIncludeDeleted(ctx, membershipID, false)
	if err != nil {
		return nil, err
	}
	if ms.CreatorID != creatorID {
		return nil, fmt.Errorf("membership not found: %w", models.ErrNotFound)
	}
	return ms, nil
}

func (s *Service) validatePublicToken(ctx context.Context, rawToken string) (*models.MembershipEstablishmentURL, *models.Membership, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, nil, fmt.Errorf("missing establishment URL token: %w", models.ErrUnauthorized)
	}
	sum := sha256.Sum256([]byte(rawToken))
	rec, err := s.urls.FindByTokenHash(ctx, hex.EncodeToString(sum[:]))
	if err != nil {
		_ = s.audit.Record(ctx, nil, nil, "membership_establishment_url", nil, models.AuditOpPublicEstablishmentRejected, models.ActorTypeSystem, "public_url", map[string]any{
			"reason": "unknown_token",
		})
		return nil, nil, fmt.Errorf("invalid establishment URL: %w", models.ErrNotFound)
	}
	if rec.Status != models.EstablishmentURLActive {
		_ = s.audit.Record(ctx, &rec.CreatorID, &rec.MembershipID, "membership_establishment_url", &rec.ID, models.AuditOpPublicEstablishmentRejected, models.ActorTypeSystem, "public_url", map[string]any{
			"reason": string(rec.Status),
		})
		return nil, nil, fmt.Errorf("establishment URL is %s: %w", rec.Status, models.ErrForbidden)
	}
	ms, err := s.memberships.FindByIDIncludeDeleted(ctx, rec.MembershipID, false)
	if err != nil {
		return nil, nil, fmt.Errorf("membership unavailable: %w", models.ErrNotFound)
	}
	return rec, ms, nil
}

func (s *Service) validatePublicURLAndMember(ctx context.Context, rawToken, memberID string) (*models.MembershipEstablishmentURL, *models.Membership, *models.Member, error) {
	rec, ms, err := s.validatePublicToken(ctx, rawToken)
	if err != nil {
		return nil, nil, nil, err
	}
	m, err := s.members.FindByID(ctx, memberID)
	if err != nil || m.MembershipID != ms.ID {
		return nil, nil, nil, fmt.Errorf("member not found in this membership: %w", models.ErrNotFound)
	}
	return rec, ms, m, nil
}

func formatEstablishmentURL(baseURL, token string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://memberbase.local/establish"
	}
	return fmt.Sprintf("%s?token=%s", baseURL, token)
}
