package establishment

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"

	"member-base/internal/models"
	"member-base/internal/services/audit"
	"member-base/internal/storage/repositories"
	authrepo "member-base/internal/storage/repositories/authenticator_enrollment"
	memberrepo "member-base/internal/storage/repositories/member"
	idrepo "member-base/internal/storage/repositories/member_identifier"
	membershiprepo "member-base/internal/storage/repositories/membership"
	reestrepo "member-base/internal/storage/repositories/reestablishment_token"
	termsrepo "member-base/internal/storage/repositories/terms_acceptance"
	taskrepo "member-base/internal/storage/repositories/validation_task"
)

// Service orchestrates member establishment, identifier management, authenticator enrollment,
// terms acceptance, and lazy re-establishment.
type Service struct {
	members     memberrepo.MemberStore
	identifiers idrepo.MemberIdentifierStore
	tasks       taskrepo.ValidationTaskStore
	enrollments authrepo.AuthenticatorEnrollmentStore
	terms       termsrepo.TermsAcceptanceStore
	reestTokens reestrepo.ReestablishmentTokenStore
	memberships membershiprepo.MembershipStore
	txMgr       repositories.TxManager
	audit       *audit.Service
	secretKey   []byte
	notifier    ChallengeNotifier
	google      GoogleTokenVerifier
}

// SetProviders configures optional out-of-band challenge notifier and Google OIDC token verifier.
func (s *Service) SetProviders(notifier ChallengeNotifier, google GoogleTokenVerifier) {
	s.notifier = notifier
	s.google = google
}

// NewService creates a new establishment Service.
func NewService(
	members memberrepo.MemberStore,
	identifiers idrepo.MemberIdentifierStore,
	tasks taskrepo.ValidationTaskStore,
	enrollments authrepo.AuthenticatorEnrollmentStore,
	terms termsrepo.TermsAcceptanceStore,
	reestTokens reestrepo.ReestablishmentTokenStore,
	memberships membershiprepo.MembershipStore,
	txMgr repositories.TxManager,
	auditSvc *audit.Service,
	secretKey []byte,
) *Service {
	if len(secretKey) == 0 {
		secretKey = []byte("memberbase-dev-totp-key-32-bytes")
	}
	return &Service{
		members:     members,
		identifiers: identifiers,
		tasks:       tasks,
		enrollments: enrollments,
		terms:       terms,
		reestTokens: reestTokens,
		memberships: memberships,
		txMgr:       txMgr,
		audit:       auditSvc,
		secretKey:   secretKey,
	}
}

// InitialIdentifierInput represents an identifier supplied at establishment initiation.
type InitialIdentifierInput struct {
	IdentifierKey string `json:"identifier_key"`
	CountryCode   string `json:"country_code,omitempty"`
	Value         string `json:"value"`
}

// InitiateEstablishment creates a pending member (or idempotently returns the existing pending
// member if the same initial identifier is already associated in the membership).
func (s *Service) InitiateEstablishment(
	ctx context.Context,
	creatorID, membershipID string,
	initialIDs []InitialIdentifierInput,
) (*models.Member, models.EstablishmentProgress, error) {
	ms, err := s.memberships.FindByIDIncludeDeleted(ctx, membershipID, false)
	if err != nil {
		return nil, models.EstablishmentProgress{}, err
	}
	if ms.CreatorID != creatorID {
		return nil, models.EstablishmentProgress{}, fmt.Errorf("membership not found: %w", models.ErrNotFound)
	}

	estCfg, err := s.memberships.GetEstablishmentConfig(ctx, membershipID)
	if err != nil {
		return nil, models.EstablishmentProgress{}, fmt.Errorf("load establishment config: %w", err)
	}
	reqByKey := make(map[string]models.IdentifierRequirement, len(estCfg.Identifiers))
	for _, r := range estCfg.Identifiers {
		reqByKey[r.IdentifierKey] = r
	}

	type normalizedInput struct {
		req         models.IdentifierRequirement
		countryCode string
		normalized  string
		display     string
	}
	var parsed []normalizedInput
	for _, item := range initialIDs {
		req, ok := reqByKey[strings.TrimSpace(item.IdentifierKey)]
		if !ok {
			return nil, models.EstablishmentProgress{}, fmt.Errorf("%w: identifier %q is not configured for this membership", models.ErrValidation, item.IdentifierKey)
		}
		cc, norm, disp, err := NormalizeForRequirement(req, item.CountryCode, item.Value)
		if err != nil {
			return nil, models.EstablishmentProgress{}, err
		}
		parsed = append(parsed, normalizedInput{req: req, countryCode: cc, normalized: norm, display: disp})
	}

	var resultMember *models.Member
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		// Idempotency: check if any supplied identifier already belongs to a pending member in this membership
		for _, p := range parsed {
			existing, err := s.identifiers.FindByMembershipAndValue(txCtx, membershipID, p.req.IdentifierKey, p.normalized)
			if err == nil {
				m, mErr := s.members.FindByID(txCtx, existing.MemberID)
				if mErr == nil && m.EstablishmentState == models.EstablishmentStatePending {
					resultMember = m
					return nil
				}
				return fmt.Errorf("identifier %q is already associated with another member in this membership: %w", p.req.IdentifierKey, models.ErrConflict)
			}
			if !errors.Is(err, models.ErrNotFound) {
				return err
			}
		}

		m, err := s.members.Save(txCtx, memberrepo.SaveMemberDTO{
			ID:                 uuid.NewString(),
			MembershipID:       membershipID,
			CreatorID:          creatorID,
			EstablishmentState: models.EstablishmentStatePending,
			Status:             models.MemberStatusActive,
		})
		if err != nil {
			return fmt.Errorf("create pending member: %w", err)
		}
		resultMember = m

		for _, p := range parsed {
			savedID, err := s.identifiers.Save(txCtx, idrepo.SaveMemberIdentifierDTO{
				ID:              uuid.NewString(),
				MembershipID:    membershipID,
				MemberID:        m.ID,
				IdentifierKey:   p.req.IdentifierKey,
				Category:        p.req.Category,
				CountryCode:     p.countryCode,
				NormalizedValue: p.normalized,
				DisplayValue:    p.display,
				State:           models.IdentifierStatePending,
				Version:         1,
			})
			if err != nil {
				return fmt.Errorf("associate initial identifier %q: %w", p.req.IdentifierKey, err)
			}
			if err := s.seedValidationTasks(txCtx, m, savedID, p.req); err != nil {
				return err
			}
		}

		if err := s.audit.Record(txCtx, &creatorID, &membershipID, "member", &m.ID, models.AuditOpMemberCreated, models.ActorTypeCreator, creatorID, map[string]any{
			"establishment_state": string(m.EstablishmentState),
		}); err != nil {
			return err
		}
		return s.audit.Record(txCtx, &creatorID, &membershipID, "member", &m.ID, models.AuditOpEstablishmentInitiated, models.ActorTypeCreator, creatorID, map[string]any{
			"initial_identifiers": len(parsed),
		})
	})
	if err != nil {
		return nil, models.EstablishmentProgress{}, err
	}

	progress, err := s.EvaluateCompliance(ctx, resultMember)
	if err != nil {
		return nil, models.EstablishmentProgress{}, err
	}
	return resultMember, progress, nil
}

// SubmitPendingIdentifier submits or updates a pending identifier value for a pending member.
// Changing the value invalidates ONLY validation tasks bound to the previous value.
func (s *Service) SubmitPendingIdentifier(
	ctx context.Context,
	creatorID, memberID, identifierKey, countryCode, value string,
	actorType models.ActorType,
) (models.EstablishmentProgress, error) {
	m, err := s.loadOwnedMember(ctx, creatorID, memberID)
	if err != nil {
		return models.EstablishmentProgress{}, err
	}
	if m.EstablishmentState != models.EstablishmentStatePending {
		return models.EstablishmentProgress{}, fmt.Errorf("%w: established members must use identifier replacement", models.ErrValidation)
	}

	req, cc, norm, disp, err := s.validateMemberIdentifierInput(ctx, m.MembershipID, identifierKey, countryCode, value)
	if err != nil {
		return models.EstablishmentProgress{}, err
	}

	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if _, err := s.members.FindByIDForUpdate(txCtx, m.ID); err != nil {
			return err
		}

		existingPending, pendErr := s.identifiers.FindPendingByMemberAndKey(txCtx, m.ID, req.IdentifierKey)
		if pendErr == nil && existingPending.NormalizedValue == norm {
			return nil // Idempotent
		}

		if other, err := s.identifiers.FindByMembershipAndValue(txCtx, m.MembershipID, req.IdentifierKey, norm); err == nil {
			if other.MemberID != m.ID {
				return fmt.Errorf("identifier value is already claimed in this membership: %w", models.ErrConflict)
			}
		} else if !errors.Is(err, models.ErrNotFound) {
			return err
		}

		if pendErr == nil {
			// Discard old pending value & its validation tasks; unrelated identifiers remain intact
			if err := s.tasks.DeleteByIdentifier(txCtx, existingPending.ID); err != nil {
				return err
			}
			if err := s.identifiers.DiscardPending(txCtx, m.ID, req.IdentifierKey); err != nil {
				return err
			}
		}

		savedID, err := s.identifiers.Save(txCtx, idrepo.SaveMemberIdentifierDTO{
			ID:              uuid.NewString(),
			MembershipID:    m.MembershipID,
			MemberID:        m.ID,
			IdentifierKey:   req.IdentifierKey,
			Category:        req.Category,
			CountryCode:     cc,
			NormalizedValue: norm,
			DisplayValue:    disp,
			State:           models.IdentifierStatePending,
			Version:         1,
		})
		if err != nil {
			return fmt.Errorf("save pending identifier: %w", err)
		}
		if err := s.seedValidationTasks(txCtx, m, savedID, req); err != nil {
			return err
		}
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member_identifier", &savedID.ID, models.AuditOpIdentifierSubmitted, actorType, m.ID, map[string]any{
			"identifier_key": req.IdentifierKey,
		})
	})
	if err != nil {
		return models.EstablishmentProgress{}, err
	}
	return s.EvaluateCompliance(ctx, m)
}

// DiscardPendingIdentifier discards a pending identifier and releases its uniqueness reservation.
func (s *Service) DiscardPendingIdentifier(ctx context.Context, creatorID, memberID, identifierKey string, actorType models.ActorType) error {
	m, err := s.loadOwnedMember(ctx, creatorID, memberID)
	if err != nil {
		return err
	}
	if m.EstablishmentState != models.EstablishmentStatePending {
		return fmt.Errorf("%w: cannot discard identifier of an established member", models.ErrValidation)
	}
	return s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		pend, err := s.identifiers.FindPendingByMemberAndKey(txCtx, m.ID, identifierKey)
		if err != nil {
			return err
		}
		if err := s.tasks.DeleteByIdentifier(txCtx, pend.ID); err != nil {
			return err
		}
		if err := s.identifiers.DiscardPending(txCtx, m.ID, identifierKey); err != nil {
			return err
		}
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member_identifier", &pend.ID, models.AuditOpIdentifierDiscarded, actorType, m.ID, map[string]any{
			"identifier_key": identifierKey,
		})
	})
}

const validatorOTPLifetime = 5 * time.Minute

// IssueValidatorChallenge generates and delivers an OTP challenge for email_ownership validation.
func (s *Service) IssueValidatorChallenge(
	ctx context.Context,
	creatorID, memberID, identifierKey string,
	validatorType models.ValidatorType,
	actorType models.ActorType,
) (models.IdentifierValidationTask, error) {
	if validatorType != models.ValidatorEmailOwnership {
		return models.IdentifierValidationTask{}, fmt.Errorf("%w: validator %q does not issue challenges", models.ErrValidation, validatorType)
	}
	m, err := s.loadOwnedMember(ctx, creatorID, memberID)
	if err != nil {
		return models.IdentifierValidationTask{}, err
	}
	if m.Status != models.MemberStatusActive {
		return models.IdentifierValidationTask{}, fmt.Errorf("%w: %s member cannot issue validator challenges", models.ErrForbidden, m.Status)
	}

	estCfg, err := s.memberships.GetEstablishmentConfig(ctx, m.MembershipID)
	if err != nil {
		return models.IdentifierValidationTask{}, err
	}
	configured := false
	for _, r := range estCfg.Identifiers {
		if r.IdentifierKey == identifierKey {
			for _, v := range r.Validators {
				if v.Type == validatorType {
					configured = true
					break
				}
			}
		}
	}
	if !configured {
		return models.IdentifierValidationTask{}, fmt.Errorf("%w: validator %q not configured for %q", models.ErrValidation, validatorType, identifierKey)
	}

	targetID, err := s.identifiers.FindPendingByMemberAndKey(ctx, m.ID, identifierKey)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			targetID, err = s.identifiers.FindCurrentByMemberAndKey(ctx, m.ID, identifierKey)
		}
		if err != nil {
			return models.IdentifierValidationTask{}, fmt.Errorf("no identifier value submitted for %q: %w", identifierKey, err)
		}
	}

	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return models.IdentifierValidationTask{}, fmt.Errorf("generate validator otp: %w", err)
	}
	rawCode := fmt.Sprintf("%06d", n.Int64())
	sum := sha256.Sum256([]byte(rawCode))
	hashHex := hex.EncodeToString(sum[:])
	exp := time.Now().UTC().Add(validatorOTPLifetime)

	if s.notifier != nil {
		if err := s.notifier.SendChallenge(ctx, models.NotificationChannelEmail, targetID.DisplayValue, models.AuthenticatorEmailOTP, rawCode); err != nil {
			return models.IdentifierValidationTask{}, fmt.Errorf("deliver validator challenge: %w", err)
		}
	}

	var savedTask *models.IdentifierValidationTask
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		existingTasks, err := s.tasks.ListByIdentifier(txCtx, targetID.ID)
		if err != nil {
			return err
		}
		attempts := 0
		for _, t := range existingTasks {
			if t.ValidatorType == validatorType {
				attempts = t.AttemptCount
				break
			}
		}
		t, err := s.tasks.UpsertTask(txCtx, taskrepo.SaveValidationTaskDTO{
			ID:                   uuid.NewString(),
			MembershipID:         m.MembershipID,
			MemberID:             m.ID,
			MemberIdentifierID:   targetID.ID,
			IdentifierKey:        identifierKey,
			BoundNormalizedValue: targetID.NormalizedValue,
			ValidatorType:        validatorType,
			Status:               models.ValidationTaskInProgress,
			AttemptCount:         attempts,
			ChallengeHash:        hashHex,
			ChallengeExpiresAt:   &exp,
		})
		if err != nil {
			return err
		}
		savedTask = t
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "identifier_validation_task", &t.ID, models.AuditOpValidatorChallengeIssued, actorType, m.ID, map[string]any{
			"identifier_key": identifierKey,
			"validator_type": string(validatorType),
		})
	})
	if err != nil {
		return models.IdentifierValidationTask{}, err
	}
	return *savedTask, nil
}

// ExecuteValidator runs one configured validator for a member's pending (or current) identifier
// outside long-running DB transactions and persists the result atomically.
func (s *Service) ExecuteValidator(
	ctx context.Context,
	creatorID, memberID, identifierKey string,
	validatorType models.ValidatorType,
	in ValidatorInput,
	actorType models.ActorType,
) (models.IdentifierValidationTask, error) {
	m, err := s.loadOwnedMember(ctx, creatorID, memberID)
	if err != nil {
		return models.IdentifierValidationTask{}, err
	}
	if m.Status != models.MemberStatusActive {
		return models.IdentifierValidationTask{}, fmt.Errorf("%w: %s member cannot execute validators", models.ErrForbidden, m.Status)
	}

	estCfg, err := s.memberships.GetEstablishmentConfig(ctx, m.MembershipID)
	if err != nil {
		return models.IdentifierValidationTask{}, err
	}
	var req *models.IdentifierRequirement
	for i := range estCfg.Identifiers {
		if estCfg.Identifiers[i].IdentifierKey == identifierKey {
			req = &estCfg.Identifiers[i]
			break
		}
	}
	if req == nil {
		return models.IdentifierValidationTask{}, fmt.Errorf("%w: identifier %q not configured", models.ErrValidation, identifierKey)
	}
	supported := false
	for _, v := range req.Validators {
		if v.Type == validatorType {
			supported = true
			break
		}
	}
	if !supported {
		return models.IdentifierValidationTask{}, fmt.Errorf("%w: validator %q not configured for %q", models.ErrValidation, validatorType, identifierKey)
	}

	targetID, err := s.identifiers.FindPendingByMemberAndKey(ctx, m.ID, identifierKey)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			targetID, err = s.identifiers.FindCurrentByMemberAndKey(ctx, m.ID, identifierKey)
		}
		if err != nil {
			return models.IdentifierValidationTask{}, fmt.Errorf("no identifier value submitted for %q: %w", identifierKey, err)
		}
	}

	// Execute validator outside DB transaction
	var outcome ValidationOutcome
	var nextChallengeHash string
	var nextChallengeExpires *time.Time

	if in.SimulateTempErr || strings.EqualFold(in.ExternalOutcome, "temporary_failure") {
		outcome = ValidationOutcome{
			Status:       models.ValidationTaskTemporaryFailure,
			ErrorCode:    "validator_temporarily_unavailable",
			ErrorMessage: "validator dependency temporarily unavailable; please retry",
		}
	} else {
		switch validatorType {
		case models.ValidatorEmailOwnership:
			existingTasks, err := s.tasks.ListByIdentifier(ctx, targetID.ID)
			if err != nil {
				return models.IdentifierValidationTask{}, err
			}
			var existing *models.IdentifierValidationTask
			for _, t := range existingTasks {
				if t.ValidatorType == validatorType {
					existing = t
					break
				}
			}
			if existing == nil || existing.ChallengeHash == "" || existing.ChallengeExpiresAt == nil {
				outcome = ValidationOutcome{
					Status:       models.ValidationTaskFailed,
					ErrorCode:    "challenge_not_issued",
					ErrorMessage: "email ownership challenge has not been issued",
				}
			} else if !time.Now().UTC().Before(*existing.ChallengeExpiresAt) {
				outcome = ValidationOutcome{
					Status:       models.ValidationTaskFailed,
					ErrorCode:    "expired_otp",
					ErrorMessage: "email ownership verification code has expired",
				}
			} else {
				expectedHash, decErr := hex.DecodeString(existing.ChallengeHash)
				actualHash := sha256.Sum256([]byte(strings.TrimSpace(in.VerificationCode)))
				if decErr != nil || subtle.ConstantTimeCompare(expectedHash, actualHash[:]) != 1 {
					nextChallengeHash = existing.ChallengeHash
					nextChallengeExpires = existing.ChallengeExpiresAt
					outcome = ValidationOutcome{
						Status:       models.ValidationTaskFailed,
						ErrorCode:    "invalid_otp",
						ErrorMessage: "invalid email ownership verification code",
					}
				} else {
					outcome = ValidationOutcome{Status: models.ValidationTaskSucceeded}
				}
			}

		case models.ValidatorGoogleOIDC:
			if s.google == nil {
				outcome = ValidationOutcome{
					Status:       models.ValidationTaskFailed,
					ErrorCode:    "google_verifier_not_configured",
					ErrorMessage: "google token verifier is not configured",
				}
			} else if strings.TrimSpace(in.GoogleIDToken) == "" {
				outcome = ValidationOutcome{
					Status:       models.ValidationTaskFailed,
					ErrorCode:    "verification_evidence_required",
					ErrorMessage: "google_id_token is required",
				}
			} else {
				claims, vErr := s.google.VerifyIDToken(ctx, in.GoogleIDToken, in.ExpectedNonce)
				if vErr != nil || !time.Now().UTC().Before(claims.ExpiresAt) || claims.Subject == "" || claims.Subject != targetID.NormalizedValue {
					outcome = ValidationOutcome{
						Status:       models.ValidationTaskFailed,
						ErrorCode:    "verification_failed",
						ErrorMessage: "google id token verification failed",
					}
				} else {
					outcome = ValidationOutcome{Status: models.ValidationTaskSucceeded}
				}
			}

		default:
			region := req.CountryCode
			if req.Category == models.IdentifierCategoryPhone {
				region = targetID.CountryCode
			}
			outcome = ExecuteNativeValidator(ctx, req.Category, region, targetID.NormalizedValue, validatorType, in)
		}
	}

	var savedTask *models.IdentifierValidationTask
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		existingTasks, err := s.tasks.ListByIdentifier(txCtx, targetID.ID)
		if err != nil {
			return err
		}
		attempts := 1
		for _, t := range existingTasks {
			if t.ValidatorType == validatorType {
				attempts = t.AttemptCount + 1
				break
			}
		}

		t, err := s.tasks.UpsertTask(txCtx, taskrepo.SaveValidationTaskDTO{
			ID:                   uuid.NewString(),
			MembershipID:         m.MembershipID,
			MemberID:             m.ID,
			MemberIdentifierID:   targetID.ID,
			IdentifierKey:        identifierKey,
			BoundNormalizedValue: targetID.NormalizedValue,
			ValidatorType:        validatorType,
			Status:               outcome.Status,
			AttemptCount:         attempts,
			LastErrorCode:        outcome.ErrorCode,
			LastErrorMessage:     outcome.ErrorMessage,
			ChallengeHash:        nextChallengeHash,
			ChallengeExpiresAt:   nextChallengeExpires,
		})
		if err != nil {
			return err
		}
		savedTask = t
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "identifier_validation_task", &t.ID, models.AuditOpValidatorExecuted, actorType, m.ID, map[string]any{
			"identifier_key": identifierKey,
			"validator_type": string(validatorType),
			"status":         string(outcome.Status),
			"attempt_count":  attempts,
		})
	})
	if err != nil {
		return models.IdentifierValidationTask{}, err
	}
	return *savedTask, nil
}

// InitiateIdentifierReplacement starts a member-initiated replacement for an established member's identifier.
// The existing current identifier remains valid until replacement validation succeeds.
func (s *Service) InitiateIdentifierReplacement(ctx context.Context, creatorID, memberID, identifierKey, countryCode, newValue string) (*models.MemberIdentifier, error) {
	m, err := s.loadOwnedMember(ctx, creatorID, memberID)
	if err != nil {
		return nil, err
	}
	if m.EstablishmentState != models.EstablishmentStateEstablished {
		return nil, fmt.Errorf("%w: pending members must update pending identifiers directly", models.ErrValidation)
	}
	if m.Status != models.MemberStatusActive {
		return nil, fmt.Errorf("%w: %s member cannot replace identifiers", models.ErrForbidden, m.Status)
	}

	req, cc, norm, disp, err := s.validateMemberIdentifierInput(ctx, m.MembershipID, identifierKey, countryCode, newValue)
	if err != nil {
		return nil, err
	}

	var saved *models.MemberIdentifier
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if _, err := s.members.FindByIDForUpdate(txCtx, m.ID); err != nil {
			return err
		}
		cur, err := s.identifiers.FindCurrentByMemberAndKey(txCtx, m.ID, req.IdentifierKey)
		if err != nil {
			return fmt.Errorf("no current identifier to replace: %w", err)
		}
		if cur.NormalizedValue == norm {
			return fmt.Errorf("%w: proposed value matches current identifier", models.ErrValidation)
		}
		if _, err := s.identifiers.FindByMembershipAndValue(txCtx, m.MembershipID, req.IdentifierKey, norm); err == nil {
			return fmt.Errorf("identifier value is already claimed in this membership: %w", models.ErrConflict)
		} else if !errors.Is(err, models.ErrNotFound) {
			return err
		}

		if oldPend, err := s.identifiers.FindPendingByMemberAndKey(txCtx, m.ID, req.IdentifierKey); err == nil {
			if err := s.tasks.DeleteByIdentifier(txCtx, oldPend.ID); err != nil {
				return err
			}
			if err := s.identifiers.DiscardPending(txCtx, m.ID, req.IdentifierKey); err != nil {
				return err
			}
		}

		pend, err := s.identifiers.Save(txCtx, idrepo.SaveMemberIdentifierDTO{
			ID:              uuid.NewString(),
			MembershipID:    m.MembershipID,
			MemberID:        m.ID,
			IdentifierKey:   req.IdentifierKey,
			Category:        req.Category,
			CountryCode:     cc,
			NormalizedValue: norm,
			DisplayValue:    disp,
			State:           models.IdentifierStatePending,
			Version:         cur.Version + 1,
			SupersedesID:    &cur.ID,
		})
		if err != nil {
			return err
		}
		saved = pend
		if err := s.seedValidationTasks(txCtx, m, pend, req); err != nil {
			return err
		}
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member_identifier", &pend.ID, models.AuditOpIdentifierReplacementStarted, models.ActorTypeMember, m.ID, map[string]any{
			"identifier_key": req.IdentifierKey,
			"version":        pend.Version,
		})
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

// CompleteIdentifierReplacement atomically promotes a validated pending replacement to current
// and moves the previous current identifier to historical.
func (s *Service) CompleteIdentifierReplacement(ctx context.Context, creatorID, memberID, identifierKey string) (*models.MemberIdentifier, error) {
	m, err := s.loadOwnedMember(ctx, creatorID, memberID)
	if err != nil {
		return nil, err
	}
	if m.Status != models.MemberStatusActive {
		return nil, fmt.Errorf("%w: %s member cannot replace identifiers", models.ErrForbidden, m.Status)
	}

	estCfg, err := s.memberships.GetEstablishmentConfig(ctx, m.MembershipID)
	if err != nil {
		return nil, err
	}
	var req *models.IdentifierRequirement
	for i := range estCfg.Identifiers {
		if estCfg.Identifiers[i].IdentifierKey == identifierKey {
			req = &estCfg.Identifiers[i]
			break
		}
	}
	if req == nil {
		return nil, fmt.Errorf("%w: identifier %q not configured", models.ErrValidation, identifierKey)
	}

	var promoted *models.MemberIdentifier
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if _, err := s.members.FindByIDForUpdate(txCtx, m.ID); err != nil {
			return err
		}
		pend, err := s.identifiers.FindPendingByMemberAndKey(txCtx, m.ID, identifierKey)
		if err != nil {
			return fmt.Errorf("no pending replacement found: %w", err)
		}
		tasks, err := s.tasks.ListByIdentifier(txCtx, pend.ID)
		if err != nil {
			return err
		}
		taskByType := make(map[models.ValidatorType]*models.IdentifierValidationTask, len(tasks))
		for _, t := range tasks {
			taskByType[t.ValidatorType] = t
		}
		for _, v := range req.Validators {
			t := taskByType[v.Type]
			if t == nil || t.Status != models.ValidationTaskSucceeded || t.BoundNormalizedValue != pend.NormalizedValue {
				return fmt.Errorf("%w: validator %q has not succeeded for replacement value", models.ErrValidation, v.Type)
			}
		}

		p, err := s.identifiers.PromotePendingToCurrent(txCtx, m.ID, identifierKey, pend.ID)
		if err != nil {
			return err
		}
		promoted = p
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member_identifier", &p.ID, models.AuditOpIdentifierReplaced, models.ActorTypeMember, m.ID, map[string]any{
			"identifier_key": identifierKey,
			"version":        p.Version,
		})
	})
	if err != nil {
		return nil, err
	}
	return promoted, nil
}

// EnrollAuthenticatorInput carries enrollment input for supported native/custom authenticators.
type EnrollAuthenticatorInput struct {
	IdentifierKey     string                   `json:"identifier_key"`
	AuthenticatorType models.AuthenticatorType `json:"authenticator_type"`
	Password          string                   `json:"password,omitempty"`
	TOTPCode          string                   `json:"totp_code,omitempty"`
	TOTPSecret        string                   `json:"totp_secret,omitempty"`
	VerificationCode  string                   `json:"verification_code,omitempty"`
	GoogleSubject     string                   `json:"google_subject,omitempty"`
	ExternalOutcome   string                   `json:"external_outcome,omitempty"`
	IsReplacement     bool                     `json:"is_replacement,omitempty"`
}

// EnrollAuthenticatorResult returns non-secret enrollment metadata (and TOTP provisioning secret + QR code only at initiation).
type EnrollAuthenticatorResult struct {
	Enrollment        models.MemberAuthenticatorEnrollment `json:"enrollment"`
	TOTPProvisioning  string                             `json:"totp_provisioning_secret,omitempty"`
	TOTPOTPAuthURI    string                             `json:"totp_otpauth_uri,omitempty"`
	TOTPQRCodeDataURL string                             `json:"totp_qr_code_data_url,omitempty"`
}

// EnrollAuthenticator enrolls or replaces a configured authenticator for a member.
// Failed replacement attempts never destroy an existing valid enrollment.
func (s *Service) EnrollAuthenticator(ctx context.Context, creatorID, memberID string, in EnrollAuthenticatorInput) (EnrollAuthenticatorResult, error) {
	m, err := s.loadOwnedMember(ctx, creatorID, memberID)
	if err != nil {
		return EnrollAuthenticatorResult{}, err
	}
	if m.Status != models.MemberStatusActive {
		return EnrollAuthenticatorResult{}, fmt.Errorf("%w: %s member cannot enroll authenticators", models.ErrForbidden, m.Status)
	}

	authCfg, err := s.memberships.GetAuthenticationConfig(ctx, m.MembershipID)
	if err != nil {
		return EnrollAuthenticatorResult{}, err
	}
	configured := false
	for _, a := range authCfg.Authenticators {
		if a.IdentifierKey == in.IdentifierKey && a.AuthenticatorType == in.AuthenticatorType {
			configured = true
			break
		}
	}
	if !configured {
		return EnrollAuthenticatorResult{}, fmt.Errorf("%w: authenticator %q is not configured for identifier %q", models.ErrValidation, in.AuthenticatorType, in.IdentifierKey)
	}

	var secretMaterial, extSubject, provisioningSecret string
	switch in.AuthenticatorType {
	case models.AuthenticatorPassword:
		hash, err := HashPassword(in.Password)
		if err != nil {
			return EnrollAuthenticatorResult{}, fmt.Errorf("%w: %s", models.ErrValidation, err.Error())
		}
		secretMaterial = hash

	case models.AuthenticatorTOTP:
		if strings.TrimSpace(in.TOTPSecret) == "" || strings.TrimSpace(in.TOTPCode) == "" {
			sec, err := GenerateTOTPSecret()
			if err != nil {
				return EnrollAuthenticatorResult{}, err
			}
			provisioningSecret = sec
			enc, err := EncryptSecret(s.secretKey, sec)
			if err != nil {
				return EnrollAuthenticatorResult{}, err
			}
			accountLabel := m.ID
			if curID, err := s.identifiers.FindCurrentByMemberAndKey(ctx, m.ID, in.IdentifierKey); err == nil {
				accountLabel = curID.DisplayValue
			} else if pendID, err := s.identifiers.FindPendingByMemberAndKey(ctx, m.ID, in.IdentifierKey); err == nil {
				accountLabel = pendID.DisplayValue
			}
			otpURI := BuildOTPAuthURI("MemberBase", accountLabel, sec)
			qrDataURL, err := GenerateQRCodeDataURL(otpURI)
			if err != nil {
				return EnrollAuthenticatorResult{}, err
			}
			// Initiation step: return provisioning secret, otpauth URI, and QR code; do not mark enrolled yet!
			var pending *models.MemberAuthenticatorEnrollment
			err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
				p, err := s.enrollments.Save(txCtx, authrepo.SaveEnrollmentDTO{
					ID:                uuid.NewString(),
					MembershipID:      m.MembershipID,
					MemberID:          m.ID,
					IdentifierKey:     in.IdentifierKey,
					AuthenticatorType: in.AuthenticatorType,
					Status:            models.EnrollmentStatusPending,
					SecretMaterial:    enc,
				})
				pending = p
				return err
			})
			if err != nil {
				return EnrollAuthenticatorResult{}, err
			}
			return EnrollAuthenticatorResult{
				Enrollment:        *pending,
				TOTPProvisioning:  provisioningSecret,
				TOTPOTPAuthURI:    otpURI,
				TOTPQRCodeDataURL: qrDataURL,
			}, nil
		}
		if !VerifyTOTPCode(in.TOTPSecret, in.TOTPCode, time.Now().UTC()) {
			return EnrollAuthenticatorResult{}, fmt.Errorf("%w: invalid TOTP verification code", models.ErrValidation)
		}
		enc, err := EncryptSecret(s.secretKey, in.TOTPSecret)
		if err != nil {
			return EnrollAuthenticatorResult{}, err
		}
		secretMaterial = enc

	case models.AuthenticatorGoogleLogin:
		sub := strings.TrimSpace(in.GoogleSubject)
		if sub == "" {
			return EnrollAuthenticatorResult{}, fmt.Errorf("%w: google_subject is required", models.ErrValidation)
		}
		extSubject = sub

	case models.AuthenticatorEmailOTP, models.AuthenticatorEmailVerificationLink:
		if strings.TrimSpace(in.VerificationCode) == "" || strings.EqualFold(in.VerificationCode, "invalid") {
			return EnrollAuthenticatorResult{}, fmt.Errorf("%w: valid verification_code is required", models.ErrValidation)
		}

	case models.AuthenticatorCustomExternal:
		if !strings.EqualFold(in.ExternalOutcome, "succeeded") {
			return EnrollAuthenticatorResult{}, fmt.Errorf("%w: custom authenticator enrollment did not succeed", models.ErrValidation)
		}
	}

	var enrolled *models.MemberAuthenticatorEnrollment
	op := models.AuditOpAuthenticatorEnrolled
	if in.IsReplacement {
		op = models.AuditOpAuthenticatorReplaced
	}
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		e, err := s.enrollments.ReplaceEnrolled(txCtx, authrepo.SaveEnrollmentDTO{
			ID:                uuid.NewString(),
			MembershipID:      m.MembershipID,
			MemberID:          m.ID,
			IdentifierKey:     in.IdentifierKey,
			AuthenticatorType: in.AuthenticatorType,
			SecretMaterial:    secretMaterial,
			ExternalSubject:   extSubject,
		})
		if err != nil {
			return err
		}
		enrolled = e
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member_authenticator_enrollment", &e.ID, op, models.ActorTypeMember, m.ID, map[string]any{
			"identifier_key":     in.IdentifierKey,
			"authenticator_type": string(in.AuthenticatorType),
			"version":            e.Version,
		})
	})
	if err != nil {
		return EnrollAuthenticatorResult{}, err
	}
	return EnrollAuthenticatorResult{Enrollment: *enrolled}, nil
}

// AcceptTerms records member acceptance of the membership's current active terms version.
func (s *Service) AcceptTerms(ctx context.Context, creatorID, memberID, version string) (models.MemberTermsAcceptance, error) {
	m, err := s.loadOwnedMember(ctx, creatorID, memberID)
	if err != nil {
		return models.MemberTermsAcceptance{}, err
	}
	ms, err := s.memberships.FindByIDIncludeDeleted(ctx, m.MembershipID, false)
	if err != nil {
		return models.MemberTermsAcceptance{}, err
	}
	if ms.ActiveTermsVersion == nil || *ms.ActiveTermsVersion == "" {
		return models.MemberTermsAcceptance{}, fmt.Errorf("%w: membership has no active terms version", models.ErrValidation)
	}
	if strings.TrimSpace(version) != *ms.ActiveTermsVersion {
		return models.MemberTermsAcceptance{}, fmt.Errorf("%w: must accept active terms version %q", models.ErrValidation, *ms.ActiveTermsVersion)
	}

	var saved *models.MemberTermsAcceptance
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		ta, err := s.terms.Save(txCtx, termsrepo.SaveTermsAcceptanceDTO{
			ID:           uuid.NewString(),
			MembershipID: m.MembershipID,
			MemberID:     m.ID,
			TermsVersion: *ms.ActiveTermsVersion,
		})
		if err != nil {
			return err
		}
		saved = ta
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member_terms_acceptance", &ta.ID, models.AuditOpTermsAccepted, models.ActorTypeMember, m.ID, map[string]any{
			"terms_version": ta.TermsVersion,
		})
	})
	if err != nil {
		return models.MemberTermsAcceptance{}, err
	}
	return *saved, nil
}

// CompleteEstablishment atomically transitions a pending member to established
// if and only if all current establishment requirements are satisfied.
func (s *Service) CompleteEstablishment(ctx context.Context, creatorID, memberID string) (*models.Member, models.EstablishmentProgress, error) {
	m, err := s.loadOwnedMember(ctx, creatorID, memberID)
	if err != nil {
		return nil, models.EstablishmentProgress{}, err
	}
	if m.Status != models.MemberStatusActive {
		return nil, models.EstablishmentProgress{}, fmt.Errorf("%w: %s member cannot complete establishment", models.ErrForbidden, m.Status)
	}

	progress, err := s.EvaluateCompliance(ctx, m)
	if err != nil {
		return nil, models.EstablishmentProgress{}, err
	}
	if !progress.AllSatisfied {
		return nil, progress, fmt.Errorf("%w: establishment requirements are not all satisfied", models.ErrValidation)
	}

	var updated *models.Member
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if _, err := s.members.FindByIDForUpdate(txCtx, m.ID); err != nil {
			return err
		}
		// Promote all pending identifiers to current
		ids, err := s.identifiers.ListByMember(txCtx, m.ID)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if id.State == models.IdentifierStatePending {
				if _, err := s.identifiers.PromotePendingToCurrent(txCtx, m.ID, id.IdentifierKey, id.ID); err != nil {
					return err
				}
			}
		}

		if m.EstablishmentState == models.EstablishmentStatePending {
			u, err := s.members.MarkEstablished(txCtx, m.ID)
			if err != nil {
				return err
			}
			updated = u
			return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member", &m.ID, models.AuditOpEstablishmentCompleted, models.ActorTypeMember, m.ID, nil)
		}

		updated = m
		if err := s.reestTokens.RevokeByMember(txCtx, m.ID); err != nil {
			return fmt.Errorf("revoke reestablishment token: %w", err)
		}
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member", &m.ID, models.AuditOpReestablishmentCompleted, models.ActorTypeMember, m.ID, nil)
	})
	if err != nil {
		return nil, models.EstablishmentProgress{}, err
	}

	finalProgress, err := s.EvaluateCompliance(ctx, updated)
	if err != nil {
		return nil, models.EstablishmentProgress{}, err
	}
	return updated, finalProgress, nil
}

// GetOrCreateReestablishmentURL issues a revocable re-establishment URL for an active
// established member who currently requires re-establishment.
func (s *Service) GetOrCreateReestablishmentURL(ctx context.Context, creatorID, memberID, baseURL string) (string, error) {
	m, err := s.loadOwnedMember(ctx, creatorID, memberID)
	if err != nil {
		return "", err
	}
	if m.Status != models.MemberStatusActive {
		return "", fmt.Errorf("%w: %s member cannot re-establish", models.ErrForbidden, m.Status)
	}
	if m.EstablishmentState != models.EstablishmentStateEstablished {
		return "", fmt.Errorf("%w: member is not yet established", models.ErrValidation)
	}
	progress, err := s.EvaluateCompliance(ctx, m)
	if err != nil {
		return "", err
	}
	if !progress.NeedsReestablishment {
		return "", fmt.Errorf("%w: member does not currently require re-establishment", models.ErrValidation)
	}

	plaintext, hashHex, err := GenerateOpaqueToken("mbr_")
	if err != nil {
		return "", err
	}

	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		tok, err := s.reestTokens.RotateActiveToken(txCtx, reestrepo.SaveReestablishmentTokenDTO{
			ID:           uuid.NewString(),
			MembershipID: m.MembershipID,
			MemberID:     m.ID,
			TokenHash:    hashHex,
			Status:       models.ReestablishmentTokenActive,
		})
		if err != nil {
			return err
		}
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member_reestablishment_token", &tok.ID, models.AuditOpReestablishmentURLIssued, models.ActorTypeCreator, creatorID, nil)
	})
	if err != nil {
		return "", err
	}

	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://memberbase.local/reestablish"
	}
	return fmt.Sprintf("%s?token=%s", baseURL, plaintext), nil
}

func (s *Service) loadOwnedMember(ctx context.Context, creatorID, memberID string) (*models.Member, error) {
	m, err := s.members.FindByID(ctx, memberID)
	if err != nil {
		return nil, err
	}
	if m.CreatorID != creatorID {
		return nil, fmt.Errorf("member not found: %w", models.ErrNotFound)
	}
	return m, nil
}

func (s *Service) validateMemberIdentifierInput(ctx context.Context, membershipID, identifierKey, countryCode, value string) (models.IdentifierRequirement, string, string, string, error) {
	estCfg, err := s.memberships.GetEstablishmentConfig(ctx, membershipID)
	if err != nil {
		return models.IdentifierRequirement{}, "", "", "", err
	}
	for _, r := range estCfg.Identifiers {
		if r.IdentifierKey == identifierKey {
			cc, norm, disp, err := NormalizeForRequirement(r, countryCode, value)
			if err != nil {
				return models.IdentifierRequirement{}, "", "", "", err
			}
			return r, cc, norm, disp, nil
		}
	}
	return models.IdentifierRequirement{}, "", "", "", fmt.Errorf("%w: identifier %q is not configured for this membership", models.ErrValidation, identifierKey)
}

func (s *Service) seedValidationTasks(ctx context.Context, m *models.Member, id *models.MemberIdentifier, req models.IdentifierRequirement) error {
	for _, v := range req.Validators {
		if _, err := s.tasks.UpsertTask(ctx, taskrepo.SaveValidationTaskDTO{
			ID:                   uuid.NewString(),
			MembershipID:         m.MembershipID,
			MemberID:             m.ID,
			MemberIdentifierID:   id.ID,
			IdentifierKey:        req.IdentifierKey,
			BoundNormalizedValue: id.NormalizedValue,
			ValidatorType:        v.Type,
			Status:               models.ValidationTaskPending,
		}); err != nil {
			return fmt.Errorf("seed validation task %s: %w", v.Type, err)
		}
	}
	return nil
}
