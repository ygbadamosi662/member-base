package member

import (
	"context"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type MemberStore interface {
	repositories.BaseRepo[
		string,
		SaveMemberDTO,
		MemberFilter,
		*models.Member,
	]

	FindByIDForUpdate(ctx context.Context, id string) (*models.Member, error)
	MarkEstablished(ctx context.Context, id string) (*models.Member, error)
	UpdateStatus(ctx context.Context, id string, status models.MemberStatus) (*models.Member, error)
	ListAllByMembership(ctx context.Context, membershipID string, status models.MemberStatus, estState models.EstablishmentState) ([]*models.Member, error)
}
