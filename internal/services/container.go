package services

import (
	"context"
	"fmt"

	"member-base/internal/config"
	"member-base/internal/providers"
	"member-base/internal/services/audit"
	"member-base/internal/services/authentication"
	"member-base/internal/services/creator"
	"member-base/internal/services/credential"
	"member-base/internal/services/discovery"
	"member-base/internal/services/establishment"
	"member-base/internal/services/establishment_url"
	"member-base/internal/services/member"
	"member-base/internal/services/membership"
	"member-base/internal/storage"
	"member-base/internal/storage/repositories"
	auditrepo "member-base/internal/storage/repositories/audit_event"
	attemptrepo "member-base/internal/storage/repositories/auth_attempt"
	authrepo "member-base/internal/storage/repositories/authenticator_enrollment"
	creatorrepo "member-base/internal/storage/repositories/creator"
	credrepo "member-base/internal/storage/repositories/creator_credential"
	urlrepo "member-base/internal/storage/repositories/establishment_url"
	memberrepo "member-base/internal/storage/repositories/member"
	memcredrepo "member-base/internal/storage/repositories/member_credential"
	idrepo "member-base/internal/storage/repositories/member_identifier"
	membershiprepo "member-base/internal/storage/repositories/membership"
	reestrepo "member-base/internal/storage/repositories/reestablishment_token"
	termsrepo "member-base/internal/storage/repositories/terms_acceptance"
	taskrepo "member-base/internal/storage/repositories/validation_task"
)

// Container wires all domain services and infrastructure providers.
type Container struct {
	Audit            *audit.Service
	Creator          *creator.Service
	Membership       *membership.Service
	Establishment    *establishment.Service
	Member           *member.Service
	Credential       *credential.Service
	Authentication   *authentication.Service
	Discovery        *discovery.Service
	EstablishmentURL *establishment_url.Service
}

// NewContainer initializes repositories and domain services from the active storage driver and config.
func NewContainer(_ context.Context, driver *storage.Driver, cfg config.Config) (*Container, error) {
	if driver == nil {
		return nil, fmt.Errorf("storage driver is not initialized")
	}

	txMgr, err := repositories.NewTxManager(driver)
	if err != nil {
		return nil, fmt.Errorf("init tx manager: %w", err)
	}
	creators, err := creatorrepo.NewCreatorRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("init creator repository: %w", err)
	}
	creds, err := credrepo.NewCreatorCredentialRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("init creator credential repository: %w", err)
	}
	memberships, err := membershiprepo.NewMembershipRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("init membership repository: %w", err)
	}
	audits, err := auditrepo.NewAuditEventRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("init audit repository: %w", err)
	}
	members, err := memberrepo.NewMemberRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("init member repository: %w", err)
	}
	identifiers, err := idrepo.NewMemberIdentifierRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("init member identifier repository: %w", err)
	}
	tasks, err := taskrepo.NewValidationTaskRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("init validation task repository: %w", err)
	}
	enrollments, err := authrepo.NewAuthenticatorEnrollmentRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("init authenticator enrollment repository: %w", err)
	}
	terms, err := termsrepo.NewTermsAcceptanceRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("init terms acceptance repository: %w", err)
	}
	reestTokens, err := reestrepo.NewReestablishmentTokenRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("init reestablishment token repository: %w", err)
	}
	attempts, err := attemptrepo.NewAuthAttemptRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("init auth attempt repository: %w", err)
	}
	memberCreds, err := memcredrepo.NewMemberCredentialRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("init member credential repository: %w", err)
	}
	estURLs, err := urlrepo.NewEstablishmentURLRepository(driver)
	if err != nil {
		return nil, fmt.Errorf("init establishment url repository: %w", err)
	}

	var notifier establishment.ChallengeNotifier
	if cfg.SMTPHost != "" {
		smtpNotifier, err := providers.NewSMTPNotifier(providers.SMTPConfig{
			Host:          cfg.SMTPHost,
			Port:          cfg.SMTPPort,
			Username:      cfg.SMTPUsername,
			Password:      cfg.SMTPPassword,
			From:          cfg.SMTPFrom,
			VerifyBaseURL: cfg.EmailVerifyBaseURL,
		})
		if err != nil {
			return nil, fmt.Errorf("init smtp notifier: %w", err)
		}
		notifier = smtpNotifier
	}

	var googleVerifier establishment.GoogleTokenVerifier
	if cfg.GoogleClientID != "" {
		googleVerifier = providers.NewGoogleOIDCVerifier(cfg.GoogleClientID)
	}

	auditSvc := audit.NewService(audits)
	creatorSvc := creator.NewService(creators, creds, txMgr, auditSvc)
	membershipSvc := membership.NewService(memberships, audits, txMgr, auditSvc)
	estSvc := establishment.NewService(members, identifiers, tasks, enrollments, terms, reestTokens, memberships, txMgr, auditSvc, cfg.TOTPEncryptionKey)
	estSvc.SetProviders(notifier, googleVerifier)
	memberSvc := member.NewService(members, identifiers, memberships, audits, estSvc, txMgr, auditSvc)
	credSvc := credential.NewService(memberCreds, members, memberships, estSvc, txMgr, auditSvc)
	authSvc := authentication.NewService(attempts, members, identifiers, enrollments, memberships, estSvc, credSvc, txMgr, auditSvc, notifier, googleVerifier, cfg.TOTPEncryptionKey)
	discoverySvc := discovery.NewService(identifiers, auditSvc)
	estURLSvc := establishment_url.NewService(estURLs, memberships, members, identifiers, reestTokens, estSvc, txMgr, auditSvc)

	return &Container{
		Audit:            auditSvc,
		Creator:          creatorSvc,
		Membership:       membershipSvc,
		Establishment:    estSvc,
		Member:           memberSvc,
		Credential:       credSvc,
		Authentication:   authSvc,
		Discovery:        discoverySvc,
		EstablishmentURL: estURLSvc,
	}, nil
}
