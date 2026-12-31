package establishment

import (
	"context"
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/nyaruka/phonenumbers"

	"member-base/internal/models"
)

// ChallengeNotifier delivers OTP codes or verification links out-of-band.
type ChallengeNotifier interface {
	SendChallenge(ctx context.Context, channel models.NotificationChannel, destination string, authType models.AuthenticatorType, secretCodeOrToken string) error
}

// GoogleIDTokenClaims represents verified OpenID Connect claims from Google.
type GoogleIDTokenClaims struct {
	Subject   string
	Issuer    string
	Audience  string
	Nonce     string
	ExpiresAt time.Time
}

// GoogleTokenVerifier verifies a Google OpenID Connect ID token.
type GoogleTokenVerifier interface {
	VerifyIDToken(ctx context.Context, idToken, expectedNonce string) (GoogleIDTokenClaims, error)
}

var phoneDigitsRegex = regexp.MustCompile(`^\+?[1-9]\d{6,14}$`)

// NormalizeIdentifierValue validates basic syntax and returns (normalized, display, error).
func NormalizeIdentifierValue(category models.IdentifierCategory, raw string) (string, string, error) {
	return NormalizeIdentifierValueWithRegion(category, "", raw)
}

// NormalizeForRequirement validates country_code against the requirement's allowed countries (for phone)
// and returns (persistedCountryCode, normalizedValue, displayValue, error).
func NormalizeForRequirement(req models.IdentifierRequirement, countryCode, raw string) (string, string, string, error) {
	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	if req.Category == models.IdentifierCategoryPhone {
		if cc == "" {
			return "", "", "", fmt.Errorf("%w: country_code is required for phone identifier", models.ErrValidation)
		}
		allowed := false
		for _, a := range req.AllowedCountryCodes {
			if strings.EqualFold(a, cc) {
				allowed = true
				break
			}
		}
		if !allowed {
			return "", "", "", fmt.Errorf("%w: country_code %q is not allowed for this membership's phone identifier", models.ErrValidation, cc)
		}
		norm, disp, err := NormalizeIdentifierValueWithRegion(models.IdentifierCategoryPhone, cc, raw)
		if err != nil {
			return "", "", "", err
		}
		return cc, norm, disp, nil
	}
	if cc != "" && req.Category != models.IdentifierCategoryIdentityDocument {
		return "", "", "", fmt.Errorf("%w: country_code must not be specified for %s identifier", models.ErrValidation, req.Category)
	}
	norm, disp, err := NormalizeIdentifierValueWithRegion(req.Category, req.CountryCode, raw)
	if err != nil {
		return "", "", "", err
	}
	return "", norm, disp, nil
}

// NormalizeIdentifierValueWithRegion normalizes an identifier value using an optional ISO 3166-1 alpha-2 region.
// For region-scoped phone identifiers, the caller supplies only the national number (without country code);
// spaces, hyphens, parentheses, and all leading zeros are stripped, and the number is normalized to E.164.
func NormalizeIdentifierValueWithRegion(category models.IdentifierCategory, countryCode, raw string) (string, string, error) {
	display := strings.TrimSpace(raw)
	if display == "" {
		return "", "", fmt.Errorf("%w: identifier value is required", models.ErrValidation)
	}
	switch category {
	case models.IdentifierCategoryEmail:
		return strings.ToLower(display), display, nil
	case models.IdentifierCategoryPhone:
		cc := strings.ToUpper(strings.TrimSpace(countryCode))
		cleaned := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(display)
		if cc != "" {
			if strings.HasPrefix(cleaned, "+") {
				return "", "", fmt.Errorf("%w: phone number must be provided without country code", models.ErrValidation)
			}
			national := strings.TrimLeft(cleaned, "0")
			if national == "" {
				return "", "", fmt.Errorf("%w: phone number is invalid", models.ErrValidation)
			}
			parsed, err := phonenumbers.Parse(national, cc)
			if err != nil {
				return "", "", fmt.Errorf("%w: invalid phone number for region %s", models.ErrValidation, cc)
			}
			return phonenumbers.Format(parsed, phonenumbers.E164), display, nil
		}
		if strings.HasPrefix(cleaned, "+") {
			if parsed, err := phonenumbers.Parse(cleaned, ""); err == nil {
				return phonenumbers.Format(parsed, phonenumbers.E164), display, nil
			}
		}
		return cleaned, display, nil
	default:
		return display, display, nil
	}
}

// ValidatorInput carries evidence for executing a validator.
type ValidatorInput struct {
	VerificationCode string `json:"verification_code,omitempty"`
	GoogleIDToken    string `json:"google_id_token,omitempty"`
	ExpectedNonce    string `json:"expected_nonce,omitempty"`
	ExternalOutcome  string `json:"external_outcome,omitempty"` // "succeeded", "failed", "temporary_failure"
	SimulateTempErr  bool   `json:"simulate_temporary_failure,omitempty"`
}

// ValidationOutcome is the result of executing a validator outside a DB transaction.
type ValidationOutcome struct {
	Status       models.ValidationTaskStatus
	ErrorCode    string
	ErrorMessage string
}

// ExecuteNativeValidator runs a MemberBase-owned validator (or records custom_external outcome).
func ExecuteNativeValidator(
	_ context.Context,
	category models.IdentifierCategory,
	countryCode string,
	normalizedValue string,
	vType models.ValidatorType,
	in ValidatorInput,
) ValidationOutcome {
	if in.SimulateTempErr || strings.EqualFold(in.ExternalOutcome, "temporary_failure") {
		return ValidationOutcome{
			Status:       models.ValidationTaskTemporaryFailure,
			ErrorCode:    "validator_temporarily_unavailable",
			ErrorMessage: "validator dependency temporarily unavailable; please retry",
		}
	}

	switch vType {
	case models.ValidatorEmailSyntax:
		addr, err := mail.ParseAddress(normalizedValue)
		if err != nil || addr.Address == "" || !strings.Contains(addr.Address, "@") {
			return ValidationOutcome{
				Status:       models.ValidationTaskFailed,
				ErrorCode:    "invalid_email_syntax",
				ErrorMessage: "email address format is invalid",
			}
		}
		return ValidationOutcome{Status: models.ValidationTaskSucceeded}

	case models.ValidatorEmailGmailOnly:
		if !strings.HasSuffix(normalizedValue, "@gmail.com") && !strings.HasSuffix(normalizedValue, "@googlemail.com") {
			return ValidationOutcome{
				Status:       models.ValidationTaskFailed,
				ErrorCode:    "gmail_required",
				ErrorMessage: "a Gmail address is required",
			}
		}
		return ValidationOutcome{Status: models.ValidationTaskSucceeded}

	case models.ValidatorPhoneSyntax:
		cc := strings.ToUpper(strings.TrimSpace(countryCode))
		if cc != "" {
			parsed, err := phonenumbers.Parse(normalizedValue, cc)
			if err != nil || !phonenumbers.IsValidNumberForRegion(parsed, cc) {
				return ValidationOutcome{
					Status:       models.ValidationTaskFailed,
					ErrorCode:    "invalid_phone_syntax",
					ErrorMessage: fmt.Sprintf("phone number is not valid for region %s", cc),
				}
			}
			return ValidationOutcome{Status: models.ValidationTaskSucceeded}
		}
		if !phoneDigitsRegex.MatchString(normalizedValue) {
			return ValidationOutcome{
				Status:       models.ValidationTaskFailed,
				ErrorCode:    "invalid_phone_syntax",
				ErrorMessage: "phone number must be a valid international number",
			}
		}
		return ValidationOutcome{Status: models.ValidationTaskSucceeded}

	case models.ValidatorDocumentSyntax:
		if len(normalizedValue) < 4 {
			return ValidationOutcome{
				Status:       models.ValidationTaskFailed,
				ErrorCode:    "invalid_document_syntax",
				ErrorMessage: "identity document value is too short",
			}
		}
		return ValidationOutcome{Status: models.ValidationTaskSucceeded}

	case models.ValidatorPhoneOTP, models.ValidatorDocumentVerification:
		if strings.TrimSpace(in.VerificationCode) == "" && !strings.EqualFold(in.ExternalOutcome, "succeeded") {
			return ValidationOutcome{
				Status:       models.ValidationTaskFailed,
				ErrorCode:    "verification_evidence_required",
				ErrorMessage: fmt.Sprintf("validator %s requires verification evidence", vType),
			}
		}
		if strings.EqualFold(in.VerificationCode, "invalid") || strings.EqualFold(in.ExternalOutcome, "failed") {
			return ValidationOutcome{
				Status:       models.ValidationTaskFailed,
				ErrorCode:    "verification_failed",
				ErrorMessage: "verification evidence was rejected",
			}
		}
		return ValidationOutcome{Status: models.ValidationTaskSucceeded}

	case models.ValidatorCustomExternal:
		switch strings.ToLower(strings.TrimSpace(in.ExternalOutcome)) {
		case "succeeded":
			return ValidationOutcome{Status: models.ValidationTaskSucceeded}
		case "failed":
			return ValidationOutcome{
				Status:       models.ValidationTaskFailed,
				ErrorCode:    "custom_validation_failed",
				ErrorMessage: "custom external validator reported failure",
			}
		default:
			return ValidationOutcome{
				Status:       models.ValidationTaskPending,
				ErrorCode:    "awaiting_external_outcome",
				ErrorMessage: "awaiting custom external validator outcome",
			}
		}

	default:
		return ValidationOutcome{
			Status:       models.ValidationTaskFailed,
			ErrorCode:    "unsupported_validator",
			ErrorMessage: fmt.Sprintf("unsupported validator %q for category %q", vType, category),
		}
	}
}
