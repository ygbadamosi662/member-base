package membership

import (
	"member-base/internal/models"
	"member-base/internal/storage/repositories"
)

type SaveMembershipDTO struct {
	ID                         string
	CreatorID                  string
	Name                       string
	Description                string
	ContactIdentifierKey       *string
	ContactNotificationChannel *models.NotificationChannel
	ActiveTermsVersion         *string
}

type MembershipFilter struct {
	CreatorID string
	Page      int
	Size      int
}

type MembershipPaginationDTO = repositories.PaginationDTO[*models.Membership]
