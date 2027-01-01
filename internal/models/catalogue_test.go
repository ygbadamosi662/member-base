package models_test

import (
	"testing"

	"member-base/internal/models"
)

func TestCanonicalIdentifierKey(t *testing.T) {
	if key, err := models.CanonicalIdentifierKey(models.IdentifierCategoryEmail, "", ""); err != nil || key != "email" {
		t.Fatalf("expected email, got %q err=%v", key, err)
	}
	if key, err := models.CanonicalIdentifierKey(models.IdentifierCategoryIdentityDocument, "ng", "BVN"); err != nil || key != "identity_document:NG:bvn" {
		t.Fatalf("expected identity_document:NG:bvn, got %q err=%v", key, err)
	}
	if _, err := models.CanonicalIdentifierKey(models.IdentifierCategoryIdentityDocument, "NGA", "bvn"); err == nil {
		t.Fatal("expected invalid country_code error")
	}
	if _, err := models.CanonicalIdentifierKey(models.IdentifierCategoryEmail, "US", "passport"); err == nil {
		t.Fatal("expected error when email specifies country/doc")
	}
	if key, err := models.CanonicalIdentifierKey(models.IdentifierCategoryPhone, "", ""); err != nil || key != "phone" {
		t.Fatalf("expected phone, got %q err=%v", key, err)
	}
	if _, err := models.CanonicalIdentifierKey(models.IdentifierCategoryPhone, "NG", ""); err == nil {
		t.Fatal("expected error when phone specifies country_code on requirement key")
	}
	if _, err := models.ValidateAllowedCountryCodes(nil); err == nil {
		t.Fatal("expected error when allowed_country_codes is empty")
	}
	if codes, err := models.ValidateAllowedCountryCodes([]string{"ng", "GH", "ng"}); err != nil || len(codes) != 2 || codes[0] != "NG" || codes[1] != "GH" {
		t.Fatalf("expected [NG GH], got %v err=%v", codes, err)
	}
	if _, err := models.ValidateAllowedCountryCodes([]string{"ZZ"}); err == nil {
		t.Fatal("expected error for invalid region ZZ")
	}
	if key, err := models.CanonicalIdentifierKeyWithCustom(models.IdentifierCategoryCustom, "", "", "Stripe_Customer_ID"); err != nil || key != "custom:stripe_customer_id" {
		t.Fatalf("expected custom:stripe_customer_id, got %q err=%v", key, err)
	}
	if _, err := models.CanonicalIdentifierKeyWithCustom(models.IdentifierCategoryCustom, "", "", ""); err == nil {
		t.Fatal("expected error when custom omits custom_key")
	}
	if _, err := models.CanonicalIdentifierKeyWithCustom(models.IdentifierCategoryEmail, "", "", "my_email"); err == nil {
		t.Fatal("expected error when email specifies custom_key")
	}
}

func TestSanitizeAuditMetadata(t *testing.T) {
	sanitized := models.SanitizeAuditMetadata(map[string]any{
		"name":     "Acme",
		"api_key":  "secret",
		"password": "pw",
		"key_hash": "hash",
		"nested":   map[string]any{"otp": "123456", "ok": true},
	})
	for _, bad := range []string{"api_key", "password", "key_hash"} {
		if _, exists := sanitized[bad]; exists {
			t.Fatalf("expected %s to be stripped", bad)
		}
	}
	nested := sanitized["nested"].(map[string]any)
	if _, exists := nested["otp"]; exists {
		t.Fatal("expected nested otp to be stripped")
	}
	if nested["ok"] != true {
		t.Fatal("expected safe nested field to be preserved")
	}
}
