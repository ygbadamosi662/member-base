package establishment_url

import (
	"context"

	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type EstablishmentURLStore interface {
	repositories.BaseRepo[
		string,
		SaveEstablishmentURLDTO,
		EstablishmentURLFilter,
		*models.MembershipEstablishmentURL,
	]

	FindCurrentByMembership(ctx context.Context, membershipID string) (*models.MembershipEstablishmentURL, error)
	FindByTokenHash(ctx context.Context, tokenHash string) (*models.MembershipEstablishmentURL, error)
	SupersedeAndCreate(ctx context.Context, dto SaveEstablishmentURLDTO) (*models.MembershipEstablishmentURL, error)
	UpdateStatus(ctx context.Context, id string, status models.EstablishmentURLStatus) (*models.MembershipEstablishmentURL, error)
}
