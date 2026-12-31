package creator

import (
	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type SaveCreatorDTO struct {
	ID     string
	Name   string
	Status models.CreatorStatus
}

type CreatorFilter struct {
	ID     string
	Status models.CreatorStatus
	Page   int
	Size   int
}

type CreatorPaginationDTO = repositories.PaginationDTO[*models.Creator]
