package models

import "time"

// AuthAttemptStatus represents the state of an authentication attempt.
type AuthAttemptStatus string

const (
	AuthAttemptInProgress AuthAttemptStatus = "in_progress"
	AuthAttemptSucceeded  AuthAttemptStatus = "succeeded"
	AuthAttemptFailed     AuthAttemptStatus = "failed"
	AuthAttemptExpired    AuthAttemptStatus = "expired"
	AuthAttemptCancelled  AuthAttemptStatus = "cancelled"
)

// AuthTaskStatus represents the state of an individual authenticator task within an attempt.
type AuthTaskStatus string

const (
	AuthTaskPending    AuthTaskStatus = "pending"
	AuthTaskInProgress AuthTaskStatus = "in_progress"
	AuthTaskSucceeded  AuthTaskStatus = "succeeded"
	AuthTaskFailed     AuthTaskStatus = "failed"
	AuthTaskExpired    AuthTaskStatus = "expired"
	AuthTaskCancelled  AuthTaskStatus = "cancelled"
)

// AuthResultCode provides structured machine-readable outcomes for authentication & credential validation.
type AuthResultCode string

const (
	AuthCodeRequired                 AuthResultCode = "authentication_required"
	AuthCodeSuccessful               AuthResultCode = "authentication_successful"
	AuthCodeInvalidAuthenticator     AuthResultCode = "invalid_authenticator"
	AuthCodeExpiredOTP               AuthResultCode = "expired_otp"
	AuthCodeInvalidOTP               AuthResultCode = "invalid_otp"
	AuthCodeExpiredAttempt           AuthResultCode = "expired_authentication_attempt"
	AuthCodeOutdatedIdentifier       AuthResultCode = "outdated_identifier"
	AuthCodeMemberNotFound           AuthResultCode = "member_not_found"
	AuthCodeMemberNotEstablished     AuthResultCode = "member_not_established"
	AuthCodeMemberSuspended          AuthResultCode = "member_suspended"
	AuthCodeMemberRevoked            AuthResultCode = "member_revoked"
	AuthCodeReestablishmentRequired  AuthResultCode = "reestablishment_required"
	AuthCodeDependencyUnsatisfied    AuthResultCode = "dependency_unsatisfied"
	AuthCodeAttemptLimitExceeded     AuthResultCode = "attempt_limit_exceeded"
	AuthCodeCredentialIssuanceFailed AuthResultCode = "credential_issuance_failed"
	AuthCodeCredentialValid          AuthResultCode = "credential_valid"
	AuthCodeCredentialInvalid        AuthResultCode = "credential_invalid"
	AuthCodeCredentialExpired        AuthResultCode = "credential_expired"
	AuthCodeCredentialRevoked        AuthResultCode = "credential_revoked"
)

// AuthenticationAttempt tracks a progressive, bounded-lifetime authentication session.
type AuthenticationAttempt struct {
	ID            string            `json:"id"`
	MembershipID  string            `json:"membership_id"`
	MemberID      string            `json:"member_id"`
	IdentifierKey string            `json:"identifier_key"`
	Status        AuthAttemptStatus `json:"status"`
	ExpiresAt     time.Time         `json:"expires_at"`
	CompletedAt   *time.Time        `json:"completed_at,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// AuthenticationTask tracks one required authenticator within an AuthenticationAttempt.
type AuthenticationTask struct {
	ID                     string            `json:"id"`
	AttemptID              string            `json:"attempt_id"`
	MembershipID           string            `json:"membership_id"`
	MemberID               string            `json:"member_id"`
	DependencyMembershipID string            `json:"dependency_membership_id,omitempty"`
	IdentifierKey          string            `json:"identifier_key"`
	AuthenticatorType      AuthenticatorType `json:"authenticator_type"`
	Status                 AuthTaskStatus    `json:"status"`
	ChallengeHash          string            `json:"-"`
	ChallengeExpiresAt     *time.Time        `json:"challenge_expires_at,omitempty"`
	AttemptCount           int               `json:"attempt_count"`
	LastErrorCode          string            `json:"last_error_code,omitempty"`
	SucceededAt            *time.Time        `json:"succeeded_at,omitempty"`
	CreatedAt              time.Time         `json:"created_at"`
	UpdatedAt              time.Time         `json:"updated_at"`
}

// MemberAccessCredential represents an issued opaque access token (hash stored, plaintext never persisted).
type MemberAccessCredential struct {
	ID                  string         `json:"id"`
	MembershipID        string         `json:"membership_id"`
	MemberID            string         `json:"member_id"`
	CredentialType      CredentialType `json:"credential_type"`
	TokenHash           string         `json:"-"`
	IssuedConfigVersion int64          `json:"issued_config_version"`
	ExpiresAt           time.Time      `json:"expires_at"`
	RevokedAt           *time.Time     `json:"revoked_at,omitempty"`
	CreatedAt           time.Time      `json:"created_at"`
}

// IssuedCredentialResponse is returned ONLY at initial credential issuance.
type IssuedCredentialResponse struct {
	Credential  MemberAccessCredential `json:"credential"`
	AccessToken string                 `json:"access_token"`
}

// AuthenticationResult is the structured response for authentication operations.
type AuthenticationResult struct {
	ResultCode         AuthResultCode            `json:"result_code"`
	Message            string                    `json:"message,omitempty"`
	ReestablishmentURL string                    `json:"reestablishment_url,omitempty"`
	Attempt            *AuthenticationAttempt    `json:"attempt,omitempty"`
	Tasks              []AuthenticationTask      `json:"tasks,omitempty"`
	CredentialIssued   bool                      `json:"credential_issued"`
	Credential         *IssuedCredentialResponse `json:"credential,omitempty"`
}

// CredentialValidationResult is returned when validating a Bearer access token.
type CredentialValidationResult struct {
	Valid        bool           `json:"valid"`
	ResultCode   AuthResultCode `json:"result_code"`
	Message      string         `json:"message,omitempty"`
	CredentialID string         `json:"credential_id,omitempty"`
	MemberID     string         `json:"member_id,omitempty"`
	MembershipID string         `json:"membership_id,omitempty"`
	MemberStatus MemberStatus   `json:"member_status,omitempty"`
	ExpiresAt    *time.Time     `json:"expires_at,omitempty"`
}
