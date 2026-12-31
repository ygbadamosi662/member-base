package creator

import (
	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type CreatorStore interface {
	repositories.BaseRepo[
		string,
		SaveCreatorDTO,
		CreatorFilter,
		*models.Creator,
	]
}
