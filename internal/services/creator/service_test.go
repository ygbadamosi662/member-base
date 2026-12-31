package creator_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"member-base/internal/models"
	"member-base/internal/services/audit"
	"member-base/internal/services/creator"
	"member-base/internal/storage/repositories"
	auditrepo "member-base/internal/storage/repositories/audit_event"
	creatorrepo "member-base/internal/storage/repositories/creator"
	credrepo "member-base/internal/storage/repositories/creator_credential"
)

type noopTx struct{}

func (n *noopTx) RunInTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type memCreatorStore struct {
	mu       sync.Mutex
	creators map[string]models.Creator
}

func newMemCreatorStore() *memCreatorStore {
	return &memCreatorStore{creators: make(map[string]models.Creator)}
}

func (s *memCreatorStore) Save(_ context.Context, dto creatorrepo.SaveCreatorDTO) (*models.Creator, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	c := models.Creator{ID: dto.ID, Name: dto.Name, Status: dto.Status, CreatedAt: now, UpdatedAt: now}
	s.creators[c.ID] = c
	return &c, nil
}
func (s *memCreatorStore) FindByID(_ context.Context, id string) (*models.Creator, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.creators[id]
	if !ok || c.DeletedAt != nil {
		return nil, models.ErrNotFound
	}
	return &c, nil
}
func (s *memCreatorStore) FindByFilter(_ context.Context, _ creatorrepo.CreatorFilter) (*repositories.PaginationDTO[*models.Creator], error) {
	return &repositories.PaginationDTO[*models.Creator]{}, nil
}
func (s *memCreatorStore) Update(_ context.Context, dto creatorrepo.SaveCreatorDTO) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.creators[dto.ID]
	if !ok {
		return models.ErrNotFound
	}
	c.Name = dto.Name
	s.creators[dto.ID] = c
	return nil
}
func (s *memCreatorStore) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.creators[id]
	if !ok {
		return models.ErrNotFound
	}
	now := time.Now().UTC()
	c.DeletedAt = &now
	s.creators[id] = c
	return nil
}

type memCredStore struct {
	mu       sync.Mutex
	creds    map[string]models.CreatorCredential
	byPrefix map[string]string
}

func newMemCredStore() *memCredStore {
	return &memCredStore{creds: make(map[string]models.CreatorCredential), byPrefix: make(map[string]string)}
}

func (s *memCredStore) Save(_ context.Context, dto credrepo.SaveCreatorCredentialDTO) (*models.CreatorCredential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := models.CreatorCredential{
		ID: dto.ID, CreatorID: dto.CreatorID, Name: dto.Name,
		KeyPrefix: dto.KeyPrefix, KeyHash: dto.KeyHash, CreatedAt: time.Now().UTC(),
	}
	s.creds[c.ID] = c
	s.byPrefix[c.KeyPrefix] = c.ID
	return &c, nil
}
func (s *memCredStore) FindByID(_ context.Context, id string) (*models.CreatorCredential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.creds[id]
	if !ok {
		return nil, models.ErrNotFound
	}
	return &c, nil
}
func (s *memCredStore) FindByPrefix(_ context.Context, prefix string) (*models.CreatorCredential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.byPrefix[prefix]
	if !ok {
		return nil, models.ErrNotFound
	}
	c := s.creds[id]
	return &c, nil
}
func (s *memCredStore) FindByFilter(_ context.Context, filter credrepo.CreatorCredentialFilter) (*repositories.PaginationDTO[*models.CreatorCredential], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var items []*models.CreatorCredential
	for _, c := range s.creds {
		if c.CreatorID == filter.CreatorID {
			cp := c
			items = append(items, &cp)
		}
	}
	return &repositories.PaginationDTO[*models.CreatorCredential]{Items: items}, nil
}
func (s *memCredStore) Update(_ context.Context, _ credrepo.SaveCreatorCredentialDTO) error {
	return nil
}
func (s *memCredStore) Delete(_ context.Context, id string) error {
	return s.Revoke(context.Background(), id)
}
func (s *memCredStore) Revoke(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.creds[id]
	if !ok {
		return models.ErrNotFound
	}
	now := time.Now().UTC()
	c.RevokedAt = &now
	s.creds[id] = c
	return nil
}
func (s *memCredStore) TouchLastUsed(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.creds[id]; ok {
		now := time.Now().UTC()
		c.LastUsedAt = &now
		s.creds[id] = c
	}
	return nil
}

type memAuditStore struct {
	mu     sync.Mutex
	events []models.AuditEvent
}

func (s *memAuditStore) Save(_ context.Context, dto auditrepo.SaveAuditEventDTO) (*models.AuditEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ev := models.AuditEvent{
		ID: dto.ID, CreatorID: dto.CreatorID, MembershipID: dto.MembershipID,
		ResourceType: dto.ResourceType, ResourceID: dto.ResourceID,
		Operation: dto.Operation, ActorType: dto.ActorType, ActorID: dto.ActorID,
		Metadata: dto.Metadata, CreatedAt: time.Now().UTC(),
	}
	s.events = append(s.events, ev)
	return &ev, nil
}
func (s *memAuditStore) FindByFilter(_ context.Context, _ auditrepo.AuditEventFilter) (*repositories.PaginationDTO[*models.AuditEvent], error) {
	return &repositories.PaginationDTO[*models.AuditEvent]{}, nil
}
func (s *memAuditStore) ListByMembership(_ context.Context, _, _ string, _, _ int) ([]models.AuditEvent, int, error) {
	return nil, 0, nil
}

func TestCreatorComprehensiveLifecycleAndIsolation(t *testing.T) {
	ctx := context.Background()
	auditStore := &memAuditStore{}
	creatorStore := newMemCreatorStore()
	credStore := newMemCredStore()
	svc := creator.NewService(creatorStore, credStore, &noopTx{}, audit.NewService(auditStore))

	// Empty name rejected
	if _, _, _, err := svc.CreateCreator(ctx, "   ", ""); !errors.Is(err, models.ErrValidation) {
		t.Fatalf("expected ErrValidation for empty creator name, got %v", err)
	}

	crA, credA, keyA, err := svc.CreateCreator(ctx, "Creator A", "")
	if err != nil {
		t.Fatalf("CreateCreator A: %v", err)
	}
	if credA.Name != "default" {
		t.Fatalf("expected default key name, got %q", credA.Name)
	}
	if credA.KeyHash == "" || credA.KeyHash == keyA {
		t.Fatal("credential hash must not equal plaintext key")
	}

	crB, _, keyB, err := svc.CreateCreator(ctx, "Creator B", "key-b")
	if err != nil {
		t.Fatalf("CreateCreator B: %v", err)
	}

	// Retrieval
	gotA, err := svc.GetCreator(ctx, crA.ID)
	if err != nil || gotA.ID != crA.ID {
		t.Fatalf("GetCreator A failed: %v", err)
	}
	if _, err := svc.GetCreator(ctx, "nonexistent"); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown creator, got %v", err)
	}

	// Invalid token formats
	for _, bad := range []string{"", "invalid", "mbc_", "mbc_onlyprefix", "mbc_prefix_", "mbc_wrong_secret", keyA + "tampered"} {
		if _, _, err := svc.ValidateAPIKey(ctx, bad); !errors.Is(err, models.ErrUnauthorized) {
			t.Fatalf("expected ErrUnauthorized for token %q, got %v", bad, err)
		}
	}

	// Issue second credential & list
	_, keyA2, err := svc.IssueCredential(ctx, crA.ID, "secondary")
	if err != nil {
		t.Fatalf("IssueCredential: %v", err)
	}
	creds, err := svc.ListCredentials(ctx, crA.ID)
	if err != nil || len(creds) != 2 {
		t.Fatalf("expected 2 credentials for Creator A, got %d err=%v", len(creds), err)
	}

	// Cross-creator isolation: Creator B cannot rotate or revoke Creator A's credential
	if _, _, err := svc.RotateCredential(ctx, crB.ID, credA.ID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("expected ErrNotFound when Creator B rotates Creator A's credential, got %v", err)
	}
	if err := svc.RevokeCredential(ctx, crB.ID, credA.ID); !errors.Is(err, models.ErrNotFound) {
		t.Fatalf("expected ErrNotFound when Creator B revokes Creator A's credential, got %v", err)
	}

	// Rotate credA -> keyA stops working, rotated key works, keyA2 still works
	rotated, rotatedKey, err := svc.RotateCredential(ctx, crA.ID, credA.ID)
	if err != nil {
		t.Fatalf("RotateCredential: %v", err)
	}
	if _, _, err := svc.ValidateAPIKey(ctx, keyA); !errors.Is(err, models.ErrUnauthorized) {
		t.Fatalf("expected rotated-out keyA to fail, got %v", err)
	}
	if _, _, err := svc.ValidateAPIKey(ctx, rotatedKey); err != nil {
		t.Fatalf("expected rotatedKey to succeed: %v", err)
	}
	if _, _, err := svc.ValidateAPIKey(ctx, keyA2); err != nil {
		t.Fatalf("expected unrelated keyA2 to remain valid: %v", err)
	}

	// Revoke is idempotent and blocks auth
	if err := svc.RevokeCredential(ctx, crA.ID, rotated.ID); err != nil {
		t.Fatalf("RevokeCredential: %v", err)
	}
	if err := svc.RevokeCredential(ctx, crA.ID, rotated.ID); err != nil {
		t.Fatalf("idempotent RevokeCredential failed: %v", err)
	}
	if _, _, err := svc.ValidateAPIKey(ctx, rotatedKey); !errors.Is(err, models.ErrUnauthorized) {
		t.Fatalf("expected revoked key to fail, got %v", err)
	}

	// Creator B's key is unaffected
	if _, _, err := svc.ValidateAPIKey(ctx, keyB); err != nil {
		t.Fatalf("expected Creator B key to still work: %v", err)
	}

	// Soft-deleted creator cannot authenticate
	if err := creatorStore.Delete(ctx, crA.ID); err != nil {
		t.Fatalf("delete creator A: %v", err)
	}
	if _, _, err := svc.ValidateAPIKey(ctx, keyA2); !errors.Is(err, models.ErrUnauthorized) {
		t.Fatalf("expected deleted creator key to fail auth, got %v", err)
	}

	// Verify no plaintext secrets in any audit metadata
	for _, ev := range auditStore.events {
		for k := range ev.Metadata {
			if k == "api_key" || k == "key_hash" || k == "secret" {
				t.Fatalf("audit event %s leaked sensitive key %s", ev.Operation, k)
			}
		}
	}
}
