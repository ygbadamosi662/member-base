package credential

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"member-base/internal/models"
	"member-base/internal/services/audit"
	"member-base/internal/services/establishment"
	"member-base/internal/storage/repositories"
	memberrepo "member-base/internal/storage/repositories/member"
	credrepo "member-base/internal/storage/repositories/member_credential"
	membershiprepo "member-base/internal/storage/repositories/membership"
)

// Service manages member opaque access credentials (issuance, validation, revocation).
type Service struct {
	creds       credrepo.MemberCredentialStore
	members     memberrepo.MemberStore
	memberships membershiprepo.MembershipStore
	estSvc      *establishment.Service
	txMgr       repositories.TxManager
	audit       *audit.Service
}

// NewService creates a new member credential Service.
func NewService(
	creds credrepo.MemberCredentialStore,
	members memberrepo.MemberStore,
	memberships membershiprepo.MembershipStore,
	estSvc *establishment.Service,
	txMgr repositories.TxManager,
	auditSvc *audit.Service,
) *Service {
	return &Service{
		creds:       creds,
		members:     members,
		memberships: memberships,
		estSvc:      estSvc,
		txMgr:       txMgr,
		audit:       auditSvc,
	}
}

// IssueForMember issues a new opaque access token for an authenticated, eligible member.
// The plaintext token is returned ONLY in this response and is never stored.
func (s *Service) IssueForMember(ctx context.Context, m *models.Member, ms *models.Membership, cfg *models.CredentialIssuanceConfig) (*models.IssuedCredentialResponse, error) {
	if cfg == nil {
		return nil, nil
	}
	if m.Status != models.MemberStatusActive || m.EstablishmentState != models.EstablishmentStateEstablished || m.DeletedAt != nil {
		return nil, fmt.Errorf("ineligible member cannot be issued credentials: %w", models.ErrForbidden)
	}

	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return nil, fmt.Errorf("generate opaque access token: %w", err)
	}
	plaintext := "mba_" + hex.EncodeToString(rawBytes)
	sum := sha256.Sum256([]byte(plaintext))
	tokenHash := hex.EncodeToString(sum[:])

	expiresAt := time.Now().UTC().Add(time.Duration(cfg.ExpirationSeconds) * time.Second)
	var saved *models.MemberAccessCredential

	err := s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		c, err := s.creds.Save(txCtx, credrepo.SaveCredentialDTO{
			ID:                  uuid.NewString(),
			MembershipID:        m.MembershipID,
			MemberID:            m.ID,
			CredentialType:      cfg.CredentialType,
			TokenHash:           tokenHash,
			IssuedConfigVersion: ms.ConfigVersion,
			ExpiresAt:           expiresAt,
		})
		if err != nil {
			return fmt.Errorf("persist member access credential: %w", err)
		}
		saved = c
		return s.audit.Record(txCtx, &m.CreatorID, &m.MembershipID, "member_access_credential", &c.ID, models.AuditOpCredentialIssued, models.ActorTypeMember, m.ID, map[string]any{
			"credential_type": string(cfg.CredentialType),
			"expires_at":      expiresAt.Format(time.RFC3339),
		})
	})
	if err != nil {
		return nil, err
	}

	return &models.IssuedCredentialResponse{
		Credential:  *saved,
		AccessToken: plaintext,
	}, nil
}

// ValidateToken validates a member Bearer token against stored hash, expiration, revocation,
// member operational status (active + established + not deleted), and current establishment compliance.
func (s *Service) ValidateToken(ctx context.Context, rawToken string) (models.CredentialValidationResult, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return models.CredentialValidationResult{
			Valid:      false,
			ResultCode: models.AuthCodeCredentialInvalid,
			Message:    "missing access token",
		}, nil
	}

	sum := sha256.Sum256([]byte(rawToken))
	tokenHash := hex.EncodeToString(sum[:])

	cred, err := s.creds.FindByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return models.CredentialValidationResult{
				Valid:      false,
				ResultCode: models.AuthCodeCredentialInvalid,
				Message:    "invalid access token",
			}, nil
		}
		return models.CredentialValidationResult{}, err
	}

	if cred.RevokedAt != nil {
		_ = s.auditReject(ctx, cred, models.AuthCodeCredentialRevoked)
		return models.CredentialValidationResult{
			Valid:        false,
			ResultCode:   models.AuthCodeCredentialRevoked,
			Message:      "credential has been revoked",
			CredentialID: cred.ID,
		}, nil
	}

	if !time.Now().UTC().Before(cred.ExpiresAt) {
		_ = s.auditReject(ctx, cred, models.AuthCodeCredentialExpired)
		return models.CredentialValidationResult{
			Valid:        false,
			ResultCode:   models.AuthCodeCredentialExpired,
			Message:      "credential has expired",
			CredentialID: cred.ID,
		}, nil
	}

	m, err := s.members.FindByID(ctx, cred.MemberID)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return models.CredentialValidationResult{
				Valid:      false,
				ResultCode: models.AuthCodeMemberNotFound,
				Message:    "member not found or deleted",
			}, nil
		}
		return models.CredentialValidationResult{}, err
	}

	if m.EstablishmentState != models.EstablishmentStateEstablished {
		_ = s.auditReject(ctx, cred, models.AuthCodeMemberNotEstablished)
		return models.CredentialValidationResult{
			Valid:      false,
			ResultCode: models.AuthCodeMemberNotEstablished,
			Message:    "member is not established",
		}, nil
	}
	if m.Status == models.MemberStatusSuspended {
		_ = s.auditReject(ctx, cred, models.AuthCodeMemberSuspended)
		return models.CredentialValidationResult{
			Valid:      false,
			ResultCode: models.AuthCodeMemberSuspended,
			Message:    "member is suspended",
		}, nil
	}
	if m.Status == models.MemberStatusRevoked {
		_ = s.auditReject(ctx, cred, models.AuthCodeMemberRevoked)
		return models.CredentialValidationResult{
			Valid:      false,
			ResultCode: models.AuthCodeMemberRevoked,
			Message:    "member is revoked",
		}, nil
	}

	prog, err := s.estSvc.EvaluateCompliance(ctx, m)
	if err != nil {
		return models.CredentialValidationResult{}, err
	}
	if prog.NeedsReestablishment || !prog.AllSatisfied {
		code := models.AuthCodeReestablishmentRequired
		msg := "member requires re-establishment"
		for _, dep := range prog.Dependencies {
			if !dep.Satisfied {
				code = models.AuthCodeDependencyUnsatisfied
				msg = dep.Reason
				break
			}
		}
		_ = s.auditReject(ctx, cred, code)
		return models.CredentialValidationResult{
			Valid:      false,
			ResultCode: code,
			Message:    msg,
		}, nil
	}

	if err := s.audit.Record(ctx, &m.CreatorID, &m.MembershipID, "member_access_credential", &cred.ID, models.AuditOpCredentialValidated, models.ActorTypeSystem, "api", nil); err != nil {
		return models.CredentialValidationResult{}, err
	}

	return models.CredentialValidationResult{
		Valid:        true,
		ResultCode:   models.AuthCodeCredentialValid,
		CredentialID: cred.ID,
		MemberID:     m.ID,
		MembershipID: m.MembershipID,
		MemberStatus: m.Status,
		ExpiresAt:    &cred.ExpiresAt,
	}, nil
}

// GetMetadata retrieves non-secret credential metadata for an owned membership.
func (s *Service) GetMetadata(ctx context.Context, creatorID, credentialID string) (*models.MemberAccessCredential, error) {
	cred, err := s.creds.FindByID(ctx, credentialID)
	if err != nil {
		return nil, err
	}
	ms, err := s.memberships.FindByIDIncludeDeleted(ctx, cred.MembershipID, true)
	if err != nil || ms.CreatorID != creatorID {
		return nil, fmt.Errorf("credential not found: %w", models.ErrNotFound)
	}
	return cred, nil
}

// RevokeCredential revokes a single credential independently (idempotent).
func (s *Service) RevokeCredential(ctx context.Context, creatorID, credentialID string) error {
	cred, err := s.GetMetadata(ctx, creatorID, credentialID)
	if err != nil {
		return err
	}
	if cred.RevokedAt != nil {
		return nil
	}
	return s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.creds.Revoke(txCtx, cred.ID); err != nil {
			return err
		}
		return s.audit.Record(txCtx, &creatorID, &cred.MembershipID, "member_access_credential", &cred.ID, models.AuditOpCredentialRevoked, models.ActorTypeCreator, creatorID, map[string]any{
			"member_id": cred.MemberID,
		})
	})
}

func (s *Service) auditReject(ctx context.Context, cred *models.MemberAccessCredential, reason models.AuthResultCode) error {
	return s.audit.Record(ctx, nil, &cred.MembershipID, "member_access_credential", &cred.ID, models.AuditOpCredentialRejected, models.ActorTypeSystem, "api", map[string]any{
		"member_id": cred.MemberID,
		"reason":    string(reason),
	})
}
