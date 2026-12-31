package member

import (
	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type SaveMemberDTO struct {
	ID                 string
	MembershipID       string
	CreatorID          string
	EstablishmentState models.EstablishmentState
	Status             models.MemberStatus
}

type MemberFilter struct {
	MembershipID       string
	CreatorID          string
	Status             models.MemberStatus
	EstablishmentState models.EstablishmentState
	SortBy             string
	SortOrder          string
	Page               int
	Size               int
}

type MemberPaginationDTO = repositories.PaginationDTO[*models.Member]
