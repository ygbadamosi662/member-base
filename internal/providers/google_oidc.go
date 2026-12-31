package providers

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"member-base/internal/services/establishment"
)

const (
	defaultGoogleJWKSURL = "https://www.googleapis.com/oauth2/v3/certs"
	defaultJWKSCacheTTL  = 1 * time.Hour
	minJWKSRefreshGap    = 1 * time.Minute
)

var _ establishment.GoogleTokenVerifier = (*GoogleOIDCVerifier)(nil)

// GoogleOIDCVerifier verifies Google OpenID Connect ID tokens against Google's JWKS.
type GoogleOIDCVerifier struct {
	clientID   string
	jwksURL    string
	httpClient *http.Client

	mu        sync.RWMutex
	keys      map[string]*rsa.PublicKey
	fetchedAt time.Time
}

// NewGoogleOIDCVerifier creates a verifier for Google OIDC ID tokens bound to the given OAuth client ID.
func NewGoogleOIDCVerifier(clientID string) *GoogleOIDCVerifier {
	return NewGoogleOIDCVerifierWithURL(clientID, defaultGoogleJWKSURL, &http.Client{Timeout: 10 * time.Second})
}

// NewGoogleOIDCVerifierWithURL creates a verifier using a custom JWKS endpoint (useful for testing).
func NewGoogleOIDCVerifierWithURL(clientID, jwksURL string, httpClient *http.Client) *GoogleOIDCVerifier {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &GoogleOIDCVerifier{
		clientID:   strings.TrimSpace(clientID),
		jwksURL:    strings.TrimSpace(jwksURL),
		httpClient: httpClient,
		keys:       make(map[string]*rsa.PublicKey),
	}
}

// VerifyIDToken verifies a Google OIDC ID token's RS256 signature, issuer, audience, expiration, and nonce.
func (v *GoogleOIDCVerifier) VerifyIDToken(ctx context.Context, idToken, expectedNonce string) (establishment.GoogleIDTokenClaims, error) {
	parts := strings.Split(strings.TrimSpace(idToken), ".")
	if len(parts) != 3 {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("invalid jwt format")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("decode jwt header: %w", err)
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("parse jwt header: %w", err)
	}
	if hdr.Alg != "RS256" || hdr.Kid == "" {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("unsupported jwt alg %q or missing kid", hdr.Alg)
	}

	pubKey, err := v.getPublicKey(ctx, hdr.Kid)
	if err != nil {
		return establishment.GoogleIDTokenClaims{}, err
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("decode jwt signature: %w", err)
	}
	signedContent := parts[0] + "." + parts[1]
	digest := sha256.Sum256([]byte(signedContent))
	if err := rsa.VerifyPKCS1v15(pubKey, crypto.SHA256, digest[:], sigBytes); err != nil {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("verify jwt signature: %w", err)
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("decode jwt payload: %w", err)
	}
	var rawClaims struct {
		Sub   string `json:"sub"`
		Iss   string `json:"iss"`
		Aud   any    `json:"aud"`
		Nonce string `json:"nonce"`
		Exp   int64  `json:"exp"`
	}
	if err := json.Unmarshal(payloadBytes, &rawClaims); err != nil {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("parse jwt payload: %w", err)
	}

	if rawClaims.Sub == "" {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("missing sub claim")
	}
	if rawClaims.Iss != "https://accounts.google.com" && rawClaims.Iss != "accounts.google.com" {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("invalid issuer %q", rawClaims.Iss)
	}
	exp := time.Unix(rawClaims.Exp, 0).UTC()
	if !time.Now().UTC().Before(exp) {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("google id token expired")
	}

	audMatched, audStr := matchAudience(rawClaims.Aud, v.clientID)
	if !audMatched {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("audience mismatch")
	}
	if expectedNonce != "" && rawClaims.Nonce != expectedNonce {
		return establishment.GoogleIDTokenClaims{}, fmt.Errorf("nonce mismatch")
	}

	return establishment.GoogleIDTokenClaims{
		Subject:   rawClaims.Sub,
		Issuer:    rawClaims.Iss,
		Audience:  audStr,
		Nonce:     rawClaims.Nonce,
		ExpiresAt: exp,
	}, nil
}

func matchAudience(rawAud any, expectedClientID string) (bool, string) {
	switch val := rawAud.(type) {
	case string:
		if expectedClientID == "" {
			return val != "", val
		}
		return val == expectedClientID, val
	case []any:
		for _, item := range val {
			if s, ok := item.(string); ok {
				if expectedClientID == "" || s == expectedClientID {
					return true, s
				}
			}
		}
	}
	return false, ""
}

func (v *GoogleOIDCVerifier) getPublicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	v.mu.RLock()
	key, ok := v.keys[kid]
	fresh := !v.fetchedAt.IsZero() && time.Since(v.fetchedAt) < defaultJWKSCacheTTL
	canRefresh := v.fetchedAt.IsZero() || time.Since(v.fetchedAt) >= minJWKSRefreshGap
	v.mu.RUnlock()

	if ok && fresh {
		return key, nil
	}
	if !ok && !canRefresh {
		return nil, fmt.Errorf("google jwk kid %q not found", kid)
	}

	if err := v.refreshJWKS(ctx); err != nil {
		if ok {
			return key, nil
		}
		return nil, err
	}

	v.mu.RLock()
	key, ok = v.keys[kid]
	v.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("google jwk kid %q not found", kid)
	}
	return key, nil
}

func (v *GoogleOIDCVerifier) refreshJWKS(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return fmt.Errorf("build jwks request: %w", err)
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("fetch google jwks: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch google jwks: unexpected status %d", resp.StatusCode)
	}

	var jwks struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			Alg string `json:"alg"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&jwks); err != nil {
		return fmt.Errorf("decode google jwks: %w", err)
	}

	parsed := make(map[string]*rsa.PublicKey, len(jwks.Keys))
	for _, k := range jwks.Keys {
		if k.Kty != "RSA" || k.Kid == "" || k.N == "" || k.E == "" {
			continue
		}
		nBytes, err := base64.RawURLEncoding.DecodeString(k.N)
		if err != nil {
			continue
		}
		eBytes, err := base64.RawURLEncoding.DecodeString(k.E)
		if err != nil {
			continue
		}
		var eInt int
		for _, b := range eBytes {
			eInt = eInt<<8 + int(b)
		}
		if eInt <= 0 {
			continue
		}
		parsed[k.Kid] = &rsa.PublicKey{
			N: new(big.Int).SetBytes(nBytes),
			E: eInt,
		}
	}

	v.mu.Lock()
	v.keys = parsed
	v.fetchedAt = time.Now().UTC()
	v.mu.Unlock()
	return nil
}
