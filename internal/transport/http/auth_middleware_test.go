package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"member-base/internal/models"
	"member-base/internal/services"
	"member-base/internal/services/audit"
	"member-base/internal/services/creator"
	"member-base/internal/services/membership"
	"member-base/internal/storage/repositories"
	auditrepo "member-base/internal/storage/repositories/audit_event"
	creatorrepo "member-base/internal/storage/repositories/creator"
	credrepo "member-base/internal/storage/repositories/creator_credential"
	membershiprepo "member-base/internal/storage/repositories/membership"
	httpTransport "member-base/internal/transport/http"
)

type testStore struct {
	mu          sync.Mutex
	creators    map[string]models.Creator
	creds       map[string]models.CreatorCredential
	byPrefix    map[string]string
	memberships map[string]models.Membership
	est         map[string]models.EstablishmentConfig
	auth        map[string]models.AuthenticationConfig
	credCfg     map[string]models.CredentialIssuanceConfig
	terms       map[string][]models.TermsVersion
	events      []models.AuditEvent
}

func newTestStore() *testStore {
	return &testStore{
		creators:    make(map[string]models.Creator),
		creds:       make(map[string]models.CreatorCredential),
		byPrefix:    make(map[string]string),
		memberships: make(map[string]models.Membership),
		est:         make(map[string]models.EstablishmentConfig),
		auth:        make(map[string]models.AuthenticationConfig),
		credCfg:     make(map[string]models.CredentialIssuanceConfig),
		terms:       make(map[string][]models.TermsVersion),
	}
}

func (s *testStore) RunInTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type creatorAdapter struct{ *testStore }
func (a *creatorAdapter) Save(_ context.Context, dto creatorrepo.SaveCreatorDTO) (*models.Creator, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	c := models.Creator{ID: dto.ID, Name: dto.Name, Status: dto.Status, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	a.creators[c.ID] = c; return &c, nil
}
func (a *creatorAdapter) FindByID(_ context.Context, id string) (*models.Creator, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	c, ok := a.creators[id]; if !ok { return nil, models.ErrNotFound }; return &c, nil
}
func (a *creatorAdapter) FindByFilter(_ context.Context, _ creatorrepo.CreatorFilter) (*repositories.PaginationDTO[*models.Creator], error) {
	return &repositories.PaginationDTO[*models.Creator]{}, nil
}
func (a *creatorAdapter) Update(_ context.Context, _ creatorrepo.SaveCreatorDTO) error { return nil }
func (a *creatorAdapter) Delete(_ context.Context, _ string) error { return nil }

type credAdapter struct{ *testStore }
func (a *credAdapter) Save(_ context.Context, dto credrepo.SaveCreatorCredentialDTO) (*models.CreatorCredential, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	c := models.CreatorCredential{ID: dto.ID, CreatorID: dto.CreatorID, Name: dto.Name, KeyPrefix: dto.KeyPrefix, KeyHash: dto.KeyHash, CreatedAt: time.Now().UTC()}
	a.creds[c.ID] = c; a.byPrefix[c.KeyPrefix] = c.ID; return &c, nil
}
func (a *credAdapter) FindByID(_ context.Context, id string) (*models.CreatorCredential, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	c, ok := a.creds[id]; if !ok { return nil, models.ErrNotFound }; return &c, nil
}
func (a *credAdapter) FindByPrefix(_ context.Context, prefix string) (*models.CreatorCredential, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	id, ok := a.byPrefix[prefix]; if !ok { return nil, models.ErrNotFound }; c := a.creds[id]; return &c, nil
}
func (a *credAdapter) FindByFilter(_ context.Context, f credrepo.CreatorCredentialFilter) (*repositories.PaginationDTO[*models.CreatorCredential], error) {
	a.mu.Lock(); defer a.mu.Unlock()
	var items []*models.CreatorCredential
	for _, c := range a.creds { if c.CreatorID == f.CreatorID { cp := c; items = append(items, &cp) } }
	return &repositories.PaginationDTO[*models.CreatorCredential]{Items: items}, nil
}
func (a *credAdapter) Update(_ context.Context, _ credrepo.SaveCreatorCredentialDTO) error { return nil }
func (a *credAdapter) Delete(_ context.Context, id string) error { return a.Revoke(context.Background(), id) }
func (a *credAdapter) Revoke(_ context.Context, id string) error {
	a.mu.Lock(); defer a.mu.Unlock()
	c := a.creds[id]; now := time.Now().UTC(); c.RevokedAt = &now; a.creds[id] = c; return nil
}
func (a *credAdapter) TouchLastUsed(_ context.Context, _ string) error { return nil }

type membershipAdapter struct{ *testStore }
func (a *membershipAdapter) Save(_ context.Context, dto membershiprepo.SaveMembershipDTO) (*models.Membership, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	m := models.Membership{ID: dto.ID, CreatorID: dto.CreatorID, Name: dto.Name, Description: dto.Description, ConfigVersion: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	a.memberships[m.ID] = m; return &m, nil
}
func (a *membershipAdapter) FindByID(_ context.Context, id string) (*models.Membership, error) {
	return a.FindByIDIncludeDeleted(context.Background(), id, false)
}
func (a *membershipAdapter) FindByIDIncludeDeleted(_ context.Context, id string, includeDeleted bool) (*models.Membership, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	m, ok := a.memberships[id]; if !ok || (!includeDeleted && m.DeletedAt != nil) { return nil, models.ErrNotFound }; return &m, nil
}
func (a *membershipAdapter) FindByFilter(_ context.Context, _ membershiprepo.MembershipFilter) (*repositories.PaginationDTO[*models.Membership], error) {
	return &repositories.PaginationDTO[*models.Membership]{}, nil
}
func (a *membershipAdapter) ListByCreator(_ context.Context, creatorID string, _, _ int) ([]models.Membership, int, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	var out []models.Membership
	for _, m := range a.memberships { if m.CreatorID == creatorID && m.DeletedAt == nil { out = append(out, m) } }
	return out, len(out), nil
}
func (a *membershipAdapter) Update(_ context.Context, dto membershiprepo.SaveMembershipDTO) error {
	a.mu.Lock(); defer a.mu.Unlock()
	ex := a.memberships[dto.ID]; ex.Name = dto.Name; ex.Description = dto.Description
	ex.ContactIdentifierKey = dto.ContactIdentifierKey; ex.ContactNotificationChannel = dto.ContactNotificationChannel
	ex.ActiveTermsVersion = dto.ActiveTermsVersion; ex.ConfigVersion++; a.memberships[dto.ID] = ex; return nil
}
func (a *membershipAdapter) Delete(_ context.Context, id string) error {
	a.mu.Lock(); defer a.mu.Unlock()
	m := a.memberships[id]; now := time.Now().UTC(); m.DeletedAt = &now; a.memberships[id] = m; return nil
}
func (a *membershipAdapter) Restore(_ context.Context, id string) error {
	a.mu.Lock(); defer a.mu.Unlock()
	m := a.memberships[id]; m.DeletedAt = nil; a.memberships[id] = m; return nil
}
func (a *membershipAdapter) ReplaceEstablishmentConfig(_ context.Context, id string, ids []models.IdentifierRequirement, deps []models.MembershipDependency) error {
	a.mu.Lock(); defer a.mu.Unlock(); a.est[id] = models.EstablishmentConfig{Identifiers: ids, Dependencies: deps}; return nil
}
func (a *membershipAdapter) GetEstablishmentConfig(_ context.Context, id string) (models.EstablishmentConfig, error) {
	a.mu.Lock(); defer a.mu.Unlock(); return a.est[id], nil
}
func (a *membershipAdapter) ReplaceAuthenticationConfig(_ context.Context, id string, auths []models.AuthenticatorRequirement) error {
	a.mu.Lock(); defer a.mu.Unlock(); a.auth[id] = models.AuthenticationConfig{Authenticators: auths}; return nil
}
func (a *membershipAdapter) GetAuthenticationConfig(_ context.Context, id string) (models.AuthenticationConfig, error) {
	a.mu.Lock(); defer a.mu.Unlock(); return a.auth[id], nil
}
func (a *membershipAdapter) UpsertCredentialIssuanceConfig(_ context.Context, cfg models.CredentialIssuanceConfig) error {
	a.mu.Lock(); defer a.mu.Unlock(); a.credCfg[cfg.MembershipID] = cfg; return nil
}
func (a *membershipAdapter) DeleteCredentialIssuanceConfig(_ context.Context, id string) error {
	a.mu.Lock(); defer a.mu.Unlock(); delete(a.credCfg, id); return nil
}
func (a *membershipAdapter) GetCredentialIssuanceConfig(_ context.Context, id string) (*models.CredentialIssuanceConfig, error) {
	a.mu.Lock(); defer a.mu.Unlock(); c, ok := a.credCfg[id]; if !ok { return nil, nil }; return &c, nil
}
func (a *membershipAdapter) CreateTermsVersion(_ context.Context, tv models.TermsVersion) error {
	a.mu.Lock(); defer a.mu.Unlock()
	for _, ex := range a.terms[tv.MembershipID] { if ex.Version == tv.Version { return models.ErrConflict } }
	a.terms[tv.MembershipID] = append([]models.TermsVersion{tv}, a.terms[tv.MembershipID]...)
	return nil
}
func (a *membershipAdapter) ListTermsVersions(_ context.Context, id string) ([]models.TermsVersion, error) {
	a.mu.Lock(); defer a.mu.Unlock(); return a.terms[id], nil
}

type auditAdapter struct{ *testStore }
func (a *auditAdapter) Save(_ context.Context, dto auditrepo.SaveAuditEventDTO) (*models.AuditEvent, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	ev := models.AuditEvent{ID: dto.ID, CreatorID: dto.CreatorID, MembershipID: dto.MembershipID, Operation: dto.Operation, CreatedAt: time.Now().UTC()}
	a.events = append(a.events, ev); return &ev, nil
}
func (a *auditAdapter) FindByFilter(_ context.Context, _ auditrepo.AuditEventFilter) (*repositories.PaginationDTO[*models.AuditEvent], error) {
	return &repositories.PaginationDTO[*models.AuditEvent]{}, nil
}
func (a *auditAdapter) ListByMembership(_ context.Context, creatorID, membershipID string, _, _ int) ([]models.AuditEvent, int, error) {
	a.mu.Lock(); defer a.mu.Unlock()
	var out []models.AuditEvent
	for _, ev := range a.events {
		if ev.CreatorID != nil && *ev.CreatorID == creatorID && ev.MembershipID != nil && *ev.MembershipID == membershipID {
			out = append(out, ev)
		}
	}
	return out, len(out), nil
}

func TestHTTPFiberComprehensiveEndpointsAndIsolation(t *testing.T) {
	st := newTestStore()
	auditSvc := audit.NewService(&auditAdapter{st})
	svcs := &services.Container{
		Audit:      auditSvc,
		Creator:    creator.NewService(&creatorAdapter{st}, &credAdapter{st}, st, auditSvc),
		Membership: membership.NewService(&membershipAdapter{st}, &auditAdapter{st}, st, auditSvc),
	}

	app, err := httpTransport.Setup(httpTransport.DefaultConfig(), svcs)
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}

	doReq := func(method, path, bearer string, body any) *http.Response {
		var rdr *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		} else {
			rdr = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, rdr)
		req.Header.Set("Content-Type", "application/json")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("app.Test %s %s: %v", method, path, err)
		}
		return resp
	}

	// Health & Catalogue (both GET and POST for vec-os)
	if resp := doReq(http.MethodGet, "/health", "", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /health: expected 200, got %d", resp.StatusCode)
	}
	if resp := doReq(http.MethodPost, "/health", "", map[string]any{}); resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /health: expected 200, got %d", resp.StatusCode)
	}
	if resp := doReq(http.MethodGet, "/api/v1/catalogue", "", nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/catalogue: expected 200, got %d", resp.StatusCode)
	}
	if resp := doReq(http.MethodPost, "/api/v1/catalogue", "", map[string]any{}); resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/catalogue: expected 200, got %d", resp.StatusCode)
	}

	// Unauthenticated & invalid token -> 401
	if resp := doReq(http.MethodPost, "/api/v1/memberships/list", "", map[string]any{}); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}
	if resp := doReq(http.MethodPost, "/api/v1/memberships/list", "mbc_bad_key", map[string]any{}); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad key, got %d", resp.StatusCode)
	}

	// Create Creator A & Creator B
	respA := doReq(http.MethodPost, "/api/v1/creators/create", "", map[string]any{"name": "Creator A"})
	var outA struct {
		Creator models.Creator `json:"creator"`
		APIKey  string         `json:"api_key"`
	}
	_ = json.NewDecoder(respA.Body).Decode(&outA)

	respB := doReq(http.MethodPost, "/api/v1/creators/create", "", map[string]any{"name": "Creator B"})
	var outB struct {
		Creator models.Creator `json:"creator"`
		APIKey  string         `json:"api_key"`
	}
	_ = json.NewDecoder(respB.Body).Decode(&outB)

	// Token via JSON access_token body works too
	if resp := doReq(http.MethodPost, "/api/v1/creators/get", "", map[string]any{"access_token": outA.APIKey}); resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 using access_token in body, got %d", resp.StatusCode)
	}

	// Creator B tries to spoof creator_id in body when creating membership -> still owned by Creator B!
	mRespB := doReq(http.MethodPost, "/api/v1/memberships/create", outB.APIKey, map[string]any{
		"creator_id": outA.Creator.ID,
		"name":       "B Membership",
		"establishment": map[string]any{
			"identifiers": []map[string]any{{"category": "email", "validators": []any{}}},
		},
	})
	if mRespB.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d", mRespB.StatusCode)
	}
	var mCfgB models.MembershipConfiguration
	_ = json.NewDecoder(mRespB.Body).Decode(&mCfgB)
	if mCfgB.Membership.CreatorID != outB.Creator.ID {
		t.Fatalf("ownership must come from authenticated creator %s, not request body %s", outB.Creator.ID, mCfgB.Membership.CreatorID)
	}

	// Creator A creates membership and updates all configuration surfaces
	mRespA := doReq(http.MethodPost, "/api/v1/memberships/create", outA.APIKey, map[string]any{
		"name": "Gold Tier",
		"establishment": map[string]any{
			"identifiers": []map[string]any{
				{"category": "email", "validators": []map[string]any{{"type": "email_syntax"}}},
			},
		},
	})
	var mCfgA models.MembershipConfiguration
	_ = json.NewDecoder(mRespA.Body).Decode(&mCfgA)
	mID := mCfgA.Membership.ID

	// Update auth, credential issuance, contact identifier, terms
	if resp := doReq(http.MethodPost, "/api/v1/memberships/configuration/authentication/update", outA.APIKey, map[string]any{
		"membership_id": mID,
		"authentication": map[string]any{
			"authenticators": []map[string]any{{"identifier_key": "email", "authenticator_type": "password"}},
		},
	}); resp.StatusCode != http.StatusOK {
		t.Fatalf("auth config update: expected 200, got %d", resp.StatusCode)
	}
	if resp := doReq(http.MethodPost, "/api/v1/memberships/configuration/credential-issuance/update", outA.APIKey, map[string]any{
		"membership_id":       mID,
		"credential_issuance": map[string]any{"credential_type": "opaque_access_token", "expiration_seconds": 3600},
	}); resp.StatusCode != http.StatusOK {
		t.Fatalf("credential issuance update: expected 200, got %d", resp.StatusCode)
	}
	if resp := doReq(http.MethodPost, "/api/v1/memberships/configuration/contact-identifier/update", outA.APIKey, map[string]any{
		"membership_id":  mID,
		"identifier_key": "email",
	}); resp.StatusCode != http.StatusOK {
		t.Fatalf("contact identifier update: expected 200, got %d", resp.StatusCode)
	}
	if resp := doReq(http.MethodPost, "/api/v1/memberships/terms/publish", outA.APIKey, map[string]any{
		"membership_id": mID, "version": "1.0", "title": "TOS",
	}); resp.StatusCode != http.StatusCreated {
		t.Fatalf("terms publish: expected 201, got %d", resp.StatusCode)
	}

	// Cross-creator rejection across endpoints
	for _, path := range []string{
		"/api/v1/memberships/get",
		"/api/v1/memberships/configuration/get",
		"/api/v1/memberships/delete",
		"/api/v1/memberships/terms/list",
		"/api/v1/memberships/audit-events/list",
	} {
		if resp := doReq(http.MethodPost, path, outB.APIKey, map[string]any{"membership_id": mID}); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("cross-creator %s: expected 404, got %d", path, resp.StatusCode)
		}
	}

	// Soft delete -> active endpoints return 404 -> restore -> 200 again
	if resp := doReq(http.MethodPost, "/api/v1/memberships/delete", outA.APIKey, map[string]any{"membership_id": mID}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: expected 204, got %d", resp.StatusCode)
	}
	if resp := doReq(http.MethodPost, "/api/v1/memberships/get", outA.APIKey, map[string]any{"membership_id": mID}); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("get deleted: expected 404, got %d", resp.StatusCode)
	}
	if resp := doReq(http.MethodPost, "/api/v1/memberships/restore", outA.APIKey, map[string]any{"membership_id": mID}); resp.StatusCode != http.StatusOK {
		t.Fatalf("restore: expected 200, got %d", resp.StatusCode)
	}
}
