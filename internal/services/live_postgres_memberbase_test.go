package services_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"member-base/internal/config"
	"member-base/internal/models"
	"member-base/internal/services"
	"member-base/internal/services/authentication"
	"member-base/internal/services/establishment"
	"member-base/internal/services/membership"
	"member-base/internal/storage"
	"member-base/internal/storage/dbs"
	httpTransport "member-base/internal/transport/http"
)

func TestLivePostgresMemberBaseFoundation(t *testing.T) {
	if os.Getenv("RUN_LIVE_POSTGRES_TESTS") != "1" {
		t.Skip("set RUN_LIVE_POSTGRES_TESTS=1 to run live PostgreSQL integration tests")
	}

	ctx := context.Background()
	pool, err := dbs.InitPostgresPool(ctx, dbs.NewPostgresConfigFromEnv())
	if err != nil {
		t.Fatalf("InitPostgresPool: %v", err)
	}
	defer pool.Close()

	driver := &storage.Driver{
		Active:   storage.DriverPostgres,
		Postgres: pool,
	}
	svcs, err := services.NewContainer(ctx, driver, config.Config{})
	if err != nil {
		t.Fatalf("NewContainer: %v", err)
	}

	// 1. Creator creation, credential rotation, revocation
	crA, credA, keyA, err := svcs.Creator.CreateCreator(ctx, "Live Creator A", "ci-a")
	if err != nil {
		t.Fatalf("CreateCreator A: %v", err)
	}
	crB, _, keyB, err := svcs.Creator.CreateCreator(ctx, "Live Creator B", "ci-b")
	if err != nil {
		t.Fatalf("CreateCreator B: %v", err)
	}
	if _, _, err := svcs.Creator.ValidateAPIKey(ctx, keyA); err != nil {
		t.Fatalf("ValidateAPIKey A: %v", err)
	}
	rotatedA, newKeyA, err := svcs.Creator.RotateCredential(ctx, crA.ID, credA.ID)
	if err != nil {
		t.Fatalf("RotateCredential: %v", err)
	}
	if _, _, err := svcs.Creator.ValidateAPIKey(ctx, keyA); !errors.Is(err, models.ErrUnauthorized) {
		t.Fatalf("expected old rotated key to fail, got %v", err)
	}
	if _, _, err := svcs.Creator.ValidateAPIKey(ctx, newKeyA); err != nil {
		t.Fatalf("expected new rotated key to succeed: %v", err)
	}
	_ = rotatedA
	_ = keyB

	// 2. Membership + full config + terms + soft delete + restore
	emailKey := "email"
	cfg, err := svcs.Membership.CreateMembership(ctx, crA.ID, membership.CreateInput{
		Name: "Live PG Membership",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{
					Category: models.IdentifierCategoryEmail,
					Validators: []models.ValidatorConfig{
						{Type: models.ValidatorEmailSyntax},
						{Type: models.ValidatorEmailOwnership},
					},
				},
			},
		},
		Authentication: &models.AuthenticationConfig{
			Authenticators: []models.AuthenticatorRequirement{
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorPassword},
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorTOTP},
			},
		},
		CredentialIssuance: &models.CredentialIssuanceConfig{
			CredentialType:    models.CredentialTypeOpaqueAccessToken,
			ExpirationSeconds: 3600,
		},
		ContactIdentifier: &emailKey,
	})
	if err != nil {
		t.Fatalf("CreateMembership: %v", err)
	}

	// Cross-creator isolation in live DB
	if _, err := svcs.Membership.GetMembership(ctx, crB.ID, cfg.Membership.ID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-creator GetMembership, got %v", err)
	}

	// Terms versioning & duplicate conflict in live DB
	if _, err := svcs.Membership.PublishTermsVersion(ctx, crA.ID, cfg.Membership.ID, "v1", "Terms v1", "https://example.com/v1", "hash1"); err != nil {
		t.Fatalf("PublishTermsVersion v1: %v", err)
	}
	if _, err := svcs.Membership.PublishTermsVersion(ctx, crA.ID, cfg.Membership.ID, "v1", "Dup", "", ""); !errors.Is(err, models.ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate terms version in PG, got %v", err)
	}

	// Soft delete -> inaccessible -> restore -> accessible
	if err := svcs.Membership.SoftDeleteMembership(ctx, crA.ID, cfg.Membership.ID); err != nil {
		t.Fatalf("SoftDeleteMembership: %v", err)
	}
	if _, err := svcs.Membership.GetMembership(ctx, crA.ID, cfg.Membership.ID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after soft delete, got %v", err)
	}
	if _, err := svcs.Membership.RestoreMembership(ctx, crA.ID, cfg.Membership.ID); err != nil {
		t.Fatalf("RestoreMembership: %v", err)
	}

	// 3. Transaction rollback test: invalid dependency mid-create must not leave partial membership row
	_, beforeTotal, err := svcs.Membership.ListMemberships(ctx, crA.ID, 50, 0)
	if err != nil {
		t.Fatalf("ListMemberships: %v", err)
	}
	_, _ = svcs.Membership.CreateMembership(ctx, crA.ID, membership.CreateInput{
		Name: "Should Rollback",
		Establishment: models.EstablishmentConfig{
			Identifiers:  []models.IdentifierRequirement{{Category: models.IdentifierCategoryEmail}},
			Dependencies: []models.MembershipDependency{{DependencyMembershipID: "nonexistent-id"}},
		},
	})
	_, afterTotal, err := svcs.Membership.ListMemberships(ctx, crA.ID, 50, 0)
	if err != nil || afterTotal != beforeTotal {
		t.Fatalf("expected membership count to remain %d after failed create, got %d", beforeTotal, afterTotal)
	}

	// 4. DB-level constraint checks: self-dependency CHECK and audit immutability trigger
	if _, err := pool.Exec(ctx, `
		INSERT INTO membership_dependencies (id, membership_id, dependency_membership_id, selected_authenticators)
		VALUES ('self-dep-test', $1, $1, '[]'::jsonb)
	`, cfg.Membership.ID); err == nil {
		t.Fatal("expected PostgreSQL CHECK constraint to reject self-dependency")
	}

	events, total, err := svcs.Membership.ListAuditEvents(ctx, crA.ID, cfg.Membership.ID, 50, 0)
	if err != nil || total < 4 || len(events) < 4 {
		t.Fatalf("expected >=4 audit events, got total=%d err=%v", total, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE audit_events SET operation = 'tampered' WHERE id = $1`, events[0].ID); err == nil {
		t.Fatal("expected audit_events immutability trigger to reject UPDATE")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM audit_events WHERE id = $1`, events[0].ID); err == nil {
		t.Fatal("expected audit_events immutability trigger to reject DELETE")
	}

	// 5. Phase 2 live PostgreSQL member establishment, identifier replacement, lifecycle, & concurrency
	mem, _, err := svcs.Establishment.InitiateEstablishment(ctx, crA.ID, cfg.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: "live-member@example.com"},
	})
	if err != nil {
		t.Fatalf("InitiateEstablishment: %v", err)
	}
	if _, err := svcs.Establishment.ExecuteValidator(ctx, crA.ID, mem.ID, "email", models.ValidatorEmailSyntax, establishment.ValidatorInput{}, models.ActorTypeMember); err != nil {
		t.Fatalf("ExecuteValidator syntax: %v", err)
	}
	liveNotif := &liveTestNotifier{}
	svcs.Establishment.SetProviders(liveNotif, nil)
	if _, err := svcs.Establishment.IssueValidatorChallenge(ctx, crA.ID, mem.ID, "email", models.ValidatorEmailOwnership, models.ActorTypeMember); err != nil {
		t.Fatalf("IssueValidatorChallenge ownership: %v", err)
	}
	if _, err := svcs.Establishment.ExecuteValidator(ctx, crA.ID, mem.ID, "email", models.ValidatorEmailOwnership, establishment.ValidatorInput{VerificationCode: liveNotif.lastSecret}, models.ActorTypeMember); err != nil {
		t.Fatalf("ExecuteValidator ownership: %v", err)
	}
	if _, err := svcs.Establishment.EnrollAuthenticator(ctx, crA.ID, mem.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "email", AuthenticatorType: models.AuthenticatorPassword, Password: "LivePassword123!",
	}); err != nil {
		t.Fatalf("EnrollAuthenticator password: %v", err)
	}
	totpInit, err := svcs.Establishment.EnrollAuthenticator(ctx, crA.ID, mem.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "email", AuthenticatorType: models.AuthenticatorTOTP,
	})
	if err != nil || totpInit.TOTPQRCodeDataURL == "" {
		t.Fatalf("TOTP initiate in live DB failed: %v", err)
	}
	if err := svcs.Establishment.DiscardPendingIdentifier(ctx, crA.ID, mem.ID, "email", models.ActorTypeMember); err != nil {
		t.Fatalf("DiscardPendingIdentifier in live DB: %v", err)
	}

	// Concurrent establishment initiation race for the same email in the same membership
	var wg sync.WaitGroup
	var mu sync.Mutex
	memberIDs := make(map[string]struct{})
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m, _, err := svcs.Establishment.InitiateEstablishment(ctx, crA.ID, cfg.Membership.ID, []establishment.InitialIdentifierInput{
				{IdentifierKey: "email", Value: "race@example.com"},
			})
			if err == nil && m != nil {
				mu.Lock()
				memberIDs[m.ID] = struct{}{}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(memberIDs) != 1 {
		t.Fatalf("expected exactly 1 member created under concurrent initiation race, got %d", len(memberIDs))
	}

	// 6. Phase 2 Fiber HTTP routes end-to-end against live PostgreSQL
	app, err := httpTransport.Setup(httpTransport.DefaultConfig(), svcs)
	if err != nil {
		t.Fatalf("httpTransport.Setup: %v", err)
	}
	doPost := func(path, token string, body any) *http.Response {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("app.Test %s: %v", path, err)
		}
		return resp
	}
	initResp := doPost("/api/v1/establishments/initiate", newKeyA, map[string]any{
		"membership_id": cfg.Membership.ID,
		"initial_identifiers": []map[string]any{
			{"identifier_key": "email", "value": "http-p2@example.com"},
		},
	})
	if initResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/establishments/initiate: expected 201, got %d", initResp.StatusCode)
	}
	var initBody struct {
		Member models.Member `json:"member"`
	}
	_ = json.NewDecoder(initResp.Body).Decode(&initBody)

	if resp := doPost("/api/v1/members/progress", newKeyA, map[string]any{"member_id": initBody.Member.ID}); resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/members/progress: expected 200, got %d", resp.StatusCode)
	}
	if resp := doPost("/api/v1/members/get", keyB, map[string]any{"member_id": initBody.Member.ID}); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-creator POST /api/v1/members/get: expected 404, got %d", resp.StatusCode)
	}

	// 7. Phase 3 live PostgreSQL authentication & opaque credential issuance + validation + revocation
	p3Cfg, err := svcs.Membership.CreateMembership(ctx, crA.ID, membership.CreateInput{
		Name: "Phase 3 Auth Membership",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryEmail, Validators: []models.ValidatorConfig{{Type: models.ValidatorEmailSyntax}}},
			},
		},
		Authentication: &models.AuthenticationConfig{
			Authenticators: []models.AuthenticatorRequirement{
				{IdentifierKey: "email", AuthenticatorType: models.AuthenticatorPassword},
			},
		},
		CredentialIssuance: &models.CredentialIssuanceConfig{
			CredentialType:    models.CredentialTypeOpaqueAccessToken,
			ExpirationSeconds: 3600,
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership Phase 3: %v", err)
	}
	p3Email := "p3-live-" + crA.ID[:8] + "@example.com"
	p3Mem, _, err := svcs.Establishment.InitiateEstablishment(ctx, crA.ID, p3Cfg.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: p3Email},
	})
	if err != nil {
		t.Fatalf("InitiateEstablishment Phase 3: %v", err)
	}
	_, _ = svcs.Establishment.ExecuteValidator(ctx, crA.ID, p3Mem.ID, "email", models.ValidatorEmailSyntax, establishment.ValidatorInput{}, models.ActorTypeMember)
	_, _ = svcs.Establishment.EnrollAuthenticator(ctx, crA.ID, p3Mem.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "email", AuthenticatorType: models.AuthenticatorPassword, Password: "Phase3Password!",
	})
	if _, _, err := svcs.Establishment.CompleteEstablishment(ctx, crA.ID, p3Mem.ID); err != nil {
		t.Fatalf("CompleteEstablishment for Phase 3: %v", err)
	}

	authInit, err := svcs.Authentication.InitiateAuthentication(ctx, p3Cfg.Membership.ID, "email", "", p3Email)
	if err != nil || authInit.ResultCode != models.AuthCodeRequired || len(authInit.Tasks) != 1 {
		t.Fatalf("InitiateAuthentication live DB: %+v err=%v", authInit, err)
	}
	authDone, err := svcs.Authentication.SubmitEvidence(ctx, authInit.Attempt.ID, authInit.Tasks[0].ID, authentication.EvidenceInput{
		Password: "Phase3Password!",
	})
	if err != nil || authDone.ResultCode != models.AuthCodeSuccessful || !authDone.CredentialIssued || authDone.Credential == nil {
		t.Fatalf("SubmitEvidence live DB: %+v err=%v", authDone, err)
	}
	valResp := doPost("/api/v1/credentials/validate", authDone.Credential.AccessToken, map[string]any{})
	if valResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/credentials/validate: expected 200, got %d", valResp.StatusCode)
	}
	if err := svcs.Credential.RevokeCredential(ctx, crA.ID, authDone.Credential.Credential.ID); err != nil {
		t.Fatalf("RevokeCredential live DB: %v", err)
	}
	valAfterRevoke := doPost("/api/v1/credentials/validate", authDone.Credential.AccessToken, map[string]any{})
	if valAfterRevoke.StatusCode != http.StatusUnauthorized {
		t.Fatalf("POST /api/v1/credentials/validate after revoke: expected 401, got %d", valAfterRevoke.StatusCode)
	}

	// HTTP /api/v1/auth/* and /api/v1/credentials/{get,revoke} end-to-end
	httpAuthInit := doPost("/api/v1/auth/initiate", "", map[string]any{
		"membership_id":  p3Cfg.Membership.ID,
		"identifier_key": "email",
		"value":          p3Email,
	})
	if httpAuthInit.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/auth/initiate: expected 200, got %d", httpAuthInit.StatusCode)
	}
	var httpInitRes models.AuthenticationResult
	_ = json.NewDecoder(httpAuthInit.Body).Decode(&httpInitRes)

	httpSubmit := doPost("/api/v1/auth/evidence/submit", "", map[string]any{
		"attempt_id": httpInitRes.Attempt.ID,
		"task_id":    httpInitRes.Tasks[0].ID,
		"password":   "Phase3Password!",
	})
	if httpSubmit.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/auth/evidence/submit: expected 200, got %d", httpSubmit.StatusCode)
	}
	var httpDoneRes models.AuthenticationResult
	_ = json.NewDecoder(httpSubmit.Body).Decode(&httpDoneRes)
	if httpDoneRes.ResultCode != models.AuthCodeSuccessful || !httpDoneRes.CredentialIssued {
		t.Fatalf("expected successful HTTP auth with credential, got %+v", httpDoneRes)
	}

	// Creator A can get/revoke credential; Creator B gets 404
	if resp := doPost("/api/v1/credentials/get", keyB, map[string]any{"credential_id": httpDoneRes.Credential.Credential.ID}); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-creator POST /api/v1/credentials/get: expected 404, got %d", resp.StatusCode)
	}
	if resp := doPost("/api/v1/credentials/get", newKeyA, map[string]any{"credential_id": httpDoneRes.Credential.Credential.ID}); resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/credentials/get: expected 200, got %d", resp.StatusCode)
	}
	if resp := doPost("/api/v1/credentials/revoke", newKeyA, map[string]any{"credential_id": httpDoneRes.Credential.Credential.ID}); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /api/v1/credentials/revoke: expected 204, got %d", resp.StatusCode)
	}

	// 8. Phase 4 live PostgreSQL Discovery & Establishment URLs (public self-service + concurrency)
	// Discovery identifiers & search
	if resp := doPost("/api/v1/discovery/identifiers", "", map[string]any{}); resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/discovery/identifiers: expected 200, got %d", resp.StatusCode)
	}
	discNoMatch := doPost("/api/v1/discovery/search", "", map[string]any{"category": "email", "value": "unknown-p4@example.com"})
	var discRes models.DiscoveryResponse
	_ = json.NewDecoder(discNoMatch.Body).Decode(&discRes)
	if discRes.Matched || len(discRes.Matches) != 0 {
		t.Fatalf("expected no-match discovery, got %+v", discRes)
	}

	discMatch := doPost("/api/v1/discovery/search", "", map[string]any{"category": "email", "value": p3Email})
	var discMatchRes models.DiscoveryResponse
	_ = json.NewDecoder(discMatch.Body).Decode(&discMatchRes)
	if !discMatchRes.Matched || len(discMatchRes.Matches) != 1 || discMatchRes.Matches[0].MembershipID != p3Cfg.Membership.ID {
		t.Fatalf("expected p3Cfg match, got %+v", discMatchRes)
	}

	// Establishment URL lifecycle: concurrent get-or-create -> single URL
	var urlWg sync.WaitGroup
	var urlMu sync.Mutex
	var issuedURL string
	urlRecordIDs := make(map[string]struct{})
	for i := 0; i < 5; i++ {
		urlWg.Add(1)
		go func() {
			defer urlWg.Done()
			res, err := svcs.EstablishmentURL.GetOrCreateURL(ctx, crA.ID, p3Cfg.Membership.ID, "https://app.example.com/join")
			if err == nil {
				urlMu.Lock()
				urlRecordIDs[res.URLRecord.ID] = struct{}{}
				if res.EstablishmentURL != "" {
					issuedURL = res.EstablishmentURL
				}
				urlMu.Unlock()
			}
		}()
	}
	urlWg.Wait()
	if len(urlRecordIDs) != 1 || !strings.Contains(issuedURL, "token=mbe_") {
		t.Fatalf("expected 1 current URL record across concurrent calls, got %d url=%q", len(urlRecordIDs), issuedURL)
	}
	urlToken := strings.SplitN(issuedURL, "token=", 2)[1]

	// Disable -> public resolve 403 -> Enable -> public resolve 200
	if resp := doPost("/api/v1/memberships/establishment-url/disable", newKeyA, map[string]any{"membership_id": p3Cfg.Membership.ID}); resp.StatusCode != http.StatusOK {
		t.Fatalf("disable url: expected 200, got %d", resp.StatusCode)
	}
	if resp := doPost("/api/v1/public/establish/resolve", "", map[string]any{"token": urlToken}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("disabled public resolve: expected 403, got %d", resp.StatusCode)
	}
	if resp := doPost("/api/v1/memberships/establishment-url/enable", newKeyA, map[string]any{"membership_id": p3Cfg.Membership.ID}); resp.StatusCode != http.StatusOK {
		t.Fatalf("enable url: expected 200, got %d", resp.StatusCode)
	}
	if resp := doPost("/api/v1/public/establish/resolve", "", map[string]any{"token": urlToken}); resp.StatusCode != http.StatusOK {
		t.Fatalf("re-enabled public resolve: expected 200, got %d", resp.StatusCode)
	}

	// Public self-service: start new pending member -> regenerate URL -> continue pending with new URL -> complete!
	startResp := doPost("/api/v1/public/establish/start", "", map[string]any{
		"token": urlToken,
		"initial_identifiers": []map[string]any{
			{"identifier_key": "email", "value": "self-service@example.com"},
		},
	})
	if startResp.StatusCode != http.StatusOK {
		t.Fatalf("public start: expected 200, got %d", startResp.StatusCode)
	}
	var startRes models.PublicEstablishmentStartResult
	_ = json.NewDecoder(startResp.Body).Decode(&startRes)
	if startRes.Outcome != "new_pending" || startRes.Member == nil {
		t.Fatalf("expected new_pending, got %+v", startRes)
	}

	// Regenerate URL -> old token rejected, new token continues pending member
	regenResp := doPost("/api/v1/memberships/establishment-url/regenerate", newKeyA, map[string]any{
		"membership_id": p3Cfg.Membership.ID,
		"base_url":      "https://app.example.com/join",
	})
	var regenRes models.EstablishmentURLResponse
	_ = json.NewDecoder(regenResp.Body).Decode(&regenRes)
	newURLToken := strings.SplitN(regenRes.EstablishmentURL, "token=", 2)[1]

	if resp := doPost("/api/v1/public/establish/resolve", "", map[string]any{"token": urlToken}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("superseded url should be 403, got %d", resp.StatusCode)
	}
	contResp := doPost("/api/v1/public/establish/start", "", map[string]any{
		"token": newURLToken,
		"initial_identifiers": []map[string]any{
			{"identifier_key": "email", "value": "self-service@example.com"},
		},
	})
	var contRes models.PublicEstablishmentStartResult
	_ = json.NewDecoder(contResp.Body).Decode(&contRes)
	if contRes.Outcome != "continued_pending" || contRes.Member.ID != startRes.Member.ID {
		t.Fatalf("expected continued_pending for %s, got %+v", startRes.Member.ID, contRes)
	}

	// Complete self-service establishment via newURLToken
	_ = doPost("/api/v1/public/establish/validators/execute", "", map[string]any{
		"token": newURLToken, "member_id": startRes.Member.ID, "identifier_key": "email", "validator_type": "email_syntax",
	})
	_ = doPost("/api/v1/public/establish/authenticators/enroll", "", map[string]any{
		"token": newURLToken, "member_id": startRes.Member.ID, "identifier_key": "email", "authenticator_type": "password", "password": "SelfService123!",
	})
	compResp := doPost("/api/v1/public/establish/complete", "", map[string]any{
		"token": newURLToken, "member_id": startRes.Member.ID,
	})
	if compResp.StatusCode != http.StatusOK {
		t.Fatalf("public complete: expected 200, got %d", compResp.StatusCode)
	}

	// Revoke URL -> permanently invalid
	if resp := doPost("/api/v1/memberships/establishment-url/revoke", newKeyA, map[string]any{"membership_id": p3Cfg.Membership.ID}); resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke url: expected 200, got %d", resp.StatusCode)
	}
	if resp := doPost("/api/v1/memberships/establishment-url/enable", newKeyA, map[string]any{"membership_id": p3Cfg.Membership.ID}); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("enable revoked url: expected 404 (no current url), got %d", resp.StatusCode)
	}

	// 9. Phase 4 comprehensive gaps: multi-membership discovery, pending exclusion, suspended/historical discovery,
	//    cross-creator URL isolation, cross-membership public URL tampering, already_established + reestablish resolve,
	//    new URL after revoke, concurrent regenerate & concurrent public start.
	// New URL after revoke succeeds & repeated get-or-create returns already_issued=true
	afterRevokeURL, err := svcs.EstablishmentURL.GetOrCreateURL(ctx, crA.ID, p3Cfg.Membership.ID, "https://app.example.com/join")
	if err != nil || afterRevokeURL.EstablishmentURL == "" || afterRevokeURL.AlreadyIssued {
		t.Fatalf("expected fresh URL after revoke, got %+v err=%v", afterRevokeURL, err)
	}
	repeatURL, err := svcs.EstablishmentURL.GetOrCreateURL(ctx, crA.ID, p3Cfg.Membership.ID, "https://app.example.com/join")
	if err != nil || !repeatURL.AlreadyIssued || repeatURL.EstablishmentURL != "" {
		t.Fatalf("expected already_issued=true on repeat get-or-create, got %+v err=%v", repeatURL, err)
	}
	freshToken := strings.SplitN(afterRevokeURL.EstablishmentURL, "token=", 2)[1]

	// Cross-creator URL management rejected (404)
	for _, path := range []string{
		"/api/v1/memberships/establishment-url/get-or-create",
		"/api/v1/memberships/establishment-url/regenerate",
		"/api/v1/memberships/establishment-url/disable",
		"/api/v1/memberships/establishment-url/enable",
		"/api/v1/memberships/establishment-url/revoke",
	} {
		if resp := doPost(path, keyB, map[string]any{"membership_id": p3Cfg.Membership.ID}); resp.StatusCode != http.StatusNotFound {
			t.Fatalf("cross-creator %s: expected 404, got %d", path, resp.StatusCode)
		}
	}

	// Cross-membership member tampering via public URL rejected (404)
	if resp := doPost("/api/v1/public/establish/progress", "", map[string]any{
		"token":     freshToken,
		"member_id": mem.ID, // belongs to cfg.Membership.ID, not p3Cfg.Membership.ID
	}); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-membership public progress: expected 404, got %d", resp.StatusCode)
	}

	// Multi-membership discovery: establish the same p3Email in a second membership (cfg2)
	cfg2, err := svcs.Membership.CreateMembership(ctx, crB.ID, membership.CreateInput{
		Name: "Creator B Discovery Membership",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryEmail, Validators: []models.ValidatorConfig{{Type: models.ValidatorEmailSyntax}}},
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership cfg2: %v", err)
	}
	// Pending member in cfg2 is NOT discoverable yet
	pendB, _, _ := svcs.Establishment.InitiateEstablishment(ctx, crB.ID, cfg2.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "email", Value: p3Email},
	})
	discBeforeEst, _ := svcs.Discovery.DiscoverMemberships(ctx, models.IdentifierCategoryEmail, "", "", p3Email)
	if len(discBeforeEst.Matches) != 1 {
		t.Fatalf("expected pending member excluded from discovery (1 match), got %d", len(discBeforeEst.Matches))
	}
	// Complete pendB -> now 2 separate memberships match p3Email!
	_, _ = svcs.Establishment.ExecuteValidator(ctx, crB.ID, pendB.ID, "email", models.ValidatorEmailSyntax, establishment.ValidatorInput{}, models.ActorTypeMember)
	_, _, _ = svcs.Establishment.CompleteEstablishment(ctx, crB.ID, pendB.ID)
	discTwo, _ := svcs.Discovery.DiscoverMemberships(ctx, models.IdentifierCategoryEmail, "", "", p3Email)
	if !discTwo.Matched || len(discTwo.Matches) != 2 {
		t.Fatalf("expected 2 separate membership matches, got %+v", discTwo)
	}

	// Suspended established member remains discoverable
	if _, err := svcs.Member.SuspendMember(ctx, crB.ID, pendB.ID); err != nil {
		t.Fatalf("SuspendMember pendB: %v", err)
	}
	discSuspended, _ := svcs.Discovery.DiscoverMemberships(ctx, models.IdentifierCategoryEmail, "", "", p3Email)
	if len(discSuspended.Matches) != 2 {
		t.Fatalf("expected suspended established member to remain discoverable (2 matches), got %d", len(discSuspended.Matches))
	}

	// Already established member accessing public start -> already_established (+ reestablishment_url when terms updated)
	if _, err := svcs.Membership.PublishTermsVersion(ctx, crA.ID, p3Cfg.Membership.ID, "v2", "P3 Terms v2", "", ""); err != nil {
		t.Fatalf("PublishTermsVersion p3Cfg: %v", err)
	}
	alreadyResp := doPost("/api/v1/public/establish/start", "", map[string]any{
		"token":               freshToken,
		"initial_identifiers": []map[string]any{{"identifier_key": "email", "value": p3Email}},
	})
	var alreadyRes models.PublicEstablishmentStartResult
	_ = json.NewDecoder(alreadyResp.Body).Decode(&alreadyRes)
	if alreadyRes.Outcome != "already_established" || !strings.Contains(alreadyRes.ReestablishmentURL, "token=mbr_") {
		t.Fatalf("expected already_established with reestablishment_url, got %+v", alreadyRes)
	}

	// Public reestablishment resolve with mbr_ token
	mbrToken := strings.SplitN(alreadyRes.ReestablishmentURL, "token=", 2)[1]
	reestResolve := doPost("/api/v1/public/reestablish/resolve", "", map[string]any{"token": mbrToken})
	if reestResolve.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/public/reestablish/resolve: expected 200, got %d", reestResolve.StatusCode)
	}

	// Concurrent public start for the same email -> exactly 1 member created
	raceEmail := "public-race-" + crA.ID[:8] + "@example.com"
	var pubWg sync.WaitGroup
	var pubMu sync.Mutex
	pubIDs := make(map[string]struct{})
	for i := 0; i < 5; i++ {
		pubWg.Add(1)
		go func() {
			defer pubWg.Done()
			res, err := svcs.EstablishmentURL.StartOrContinueByURL(ctx, freshToken, []establishment.InitialIdentifierInput{
				{IdentifierKey: "email", Value: raceEmail},
			})
			if err == nil && res.Member != nil {
				pubMu.Lock()
				pubIDs[res.Member.ID] = struct{}{}
				pubMu.Unlock()
			}
		}()
	}
	pubWg.Wait()
	if len(pubIDs) != 1 {
		t.Fatalf("expected 1 member from concurrent public start, got %d", len(pubIDs))
	}

	// 10. Country-aware phone:NG, HTTP validator challenge endpoints, and Google OIDC HTTP execution in live DB
	liveGoogle := &liveTestGoogle{sub: "live-google-sub-" + crA.ID[:8], nonce: "live-nonce-123"}
	svcs.Establishment.SetProviders(liveNotif, liveGoogle)
	ngCfg, err := svcs.Membership.CreateMembership(ctx, crA.ID, membership.CreateInput{
		Name: "Live NG/GH Phone + Validators",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryPhone, AllowedCountryCodes: []string{"NG", "GH"}, Validators: []models.ValidatorConfig{{Type: models.ValidatorPhoneSyntax}}},
				{Category: models.IdentifierCategoryEmail, Validators: []models.ValidatorConfig{{Type: models.ValidatorEmailOwnership}}},
				{Category: models.IdentifierCategoryGoogleAccount, Validators: []models.ValidatorConfig{{Type: models.ValidatorGoogleOIDC}}},
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership NG: %v", err)
	}
	ngURL, err := svcs.EstablishmentURL.GetOrCreateURL(ctx, crA.ID, ngCfg.Membership.ID, "https://app.example.com/establish")
	if err != nil {
		t.Fatalf("GetOrCreateURL NG: %v", err)
	}
	ngToken := strings.SplitN(ngURL.EstablishmentURL, "token=", 2)[1]

	ngInitResp := doPost("/api/v1/establishments/initiate", newKeyA, map[string]any{
		"membership_id": ngCfg.Membership.ID,
		"initial_identifiers": []map[string]any{
			{"identifier_key": "phone", "country_code": "NG", "value": "0803 123 4567"},
			{"identifier_key": "email", "value": "ng-live@example.com"},
			{"identifier_key": "google_account", "value": liveGoogle.sub},
		},
	})
	if ngInitResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/v1/establishments/initiate NG: expected 201, got %d", ngInitResp.StatusCode)
	}
	var ngInitBody struct {
		Member models.Member `json:"member"`
	}
	_ = json.NewDecoder(ngInitResp.Body).Decode(&ngInitBody)
	if lookupNG, err := svcs.Member.LookupByIdentifier(ctx, crA.ID, ngCfg.Membership.ID, "phone", "NG", "08031234567"); err != nil || lookupNG.MatchedIdentifier.CountryCode != "NG" || lookupNG.MatchedIdentifier.NormalizedValue != "+2348031234567" {
		t.Fatalf("expected persisted NG phone lookup in live DB, got %+v err=%v", lookupNG, err)
	}

	// Protected challenge endpoint for email_ownership
	chalResp := doPost("/api/v1/establishments/validators/challenge", newKeyA, map[string]any{
		"member_id":      ngInitBody.Member.ID,
		"identifier_key": "email",
		"validator_type": "email_ownership",
	})
	if chalResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/establishments/validators/challenge: expected 200, got %d", chalResp.StatusCode)
	}
	execEmailResp := doPost("/api/v1/establishments/validators/execute", newKeyA, map[string]any{
		"member_id":         ngInitBody.Member.ID,
		"identifier_key":    "email",
		"validator_type":    "email_ownership",
		"verification_code": liveNotif.lastSecret,
	})
	if execEmailResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/establishments/validators/execute email_ownership: expected 200, got %d", execEmailResp.StatusCode)
	}

	// Public challenge endpoint + Google OIDC execute endpoint
	pubChalResp := doPost("/api/v1/public/establish/validators/challenge", "", map[string]any{
		"token":          ngToken,
		"member_id":      ngInitBody.Member.ID,
		"identifier_key": "email",
		"validator_type": "email_ownership",
	})
	if pubChalResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/public/establish/validators/challenge: expected 200, got %d", pubChalResp.StatusCode)
	}
	pubGoogleResp := doPost("/api/v1/public/establish/validators/execute", "", map[string]any{
		"token":           ngToken,
		"member_id":       ngInitBody.Member.ID,
		"identifier_key":  "google_account",
		"validator_type":  "google_oidc",
		"google_id_token": "valid-live-google-tok",
		"expected_nonce":  liveGoogle.nonce,
	})
	if pubGoogleResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/public/establish/validators/execute google_oidc: expected 200, got %d", pubGoogleResp.StatusCode)
	}
	var pubGoogleTask models.IdentifierValidationTask
	_ = json.NewDecoder(pubGoogleResp.Body).Decode(&pubGoogleTask)
	if pubGoogleTask.Status != models.ValidationTaskSucceeded {
		t.Fatalf("expected google_oidc task succeeded via HTTP, got %+v", pubGoogleTask)
	}

	// 11. Custom identifier (custom:vecs_participant_id) end-to-end in live DB + discovery HTTP
	customCfg, err := svcs.Membership.CreateMembership(ctx, crA.ID, membership.CreateInput{
		Name: "Live Custom Identifier",
		Establishment: models.EstablishmentConfig{
			Identifiers: []models.IdentifierRequirement{
				{Category: models.IdentifierCategoryCustom, CustomKey: "vecs_participant_id", Validators: []models.ValidatorConfig{{Type: models.ValidatorCustomExternal}}},
			},
		},
		Authentication: &models.AuthenticationConfig{
			Authenticators: []models.AuthenticatorRequirement{
				{IdentifierKey: "custom:vecs_participant_id", AuthenticatorType: models.AuthenticatorCustomExternal},
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateMembership custom: %v", err)
	}
	custVal := "VECS-LIVE-" + crA.ID[:8]
	cm, _, err := svcs.Establishment.InitiateEstablishment(ctx, crA.ID, customCfg.Membership.ID, []establishment.InitialIdentifierInput{
		{IdentifierKey: "custom:vecs_participant_id", Value: custVal},
	})
	if err != nil {
		t.Fatalf("InitiateEstablishment custom: %v", err)
	}
	if _, err := svcs.Establishment.ExecuteValidator(ctx, crA.ID, cm.ID, "custom:vecs_participant_id", models.ValidatorCustomExternal, establishment.ValidatorInput{ExternalOutcome: "succeeded"}, models.ActorTypeMember); err != nil {
		t.Fatalf("ExecuteValidator custom: %v", err)
	}
	if _, err := svcs.Establishment.EnrollAuthenticator(ctx, crA.ID, cm.ID, establishment.EnrollAuthenticatorInput{
		IdentifierKey: "custom:vecs_participant_id", AuthenticatorType: models.AuthenticatorCustomExternal, ExternalOutcome: "succeeded",
	}); err != nil {
		t.Fatalf("EnrollAuthenticator custom: %v", err)
	}
	if _, _, err := svcs.Establishment.CompleteEstablishment(ctx, crA.ID, cm.ID); err != nil {
		t.Fatalf("CompleteEstablishment custom: %v", err)
	}
	discCustomResp := doPost("/api/v1/discovery/search", "", map[string]any{
		"category":   "custom",
		"custom_key": "vecs_participant_id",
		"value":      custVal,
	})
	if discCustomResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/discovery/search custom: expected 200, got %d", discCustomResp.StatusCode)
	}
	var discCustomBody models.DiscoveryResponse
	_ = json.NewDecoder(discCustomResp.Body).Decode(&discCustomBody)
	if !discCustomBody.Matched || len(discCustomBody.Matches) != 1 || discCustomBody.Matches[0].MembershipID != customCfg.Membership.ID {
		t.Fatalf("expected custom discovery match in live DB, got %+v", discCustomBody)
	}

	// Verify no plaintext establishment URL token appears in audit_events
	var leakedCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_events WHERE strpos(metadata::text, 'mbe_') > 0`).Scan(&leakedCount); err != nil {
		t.Fatalf("check audit_events for token leak: %v", err)
	}
	if leakedCount != 0 {
		t.Fatalf("expected 0 plaintext mbe_ tokens in audit_events, found %d", leakedCount)
	}
}

type liveTestNotifier struct {
	lastSecret string
}

func (n *liveTestNotifier) SendChallenge(_ context.Context, _ models.NotificationChannel, _ string, _ models.AuthenticatorType, secret string) error {
	n.lastSecret = secret
	return nil
}

type liveTestGoogle struct {
	sub   string
	nonce string
}

func (g *liveTestGoogle) VerifyIDToken(_ context.Context, idToken, expectedNonce string) (establishment.GoogleIDTokenClaims, error) {
	if idToken != "valid-live-google-tok" || expectedNonce != g.nonce {
		return establishment.GoogleIDTokenClaims{}, errors.New("invalid google token")
	}
	return establishment.GoogleIDTokenClaims{
		Subject:   g.sub,
		Nonce:     expectedNonce,
		ExpiresAt: time.Now().UTC().Add(5 * time.Minute),
	}, nil
}
