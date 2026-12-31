package creator

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"member-base/internal/models"
	"member-base/internal/services/audit"
	"member-base/internal/storage/repositories"
	creatorrepo "member-base/internal/storage/repositories/creator"
	credrepo "member-base/internal/storage/repositories/creator_credential"
)

// Service manages creator identities and API credentials.
type Service struct {
	creators    creatorrepo.CreatorStore
	credentials credrepo.CreatorCredentialStore
	txMgr       repositories.TxManager
	audit       *audit.Service
}

// NewService creates a new creator Service.
func NewService(
	creators creatorrepo.CreatorStore,
	credentials credrepo.CreatorCredentialStore,
	txMgr repositories.TxManager,
	auditSvc *audit.Service,
) *Service {
	return &Service{
		creators:    creators,
		credentials: credentials,
		txMgr:       txMgr,
		audit:       auditSvc,
	}
}

// CreateCreator creates a new creator and issues its initial API credential.
func (s *Service) CreateCreator(ctx context.Context, name, initialKeyName string) (models.Creator, models.CreatorCredential, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		verrs := &models.ValidationErrors{}
		verrs.Add("name", "required", "creator name is required")
		return models.Creator{}, models.CreatorCredential{}, "", verrs
	}
	if strings.TrimSpace(initialKeyName) == "" {
		initialKeyName = "default"
	}

	creatorID := uuid.NewString()
	credDTO, plaintext, err := generateCredentialDTO(creatorID, initialKeyName)
	if err != nil {
		return models.Creator{}, models.CreatorCredential{}, "", err
	}

	var savedCreator *models.Creator
	var savedCred *models.CreatorCredential

	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		c, err := s.creators.Save(txCtx, creatorrepo.SaveCreatorDTO{
			ID:     creatorID,
			Name:   name,
			Status: models.CreatorStatusActive,
		})
		if err != nil {
			return fmt.Errorf("create creator: %w", err)
		}
		savedCreator = c

		cred, err := s.credentials.Save(txCtx, credDTO)
		if err != nil {
			return fmt.Errorf("create initial creator credential: %w", err)
		}
		savedCred = cred

		if err := s.audit.Record(txCtx, &c.ID, nil, "creator", &c.ID, models.AuditOpCreatorCreated, models.ActorTypeSystem, "api", map[string]any{
			"creator_name": c.Name,
		}); err != nil {
			return err
		}
		return s.audit.Record(txCtx, &c.ID, nil, "creator_credential", &cred.ID, models.AuditOpCreatorCredentialIssued, models.ActorTypeSystem, "api", map[string]any{
			"key_prefix": cred.KeyPrefix,
			"name":       cred.Name,
		})
	})
	if err != nil {
		return models.Creator{}, models.CreatorCredential{}, "", err
	}
	return *savedCreator, *savedCred, plaintext, nil
}

// GetCreator retrieves a creator by ID.
func (s *Service) GetCreator(ctx context.Context, creatorID string) (models.Creator, error) {
	c, err := s.creators.FindByID(ctx, creatorID)
	if err != nil {
		return models.Creator{}, fmt.Errorf("get creator: %w", err)
	}
	return *c, nil
}

// ValidateAPIKey validates a creator API token and returns the authenticated creator and credential.
func (s *Service) ValidateAPIKey(ctx context.Context, rawToken string) (models.Creator, models.CreatorCredential, error) {
	prefix, secret, ok := parseToken(rawToken)
	if !ok {
		return models.Creator{}, models.CreatorCredential{}, fmt.Errorf("invalid creator credentials: %w", models.ErrUnauthorized)
	}

	cred, err := s.credentials.FindByPrefix(ctx, prefix)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return models.Creator{}, models.CreatorCredential{}, fmt.Errorf("invalid creator credentials: %w", models.ErrUnauthorized)
		}
		return models.Creator{}, models.CreatorCredential{}, fmt.Errorf("lookup creator credential: %w", err)
	}
	if !cred.IsActive() {
		return models.Creator{}, models.CreatorCredential{}, fmt.Errorf("creator credential has been revoked: %w", models.ErrUnauthorized)
	}

	expectedHash, err := hex.DecodeString(cred.KeyHash)
	if err != nil {
		return models.Creator{}, models.CreatorCredential{}, fmt.Errorf("decode credential hash: %w", err)
	}
	actualHash := sha256.Sum256([]byte(secret))
	if subtle.ConstantTimeCompare(expectedHash, actualHash[:]) != 1 {
		return models.Creator{}, models.CreatorCredential{}, fmt.Errorf("invalid creator credentials: %w", models.ErrUnauthorized)
	}

	c, err := s.creators.FindByID(ctx, cred.CreatorID)
	if err != nil {
		if errors.Is(err, models.ErrNotFound) {
			return models.Creator{}, models.CreatorCredential{}, fmt.Errorf("creator account unavailable: %w", models.ErrUnauthorized)
		}
		return models.Creator{}, models.CreatorCredential{}, fmt.Errorf("load creator: %w", err)
	}
	if c.Status != models.CreatorStatusActive || c.DeletedAt != nil {
		return models.Creator{}, models.CreatorCredential{}, fmt.Errorf("creator account inactive: %w", models.ErrUnauthorized)
	}

	if err := s.credentials.TouchLastUsed(ctx, cred.ID); err != nil {
		return models.Creator{}, models.CreatorCredential{}, fmt.Errorf("touch creator credential last_used_at: %w", err)
	}
	return *c, *cred, nil
}

// IssueCredential creates a new API credential for an authenticated creator.
func (s *Service) IssueCredential(ctx context.Context, creatorID, name string) (models.CreatorCredential, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "api-key"
	}
	credDTO, plaintext, err := generateCredentialDTO(creatorID, name)
	if err != nil {
		return models.CreatorCredential{}, "", err
	}

	var savedCred *models.CreatorCredential
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		cred, err := s.credentials.Save(txCtx, credDTO)
		if err != nil {
			return fmt.Errorf("create credential: %w", err)
		}
		savedCred = cred
		return s.audit.Record(txCtx, &creatorID, nil, "creator_credential", &cred.ID, models.AuditOpCreatorCredentialIssued, models.ActorTypeCreator, creatorID, map[string]any{
			"key_prefix": cred.KeyPrefix,
			"name":       cred.Name,
		})
	})
	if err != nil {
		return models.CreatorCredential{}, "", err
	}
	return *savedCred, plaintext, nil
}

// RotateCredential revokes the specified credential (owned by creatorID) and issues a replacement.
func (s *Service) RotateCredential(ctx context.Context, creatorID, credentialID string) (models.CreatorCredential, string, error) {
	existing, err := s.credentials.FindByID(ctx, credentialID)
	if err != nil {
		return models.CreatorCredential{}, "", fmt.Errorf("get credential: %w", err)
	}
	if existing.CreatorID != creatorID {
		return models.CreatorCredential{}, "", fmt.Errorf("credential not found: %w", models.ErrNotFound)
	}

	newDTO, plaintext, err := generateCredentialDTO(creatorID, existing.Name)
	if err != nil {
		return models.CreatorCredential{}, "", err
	}

	var savedCred *models.CreatorCredential
	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.credentials.Revoke(txCtx, existing.ID); err != nil {
			return fmt.Errorf("revoke old credential: %w", err)
		}
		cred, err := s.credentials.Save(txCtx, newDTO)
		if err != nil {
			return fmt.Errorf("create replacement credential: %w", err)
		}
		savedCred = cred
		return s.audit.Record(txCtx, &creatorID, nil, "creator_credential", &cred.ID, models.AuditOpCreatorCredentialRotated, models.ActorTypeCreator, creatorID, map[string]any{
			"revoked_credential_id": existing.ID,
			"new_key_prefix":        cred.KeyPrefix,
		})
	})
	if err != nil {
		return models.CreatorCredential{}, "", err
	}
	return *savedCred, plaintext, nil
}

// RevokeCredential revokes a credential owned by creatorID.
func (s *Service) RevokeCredential(ctx context.Context, creatorID, credentialID string) error {
	existing, err := s.credentials.FindByID(ctx, credentialID)
	if err != nil {
		return fmt.Errorf("get credential: %w", err)
	}
	if existing.CreatorID != creatorID {
		return fmt.Errorf("credential not found: %w", models.ErrNotFound)
	}
	if !existing.IsActive() {
		return nil
	}

	return s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.credentials.Revoke(txCtx, existing.ID); err != nil {
			return fmt.Errorf("revoke credential: %w", err)
		}
		return s.audit.Record(txCtx, &creatorID, nil, "creator_credential", &existing.ID, models.AuditOpCreatorCredentialRevoked, models.ActorTypeCreator, creatorID, map[string]any{
			"key_prefix": existing.KeyPrefix,
		})
	})
}

// ListCredentials lists credentials owned by the creator.
func (s *Service) ListCredentials(ctx context.Context, creatorID string) ([]models.CreatorCredential, error) {
	page, err := s.credentials.FindByFilter(ctx, credrepo.CreatorCredentialFilter{
		CreatorID: creatorID,
		Page:      1,
		Size:      100,
	})
	if err != nil {
		return nil, fmt.Errorf("list credentials: %w", err)
	}
	out := make([]models.CreatorCredential, 0, len(page.Items))
	for _, item := range page.Items {
		out = append(out, *item)
	}
	return out, nil
}

func generateCredentialDTO(creatorID, name string) (credrepo.SaveCreatorCredentialDTO, string, error) {
	prefixBytes := make([]byte, 6)
	if _, err := rand.Read(prefixBytes); err != nil {
		return credrepo.SaveCreatorCredentialDTO{}, "", fmt.Errorf("generate credential prefix: %w", err)
	}
	secretBytes := make([]byte, 24)
	if _, err := rand.Read(secretBytes); err != nil {
		return credrepo.SaveCreatorCredentialDTO{}, "", fmt.Errorf("generate credential secret: %w", err)
	}
	prefix := hex.EncodeToString(prefixBytes)
	secret := hex.EncodeToString(secretBytes)
	sum := sha256.Sum256([]byte(secret))

	dto := credrepo.SaveCreatorCredentialDTO{
		ID:        uuid.NewString(),
		CreatorID: creatorID,
		Name:      name,
		KeyPrefix: prefix,
		KeyHash:   hex.EncodeToString(sum[:]),
	}
	plaintext := fmt.Sprintf("mbc_%s_%s", prefix, secret)
	return dto, plaintext, nil
}

func parseToken(raw string) (prefix, secret string, ok bool) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "mbc_") {
		return "", "", false
	}
	rest := strings.TrimPrefix(raw, "mbc_")
	parts := strings.SplitN(rest, "_", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}
