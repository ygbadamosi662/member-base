package models

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/nyaruka/phonenumbers"
)

// IdentifierCategory represents a MemberBase-owned unique identifier category.
type IdentifierCategory string

const (
	IdentifierCategoryEmail            IdentifierCategory = "email"
	IdentifierCategoryPhone            IdentifierCategory = "phone"
	IdentifierCategoryIdentityDocument IdentifierCategory = "identity_document"
	IdentifierCategoryMembership       IdentifierCategory = "membership"
	IdentifierCategoryGoogleAccount    IdentifierCategory = "google_account"
	IdentifierCategoryCustom           IdentifierCategory = "custom"
)

// ValidatorType represents a MemberBase-owned identifier validator.
type ValidatorType string

const (
	ValidatorEmailSyntax          ValidatorType = "email_syntax"
	ValidatorEmailOwnership       ValidatorType = "email_ownership"
	ValidatorEmailGmailOnly       ValidatorType = "email_gmail_only"
	ValidatorPhoneSyntax          ValidatorType = "phone_syntax"
	ValidatorPhoneOTP             ValidatorType = "phone_otp"
	ValidatorDocumentSyntax       ValidatorType = "document_syntax"
	ValidatorDocumentVerification ValidatorType = "document_verification"
	ValidatorMembershipActive     ValidatorType = "membership_active"
	ValidatorGoogleOIDC           ValidatorType = "google_oidc"
	ValidatorCustomExternal       ValidatorType = "custom_external"
)

// AuthenticatorType represents a MemberBase-owned authenticator type.
type AuthenticatorType string

const (
	AuthenticatorTOTP                  AuthenticatorType = "totp"
	AuthenticatorEmailOTP              AuthenticatorType = "email_otp"
	AuthenticatorEmailVerificationLink AuthenticatorType = "email_verification_link"
	AuthenticatorPassword              AuthenticatorType = "password"
	AuthenticatorGoogleLogin           AuthenticatorType = "google_login"
	AuthenticatorCustomExternal        AuthenticatorType = "custom_external"
)

// NotificationChannel represents a MemberBase-owned notification delivery channel.
type NotificationChannel string

const (
	NotificationChannelEmail NotificationChannel = "email"
	NotificationChannelSMS   NotificationChannel = "sms"
)

// CredentialType represents a MemberBase-owned credential format.
type CredentialType string

const (
	CredentialTypeOpaqueAccessToken CredentialType = "opaque_access_token"
)

const (
	MinCredentialExpirationSeconds     int64 = 60
	MaxCredentialExpirationSeconds     int64 = 30 * 86400
	DefaultCredentialExpirationSeconds int64 = 3600
)

var (
	countryCodeRegex = regexp.MustCompile(`^[A-Z]{2}$`)
	docTypeRegex     = regexp.MustCompile(`^[a-z][a-z0-9_]{1,49}$`)
)

// IdentifierSpec describes a supported identifier category in the MemberBase catalogue.
type IdentifierSpec struct {
	Category               IdentifierCategory   `json:"category"`
	SupportsAllowedCountry bool                 `json:"supports_allowed_country_codes,omitempty"`
	RequiresCountryDoc     bool                 `json:"requires_country_and_document_type"`
	RequiresCustomKey      bool                 `json:"requires_custom_key,omitempty"`
	SupportedValidators    []ValidatorType      `json:"supported_validators"`
	SupportedAuths         []AuthenticatorType  `json:"supported_authenticators"`
	NotificationChannel    *NotificationChannel `json:"notification_channel,omitempty"`
}

// CredentialOptionSpec describes a supported credential issuance option.
type CredentialOptionSpec struct {
	Type                 CredentialType `json:"credential_type"`
	MinExpirationSeconds int64          `json:"min_expiration_seconds"`
	MaxExpirationSeconds int64          `json:"max_expiration_seconds"`
	DefaultExpirationSec int64          `json:"default_expiration_seconds"`
}

// Catalogue holds MemberBase's centrally managed capability definitions.
type Catalogue struct {
	Identifiers       []IdentifierSpec       `json:"identifiers"`
	CredentialOptions []CredentialOptionSpec `json:"credential_options"`
}

var (
	emailChannel = NotificationChannelEmail
	smsChannel   = NotificationChannelSMS

	supportedIdentifiers = map[IdentifierCategory]IdentifierSpec{
		IdentifierCategoryEmail: {
			Category: IdentifierCategoryEmail,
			SupportedValidators: []ValidatorType{
				ValidatorEmailSyntax,
				ValidatorEmailOwnership,
				ValidatorEmailGmailOnly,
				ValidatorCustomExternal,
			},
			SupportedAuths: []AuthenticatorType{
				AuthenticatorEmailOTP,
				AuthenticatorEmailVerificationLink,
				AuthenticatorPassword,
				AuthenticatorTOTP,
				AuthenticatorCustomExternal,
			},
			NotificationChannel: &emailChannel,
		},
		IdentifierCategoryPhone: {
			Category:               IdentifierCategoryPhone,
			SupportsAllowedCountry: true,
			SupportedValidators: []ValidatorType{
				ValidatorPhoneSyntax,
				ValidatorPhoneOTP,
				ValidatorCustomExternal,
			},
			SupportedAuths: []AuthenticatorType{
				AuthenticatorPassword,
				AuthenticatorTOTP,
				AuthenticatorCustomExternal,
			},
			NotificationChannel: &smsChannel,
		},
		IdentifierCategoryIdentityDocument: {
			Category:           IdentifierCategoryIdentityDocument,
			RequiresCountryDoc: true,
			SupportedValidators: []ValidatorType{
				ValidatorDocumentSyntax,
				ValidatorDocumentVerification,
				ValidatorCustomExternal,
			},
			SupportedAuths: []AuthenticatorType{
				AuthenticatorPassword,
				AuthenticatorTOTP,
				AuthenticatorCustomExternal,
			},
			NotificationChannel: nil,
		},
		IdentifierCategoryMembership: {
			Category: IdentifierCategoryMembership,
			SupportedValidators: []ValidatorType{
				ValidatorMembershipActive,
				ValidatorCustomExternal,
			},
			SupportedAuths: []AuthenticatorType{
				AuthenticatorCustomExternal,
			},
			NotificationChannel: nil,
		},
		IdentifierCategoryGoogleAccount: {
			Category: IdentifierCategoryGoogleAccount,
			SupportedValidators: []ValidatorType{
				ValidatorGoogleOIDC,
				ValidatorCustomExternal,
			},
			SupportedAuths: []AuthenticatorType{
				AuthenticatorGoogleLogin,
				AuthenticatorTOTP,
				AuthenticatorCustomExternal,
			},
			NotificationChannel: nil,
		},
		IdentifierCategoryCustom: {
			Category:          IdentifierCategoryCustom,
			RequiresCustomKey: true,
			SupportedValidators: []ValidatorType{
				ValidatorCustomExternal,
			},
			SupportedAuths: []AuthenticatorType{
				AuthenticatorCustomExternal,
			},
			NotificationChannel: nil,
		},
	}

	supportedAuthenticators = map[AuthenticatorType]struct{}{
		AuthenticatorTOTP:                  {},
		AuthenticatorEmailOTP:              {},
		AuthenticatorEmailVerificationLink: {},
		AuthenticatorPassword:              {},
		AuthenticatorGoogleLogin:           {},
		AuthenticatorCustomExternal:        {},
	}
)

// GetCatalogue returns the centrally managed MemberBase capability catalogue.
func GetCatalogue() Catalogue {
	order := []IdentifierCategory{
		IdentifierCategoryEmail,
		IdentifierCategoryPhone,
		IdentifierCategoryIdentityDocument,
		IdentifierCategoryMembership,
		IdentifierCategoryGoogleAccount,
		IdentifierCategoryCustom,
	}
	ids := make([]IdentifierSpec, 0, len(order))
	for _, cat := range order {
		ids = append(ids, supportedIdentifiers[cat])
	}
	return Catalogue{
		Identifiers: ids,
		CredentialOptions: []CredentialOptionSpec{
			{
				Type:                 CredentialTypeOpaqueAccessToken,
				MinExpirationSeconds: MinCredentialExpirationSeconds,
				MaxExpirationSeconds: MaxCredentialExpirationSeconds,
				DefaultExpirationSec: DefaultCredentialExpirationSeconds,
			},
		},
	}
}

// CanonicalIdentifierKey builds and validates the canonical key for an identifier requirement.
func CanonicalIdentifierKey(category IdentifierCategory, countryCode, documentType string) (string, error) {
	return CanonicalIdentifierKeyWithCustom(category, countryCode, documentType, "")
}

// CanonicalIdentifierKeyWithCustom builds and validates the canonical key for an identifier requirement, including custom_key.
func CanonicalIdentifierKeyWithCustom(category IdentifierCategory, countryCode, documentType, customKey string) (string, error) {
	spec, ok := supportedIdentifiers[category]
	if !ok {
		return "", fmt.Errorf("%w: unsupported identifier category %q", ErrValidation, category)
	}
	if spec.RequiresCountryDoc {
		cc := strings.ToUpper(strings.TrimSpace(countryCode))
		dt := strings.ToLower(strings.TrimSpace(documentType))
		if !countryCodeRegex.MatchString(cc) {
			return "", fmt.Errorf("%w: identity_document requires a valid ISO 3166-1 alpha-2 country_code", ErrValidation)
		}
		if !docTypeRegex.MatchString(dt) {
			return "", fmt.Errorf("%w: identity_document requires a valid lowercase document_type", ErrValidation)
		}
		if strings.TrimSpace(customKey) != "" {
			return "", fmt.Errorf("%w: identity_document must not specify custom_key", ErrValidation)
		}
		return fmt.Sprintf("%s:%s:%s", category, cc, dt), nil
	}
	if spec.RequiresCustomKey {
		ck := strings.ToLower(strings.TrimSpace(customKey))
		if !docTypeRegex.MatchString(ck) {
			return "", fmt.Errorf("%w: custom identifier requires a valid lowercase custom_key (e.g. stripe_customer_id)", ErrValidation)
		}
		if strings.TrimSpace(countryCode) != "" || strings.TrimSpace(documentType) != "" {
			return "", fmt.Errorf("%w: custom identifier must not specify country_code or document_type", ErrValidation)
		}
		return fmt.Sprintf("%s:%s", category, ck), nil
	}
	if strings.TrimSpace(countryCode) != "" || strings.TrimSpace(documentType) != "" || strings.TrimSpace(customKey) != "" {
		return "", fmt.Errorf("%w: identifier category %q must not specify country_code, document_type, or custom_key", ErrValidation, category)
	}
	return string(category), nil
}

// ValidateAllowedCountryCodes validates, uppercases, and deduplicates a non-empty list of ISO 3166-1 alpha-2 regions.
func ValidateAllowedCountryCodes(codes []string) ([]string, error) {
	if len(codes) == 0 {
		return nil, fmt.Errorf("%w: phone identifier must specify at least one country in allowed_country_codes", ErrValidation)
	}
	seen := make(map[string]struct{}, len(codes))
	out := make([]string, 0, len(codes))
	for _, raw := range codes {
		cc := strings.ToUpper(strings.TrimSpace(raw))
		if !countryCodeRegex.MatchString(cc) || phonenumbers.GetCountryCodeForRegion(cc) == 0 {
			return nil, fmt.Errorf("%w: invalid ISO 3166-1 alpha-2 country_code %q in allowed_country_codes", ErrValidation, raw)
		}
		if _, dup := seen[cc]; !dup {
			seen[cc] = struct{}{}
			out = append(out, cc)
		}
	}
	return out, nil
}

// IsValidatorSupportedForCategory checks if a validator is supported for the given identifier category.
func IsValidatorSupportedForCategory(category IdentifierCategory, v ValidatorType) bool {
	spec, ok := supportedIdentifiers[category]
	if !ok {
		return false
	}
	for _, allowed := range spec.SupportedValidators {
		if allowed == v {
			return true
		}
	}
	return false
}

// IsAuthenticatorSupportedForCategory checks if an authenticator is supported for the given identifier category.
func IsAuthenticatorSupportedForCategory(category IdentifierCategory, a AuthenticatorType) bool {
	spec, ok := supportedIdentifiers[category]
	if !ok {
		return false
	}
	for _, allowed := range spec.SupportedAuths {
		if allowed == a {
			return true
		}
	}
	return false
}

// IsValidAuthenticatorType checks if an authenticator type exists in the MemberBase catalogue.
func IsValidAuthenticatorType(a AuthenticatorType) bool {
	_, ok := supportedAuthenticators[a]
	return ok
}

// NotificationChannelForCategory returns the supported notification channel for an identifier category, if any.
func NotificationChannelForCategory(category IdentifierCategory) (NotificationChannel, bool) {
	spec, ok := supportedIdentifiers[category]
	if !ok || spec.NotificationChannel == nil {
		return "", false
	}
	return *spec.NotificationChannel, true
}
