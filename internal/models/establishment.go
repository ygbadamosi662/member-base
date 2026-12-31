package models

import "time"

// ValidationTaskStatus represents the state of an individual identifier validator task.
type ValidationTaskStatus string

const (
	ValidationTaskPending              ValidationTaskStatus = "pending"
	ValidationTaskInProgress           ValidationTaskStatus = "in_progress"
	ValidationTaskSucceeded            ValidationTaskStatus = "succeeded"
	ValidationTaskFailed               ValidationTaskStatus = "failed"
	ValidationTaskTemporaryFailure     ValidationTaskStatus = "temporary_failure"
	ValidationTaskRequiresRevalidation ValidationTaskStatus = "requires_revalidation"
)

// IdentifierValidationTask tracks one configured validator for one member identifier.
type IdentifierValidationTask struct {
	ID                   string               `json:"id"`
	MembershipID         string               `json:"membership_id"`
	MemberID             string               `json:"member_id"`
	MemberIdentifierID   string               `json:"member_identifier_id"`
	IdentifierKey        string               `json:"identifier_key"`
	BoundNormalizedValue string               `json:"-"`
	ValidatorType        ValidatorType        `json:"validator_type"`
	Status               ValidationTaskStatus `json:"status"`
	AttemptCount         int                  `json:"attempt_count"`
	LastErrorCode        string               `json:"last_error_code,omitempty"`
	LastErrorMessage     string               `json:"last_error_message,omitempty"`
	ChallengeHash        string               `json:"-"`
	ChallengeExpiresAt   *time.Time           `json:"-"`
	ValidatedAt          *time.Time           `json:"validated_at,omitempty"`
	CreatedAt            time.Time            `json:"created_at"`
	UpdatedAt            time.Time            `json:"updated_at"`
}

// AuthenticatorEnrollmentStatus represents the lifecycle of an authenticator enrollment.
type AuthenticatorEnrollmentStatus string

const (
	EnrollmentStatusPending    AuthenticatorEnrollmentStatus = "pending"
	EnrollmentStatusEnrolled   AuthenticatorEnrollmentStatus = "enrolled"
	EnrollmentStatusSuperseded AuthenticatorEnrollmentStatus = "superseded"
	EnrollmentStatusRevoked    AuthenticatorEnrollmentStatus = "revoked"
)

// MemberAuthenticatorEnrollment tracks an enrolled authenticator for a member.
// SecretMaterial is never serialized to JSON.
type MemberAuthenticatorEnrollment struct {
	ID                string                        `json:"id"`
	MembershipID      string                        `json:"membership_id"`
	MemberID          string                        `json:"member_id"`
	IdentifierKey     string                        `json:"identifier_key"`
	AuthenticatorType AuthenticatorType             `json:"authenticator_type"`
	Status            AuthenticatorEnrollmentStatus `json:"status"`
	SecretMaterial    string                        `json:"-"`
	ExternalSubject   string                        `json:"external_subject,omitempty"`
	Version           int                           `json:"version"`
	EnrolledAt        *time.Time                    `json:"enrolled_at,omitempty"`
	CreatedAt         time.Time                     `json:"created_at"`
	UpdatedAt         time.Time                     `json:"updated_at"`
}

// MemberTermsAcceptance records acceptance of a specific terms version by a member.
type MemberTermsAcceptance struct {
	ID           string    `json:"id"`
	MembershipID string    `json:"membership_id"`
	MemberID     string    `json:"member_id"`
	TermsVersion string    `json:"terms_version"`
	AcceptedAt   time.Time `json:"accepted_at"`
}

// ReestablishmentTokenStatus represents the state of a member's re-establishment access token.
type ReestablishmentTokenStatus string

const (
	ReestablishmentTokenActive  ReestablishmentTokenStatus = "active"
	ReestablishmentTokenRevoked ReestablishmentTokenStatus = "revoked"
)

// MemberReestablishmentToken represents a revocable access token for completing re-establishment.
type MemberReestablishmentToken struct {
	ID           string                     `json:"id"`
	MembershipID string                     `json:"membership_id"`
	MemberID     string                     `json:"member_id"`
	TokenHash    string                     `json:"-"`
	Status       ReestablishmentTokenStatus `json:"status"`
	CreatedAt    time.Time                  `json:"created_at"`
	RevokedAt    *time.Time                 `json:"revoked_at,omitempty"`
}

// IdentifierProgress represents the hierarchical progress for one required unique identifier.
type IdentifierProgress struct {
	IdentifierKey   string                     `json:"identifier_key"`
	Category        IdentifierCategory         `json:"category"`
	HasValue        bool                       `json:"has_value"`
	CurrentValue    string                     `json:"current_value,omitempty"`
	PendingValue    string                     `json:"pending_value,omitempty"`
	AllValidatorsOK bool                       `json:"all_validators_ok"`
	Validators      []IdentifierValidationTask `json:"validators"`
}

// AuthenticatorProgress represents the enrollment progress for one required authenticator.
type AuthenticatorProgress struct {
	IdentifierKey     string                        `json:"identifier_key"`
	AuthenticatorType AuthenticatorType             `json:"authenticator_type"`
	Status            AuthenticatorEnrollmentStatus `json:"status"`
	Enrolled          bool                          `json:"enrolled"`
}

// DependencyProgress represents the evaluation of one required membership dependency.
type DependencyProgress struct {
	DependencyMembershipID string `json:"dependency_membership_id"`
	Satisfied              bool   `json:"satisfied"`
	Reason                 string `json:"reason,omitempty"`
}

// TermsProgress represents whether the member has accepted the current active terms version.
type TermsProgress struct {
	RequiredVersion *string `json:"required_version,omitempty"`
	Accepted        bool    `json:"accepted"`
}

// EstablishmentProgress is the lazy-evaluated compliance & task progress for a member.
type EstablishmentProgress struct {
	MemberID             string                  `json:"member_id"`
	MembershipID         string                  `json:"membership_id"`
	EstablishmentState   EstablishmentState      `json:"establishment_state"`
	Status               MemberStatus            `json:"status"`
	NeedsReestablishment bool                    `json:"needs_reestablishment"`
	AllSatisfied         bool                    `json:"all_satisfied"`
	Identifiers          []IdentifierProgress    `json:"identifiers"`
	Authenticators       []AuthenticatorProgress `json:"authenticators"`
	Dependencies         []DependencyProgress    `json:"dependencies"`
	Terms                TermsProgress           `json:"terms"`
}
