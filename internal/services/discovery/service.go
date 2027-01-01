package discovery

import (
	"context"
	"fmt"

	"member-base/internal/models"
	"member-base/internal/services/audit"
	"member-base/internal/services/establishment"
	idrepo "member-base/internal/storage/repositories/member_identifier"
)

// Service provides unauthenticated public membership discovery by unique identifier.
type Service struct {
	identifiers idrepo.MemberIdentifierStore
	audit       *audit.Service
}

// NewService creates a new discovery Service.
func NewService(identifiers idrepo.MemberIdentifierStore, auditSvc *audit.Service) *Service {
	return &Service{identifiers: identifiers, audit: auditSvc}
}

// SupportedIdentifierTypes returns the MemberBase-owned identifier types available for discovery.
func (s *Service) SupportedIdentifierTypes() []models.IdentifierSpec {
	return models.GetCatalogue().Identifiers
}

// DiscoverMemberships searches across all active memberships for established members matching
// the supplied identifier type and value. It never creates members or merges memberships.
func (s *Service) DiscoverMemberships(
	ctx context.Context,
	category models.IdentifierCategory,
	countryCode, documentType, value string,
) (models.DiscoveryResponse, error) {
	return s.DiscoverMembershipsWithCustom(ctx, category, countryCode, documentType, "", value)
}

// DiscoverMembershipsWithCustom searches across all active memberships for established members matching
// the supplied identifier type, optional custom_key, and value. It never creates members or merges memberships.
func (s *Service) DiscoverMembershipsWithCustom(
	ctx context.Context,
	category models.IdentifierCategory,
	countryCode, documentType, customKey, value string,
) (models.DiscoveryResponse, error) {
	var key string
	var err error
	if category == models.IdentifierCategoryPhone {
		key, err = models.CanonicalIdentifierKey(category, "", "")
	} else {
		key, err = models.CanonicalIdentifierKeyWithCustom(category, countryCode, documentType, customKey)
	}
	if err != nil {
		return models.DiscoveryResponse{}, err
	}
	norm, _, err := establishment.NormalizeIdentifierValueWithRegion(category, countryCode, value)
	if err != nil {
		return models.DiscoveryResponse{}, err
	}

	matches, err := s.identifiers.DiscoverEstablishedByValue(ctx, key, norm)
	if err != nil {
		return models.DiscoveryResponse{}, fmt.Errorf("discover memberships: %w", err)
	}
	if matches == nil {
		matches = []models.DiscoveryMembershipMatch{}
	}

	// Never store plaintext personal identifier values in discovery audit metadata
	if err := s.audit.Record(ctx, nil, nil, "discovery", nil, models.AuditOpDiscoverySearched, models.ActorTypeSystem, "public_discovery", map[string]any{
		"identifier_key": key,
		"matched":        len(matches) > 0,
		"match_count":    len(matches),
	}); err != nil {
		return models.DiscoveryResponse{}, err
	}

	return models.DiscoveryResponse{
		Matched: len(matches) > 0,
		Matches: matches,
	}, nil
}
