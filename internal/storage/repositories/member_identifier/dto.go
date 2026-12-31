package member_identifier

import (
	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type SaveMemberIdentifierDTO struct {
	ID              string
	MembershipID    string
	MemberID        string
	IdentifierKey   string
	Category        models.IdentifierCategory
	CountryCode     string
	NormalizedValue string
	DisplayValue    string
	State           models.IdentifierState
	Version         int
	SupersedesID    *string
}

type MemberIdentifierFilter struct {
	MembershipID  string
	MemberID      string
	IdentifierKey string
	State         models.IdentifierState
	Page          int
	Size          int
}

type MemberIdentifierPaginationDTO = repositories.PaginationDTO[*models.MemberIdentifier]
