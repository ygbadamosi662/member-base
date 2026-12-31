package providers_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"member-base/internal/providers"
)

func signTestJWT(t *testing.T, priv *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	hdrBytes, _ := json.Marshal(map[string]any{"alg": "RS256", "kid": kid, "typ": "JWT"})
	payBytes, _ := json.Marshal(claims)
	signingInput := base64.RawURLEncoding.EncodeToString(hdrBytes) + "." + base64.RawURLEncoding.EncodeToString(payBytes)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("SignPKCS1v15: %v", err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestGoogleOIDCVerifier(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	const kid = "test-kid-1"
	const clientID = "test-client.apps.googleusercontent.com"

	jwksSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		eBytes := big.NewInt(int64(priv.PublicKey.E)).Bytes()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]any{
				{
					"kid": kid,
					"kty": "RSA",
					"alg": "RS256",
					"n":   base64.RawURLEncoding.EncodeToString(priv.PublicKey.N.Bytes()),
					"e":   base64.RawURLEncoding.EncodeToString(eBytes),
				},
			},
		})
	}))
	defer jwksSrv.Close()

	verifier := providers.NewGoogleOIDCVerifierWithURL(clientID, jwksSrv.URL, jwksSrv.Client())
	ctx := context.Background()

	// Valid token
	validTok := signTestJWT(t, priv, kid, map[string]any{
		"sub":   "google-sub-999",
		"iss":   "https://accounts.google.com",
		"aud":   clientID,
		"nonce": "nonce-123",
		"exp":   time.Now().UTC().Add(10 * time.Minute).Unix(),
	})
	claims, err := verifier.VerifyIDToken(ctx, validTok, "nonce-123")
	if err != nil || claims.Subject != "google-sub-999" || claims.Audience != clientID {
		t.Fatalf("expected valid claims, got %+v err=%v", claims, err)
	}

	// Wrong nonce
	if _, err := verifier.VerifyIDToken(ctx, validTok, "wrong-nonce"); err == nil {
		t.Fatal("expected nonce mismatch error")
	}

	// Wrong audience
	wrongAudTok := signTestJWT(t, priv, kid, map[string]any{
		"sub": "google-sub-999",
		"iss": "https://accounts.google.com",
		"aud": "other-client",
		"exp": time.Now().UTC().Add(10 * time.Minute).Unix(),
	})
	if _, err := verifier.VerifyIDToken(ctx, wrongAudTok, ""); err == nil {
		t.Fatal("expected audience mismatch error")
	}

	// Wrong issuer
	wrongIssTok := signTestJWT(t, priv, kid, map[string]any{
		"sub": "google-sub-999",
		"iss": "https://evil.example.com",
		"aud": clientID,
		"exp": time.Now().UTC().Add(10 * time.Minute).Unix(),
	})
	if _, err := verifier.VerifyIDToken(ctx, wrongIssTok, ""); err == nil {
		t.Fatal("expected issuer mismatch error")
	}

	// Expired token
	expTok := signTestJWT(t, priv, kid, map[string]any{
		"sub": "google-sub-999",
		"iss": "https://accounts.google.com",
		"aud": clientID,
		"exp": time.Now().UTC().Add(-1 * time.Minute).Unix(),
	})
	if _, err := verifier.VerifyIDToken(ctx, expTok, ""); err == nil {
		t.Fatal("expected expired token error")
	}

	// Tampered signature
	if _, err := verifier.VerifyIDToken(ctx, validTok+"tamper", "nonce-123"); err == nil {
		t.Fatal("expected signature verification error")
	}
}
