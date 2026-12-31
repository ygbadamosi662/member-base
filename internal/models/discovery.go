package models

import "time"

// DiscoveryMatchType distinguishes current vs historical identifier matches during discovery.
type DiscoveryMatchType string

const (
	DiscoveryMatchCurrent    DiscoveryMatchType = "current"
	DiscoveryMatchHistorical DiscoveryMatchType = "historical"
)

// DiscoveryMembershipMatch represents a single membership matched during discovery.
type DiscoveryMembershipMatch struct {
	MembershipID   string             `json:"membership_id"`
	MembershipName string             `json:"membership_name"`
	Description    string             `json:"description,omitempty"`
	MatchType      DiscoveryMatchType `json:"match_type"`
	ResultCode     AuthResultCode     `json:"result_code,omitempty"`
}

// DiscoveryResponse is returned by the public membership discovery endpoint.
type DiscoveryResponse struct {
	Matched bool                       `json:"matched"`
	Matches []DiscoveryMembershipMatch `json:"matches"`
}

// EstablishmentURLStatus represents the lifecycle state of a membership-specific establishment URL.
type EstablishmentURLStatus string

const (
	EstablishmentURLActive     EstablishmentURLStatus = "active"
	EstablishmentURLDisabled   EstablishmentURLStatus = "disabled"
	EstablishmentURLRevoked    EstablishmentURLStatus = "revoked"
	EstablishmentURLSuperseded EstablishmentURLStatus = "superseded"
)

// MembershipEstablishmentURL represents a creator-managed public entry point for establishing in one membership.
// TokenHash is never serialized.
type MembershipEstablishmentURL struct {
	ID           string                 `json:"id"`
	MembershipID string                 `json:"membership_id"`
	CreatorID    string                 `json:"creator_id"`
	TokenHash    string                 `json:"-"`
	Status       EstablishmentURLStatus `json:"status"`
	DisabledAt   *time.Time             `json:"disabled_at,omitempty"`
	RevokedAt    *time.Time             `json:"revoked_at,omitempty"`
	SupersededAt *time.Time             `json:"superseded_at,omitempty"`
	CreatedAt    time.Time              `json:"created_at"`
	UpdatedAt    time.Time              `json:"updated_at"`
}

// EstablishmentURLResponse is returned to the creator when generating/managing an establishment URL.
// EstablishmentURL is populated only when newly generated or regenerated.
type EstablishmentURLResponse struct {
	URLRecord        MembershipEstablishmentURL `json:"url"`
	EstablishmentURL string                     `json:"establishment_url,omitempty"`
	AlreadyIssued    bool                       `json:"already_issued,omitempty"`
}

// PublicEstablishmentContext exposes non-sensitive membership requirements for a resolved establishment URL.
type PublicEstablishmentContext struct {
	MembershipID       string                   `json:"membership_id"`
	MembershipName     string                   `json:"membership_name"`
	Description        string                   `json:"description,omitempty"`
	ActiveTermsVersion *string                  `json:"active_terms_version,omitempty"`
	Establishment      EstablishmentConfig      `json:"establishment"`
	Authentication     AuthenticationConfig     `json:"authentication"`
}

// PublicEstablishmentStartResult is returned when a potential member accesses/starts establishment via URL.
type PublicEstablishmentStartResult struct {
	Outcome          string                 `json:"outcome"` // "new_pending", "continued_pending", "already_established"
	Member           *Member                `json:"member,omitempty"`
	Progress         *EstablishmentProgress `json:"progress,omitempty"`
	ReestablishmentURL string               `json:"reestablishment_url,omitempty"`
}
