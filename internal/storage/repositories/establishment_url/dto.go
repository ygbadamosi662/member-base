package establishment_url

import (
	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type SaveEstablishmentURLDTO struct {
	ID           string
	MembershipID string
	CreatorID    string
	TokenHash    string
	Status       models.EstablishmentURLStatus
}

type EstablishmentURLFilter struct {
	MembershipID string
	Page         int
	Size         int
}

type EstablishmentURLPaginationDTO = repositories.PaginationDTO[*models.MembershipEstablishmentURL]
