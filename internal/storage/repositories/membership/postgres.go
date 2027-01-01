package membership

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"member-base/internal/models"
	"member-base/internal/storage/dbs"
	"member-base/internal/storage/repositories"
)

func (r *MembershipRepository) savePostgres(ctx context.Context, dto SaveMembershipDTO) (*models.Membership, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	id := strings.TrimSpace(dto.ID)
	if id == "" {
		id = uuid.NewString()
	}
	now := time.Now().UTC()

	var ch *string
	if dto.ContactNotificationChannel != nil {
		s := string(*dto.ContactNotificationChannel)
		ch = &s
	}

	var m models.Membership
	var chOut *string
	err := exec.QueryRow(ctx, `
		INSERT INTO memberships (
			id, creator_id, name, description,
			contact_identifier_key, contact_notification_channel,
			active_terms_version, config_version, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, 1, $8, $9)
		RETURNING id, creator_id, name, description,
			contact_identifier_key, contact_notification_channel,
			active_terms_version, config_version, created_at, updated_at, deleted_at
	`, id, dto.CreatorID, dto.Name, dto.Description,
		dto.ContactIdentifierKey, ch, dto.ActiveTermsVersion, now, now).Scan(
		&m.ID, &m.CreatorID, &m.Name, &m.Description,
		&m.ContactIdentifierKey, &chOut,
		&m.ActiveTermsVersion, &m.ConfigVersion, &m.CreatedAt, &m.UpdatedAt, &m.DeletedAt,
	)
	if err != nil {
		return nil, repositories.MapPGError("save membership", err)
	}
	if chOut != nil {
		c := models.NotificationChannel(*chOut)
		m.ContactNotificationChannel = &c
	}
	return &m, nil
}

func (r *MembershipRepository) findByIDPostgres(ctx context.Context, id string, includeDeleted bool) (*models.Membership, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	query := `
		SELECT id, creator_id, name, description,
			contact_identifier_key, contact_notification_channel,
			active_terms_version, config_version, created_at, updated_at, deleted_at
		FROM memberships
		WHERE id = $1
	`
	if !includeDeleted {
		query += " AND deleted_at IS NULL"
	}

	var m models.Membership
	var ch *string
	if err := exec.QueryRow(ctx, query, id).Scan(
		&m.ID, &m.CreatorID, &m.Name, &m.Description,
		&m.ContactIdentifierKey, &ch,
		&m.ActiveTermsVersion, &m.ConfigVersion, &m.CreatedAt, &m.UpdatedAt, &m.DeletedAt,
	); err != nil {
		return nil, repositories.MapPGError("find membership by id", err)
	}
	if ch != nil {
		c := models.NotificationChannel(*ch)
		m.ContactNotificationChannel = &c
	}
	return &m, nil
}

func (r *MembershipRepository) findByFilterPostgres(ctx context.Context, filter MembershipFilter) (*repositories.PaginationDTO[*models.Membership], error) {
	page := filter.Page
	if page <= 0 {
		page = 1
	}
	size := filter.Size
	if size <= 0 {
		size = 20
	}
	if size > 100 {
		size = 100
	}
	offset := (page - 1) * size

	list, total, err := r.listByCreatorPostgres(ctx, filter.CreatorID, size, offset)
	if err != nil {
		return nil, err
	}
	items := make([]*models.Membership, 0, len(list))
	for i := range list {
		m := list[i]
		items = append(items, &m)
	}
	totalPages := int((int64(total) + int64(size) - 1) / int64(size))
	return &repositories.PaginationDTO[*models.Membership]{
		Items: items,
		Meta: repositories.PaginationMeta{
			Total:      int64(total),
			TotalPages: totalPages,
			Page:       page,
			Size:       size,
		},
	}, nil
}

func (r *MembershipRepository) listByCreatorPostgres(ctx context.Context, creatorID string, limit, offset int) ([]models.Membership, int, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, 0, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var total int
	if err := exec.QueryRow(ctx, `
		SELECT COUNT(*) FROM memberships WHERE creator_id = $1 AND deleted_at IS NULL
	`, creatorID).Scan(&total); err != nil {
		return nil, 0, repositories.MapPGError("count memberships", err)
	}

	rows, err := exec.Query(ctx, `
		SELECT id, creator_id, name, description,
			contact_identifier_key, contact_notification_channel,
			active_terms_version, config_version, created_at, updated_at, deleted_at
		FROM memberships
		WHERE creator_id = $1 AND deleted_at IS NULL
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, creatorID, limit, offset)
	if err != nil {
		return nil, 0, repositories.MapPGError("list memberships", err)
	}
	defer rows.Close()

	var out []models.Membership
	for rows.Next() {
		var m models.Membership
		var ch *string
		if err := rows.Scan(
			&m.ID, &m.CreatorID, &m.Name, &m.Description,
			&m.ContactIdentifierKey, &ch,
			&m.ActiveTermsVersion, &m.ConfigVersion, &m.CreatedAt, &m.UpdatedAt, &m.DeletedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("scan membership: %w", err)
		}
		if ch != nil {
			c := models.NotificationChannel(*ch)
			m.ContactNotificationChannel = &c
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate memberships: %w", err)
	}
	return out, total, nil
}

func (r *MembershipRepository) updatePostgres(ctx context.Context, dto SaveMembershipDTO) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var ch *string
	if dto.ContactNotificationChannel != nil {
		s := string(*dto.ContactNotificationChannel)
		ch = &s
	}
	tag, err := exec.Exec(ctx, `
		UPDATE memberships
		SET name = $2,
			description = $3,
			contact_identifier_key = $4,
			contact_notification_channel = $5,
			active_terms_version = $6,
			config_version = config_version + 1,
			updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
	`, dto.ID, dto.Name, dto.Description, dto.ContactIdentifierKey, ch, dto.ActiveTermsVersion)
	if err != nil {
		return repositories.MapPGError("update membership", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("update membership: %w", models.ErrNotFound)
	}
	return nil
}

func (r *MembershipRepository) deletePostgres(ctx context.Context, id string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `
		UPDATE memberships SET deleted_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
	`, id)
	if err != nil {
		return repositories.MapPGError("soft delete membership", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("soft delete membership: %w", models.ErrNotFound)
	}
	return nil
}

func (r *MembershipRepository) restorePostgres(ctx context.Context, id string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	tag, err := exec.Exec(ctx, `
		UPDATE memberships SET deleted_at = NULL, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NOT NULL
	`, id)
	if err != nil {
		return repositories.MapPGError("restore membership", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("restore membership: %w", models.ErrNotFound)
	}
	return nil
}

func (r *MembershipRepository) replaceEstablishmentConfigPostgres(ctx context.Context, membershipID string, identifiers []models.IdentifierRequirement, deps []models.MembershipDependency) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	if _, err := exec.Exec(ctx, `DELETE FROM membership_identifier_requirements WHERE membership_id = $1`, membershipID); err != nil {
		return repositories.MapPGError("clear identifier requirements", err)
	}
	for _, idReq := range identifiers {
		valJSON, err := json.Marshal(idReq.Validators)
		if err != nil {
			return fmt.Errorf("marshal validators: %w", err)
		}
		allowedCountries := idReq.AllowedCountryCodes
		if allowedCountries == nil {
			allowedCountries = []string{}
		}
		countriesJSON, err := json.Marshal(allowedCountries)
		if err != nil {
			return fmt.Errorf("marshal allowed_country_codes: %w", err)
		}
		var cc, dt, ck *string
		if idReq.CountryCode != "" {
			cc = &idReq.CountryCode
		}
		if idReq.DocumentType != "" {
			dt = &idReq.DocumentType
		}
		if idReq.CustomKey != "" {
			ck = &idReq.CustomKey
		}
		reqID := idReq.ID
		if reqID == "" {
			reqID = uuid.NewString()
		}
		if _, err := exec.Exec(ctx, `
			INSERT INTO membership_identifier_requirements (
				id, membership_id, identifier_key, category, country_code, document_type, custom_key, allowed_country_codes, validators
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, reqID, membershipID, idReq.IdentifierKey, string(idReq.Category), cc, dt, ck, countriesJSON, valJSON); err != nil {
			return repositories.MapPGError("insert identifier requirement", err)
		}
	}

	if _, err := exec.Exec(ctx, `DELETE FROM membership_dependencies WHERE membership_id = $1`, membershipID); err != nil {
		return repositories.MapPGError("clear membership dependencies", err)
	}
	for _, dep := range deps {
		authJSON, err := json.Marshal(dep.SelectedAuthenticators)
		if err != nil {
			return fmt.Errorf("marshal selected authenticators: %w", err)
		}
		depID := dep.ID
		if depID == "" {
			depID = uuid.NewString()
		}
		if _, err := exec.Exec(ctx, `
			INSERT INTO membership_dependencies (
				id, membership_id, dependency_membership_id, selected_authenticators
			) VALUES ($1, $2, $3, $4)
		`, depID, membershipID, dep.DependencyMembershipID, authJSON); err != nil {
			return repositories.MapPGError("insert membership dependency", err)
		}
	}
	return nil
}

func (r *MembershipRepository) getEstablishmentConfigPostgres(ctx context.Context, membershipID string) (models.EstablishmentConfig, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return models.EstablishmentConfig{}, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	rows, err := exec.Query(ctx, `
		SELECT id, membership_id, identifier_key, category, country_code, document_type, custom_key, allowed_country_codes, validators, created_at, updated_at
		FROM membership_identifier_requirements
		WHERE membership_id = $1
		ORDER BY created_at ASC, identifier_key ASC
	`, membershipID)
	if err != nil {
		return models.EstablishmentConfig{}, repositories.MapPGError("get identifier requirements", err)
	}
	defer rows.Close()

	var cfg models.EstablishmentConfig
	for rows.Next() {
		var req models.IdentifierRequirement
		var cat string
		var cc, dt, ck *string
		var countriesJSON, valJSON []byte
		if err := rows.Scan(
			&req.ID, &req.MembershipID, &req.IdentifierKey, &cat, &cc, &dt, &ck, &countriesJSON, &valJSON, &req.CreatedAt, &req.UpdatedAt,
		); err != nil {
			return models.EstablishmentConfig{}, fmt.Errorf("scan identifier requirement: %w", err)
		}
		req.Category = models.IdentifierCategory(cat)
		if cc != nil {
			req.CountryCode = *cc
		}
		if dt != nil {
			req.DocumentType = *dt
		}
		if ck != nil {
			req.CustomKey = *ck
		}
		if len(countriesJSON) > 0 {
			if err := json.Unmarshal(countriesJSON, &req.AllowedCountryCodes); err != nil {
				return models.EstablishmentConfig{}, fmt.Errorf("unmarshal allowed_country_codes: %w", err)
			}
		}
		if err := json.Unmarshal(valJSON, &req.Validators); err != nil {
			return models.EstablishmentConfig{}, fmt.Errorf("unmarshal validators: %w", err)
		}
		cfg.Identifiers = append(cfg.Identifiers, req)
	}
	if err := rows.Err(); err != nil {
		return models.EstablishmentConfig{}, fmt.Errorf("iterate identifier requirements: %w", err)
	}

	depRows, err := exec.Query(ctx, `
		SELECT id, membership_id, dependency_membership_id, selected_authenticators, created_at, updated_at
		FROM membership_dependencies
		WHERE membership_id = $1
		ORDER BY created_at ASC
	`, membershipID)
	if err != nil {
		return models.EstablishmentConfig{}, repositories.MapPGError("get membership dependencies", err)
	}
	defer depRows.Close()

	for depRows.Next() {
		var dep models.MembershipDependency
		var authJSON []byte
		if err := depRows.Scan(
			&dep.ID, &dep.MembershipID, &dep.DependencyMembershipID, &authJSON, &dep.CreatedAt, &dep.UpdatedAt,
		); err != nil {
			return models.EstablishmentConfig{}, fmt.Errorf("scan membership dependency: %w", err)
		}
		if err := json.Unmarshal(authJSON, &dep.SelectedAuthenticators); err != nil {
			return models.EstablishmentConfig{}, fmt.Errorf("unmarshal selected authenticators: %w", err)
		}
		cfg.Dependencies = append(cfg.Dependencies, dep)
	}
	if err := depRows.Err(); err != nil {
		return models.EstablishmentConfig{}, fmt.Errorf("iterate membership dependencies: %w", err)
	}
	return cfg, nil
}

func (r *MembershipRepository) replaceAuthenticationConfigPostgres(ctx context.Context, membershipID string, auths []models.AuthenticatorRequirement) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	if _, err := exec.Exec(ctx, `DELETE FROM membership_authenticator_requirements WHERE membership_id = $1`, membershipID); err != nil {
		return repositories.MapPGError("clear authenticator requirements", err)
	}
	for _, a := range auths {
		cfgJSON, err := json.Marshal(a.Config)
		if err != nil {
			return fmt.Errorf("marshal authenticator config: %w", err)
		}
		if a.Config == nil {
			cfgJSON = []byte(`{}`)
		}
		authID := a.ID
		if authID == "" {
			authID = uuid.NewString()
		}
		if _, err := exec.Exec(ctx, `
			INSERT INTO membership_authenticator_requirements (
				id, membership_id, identifier_key, authenticator_type, config
			) VALUES ($1, $2, $3, $4, $5)
		`, authID, membershipID, a.IdentifierKey, string(a.AuthenticatorType), cfgJSON); err != nil {
			return repositories.MapPGError("insert authenticator requirement", err)
		}
	}
	return nil
}

func (r *MembershipRepository) getAuthenticationConfigPostgres(ctx context.Context, membershipID string) (models.AuthenticationConfig, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return models.AuthenticationConfig{}, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	rows, err := exec.Query(ctx, `
		SELECT id, membership_id, identifier_key, authenticator_type, config, created_at, updated_at
		FROM membership_authenticator_requirements
		WHERE membership_id = $1
		ORDER BY created_at ASC, identifier_key ASC
	`, membershipID)
	if err != nil {
		return models.AuthenticationConfig{}, repositories.MapPGError("get authentication config", err)
	}
	defer rows.Close()

	var cfg models.AuthenticationConfig
	for rows.Next() {
		var req models.AuthenticatorRequirement
		var authType string
		var cfgJSON []byte
		if err := rows.Scan(
			&req.ID, &req.MembershipID, &req.IdentifierKey, &authType, &cfgJSON, &req.CreatedAt, &req.UpdatedAt,
		); err != nil {
			return models.AuthenticationConfig{}, fmt.Errorf("scan authenticator requirement: %w", err)
		}
		req.AuthenticatorType = models.AuthenticatorType(authType)
		if len(cfgJSON) > 0 {
			if err := json.Unmarshal(cfgJSON, &req.Config); err != nil {
				return models.AuthenticationConfig{}, fmt.Errorf("unmarshal authenticator config: %w", err)
			}
		}
		cfg.Authenticators = append(cfg.Authenticators, req)
	}
	if err := rows.Err(); err != nil {
		return models.AuthenticationConfig{}, fmt.Errorf("iterate authenticator requirements: %w", err)
	}
	return cfg, nil
}

func (r *MembershipRepository) upsertCredentialIssuanceConfigPostgres(ctx context.Context, cfg models.CredentialIssuanceConfig) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	if cfg.ID == "" {
		cfg.ID = uuid.NewString()
	}
	if _, err := exec.Exec(ctx, `
		INSERT INTO membership_credential_issuance_configs (
			id, membership_id, credential_type, expiration_seconds
		) VALUES ($1, $2, $3, $4)
		ON CONFLICT (membership_id) DO UPDATE SET
			credential_type = EXCLUDED.credential_type,
			expiration_seconds = EXCLUDED.expiration_seconds,
			updated_at = NOW()
	`, cfg.ID, cfg.MembershipID, string(cfg.CredentialType), cfg.ExpirationSeconds); err != nil {
		return repositories.MapPGError("upsert credential issuance config", err)
	}
	return nil
}

func (r *MembershipRepository) deleteCredentialIssuanceConfigPostgres(ctx context.Context, membershipID string) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	if _, err := exec.Exec(ctx, `DELETE FROM membership_credential_issuance_configs WHERE membership_id = $1`, membershipID); err != nil {
		return repositories.MapPGError("delete credential issuance config", err)
	}
	return nil
}

func (r *MembershipRepository) getCredentialIssuanceConfigPostgres(ctx context.Context, membershipID string) (*models.CredentialIssuanceConfig, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	var cfg models.CredentialIssuanceConfig
	var cType string
	err := exec.QueryRow(ctx, `
		SELECT id, membership_id, credential_type, expiration_seconds, created_at, updated_at
		FROM membership_credential_issuance_configs
		WHERE membership_id = $1
	`, membershipID).Scan(
		&cfg.ID, &cfg.MembershipID, &cType, &cfg.ExpirationSeconds, &cfg.CreatedAt, &cfg.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, repositories.MapPGError("get credential issuance config", err)
	}
	cfg.CredentialType = models.CredentialType(cType)
	return &cfg, nil
}

func (r *MembershipRepository) createTermsVersionPostgres(ctx context.Context, terms models.TermsVersion) error {
	pool := r.driver.Postgres
	if pool == nil {
		return fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	if _, err := exec.Exec(ctx, `
		INSERT INTO membership_terms_versions (
			id, membership_id, version, title, content_url, content_hash, created_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, terms.ID, terms.MembershipID, terms.Version, terms.Title, terms.ContentURL, terms.ContentHash, terms.CreatedAt); err != nil {
		return repositories.MapPGError("create terms version", err)
	}
	return nil
}

func (r *MembershipRepository) listTermsVersionsPostgres(ctx context.Context, membershipID string) ([]models.TermsVersion, error) {
	pool := r.driver.Postgres
	if pool == nil {
		return nil, fmt.Errorf("postgres pool is not initialized")
	}
	exec := dbs.GetExecutor(ctx, pool)

	rows, err := exec.Query(ctx, `
		SELECT id, membership_id, version, title, content_url, content_hash, created_at
		FROM membership_terms_versions
		WHERE membership_id = $1
		ORDER BY created_at DESC
	`, membershipID)
	if err != nil {
		return nil, repositories.MapPGError("list terms versions", err)
	}
	defer rows.Close()

	var out []models.TermsVersion
	for rows.Next() {
		var tv models.TermsVersion
		if err := rows.Scan(&tv.ID, &tv.MembershipID, &tv.Version, &tv.Title, &tv.ContentURL, &tv.ContentHash, &tv.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan terms version: %w", err)
		}
		out = append(out, tv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate terms versions: %w", err)
	}
	return out, nil
}
