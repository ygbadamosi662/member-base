package models

import "time"

// EstablishmentState tracks whether a member has completed establishment.
// There is intentionally no permanent "failed" establishment state.
type EstablishmentState string

const (
	EstablishmentStatePending     EstablishmentState = "pending"
	EstablishmentStateEstablished EstablishmentState = "established"
)

// MemberStatus represents the administrative operational status of a member.
type MemberStatus string

const (
	MemberStatusActive    MemberStatus = "active"
	MemberStatusSuspended MemberStatus = "suspended"
	MemberStatusRevoked   MemberStatus = "revoked"
)

// IdentifierState tracks the lifecycle of a member's unique identifier value.
type IdentifierState string

const (
	IdentifierStatePending    IdentifierState = "pending"
	IdentifierStateCurrent    IdentifierState = "current"
	IdentifierStateHistorical IdentifierState = "historical"
)

// Member represents an individual membership record scoped to a single Membership.
type Member struct {
	ID                 string             `json:"id"`
	MembershipID       string             `json:"membership_id"`
	CreatorID          string             `json:"creator_id"`
	EstablishmentState EstablishmentState `json:"establishment_state"`
	Status             MemberStatus       `json:"status"`
	EstablishedAt      *time.Time         `json:"established_at,omitempty"`
	SuspendedAt        *time.Time         `json:"suspended_at,omitempty"`
	RevokedAt          *time.Time         `json:"revoked_at,omitempty"`
	CreatedAt          time.Time          `json:"created_at"`
	UpdatedAt          time.Time          `json:"updated_at"`
	DeletedAt          *time.Time         `json:"deleted_at,omitempty"`
}

// MemberIdentifier is a versioned unique identifier value belonging to a member.
type MemberIdentifier struct {
	ID              string             `json:"id"`
	MembershipID    string             `json:"membership_id"`
	MemberID        string             `json:"member_id"`
	IdentifierKey   string             `json:"identifier_key"`
	Category        IdentifierCategory `json:"category"`
	CountryCode     string             `json:"country_code,omitempty"`
	NormalizedValue string             `json:"normalized_value"`
	DisplayValue    string             `json:"display_value"`
	State           IdentifierState    `json:"state"`
	Version         int                `json:"version"`
	SupersedesID    *string            `json:"supersedes_id,omitempty"`
	ReplacedAt      *time.Time         `json:"replaced_at,omitempty"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
}

// MemberLookupResult wraps a member lookup by identifier, explicitly flagging historical matches.
type MemberLookupResult struct {
	Member            Member           `json:"member"`
	MatchedIdentifier MemberIdentifier `json:"matched_identifier"`
	IsHistoricalMatch bool             `json:"is_historical_match"`
}
