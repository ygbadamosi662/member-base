package membership

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"member-base/internal/models"
	"member-base/internal/services/audit"
	"member-base/internal/storage/repositories"
	auditrepo "member-base/internal/storage/repositories/audit_event"
	membershiprepo "member-base/internal/storage/repositories/membership"
)

// Service manages creator-owned memberships and their configurations.
type Service struct {
	store      membershiprepo.MembershipStore
	auditStore auditrepo.AuditEventStore
	txMgr      repositories.TxManager
	audit      *audit.Service
}

// NewService creates a new membership Service.
func NewService(
	store membershiprepo.MembershipStore,
	auditStore auditrepo.AuditEventStore,
	txMgr repositories.TxManager,
	auditSvc *audit.Service,
) *Service {
	return &Service{
		store:      store,
		auditStore: auditStore,
		txMgr:      txMgr,
		audit:      auditSvc,
	}
}

// CreateInput holds the parameters to create a new membership.
type CreateInput struct {
	Name               string
	Description        string
	Establishment      models.EstablishmentConfig
	Authentication     *models.AuthenticationConfig
	CredentialIssuance *models.CredentialIssuanceConfig
	ContactIdentifier  *string
}

// CreateMembership creates a new membership owned by creatorID.
func (s *Service) CreateMembership(ctx context.Context, creatorID string, in CreateInput) (models.MembershipConfiguration, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		verrs := &models.ValidationErrors{}
		verrs.Add("name", "required", "membership name is required")
		return models.MembershipConfiguration{}, verrs
	}

	membershipID := uuid.NewString()
	normIDs, err := validateEstablishmentConfig(membershipID, in.Establishment)
	if err != nil {
		return models.MembershipConfiguration{}, err
	}
	if err := s.validateDependenciesExist(ctx, in.Establishment.Dependencies); err != nil {
		return models.MembershipConfiguration{}, err
	}

	var normAuths []models.AuthenticatorRequirement
	if in.Authentication != nil {
		normAuths, err = validateAuthenticationConfig(membershipID, normIDs, *in.Authentication)
		if err != nil {
			return models.MembershipConfiguration{}, err
		}
		if err := validateNoRedundantDependencyAuthenticators(in.Establishment.Dependencies, normAuths); err != nil {
			return models.MembershipConfiguration{}, err
		}
	}

	if in.CredentialIssuance != nil {
		if err := validateCredentialIssuanceConfig(*in.CredentialIssuance); err != nil {
			return models.MembershipConfiguration{}, err
		}
	}

	var contactKey *string
	var contactChannel *models.NotificationChannel
	if in.ContactIdentifier != nil && strings.TrimSpace(*in.ContactIdentifier) != "" {
		cc, err := validateContactIdentifier(normIDs, *in.ContactIdentifier)
		if err != nil {
			return models.MembershipConfiguration{}, err
		}
		contactKey = &cc.IdentifierKey
		contactChannel = &cc.NotificationChannel
	}

	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		m, err := s.store.Save(txCtx, membershiprepo.SaveMembershipDTO{
			ID:                         membershipID,
			CreatorID:                  creatorID,
			Name:                       name,
			Description:                strings.TrimSpace(in.Description),
			ContactIdentifierKey:       contactKey,
			ContactNotificationChannel: contactChannel,
		})
		if err != nil {
			return fmt.Errorf("create membership: %w", err)
		}
		if err := s.store.ReplaceEstablishmentConfig(txCtx, m.ID, normIDs, in.Establishment.Dependencies); err != nil {
			return fmt.Errorf("save establishment config: %w", err)
		}
		if len(normAuths) > 0 {
			if err := s.store.ReplaceAuthenticationConfig(txCtx, m.ID, normAuths); err != nil {
				return fmt.Errorf("save authentication config: %w", err)
			}
		}
		if in.CredentialIssuance != nil {
			cfg := *in.CredentialIssuance
			cfg.ID = uuid.NewString()
			cfg.MembershipID = m.ID
			if err := s.store.UpsertCredentialIssuanceConfig(txCtx, cfg); err != nil {
				return fmt.Errorf("save credential issuance config: %w", err)
			}
		}
		return s.audit.Record(txCtx, &creatorID, &m.ID, "membership", &m.ID, models.AuditOpMembershipCreated, models.ActorTypeCreator, creatorID, map[string]any{
			"name":             m.Name,
			"identifier_count": len(normIDs),
			"dependency_count": len(in.Establishment.Dependencies),
		})
	})
	if err != nil {
		return models.MembershipConfiguration{}, err
	}

	return s.GetMembershipConfiguration(ctx, creatorID, membershipID)
}

// GetMembership retrieves an active membership owned by creatorID.
func (s *Service) GetMembership(ctx context.Context, creatorID, membershipID string) (models.Membership, error) {
	m, err := s.store.FindByIDIncludeDeleted(ctx, membershipID, false)
	if err != nil {
		return models.Membership{}, err
	}
	if m.CreatorID != creatorID {
		return models.Membership{}, fmt.Errorf("membership not found: %w", models.ErrNotFound)
	}
	return *m, nil
}

// ListMemberships lists active memberships owned by creatorID with bounded pagination.
func (s *Service) ListMemberships(ctx context.Context, creatorID string, limit, offset int) ([]models.Membership, int, error) {
	limit, offset = normalizePagination(limit, offset)
	return s.store.ListByCreator(ctx, creatorID, limit, offset)
}

// UpdateMembership updates a membership's name and description.
func (s *Service) UpdateMembership(ctx context.Context, creatorID, membershipID, name, description string) (models.Membership, error) {
	m, err := s.GetMembership(ctx, creatorID, membershipID)
	if err != nil {
		return models.Membership{}, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		verrs := &models.ValidationErrors{}
		verrs.Add("name", "required", "membership name is required")
		return models.Membership{}, verrs
	}

	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.store.Update(txCtx, membershiprepo.SaveMembershipDTO{
			ID:                         m.ID,
			CreatorID:                  m.CreatorID,
			Name:                       name,
			Description:                strings.TrimSpace(description),
			ContactIdentifierKey:       m.ContactIdentifierKey,
			ContactNotificationChannel: m.ContactNotificationChannel,
			ActiveTermsVersion:         m.ActiveTermsVersion,
		}); err != nil {
			return fmt.Errorf("update membership: %w", err)
		}
		return s.audit.Record(txCtx, &creatorID, &m.ID, "membership", &m.ID, models.AuditOpMembershipUpdated, models.ActorTypeCreator, creatorID, map[string]any{
			"name": name,
		})
	})
	if err != nil {
		return models.Membership{}, err
	}
	return s.GetMembership(ctx, creatorID, membershipID)
}

// GetMembershipConfiguration returns the full configuration for an owned membership.
func (s *Service) GetMembershipConfiguration(ctx context.Context, creatorID, membershipID string) (models.MembershipConfiguration, error) {
	m, err := s.GetMembership(ctx, creatorID, membershipID)
	if err != nil {
		return models.MembershipConfiguration{}, err
	}
	est, err := s.store.GetEstablishmentConfig(ctx, m.ID)
	if err != nil {
		return models.MembershipConfiguration{}, fmt.Errorf("get establishment config: %w", err)
	}
	auth, err := s.store.GetAuthenticationConfig(ctx, m.ID)
	if err != nil {
		return models.MembershipConfiguration{}, fmt.Errorf("get authentication config: %w", err)
	}
	cred, err := s.store.GetCredentialIssuanceConfig(ctx, m.ID)
	if err != nil {
		return models.MembershipConfiguration{}, fmt.Errorf("get credential issuance config: %w", err)
	}
	terms, err := s.store.ListTermsVersions(ctx, m.ID)
	if err != nil {
		return models.MembershipConfiguration{}, fmt.Errorf("list terms versions: %w", err)
	}

	var contactCfg *models.ContactIdentifierConfig
	if m.ContactIdentifierKey != nil && m.ContactNotificationChannel != nil {
		contactCfg = &models.ContactIdentifierConfig{
			IdentifierKey:       *m.ContactIdentifierKey,
			NotificationChannel: *m.ContactNotificationChannel,
		}
	}

	return models.MembershipConfiguration{
		Membership:         m,
		Establishment:      est,
		Authentication:     auth,
		CredentialIssuance: cred,
		ContactIdentifier:  contactCfg,
		Terms:              terms,
	}, nil
}

// UpdateEstablishmentConfig replaces the membership's establishment configuration atomically.
func (s *Service) UpdateEstablishmentConfig(ctx context.Context, creatorID, membershipID string, cfg models.EstablishmentConfig) (models.EstablishmentConfig, error) {
	m, err := s.GetMembership(ctx, creatorID, membershipID)
	if err != nil {
		return models.EstablishmentConfig{}, err
	}

	normIDs, err := validateEstablishmentConfig(m.ID, cfg)
	if err != nil {
		return models.EstablishmentConfig{}, err
	}
	if err := s.validateDependenciesExist(ctx, cfg.Dependencies); err != nil {
		return models.EstablishmentConfig{}, err
	}

	newKeys := make(map[string]struct{}, len(normIDs))
	for _, idReq := range normIDs {
		newKeys[idReq.IdentifierKey] = struct{}{}
	}
	if m.ContactIdentifierKey != nil {
		if _, ok := newKeys[*m.ContactIdentifierKey]; !ok {
			return models.EstablishmentConfig{}, fmt.Errorf("%w: cannot remove identifier %q while it is configured as the contact identifier", models.ErrValidation, *m.ContactIdentifierKey)
		}
	}

	authCfg, err := s.store.GetAuthenticationConfig(ctx, m.ID)
	if err != nil {
		return models.EstablishmentConfig{}, fmt.Errorf("get authentication config: %w", err)
	}
	for _, a := range authCfg.Authenticators {
		if _, ok := newKeys[a.IdentifierKey]; !ok {
			return models.EstablishmentConfig{}, fmt.Errorf("%w: cannot remove identifier %q while authenticator %q is bound to it", models.ErrValidation, a.IdentifierKey, a.AuthenticatorType)
		}
	}
	if err := validateNoRedundantDependencyAuthenticators(cfg.Dependencies, authCfg.Authenticators); err != nil {
		return models.EstablishmentConfig{}, err
	}

	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.store.ReplaceEstablishmentConfig(txCtx, m.ID, normIDs, cfg.Dependencies); err != nil {
			return fmt.Errorf("replace establishment config: %w", err)
		}
		if err := s.store.Update(txCtx, toSaveDTO(m)); err != nil {
			return fmt.Errorf("bump membership config version: %w", err)
		}
		return s.audit.Record(txCtx, &creatorID, &m.ID, "membership_establishment_config", &m.ID, models.AuditOpEstablishmentConfigUpdated, models.ActorTypeCreator, creatorID, map[string]any{
			"identifier_count": len(normIDs),
			"dependency_count": len(cfg.Dependencies),
		})
	})
	if err != nil {
		return models.EstablishmentConfig{}, err
	}

	return s.store.GetEstablishmentConfig(ctx, m.ID)
}

// UpdateAuthenticationConfig replaces the membership's authentication configuration atomically.
func (s *Service) UpdateAuthenticationConfig(ctx context.Context, creatorID, membershipID string, cfg models.AuthenticationConfig) (models.AuthenticationConfig, error) {
	m, err := s.GetMembership(ctx, creatorID, membershipID)
	if err != nil {
		return models.AuthenticationConfig{}, err
	}
	estCfg, err := s.store.GetEstablishmentConfig(ctx, m.ID)
	if err != nil {
		return models.AuthenticationConfig{}, fmt.Errorf("get establishment config: %w", err)
	}
	normAuths, err := validateAuthenticationConfig(m.ID, estCfg.Identifiers, cfg)
	if err != nil {
		return models.AuthenticationConfig{}, err
	}
	if err := validateNoRedundantDependencyAuthenticators(estCfg.Dependencies, normAuths); err != nil {
		return models.AuthenticationConfig{}, err
	}

	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.store.ReplaceAuthenticationConfig(txCtx, m.ID, normAuths); err != nil {
			return fmt.Errorf("replace authentication config: %w", err)
		}
		if err := s.store.Update(txCtx, toSaveDTO(m)); err != nil {
			return fmt.Errorf("bump membership config version: %w", err)
		}
		return s.audit.Record(txCtx, &creatorID, &m.ID, "membership_authentication_config", &m.ID, models.AuditOpAuthenticationConfigUpdated, models.ActorTypeCreator, creatorID, map[string]any{
			"authenticator_count": len(normAuths),
		})
	})
	if err != nil {
		return models.AuthenticationConfig{}, err
	}

	return s.store.GetAuthenticationConfig(ctx, m.ID)
}

// UpdateCredentialIssuanceConfig sets or updates the optional credential issuance configuration.
func (s *Service) UpdateCredentialIssuanceConfig(ctx context.Context, creatorID, membershipID string, cfg models.CredentialIssuanceConfig) (models.CredentialIssuanceConfig, error) {
	m, err := s.GetMembership(ctx, creatorID, membershipID)
	if err != nil {
		return models.CredentialIssuanceConfig{}, err
	}
	if err := validateCredentialIssuanceConfig(cfg); err != nil {
		return models.CredentialIssuanceConfig{}, err
	}
	cfg.MembershipID = m.ID

	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.store.UpsertCredentialIssuanceConfig(txCtx, cfg); err != nil {
			return fmt.Errorf("upsert credential issuance config: %w", err)
		}
		if err := s.store.Update(txCtx, toSaveDTO(m)); err != nil {
			return fmt.Errorf("bump membership config version: %w", err)
		}
		return s.audit.Record(txCtx, &creatorID, &m.ID, "membership_credential_issuance_config", &m.ID, models.AuditOpCredentialConfigUpdated, models.ActorTypeCreator, creatorID, map[string]any{
			"credential_type":    string(cfg.CredentialType),
			"expiration_seconds": cfg.ExpirationSeconds,
		})
	})
	if err != nil {
		return models.CredentialIssuanceConfig{}, err
	}
	res, err := s.store.GetCredentialIssuanceConfig(ctx, m.ID)
	if err != nil {
		return models.CredentialIssuanceConfig{}, err
	}
	if res == nil {
		return models.CredentialIssuanceConfig{}, fmt.Errorf("credential issuance config missing after upsert: %w", models.ErrNotFound)
	}
	return *res, nil
}

// RemoveCredentialIssuanceConfig removes the optional credential issuance configuration.
func (s *Service) RemoveCredentialIssuanceConfig(ctx context.Context, creatorID, membershipID string) error {
	m, err := s.GetMembership(ctx, creatorID, membershipID)
	if err != nil {
		return err
	}
	return s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.store.DeleteCredentialIssuanceConfig(txCtx, m.ID); err != nil {
			return fmt.Errorf("delete credential issuance config: %w", err)
		}
		if err := s.store.Update(txCtx, toSaveDTO(m)); err != nil {
			return fmt.Errorf("bump membership config version: %w", err)
		}
		return s.audit.Record(txCtx, &creatorID, &m.ID, "membership_credential_issuance_config", &m.ID, models.AuditOpCredentialConfigRemoved, models.ActorTypeCreator, creatorID, nil)
	})
}

// UpdateContactIdentifier sets or clears the membership's contact identifier configuration.
func (s *Service) UpdateContactIdentifier(ctx context.Context, creatorID, membershipID string, identifierKey *string) (*models.ContactIdentifierConfig, error) {
	m, err := s.GetMembership(ctx, creatorID, membershipID)
	if err != nil {
		return nil, err
	}

	var result *models.ContactIdentifierConfig
	if identifierKey == nil || strings.TrimSpace(*identifierKey) == "" {
		m.ContactIdentifierKey = nil
		m.ContactNotificationChannel = nil
	} else {
		estCfg, err := s.store.GetEstablishmentConfig(ctx, m.ID)
		if err != nil {
			return nil, fmt.Errorf("get establishment config: %w", err)
		}
		cc, err := validateContactIdentifier(estCfg.Identifiers, *identifierKey)
		if err != nil {
			return nil, err
		}
		m.ContactIdentifierKey = &cc.IdentifierKey
		m.ContactNotificationChannel = &cc.NotificationChannel
		result = &cc
	}

	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.store.Update(txCtx, toSaveDTO(m)); err != nil {
			return fmt.Errorf("update membership contact identifier: %w", err)
		}
		meta := map[string]any{"cleared": result == nil}
		if result != nil {
			meta["identifier_key"] = result.IdentifierKey
			meta["notification_channel"] = string(result.NotificationChannel)
		}
		return s.audit.Record(txCtx, &creatorID, &m.ID, "membership_contact_identifier", &m.ID, models.AuditOpContactIdentifierUpdated, models.ActorTypeCreator, creatorID, meta)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// PublishTermsVersion creates a new version of terms & conditions and sets it as the active version.
func (s *Service) PublishTermsVersion(ctx context.Context, creatorID, membershipID, version, title, contentURL, contentHash string) (models.TermsVersion, error) {
	m, err := s.GetMembership(ctx, creatorID, membershipID)
	if err != nil {
		return models.TermsVersion{}, err
	}
	version = strings.TrimSpace(version)
	title = strings.TrimSpace(title)
	verrs := &models.ValidationErrors{}
	if version == "" {
		verrs.Add("version", "required", "terms version is required")
	}
	if title == "" {
		verrs.Add("title", "required", "terms title is required")
	}
	if verrs.HasErrors() {
		return models.TermsVersion{}, verrs
	}

	tv := models.TermsVersion{
		ID:           uuid.NewString(),
		MembershipID: m.ID,
		Version:      version,
		Title:        title,
		ContentURL:   strings.TrimSpace(contentURL),
		ContentHash:  strings.TrimSpace(contentHash),
		CreatedAt:    time.Now().UTC(),
	}
	m.ActiveTermsVersion = &tv.Version

	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.store.CreateTermsVersion(txCtx, tv); err != nil {
			return fmt.Errorf("create terms version: %w", err)
		}
		if err := s.store.Update(txCtx, toSaveDTO(m)); err != nil {
			return fmt.Errorf("update active terms version: %w", err)
		}
		return s.audit.Record(txCtx, &creatorID, &m.ID, "membership_terms", &tv.ID, models.AuditOpTermsVersionPublished, models.ActorTypeCreator, creatorID, map[string]any{
			"version": tv.Version,
			"title":   tv.Title,
		})
	})
	if err != nil {
		return models.TermsVersion{}, err
	}
	return tv, nil
}

// ListTermsVersions lists all published terms versions for an owned membership.
func (s *Service) ListTermsVersions(ctx context.Context, creatorID, membershipID string) ([]models.TermsVersion, error) {
	if _, err := s.GetMembership(ctx, creatorID, membershipID); err != nil {
		return nil, err
	}
	return s.store.ListTermsVersions(ctx, membershipID)
}

// SoftDeleteMembership soft-deletes an owned membership.
func (s *Service) SoftDeleteMembership(ctx context.Context, creatorID, membershipID string) error {
	m, err := s.GetMembership(ctx, creatorID, membershipID)
	if err != nil {
		return err
	}
	return s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.store.Delete(txCtx, m.ID); err != nil {
			return fmt.Errorf("soft delete membership: %w", err)
		}
		return s.audit.Record(txCtx, &creatorID, &m.ID, "membership", &m.ID, models.AuditOpMembershipDeleted, models.ActorTypeCreator, creatorID, map[string]any{
			"name": m.Name,
		})
	})
}

// RestoreMembership restores a soft-deleted membership owned by creatorID.
func (s *Service) RestoreMembership(ctx context.Context, creatorID, membershipID string) (models.Membership, error) {
	m, err := s.store.FindByIDIncludeDeleted(ctx, membershipID, true)
	if err != nil {
		return models.Membership{}, err
	}
	if m.CreatorID != creatorID {
		return models.Membership{}, fmt.Errorf("membership not found: %w", models.ErrNotFound)
	}
	if m.DeletedAt == nil {
		return *m, nil
	}

	err = s.txMgr.RunInTx(ctx, func(txCtx context.Context) error {
		if err := s.store.Restore(txCtx, m.ID); err != nil {
			return fmt.Errorf("restore membership: %w", err)
		}
		return s.audit.Record(txCtx, &creatorID, &m.ID, "membership", &m.ID, models.AuditOpMembershipRestored, models.ActorTypeCreator, creatorID, map[string]any{
			"name": m.Name,
		})
	})
	if err != nil {
		return models.Membership{}, err
	}
	return s.GetMembership(ctx, creatorID, membershipID)
}

// ListSelectableDependencyAuthenticators returns authenticators configured on dependencyMembershipID
// excluding any authenticator already configured directly on membershipID (preventing redundant prompts).
func (s *Service) ListSelectableDependencyAuthenticators(ctx context.Context, creatorID, membershipID, dependencyMembershipID string) ([]models.AuthenticatorRequirement, error) {
	if _, err := s.GetMembership(ctx, creatorID, membershipID); err != nil {
		return nil, err
	}
	if _, err := s.store.FindByIDIncludeDeleted(ctx, dependencyMembershipID, false); err != nil {
		return nil, fmt.Errorf("%w: dependency membership %s not found", models.ErrNotFound, dependencyMembershipID)
	}
	directCfg, err := s.store.GetAuthenticationConfig(ctx, membershipID)
	if err != nil {
		return nil, fmt.Errorf("load direct authentication config: %w", err)
	}
	directSet := make(map[models.AuthenticatorType]struct{}, len(directCfg.Authenticators))
	for _, a := range directCfg.Authenticators {
		directSet[a.AuthenticatorType] = struct{}{}
	}
	depCfg, err := s.store.GetAuthenticationConfig(ctx, dependencyMembershipID)
	if err != nil {
		return nil, fmt.Errorf("load dependency authentication config: %w", err)
	}
	var selectable []models.AuthenticatorRequirement
	for _, a := range depCfg.Authenticators {
		if _, redundant := directSet[a.AuthenticatorType]; !redundant {
			selectable = append(selectable, a)
		}
	}
	return selectable, nil
}

// ListAuditEvents lists immutable audit events for a membership owned by creatorID.
func (s *Service) ListAuditEvents(ctx context.Context, creatorID, membershipID string, limit, offset int) ([]models.AuditEvent, int, error) {
	m, err := s.store.FindByIDIncludeDeleted(ctx, membershipID, true)
	if err != nil {
		return nil, 0, err
	}
	if m.CreatorID != creatorID {
		return nil, 0, fmt.Errorf("membership not found: %w", models.ErrNotFound)
	}
	limit, offset = normalizePagination(limit, offset)
	return s.auditStore.ListByMembership(ctx, creatorID, membershipID, limit, offset)
}

func toSaveDTO(m models.Membership) membershiprepo.SaveMembershipDTO {
	return membershiprepo.SaveMembershipDTO{
		ID:                         m.ID,
		CreatorID:                  m.CreatorID,
		Name:                       m.Name,
		Description:                m.Description,
		ContactIdentifierKey:       m.ContactIdentifierKey,
		ContactNotificationChannel: m.ContactNotificationChannel,
		ActiveTermsVersion:         m.ActiveTermsVersion,
	}
}

func (s *Service) validateDependenciesExist(ctx context.Context, deps []models.MembershipDependency) error {
	for _, dep := range deps {
		target, err := s.store.FindByIDIncludeDeleted(ctx, dep.DependencyMembershipID, false)
		if err != nil || target.DeletedAt != nil {
			return fmt.Errorf("%w: dependency membership %s does not exist or is inactive", models.ErrValidation, dep.DependencyMembershipID)
		}
		if len(dep.SelectedAuthenticators) > 0 {
			authCfg, err := s.store.GetAuthenticationConfig(ctx, dep.DependencyMembershipID)
			if err != nil {
				return fmt.Errorf("load dependency membership authentication config: %w", err)
			}
			configured := make(map[models.AuthenticatorType]struct{}, len(authCfg.Authenticators))
			for _, a := range authCfg.Authenticators {
				configured[a.AuthenticatorType] = struct{}{}
			}
			for _, sel := range dep.SelectedAuthenticators {
				if _, ok := configured[sel]; !ok {
					return fmt.Errorf("%w: selected authenticator %q is not configured on dependency membership %s", models.ErrValidation, sel, dep.DependencyMembershipID)
				}
			}
		}
	}
	return nil
}

func validateEstablishmentConfig(membershipID string, cfg models.EstablishmentConfig) ([]models.IdentifierRequirement, error) {
	if len(cfg.Identifiers) == 0 {
		return nil, fmt.Errorf("%w: at least one unique identifier must be configured", models.ErrValidation)
	}

	seenKeys := make(map[string]struct{}, len(cfg.Identifiers))
	normalized := make([]models.IdentifierRequirement, 0, len(cfg.Identifiers))

	for _, req := range cfg.Identifiers {
		key, err := models.CanonicalIdentifierKeyWithCustom(req.Category, req.CountryCode, req.DocumentType, req.CustomKey)
		if err != nil {
			return nil, err
		}
		if _, dup := seenKeys[key]; dup {
			return nil, fmt.Errorf("%w: duplicate identifier requirement %q", models.ErrValidation, key)
		}
		seenKeys[key] = struct{}{}

		seenValidators := make(map[models.ValidatorType]struct{}, len(req.Validators))
		for _, v := range req.Validators {
			if !models.IsValidatorSupportedForCategory(req.Category, v.Type) {
				return nil, fmt.Errorf("%w: validator %q is not supported for identifier category %q", models.ErrValidation, v.Type, req.Category)
			}
			if _, dup := seenValidators[v.Type]; dup {
				return nil, fmt.Errorf("%w: duplicate validator %q for identifier %q", models.ErrValidation, v.Type, key)
			}
			seenValidators[v.Type] = struct{}{}
		}

		if req.Category == models.IdentifierCategoryPhone {
			codes, err := models.ValidateAllowedCountryCodes(req.AllowedCountryCodes)
			if err != nil {
				return nil, err
			}
			req.AllowedCountryCodes = codes
		} else if len(req.AllowedCountryCodes) > 0 {
			return nil, fmt.Errorf("%w: allowed_country_codes is only supported for phone identifiers", models.ErrValidation)
		}

		req.IdentifierKey = key
		req.MembershipID = membershipID
		if req.Category == models.IdentifierCategoryIdentityDocument {
			req.CountryCode = strings.ToUpper(strings.TrimSpace(req.CountryCode))
			req.DocumentType = strings.ToLower(strings.TrimSpace(req.DocumentType))
		}
		if req.Category == models.IdentifierCategoryCustom {
			req.CustomKey = strings.ToLower(strings.TrimSpace(req.CustomKey))
			hasCustomValidator := false
			for _, v := range req.Validators {
				if v.Type == models.ValidatorCustomExternal {
					hasCustomValidator = true
					break
				}
			}
			if !hasCustomValidator {
				return nil, fmt.Errorf("%w: custom identifier %q requires the custom_external validator", models.ErrValidation, key)
			}
		}
		normalized = append(normalized, req)
	}

	seenDeps := make(map[string]struct{}, len(cfg.Dependencies))
	for _, dep := range cfg.Dependencies {
		if strings.TrimSpace(dep.DependencyMembershipID) == "" {
			return nil, fmt.Errorf("%w: dependency_membership_id is required", models.ErrValidation)
		}
		if dep.DependencyMembershipID == membershipID {
			return nil, fmt.Errorf("%w: a membership cannot depend on itself", models.ErrValidation)
		}
		if _, dup := seenDeps[dep.DependencyMembershipID]; dup {
			return nil, fmt.Errorf("%w: duplicate dependency membership %s", models.ErrValidation, dep.DependencyMembershipID)
		}
		seenDeps[dep.DependencyMembershipID] = struct{}{}

		seenAuth := make(map[models.AuthenticatorType]struct{}, len(dep.SelectedAuthenticators))
		for _, auth := range dep.SelectedAuthenticators {
			if !models.IsValidAuthenticatorType(auth) {
				return nil, fmt.Errorf("%w: unsupported dependency authenticator %q", models.ErrValidation, auth)
			}
			if _, dup := seenAuth[auth]; dup {
				return nil, fmt.Errorf("%w: duplicate selected authenticator %q on dependency %s", models.ErrValidation, auth, dep.DependencyMembershipID)
			}
			seenAuth[auth] = struct{}{}
		}
	}

	return normalized, nil
}

func validateAuthenticationConfig(membershipID string, configuredIdentifiers []models.IdentifierRequirement, cfg models.AuthenticationConfig) ([]models.AuthenticatorRequirement, error) {
	idByKey := make(map[string]models.IdentifierRequirement, len(configuredIdentifiers))
	for _, id := range configuredIdentifiers {
		idByKey[id.IdentifierKey] = id
	}

	seenPairs := make(map[string]struct{}, len(cfg.Authenticators))
	normalized := make([]models.AuthenticatorRequirement, 0, len(cfg.Authenticators))

	for _, auth := range cfg.Authenticators {
		key := strings.TrimSpace(auth.IdentifierKey)
		idReq, ok := idByKey[key]
		if !ok {
			return nil, fmt.Errorf("%w: authenticator references unconfigured identifier %q", models.ErrValidation, key)
		}
		if !models.IsAuthenticatorSupportedForCategory(idReq.Category, auth.AuthenticatorType) {
			return nil, fmt.Errorf("%w: authenticator %q is not supported for identifier %q", models.ErrValidation, auth.AuthenticatorType, key)
		}
		pairKey := key + "::" + string(auth.AuthenticatorType)
		if _, dup := seenPairs[pairKey]; dup {
			return nil, fmt.Errorf("%w: duplicate authenticator %q for identifier %q", models.ErrValidation, auth.AuthenticatorType, key)
		}
		seenPairs[pairKey] = struct{}{}

		auth.MembershipID = membershipID
		auth.IdentifierKey = key
		normalized = append(normalized, auth)
	}

	return normalized, nil
}

func validateNoRedundantDependencyAuthenticators(deps []models.MembershipDependency, directAuths []models.AuthenticatorRequirement) error {
	if len(deps) == 0 || len(directAuths) == 0 {
		return nil
	}
	directSet := make(map[models.AuthenticatorType]struct{}, len(directAuths))
	for _, a := range directAuths {
		directSet[a.AuthenticatorType] = struct{}{}
	}
	for _, dep := range deps {
		for _, sel := range dep.SelectedAuthenticators {
			if _, exists := directSet[sel]; exists {
				return fmt.Errorf("%w: authenticator %q is already configured directly on this membership and cannot be redundantly inherited from dependency %s", models.ErrValidation, sel, dep.DependencyMembershipID)
			}
		}
	}
	return nil
}

func validateCredentialIssuanceConfig(cfg models.CredentialIssuanceConfig) error {
	if cfg.CredentialType != models.CredentialTypeOpaqueAccessToken {
		return fmt.Errorf("%w: unsupported credential_type %q", models.ErrValidation, cfg.CredentialType)
	}
	if cfg.ExpirationSeconds < models.MinCredentialExpirationSeconds || cfg.ExpirationSeconds > models.MaxCredentialExpirationSeconds {
		return fmt.Errorf("%w: expiration_seconds must be between %d and %d", models.ErrValidation, models.MinCredentialExpirationSeconds, models.MaxCredentialExpirationSeconds)
	}
	return nil
}

func validateContactIdentifier(configuredIdentifiers []models.IdentifierRequirement, identifierKey string) (models.ContactIdentifierConfig, error) {
	key := strings.TrimSpace(identifierKey)
	for _, id := range configuredIdentifiers {
		if id.IdentifierKey == key {
			ch, ok := models.NotificationChannelForCategory(id.Category)
			if !ok {
				return models.ContactIdentifierConfig{}, fmt.Errorf("%w: identifier %q does not support notifications", models.ErrValidation, key)
			}
			return models.ContactIdentifierConfig{
				IdentifierKey:       key,
				NotificationChannel: ch,
			}, nil
		}
	}
	return models.ContactIdentifierConfig{}, fmt.Errorf("%w: contact identifier %q is not configured for this membership", models.ErrValidation, key)
}

func normalizePagination(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}
