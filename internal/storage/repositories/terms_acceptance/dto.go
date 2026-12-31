package terms_acceptance

import (
	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type SaveTermsAcceptanceDTO struct {
	ID           string
	MembershipID string
	MemberID     string
	TermsVersion string
}

type TermsAcceptanceFilter struct {
	MemberID string
	Page     int
	Size     int
}

type TermsAcceptancePaginationDTO = repositories.PaginationDTO[*models.MemberTermsAcceptance]
