package authentication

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
	"member-base/internal/services/credential"
	"member-base/internal/services/establishment"
	"member-base/internal/storage/repositories"
	authrepo "member-base/internal/storage/repositories/auth_attempt"
	enrollrepo "member-base/internal/storage/repositories/authenticator_enrollment"
	memberrepo "member-base/internal/storage/repositories/member"
	idrepo "member-base/internal/storage/repositories/member_identifier"
	membershiprepo "member-base/internal/storage/repositories/membership"
)

// Central MemberBase security policies (not configurable by creators).
const (
	OverallAttemptLifetime        = 15 * time.Minute
	EmailOTPLifetime              = 5 * time.Minute
	EmailVerificationLinkLifetime = 10 * time.Minute
	MaxAuthenticatorAttempts      = 5
)

// ChallengeNotifier delivers OTP codes or verification links out-of-band.
type ChallengeNotifier = establishment.ChallengeNotifier

// GoogleIDTokenClaims represents verified OpenID Connect claims from Google.
type GoogleIDTokenClaims = establishment.GoogleIDTokenClaims

// GoogleTokenVerifier verifies a Google OpenID Connect ID token.
type GoogleTokenVerifier = establishment.GoogleTokenVerifier

// Service orchestrates membership-scoped, progressive member authentication.
type Service struct {
	attempts    authrepo.AuthAttemptStore
	members     memberrepo.MemberStore
	identifiers idrepo.MemberIdentifierStore
	enrollments enrollrepo.AuthenticatorEnrollmentStore
	memberships membershiprepo.MembershipStore
	estSvc      *establishment.Service
	credSvc     *credential.Service
	txMgr       repositories.TxManager
	audit       *audit.Service
	notifier    ChallengeNotifier
	google      GoogleTokenVerifier
	secretKey   []byte
}

// NewService creates a new authentication Service.
func NewService(
	attempts authrepo.AuthAttemptStore,
	members memberrepo.MemberStore,
	identifiers idrepo.MemberIdentifierStore,
	enrollments enrollrepo.AuthenticatorEnrollmentStore,
	memberships membershiprepo.MembershipStore,
	estSvc *establishment.Service,
	credSvc *credential.Service,
	txMgr repositories.TxManager,
	auditSvc *audit.Service,
	notifier ChallengeNotifier,
	google GoogleTokenVerifier,
	secretKey []byte,
) *Service {
	if len(secretKey) == 0 {
		secretKey = []byte("memberbase-dev-totp-key-32-bytes")
	}
	return &Service{
		attempts:    attempts,
		members:     members,
		identifiers: identifiers,
		enrollments: enrollments,
		memberships: memberships,
		estSvc:      estSvc,
		credSvc:     credSvc,
		txMgr:       txMgr,
		audit:       auditSvc,
		notifier:    notifier,
		google:      google,
		secretKey:   secretKey,
	}
}

// InitiateAuthentication starts a progressive authentication attempt for a member in a specific membership.
func (s *Service) InitiateAuthentication(ctx context.Context, membershipID, identifierKey, countryCode, value string) (models.AuthenticationResult, error) {
	ms, err := s.memberships.FindByIDIncludeDeleted(ctx, membershipID, false)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return models.AuthenticationResult{ResultCode: models.AuthCodeMemberNotFound, Message: "membership unavailable"}, nil
		}
		return models.AuthenticationResult{}, err
	}

	estCfg, err := s.memberships.GetEstablishmentConfig(ctx, membershipID)
	if err != nil {
		return models.AuthenticationResult{}, err
	}
	var matchedReq models.IdentifierRequirement
	configured := false
	for _, r := range estCfg.Identifiers {
		if r.IdentifierKey == identifierKey {
			matchedReq = r
			configured = true
			break
		}
	}
	if !configured {
		return models.AuthenticationResult{}, fmt.Errorf("%w: identifier %q is not configured for this membership", models.ErrValidation, identifierKey)
	}

	_, norm, _, err := establishment.NormalizeForRequirement(matchedReq, countryCode, value)
	if err != nil {
		return models.AuthenticationResult{}, err
	}

	idRec, err := s.identifiers.FindByMembershipAndValue(ctx, membershipID, identifierKey, norm)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return models.AuthenticationResult{ResultCode: models.AuthCodeMemberNotFound, Message: "member not found"}, nil
		}
		return models.AuthenticationResult{}, err
	}

	// Historical identifiers must never authenticate
	if idRec.State == models.IdentifierStateHistorical {
		_ = s.audit.Record(ctx, &ms.CreatorID, &membershipID, "member", &idRec.MemberID, models.AuditOpAuthBlocked, models.ActorTypeMember, idRec.MemberID, map[string]any{
			"reason": string(models.AuthCodeOutdatedIdentifier),
		})
		return models.AuthenticationResult{
			ResultCode: models.AuthCodeOutdatedIdentifier,
			Message:    "this identifier is historical and cannot be used to authenticate",
		}, nil
	}
	if idRec.State != models.IdentifierStateCurrent {
		return models.AuthenticationResult{
			ResultCode: models.AuthCodeMemberNotEstablished,
			Message:    "member establishment is incomplete",
		}, nil
	}

	m, err := s.members.FindByID(ctx, idRec.MemberID)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return models.AuthenticationResult{ResultCode: models.AuthCodeMemberNotFound, Message: "member not found"}, nil
		}
		return models.AuthenticationResult{}, err
	}

	if block := s.checkMemberEligibility(ctx, m); block != nil {
		_ = s.audit.Record(ctx, &m.CreatorID, &membershipID, "member", &m.ID, models.AuditOpAuthBlocked, models.ActorTypeMember, m.ID, map[string]any{
			"reason": string(block.ResultCode),
		})
		return *block, nil
	}

	authCfg, err := s.memberships.GetAuthenticationConfig(ctx, membershipID)
	if err != nil {
		return models.AuthenticationResult{}, err
	}

	now := time.Now().UTC()
	var savedAttempt *models.AuthenticationAttempt
	var savedTasks []models.AuthenticationTask

	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		att, err := s.attempts.Save(txCtx, authrepo.SaveAttemptDTO{
			ID:            uuid.NewString(),
			MembershipID:  membershipID,
			MemberID:      m.ID,
			IdentifierKey: identifierKey,
			Status:        models.AuthAttemptInProgress,
			ExpiresAt:     now.Add(OverallAttemptLifetime),
		})
		if err != nil {
			return err
		}
		savedAttempt = att

		tasks, err := s.reconcileTasksTx(txCtx, att, authCfg, estCfg.Dependencies)
		if err != nil {
			return err
		}
		savedTasks = tasks

		return s.audit.Record(txCtx, &m.CreatorID, &membershipID, "authentication_attempt", &att.ID, models.AuditOpAuthAttemptInitiated, models.ActorTypeMember, m.ID, map[string]any{
			"identifier_key": identifierKey,
			"task_count":     len(tasks),
		})
	})
	if err != nil {
		return models.AuthenticationResult{}, err
	}

	// If no authenticators are configured at all, complete immediately
	if len(savedTasks) == 0 {
		return s.finalizeAttempt(ctx, savedAttempt, m, ms)
	}

	return models.AuthenticationResult{
		ResultCode: models.AuthCodeRequired,
		Attempt:    savedAttempt,
		Tasks:      savedTasks,
	}, nil
}

// IssueChallenge generates and delivers an Email OTP or Email Verification Link for a task.
// Reissuing invalidates the previous challenge and never extends the overall attempt expiration.
func (s *Service) IssueChallenge(ctx context.Context, attemptID, taskID string) (models.AuthenticationTask, error) {
	att, err := s.attempts.FindByID(ctx, attemptID)
	if err != nil {
		return models.AuthenticationTask{}, err
	}
	if att.Status != models.AuthAttemptInProgress || !time.Now().UTC().Before(att.ExpiresAt) {
		return models.AuthenticationTask{}, fmt.Errorf("%w: authentication attempt is no longer active", models.ErrValidation)
	}

	task, err := s.attempts.FindTaskByID(ctx, taskID)
	if err != nil || task.AttemptID != att.ID {
		return models.AuthenticationTask{}, fmt.Errorf("authentication task not found: %w", models.ErrNotFound)
	}
	if task.AuthenticatorType != models.AuthenticatorEmailOTP && task.AuthenticatorType != models.AuthenticatorEmailVerificationLink {
		return models.AuthenticationTask{}, fmt.Errorf("%w: authenticator %s does not use issued challenges", models.ErrValidation, task.AuthenticatorType)
	}

	var rawSecret string
	var lifetime time.Duration
	if task.AuthenticatorType == models.AuthenticatorEmailOTP {
		n, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if err != nil {
			return models.AuthenticationTask{}, fmt.Errorf("generate otp: %w", err)
		}
		rawSecret = fmt.Sprintf("%06d", n.Int64())
		lifetime = EmailOTPLifetime
	} else {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return models.AuthenticationTask{}, fmt.Errorf("generate verification link token: %w", err)
		}
		rawSecret = "mbv_" + hex.EncodeToString(b)
		lifetime = EmailVerificationLinkLifetime
	}

	sum := sha256.Sum256([]byte(rawSecret))
	hashHex := hex.EncodeToString(sum[:])
	chalExp := time.Now().UTC().Add(lifetime)

	// Deliver outside DB transaction
	if s.notifier != nil {
		idRec, err := s.identifiers.FindCurrentByMemberAndKey(ctx, att.MemberID, task.IdentifierKey)
		if err != nil {
			return models.AuthenticationTask{}, fmt.Errorf("resolve destination identifier: %w", err)
		}
		if err := s.notifier.SendChallenge(ctx, models.NotificationChannelEmail, idRec.DisplayValue, task.AuthenticatorType, rawSecret); err != nil {
			return models.AuthenticationTask{}, fmt.Errorf("deliver challenge: %w", err)
		}
	}

	var updated *models.AuthenticationTask
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		t, err := s.attempts.UpsertTask(txCtx, authrepo.SaveTaskDTO{
			ID:                     task.ID,
			AttemptID:              att.ID,
			MembershipID:           att.MembershipID,
			MemberID:               att.MemberID,
			DependencyMembershipID: task.DependencyMembershipID,
			IdentifierKey:          task.IdentifierKey,
			AuthenticatorType:      task.AuthenticatorType,
			Status:                 models.AuthTaskInProgress,
			ChallengeHash:          hashHex,
			ChallengeExpiresAt:     &chalExp,
			AttemptCount:           0,
		})
		if err != nil {
			return err
		}
		updated = t
		return s.audit.Record(txCtx, nil, &att.MembershipID, "authentication_task", &t.ID, models.AuditOpAuthChallengeIssued, models.ActorTypeMember, att.MemberID, map[string]any{
			"authenticator_type": string(task.AuthenticatorType),
		})
	})
	if err != nil {
		return models.AuthenticationTask{}, err
	}
	return *updated, nil
}

// EvidenceInput carries member-submitted evidence for one authentication task.
type EvidenceInput struct {
	Code            string `json:"code,omitempty"`
	Password        string `json:"password,omitempty"`
	Token           string `json:"token,omitempty"`
	GoogleIDToken   string `json:"google_id_token,omitempty"`
	ExpectedNonce   string `json:"expected_nonce,omitempty"`
	ExternalOutcome string `json:"external_outcome,omitempty"`
}

// SubmitEvidence verifies evidence for a single task within an active authentication attempt.
func (s *Service) SubmitEvidence(ctx context.Context, attemptID, taskID string, ev EvidenceInput) (models.AuthenticationResult, error) {
	att, err := s.attempts.FindByID(ctx, attemptID)
	if err != nil {
		return models.AuthenticationResult{}, err
	}
	if att.Status != models.AuthAttemptInProgress {
		return models.AuthenticationResult{
			ResultCode: models.AuthCodeExpiredAttempt,
			Message:    fmt.Sprintf("authentication attempt is %s", att.Status),
			Attempt:    att,
		}, nil
	}
	if !time.Now().UTC().Before(att.ExpiresAt) {
		_, _ = s.attempts.UpdateAttemptStatus(ctx, att.ID, models.AuthAttemptExpired)
		_ = s.audit.Record(ctx, nil, &att.MembershipID, "authentication_attempt", &att.ID, models.AuditOpAuthExpired, models.ActorTypeSystem, "api", nil)
		return models.AuthenticationResult{
			ResultCode: models.AuthCodeExpiredAttempt,
			Message:    "authentication attempt has expired",
		}, nil
	}

	m, err := s.members.FindByID(ctx, att.MemberID)
	if err != nil {
		return models.AuthenticationResult{ResultCode: models.AuthCodeMemberNotFound, Message: "member not found"}, nil
	}
	if block := s.checkMemberEligibility(ctx, m); block != nil {
		return *block, nil
	}

	ms, err := s.memberships.FindByIDIncludeDeleted(ctx, att.MembershipID, false)
	if err != nil {
		return models.AuthenticationResult{}, err
	}
	estCfg, err := s.memberships.GetEstablishmentConfig(ctx, att.MembershipID)
	if err != nil {
		return models.AuthenticationResult{}, err
	}
	authCfg, err := s.memberships.GetAuthenticationConfig(ctx, att.MembershipID)
	if err != nil {
		return models.AuthenticationResult{}, err
	}

	task, err := s.attempts.FindTaskByID(ctx, taskID)
	if err != nil || task.AttemptID != att.ID {
		return models.AuthenticationResult{}, fmt.Errorf("authentication task not found: %w", models.ErrNotFound)
	}
	if task.Status == models.AuthTaskSucceeded {
		tasks, _ := s.attempts.ListTasksByAttempt(ctx, att.ID)
		return models.AuthenticationResult{ResultCode: models.AuthCodeRequired, Attempt: att, Tasks: tasks}, nil
	}
	if task.AttemptCount >= MaxAuthenticatorAttempts {
		return models.AuthenticationResult{
			ResultCode: models.AuthCodeAttemptLimitExceeded,
			Message:    "maximum verification attempts exceeded for this task",
			Attempt:    att,
		}, nil
	}

	// Verify authenticator outside DB transaction
	verifyCode, err := s.verifyTaskEvidence(ctx, m, task, ev)
	if err != nil {
		return models.AuthenticationResult{}, err
	}

	var tasks []models.AuthenticationTask
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		lockedAtt, err := s.attempts.FindByIDForUpdate(txCtx, att.ID)
		if err != nil {
			return err
		}
		if lockedAtt.Status != models.AuthAttemptInProgress {
			return fmt.Errorf("%w: attempt already %s", models.ErrConflict, lockedAtt.Status)
		}

		if verifyCode == models.AuthCodeSuccessful {
			if _, err := s.attempts.UpsertTask(txCtx, authrepo.SaveTaskDTO{
				ID:                     task.ID,
				AttemptID:              att.ID,
				MembershipID:           att.MembershipID,
				MemberID:               att.MemberID,
				DependencyMembershipID: task.DependencyMembershipID,
				IdentifierKey:          task.IdentifierKey,
				AuthenticatorType:      task.AuthenticatorType,
				Status:                 models.AuthTaskSucceeded,
				ChallengeHash:          "", // single-use: clear challenge hash
				AttemptCount:           task.AttemptCount + 1,
			}); err != nil {
				return err
			}
			if err := s.audit.Record(txCtx, &m.CreatorID, &att.MembershipID, "authentication_task", &task.ID, models.AuditOpAuthTaskVerified, models.ActorTypeMember, m.ID, map[string]any{
				"authenticator_type": string(task.AuthenticatorType),
			}); err != nil {
				return err
			}
		} else {
			newStatus := models.AuthTaskFailed
			if verifyCode == models.AuthCodeExpiredOTP {
				newStatus = models.AuthTaskExpired
			}
			if _, err := s.attempts.UpsertTask(txCtx, authrepo.SaveTaskDTO{
				ID:                     task.ID,
				AttemptID:              att.ID,
				MembershipID:           att.MembershipID,
				MemberID:               att.MemberID,
				DependencyMembershipID: task.DependencyMembershipID,
				IdentifierKey:          task.IdentifierKey,
				AuthenticatorType:      task.AuthenticatorType,
				Status:                 newStatus,
				ChallengeHash:          task.ChallengeHash,
				ChallengeExpiresAt:     task.ChallengeExpiresAt,
				AttemptCount:           task.AttemptCount + 1,
				LastErrorCode:          string(verifyCode),
			}); err != nil {
				return err
			}
			if err := s.audit.Record(txCtx, &m.CreatorID, &att.MembershipID, "authentication_task", &task.ID, models.AuditOpAuthTaskFailed, models.ActorTypeMember, m.ID, map[string]any{
				"authenticator_type": string(task.AuthenticatorType),
				"reason":             string(verifyCode),
			}); err != nil {
				return err
			}
		}

		// Reconcile against current membership configuration (without extending ExpiresAt)
		reconciled, err := s.reconcileTasksTx(txCtx, lockedAtt, authCfg, estCfg.Dependencies)
		if err != nil {
			return err
		}
		tasks = reconciled
		return nil
	})
	if err != nil {
		return models.AuthenticationResult{}, err
	}

	if verifyCode != models.AuthCodeSuccessful {
		return models.AuthenticationResult{
			ResultCode: verifyCode,
			Message:    "authenticator verification failed",
			Attempt:    att,
			Tasks:      tasks,
		}, nil
	}

	allDone := true
	for _, t := range tasks {
		if t.Status != models.AuthTaskSucceeded {
			allDone = false
			break
		}
	}
	if !allDone {
		return models.AuthenticationResult{
			ResultCode: models.AuthCodeRequired,
			Attempt:    att,
			Tasks:      tasks,
		}, nil
	}

	return s.finalizeAttempt(ctx, att, m, ms)
}

// GetAttempt retrieves the current state and tasks of an authentication attempt.
func (s *Service) GetAttempt(ctx context.Context, attemptID string) (models.AuthenticationResult, error) {
	att, err := s.attempts.FindByID(ctx, attemptID)
	if err != nil {
		return models.AuthenticationResult{}, err
	}
	tasks, err := s.attempts.ListTasksByAttempt(ctx, att.ID)
	if err != nil {
		return models.AuthenticationResult{}, err
	}
	code := models.AuthCodeRequired
	if att.Status == models.AuthAttemptSucceeded {
		code = models.AuthCodeSuccessful
	} else if att.Status == models.AuthAttemptExpired || !time.Now().UTC().Before(att.ExpiresAt) {
		code = models.AuthCodeExpiredAttempt
	}
	return models.AuthenticationResult{ResultCode: code, Attempt: att, Tasks: tasks}, nil
}

// CancelAttempt cancels an in-progress authentication attempt.
func (s *Service) CancelAttempt(ctx context.Context, attemptID string) error {
	att, err := s.attempts.FindByID(ctx, attemptID)
	if err != nil {
		return err
	}
	if att.Status != models.AuthAttemptInProgress {
		return nil
	}
	return s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if _, err := s.attempts.UpdateAttemptStatus(txCtx, att.ID, models.AuthAttemptCancelled); err != nil {
			return err
		}
		return s.audit.Record(txCtx, nil, &att.MembershipID, "authentication_attempt", &att.ID, models.AuditOpAuthCancelled, models.ActorTypeMember, att.MemberID, nil)
	})
}

func (s *Service) checkMemberEligibility(ctx context.Context, m *models.Member) *models.AuthenticationResult {
	if m.EstablishmentState != models.EstablishmentStateEstablished {
		return &models.AuthenticationResult{ResultCode: models.AuthCodeMemberNotEstablished, Message: "member establishment is incomplete"}
	}
	if m.Status == models.MemberStatusSuspended {
		return &models.AuthenticationResult{ResultCode: models.AuthCodeMemberSuspended, Message: "member is suspended"}
	}
	if m.Status == models.MemberStatusRevoked {
		return &models.AuthenticationResult{ResultCode: models.AuthCodeMemberRevoked, Message: "member is revoked"}
	}
	prog, err := s.estSvc.EvaluateCompliance(ctx, m)
	if err != nil {
		return &models.AuthenticationResult{ResultCode: models.AuthCodeReestablishmentRequired, Message: "unable to verify current compliance"}
	}
	if prog.NeedsReestablishment || !prog.AllSatisfied {
		for _, dep := range prog.Dependencies {
			if !dep.Satisfied {
				return &models.AuthenticationResult{ResultCode: models.AuthCodeDependencyUnsatisfied, Message: dep.Reason}
			}
		}
		reestURL, err := s.estSvc.GetOrCreateReestablishmentURL(ctx, m.CreatorID, m.ID, "")
		if err != nil {
			reestURL = ""
		}
		return &models.AuthenticationResult{
			ResultCode:         models.AuthCodeReestablishmentRequired,
			Message:            "member must satisfy current establishment requirements",
			ReestablishmentURL: reestURL,
		}
	}
	return nil
}

func (s *Service) verifyTaskEvidence(ctx context.Context, m *models.Member, task *models.AuthenticationTask, ev EvidenceInput) (models.AuthResultCode, error) {
	targetMemberID := m.ID
	if task.DependencyMembershipID != "" {
		// Resolve the member's record in the dependency membership
		idRec, err := s.identifiers.FindCurrentByMemberAndKey(ctx, m.ID, task.IdentifierKey)
		if err != nil {
			return models.AuthCodeDependencyUnsatisfied, nil
		}
		depIDRec, err := s.identifiers.FindByMembershipAndValue(ctx, task.DependencyMembershipID, task.IdentifierKey, idRec.NormalizedValue)
		if err != nil || depIDRec.State != models.IdentifierStateCurrent {
			return models.AuthCodeDependencyUnsatisfied, nil
		}
		targetMemberID = depIDRec.MemberID
	}

	switch task.AuthenticatorType {
	case models.AuthenticatorPassword:
		enr, err := s.enrollments.FindEnrolled(ctx, targetMemberID, task.IdentifierKey, models.AuthenticatorPassword)
		if err != nil {
			return models.AuthCodeInvalidAuthenticator, nil
		}
		if !establishment.VerifyPassword(ev.Password, enr.SecretMaterial) {
			return models.AuthCodeInvalidAuthenticator, nil
		}
		return models.AuthCodeSuccessful, nil

	case models.AuthenticatorTOTP:
		enr, err := s.enrollments.FindEnrolled(ctx, targetMemberID, task.IdentifierKey, models.AuthenticatorTOTP)
		if err != nil {
			return models.AuthCodeInvalidAuthenticator, nil
		}
		secret, err := establishment.DecryptSecret(s.secretKey, enr.SecretMaterial)
		if err != nil {
			return "", err
		}
		if !establishment.VerifyTOTPCode(secret, ev.Code, time.Now().UTC()) {
			return models.AuthCodeInvalidAuthenticator, nil
		}
		return models.AuthCodeSuccessful, nil

	case models.AuthenticatorEmailOTP, models.AuthenticatorEmailVerificationLink:
		if task.ChallengeHash == "" || task.ChallengeExpiresAt == nil {
			return models.AuthCodeInvalidOTP, nil
		}
		if !time.Now().UTC().Before(*task.ChallengeExpiresAt) {
			return models.AuthCodeExpiredOTP, nil
		}
		submitted := strings.TrimSpace(ev.Code)
		if task.AuthenticatorType == models.AuthenticatorEmailVerificationLink {
			submitted = strings.TrimSpace(ev.Token)
		}
		expectedHash, err := hex.DecodeString(task.ChallengeHash)
		if err != nil {
			return models.AuthCodeInvalidOTP, nil
		}
		actualHash := sha256.Sum256([]byte(submitted))
		if subtle.ConstantTimeCompare(expectedHash, actualHash[:]) != 1 {
			return models.AuthCodeInvalidOTP, nil
		}
		return models.AuthCodeSuccessful, nil

	case models.AuthenticatorGoogleLogin:
		if s.google == nil {
			return models.AuthCodeInvalidAuthenticator, nil
		}
		claims, err := s.google.VerifyIDToken(ctx, ev.GoogleIDToken, ev.ExpectedNonce)
		if err != nil || !time.Now().UTC().Before(claims.ExpiresAt) {
			return models.AuthCodeInvalidAuthenticator, nil
		}
		enr, err := s.enrollments.FindEnrolled(ctx, targetMemberID, task.IdentifierKey, models.AuthenticatorGoogleLogin)
		if err != nil || enr.ExternalSubject == "" || claims.Subject != enr.ExternalSubject {
			return models.AuthCodeInvalidAuthenticator, nil
		}
		return models.AuthCodeSuccessful, nil

	case models.AuthenticatorCustomExternal:
		if strings.EqualFold(strings.TrimSpace(ev.ExternalOutcome), "succeeded") {
			return models.AuthCodeSuccessful, nil
		}
		return models.AuthCodeInvalidAuthenticator, nil

	default:
		return models.AuthCodeInvalidAuthenticator, nil
	}
}

func (s *Service) reconcileTasksTx(
	ctx context.Context,
	att *models.AuthenticationAttempt,
	authCfg models.AuthenticationConfig,
	deps []models.MembershipDependency,
) ([]models.AuthenticationTask, error) {
	existing, err := s.attempts.ListTasksByAttempt(ctx, att.ID)
	if err != nil {
		return nil, err
	}
	byKey := make(map[string]models.AuthenticationTask, len(existing))
	for _, t := range existing {
		k := t.DependencyMembershipID + "::" + t.IdentifierKey + "::" + string(t.AuthenticatorType)
		byKey[k] = t
	}

	var keepIDs []string
	var result []models.AuthenticationTask

	for _, req := range authCfg.Authenticators {
		k := "::" + req.IdentifierKey + "::" + string(req.AuthenticatorType)
		if ex, ok := byKey[k]; ok {
			keepIDs = append(keepIDs, ex.ID)
			result = append(result, ex)
			continue
		}
		created, err := s.attempts.UpsertTask(ctx, authrepo.SaveTaskDTO{
			ID:                uuid.NewString(),
			AttemptID:         att.ID,
			MembershipID:      att.MembershipID,
			MemberID:          att.MemberID,
			IdentifierKey:     req.IdentifierKey,
			AuthenticatorType: req.AuthenticatorType,
			Status:            models.AuthTaskPending,
		})
		if err != nil {
			return nil, err
		}
		keepIDs = append(keepIDs, created.ID)
		result = append(result, *created)
	}

	// Add selected authenticators from each membership dependency
	for _, dep := range deps {
		for _, authType := range dep.SelectedAuthenticators {
			k := dep.DependencyMembershipID + "::" + att.IdentifierKey + "::" + string(authType)
			if ex, ok := byKey[k]; ok {
				keepIDs = append(keepIDs, ex.ID)
				result = append(result, ex)
				continue
			}
			created, err := s.attempts.UpsertTask(ctx, authrepo.SaveTaskDTO{
				ID:                     uuid.NewString(),
				AttemptID:              att.ID,
				MembershipID:           att.MembershipID,
				MemberID:               att.MemberID,
				DependencyMembershipID: dep.DependencyMembershipID,
				IdentifierKey:          att.IdentifierKey,
				AuthenticatorType:      authType,
				Status:                 models.AuthTaskPending,
			})
			if err != nil {
				return nil, err
			}
			keepIDs = append(keepIDs, created.ID)
			result = append(result, *created)
		}
	}

	if err := s.attempts.DeleteObsoletePendingTasks(ctx, att.ID, keepIDs); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) finalizeAttempt(ctx context.Context, att *models.AuthenticationAttempt, m *models.Member, ms *models.Membership) (models.AuthenticationResult, error) {
	var completed *models.AuthenticationAttempt
	err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		u, err := s.attempts.UpdateAttemptStatus(txCtx, att.ID, models.AuthAttemptSucceeded)
		if err != nil {
			return err
		}
		completed = u
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "authentication_attempt", &att.ID, models.AuditOpAuthSucceeded, models.ActorTypeMember, m.ID, nil)
	})
	if err != nil {
		return models.AuthenticationResult{}, err
	}

	tasks, err := s.attempts.ListTasksByAttempt(ctx, att.ID)
	if err != nil {
		return models.AuthenticationResult{}, err
	}

	credCfg, err := s.memberships.GetCredentialIssuanceConfig(ctx, m.MembershipID)
	if err != nil {
		return models.AuthenticationResult{}, err
	}
	if credCfg == nil {
		return models.AuthenticationResult{
			ResultCode:       models.AuthCodeSuccessful,
			Attempt:          completed,
			Tasks:            tasks,
			CredentialIssued: false,
		}, nil
	}

	issued, err := s.credSvc.IssueForMember(ctx, m, ms, credCfg)
	if err != nil {
		_ = s.audit.Record(ctx, &m.CreatorID, &m.MembershipID, "member_access_credential", nil, models.AuditOpCredentialIssuanceFailed, models.ActorTypeSystem, "api", map[string]any{
			"member_id": m.ID,
		})
		return models.AuthenticationResult{
			ResultCode:       models.AuthCodeCredentialIssuanceFailed,
			Message:          "authentication succeeded but credential issuance failed",
			Attempt:          completed,
			Tasks:            tasks,
			CredentialIssued: false,
		}, nil
	}

	return models.AuthenticationResult{
		ResultCode:       models.AuthCodeSuccessful,
		Attempt:          completed,
		Tasks:            tasks,
		CredentialIssued: true,
		Credential:       issued,
	}, nil
}
