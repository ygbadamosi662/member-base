package creator_credential

import (
	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type SaveCreatorCredentialDTO struct {
	ID        string
	CreatorID string
	Name      string
	KeyPrefix string
	KeyHash   string
}

type CreatorCredentialFilter struct {
	CreatorID string
	Page      int
	Size      int
}

type CreatorCredentialPaginationDTO = repositories.PaginationDTO[*models.CreatorCredential]
