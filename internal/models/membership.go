package models

import "time"

// Membership represents a creator-defined membership configuration boundary.
type Membership struct {
	ID                         string               `json:"id"`
	CreatorID                  string               `json:"creator_id"`
	Name                       string               `json:"name"`
	Description                string               `json:"description,omitempty"`
	ContactIdentifierKey       *string              `json:"contact_identifier_key,omitempty"`
	ContactNotificationChannel *NotificationChannel `json:"contact_notification_channel,omitempty"`
	ActiveTermsVersion         *string              `json:"active_terms_version,omitempty"`
	ConfigVersion              int64                `json:"config_version"`
	CreatedAt                  time.Time            `json:"created_at"`
	UpdatedAt                  time.Time            `json:"updated_at"`
	DeletedAt                  *time.Time           `json:"deleted_at,omitempty"`
}

// ValidatorConfig configures a validator attached to an identifier requirement.
type ValidatorConfig struct {
	Type   ValidatorType  `json:"type"`
	Config map[string]any `json:"config,omitempty"`
}

// IdentifierRequirement defines a required unique identifier and its validators (AND semantics).
type IdentifierRequirement struct {
	ID            string             `json:"id,omitempty"`
	MembershipID  string             `json:"membership_id,omitempty"`
	IdentifierKey string             `json:"identifier_key,omitempty"`
	Category            IdentifierCategory `json:"category"`
	CountryCode         string             `json:"country_code,omitempty"`
	DocumentType        string             `json:"document_type,omitempty"`
	CustomKey           string             `json:"custom_key,omitempty"`
	AllowedCountryCodes []string           `json:"allowed_country_codes,omitempty"`
	Validators          []ValidatorConfig  `json:"validators"`
	CreatedAt     time.Time          `json:"created_at,omitempty"`
	UpdatedAt     time.Time          `json:"updated_at,omitempty"`
}

// MembershipDependency defines a required membership in another MemberBase membership
// and the specific authenticators selected from that dependency.
type MembershipDependency struct {
	ID                     string              `json:"id,omitempty"`
	MembershipID           string              `json:"membership_id,omitempty"`
	DependencyMembershipID string              `json:"dependency_membership_id"`
	SelectedAuthenticators []AuthenticatorType `json:"selected_authenticators"`
	CreatedAt              time.Time           `json:"created_at,omitempty"`
	UpdatedAt              time.Time           `json:"updated_at,omitempty"`
}

// TermsVersion represents a versioned terms & conditions document for a membership.
type TermsVersion struct {
	ID           string    `json:"id"`
	MembershipID string    `json:"membership_id"`
	Version      string    `json:"version"`
	Title        string    `json:"title"`
	ContentURL   string    `json:"content_url,omitempty"`
	ContentHash  string    `json:"content_hash,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// EstablishmentConfig holds the establishment requirements for a membership.
type EstablishmentConfig struct {
	Identifiers  []IdentifierRequirement `json:"identifiers"`
	Dependencies []MembershipDependency  `json:"dependencies,omitempty"`
}

// AuthenticatorRequirement defines an authenticator bound to a configured identifier (AND semantics).
type AuthenticatorRequirement struct {
	ID                string            `json:"id,omitempty"`
	MembershipID      string            `json:"membership_id,omitempty"`
	IdentifierKey     string            `json:"identifier_key"`
	AuthenticatorType AuthenticatorType `json:"authenticator_type"`
	Config            map[string]any    `json:"config,omitempty"`
	CreatedAt         time.Time         `json:"created_at,omitempty"`
	UpdatedAt         time.Time         `json:"updated_at,omitempty"`
}

// AuthenticationConfig holds the authentication requirements for a membership.
type AuthenticationConfig struct {
	Authenticators []AuthenticatorRequirement `json:"authenticators"`
}

// CredentialIssuanceConfig defines optional post-authentication credential issuance.
type CredentialIssuanceConfig struct {
	ID                string         `json:"id,omitempty"`
	MembershipID      string         `json:"membership_id,omitempty"`
	CredentialType    CredentialType `json:"credential_type"`
	ExpirationSeconds int64          `json:"expiration_seconds"`
	CreatedAt         time.Time      `json:"created_at,omitempty"`
	UpdatedAt         time.Time      `json:"updated_at,omitempty"`
}

// ContactIdentifierConfig defines the membership's contact identifier and notification channel.
type ContactIdentifierConfig struct {
	IdentifierKey       string              `json:"identifier_key"`
	NotificationChannel NotificationChannel `json:"notification_channel,omitempty"`
}

// MembershipConfiguration is the full configuration view for a membership.
type MembershipConfiguration struct {
	Membership         Membership                `json:"membership"`
	Establishment      EstablishmentConfig       `json:"establishment"`
	Authentication     AuthenticationConfig      `json:"authentication"`
	CredentialIssuance *CredentialIssuanceConfig `json:"credential_issuance,omitempty"`
	ContactIdentifier  *ContactIdentifierConfig  `json:"contact_identifier,omitempty"`
	Terms              []TermsVersion            `json:"terms"`
}
