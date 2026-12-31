package reestablishment_token

import "member-base/internal/models"

type SaveReestablishmentTokenDTO struct {
	ID           string
	MembershipID string
	MemberID     string
	TokenHash    string
	Status       models.ReestablishmentTokenStatus
}
