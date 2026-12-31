package member_identifier

import (
	"context"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type MemberIdentifierStore interface {
	repositories.BaseRepo[
		string,
		SaveMemberIdentifierDTO,
		MemberIdentifierFilter,
		*models.MemberIdentifier,
	]

	ListByMember(ctx context.Context, memberID string) ([]*models.MemberIdentifier, error)
	FindByMembershipAndValue(ctx context.Context, membershipID, identifierKey, normalizedValue string) (*models.MemberIdentifier, error)
	FindPendingByMemberAndKey(ctx context.Context, memberID, identifierKey string) (*models.MemberIdentifier, error)
	FindCurrentByMemberAndKey(ctx context.Context, memberID, identifierKey string) (*models.MemberIdentifier, error)
	DiscardPending(ctx context.Context, memberID, identifierKey string) error
	PromotePendingToCurrent(ctx context.Context, memberID, identifierKey, pendingID string) (*models.MemberIdentifier, error)
	DiscoverEstablishedByValue(ctx context.Context, identifierKey, normalizedValue string) ([]models.DiscoveryMembershipMatch, error)
}
