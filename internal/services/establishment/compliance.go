package establishment

import (
	"context"
	"fmt"

	"member-base/internal/models"
)

// EvaluateCompliance lazily evaluates a member's current compliance against the membership's
// authoritative current configuration. It never mutates operational membership status.
func (s *Service) EvaluateCompliance(ctx context.Context, m *models.Member) (models.EstablishmentProgress, error) {
	ms, err := s.memberships.FindByIDIncludeDeleted(ctx, m.MembershipID, false)
	if err != nil {
		return models.EstablishmentProgress{}, fmt.Errorf("load membership for compliance: %w", err)
	}
	estCfg, err := s.memberships.GetEstablishmentConfig(ctx, m.MembershipID)
	if err != nil {
		return models.EstablishmentProgress{}, fmt.Errorf("load establishment config: %w", err)
	}
	authCfg, err := s.memberships.GetAuthenticationConfig(ctx, m.MembershipID)
	if err != nil {
		return models.EstablishmentProgress{}, fmt.Errorf("load authentication config: %w", err)
	}

	ids, err := s.identifiers.ListByMember(ctx, m.ID)
	if err != nil {
		return models.EstablishmentProgress{}, fmt.Errorf("list member identifiers: %w", err)
	}
	tasks, err := s.tasks.ListByMember(ctx, m.ID)
	if err != nil {
		return models.EstablishmentProgress{}, fmt.Errorf("list validation tasks: %w", err)
	}
	enrollments, err := s.enrollments.ListByMember(ctx, m.ID)
	if err != nil {
		return models.EstablishmentProgress{}, fmt.Errorf("list authenticator enrollments: %w", err)
	}

	idProgress, allIDsOK := evaluateIdentifiers(estCfg.Identifiers, ids, tasks, m.EstablishmentState)
	authProgress, allAuthsOK := evaluateAuthenticators(authCfg.Authenticators, enrollments)
	depProgress, allDepsOK, err := s.evaluateDependencies(ctx, estCfg.Dependencies, ids)
	if err != nil {
		return models.EstablishmentProgress{}, err
	}

	termsOK := true
	if ms.ActiveTermsVersion != nil && *ms.ActiveTermsVersion != "" {
		accepted, err := s.terms.HasAcceptedVersion(ctx, m.ID, *ms.ActiveTermsVersion)
		if err != nil {
			return models.EstablishmentProgress{}, fmt.Errorf("check terms acceptance: %w", err)
		}
		termsOK = accepted
	}

	allSatisfied := allIDsOK && allAuthsOK && allDepsOK && termsOK
	needsReest := m.EstablishmentState == models.EstablishmentStateEstablished && !allSatisfied

	return models.EstablishmentProgress{
		MemberID:             m.ID,
		MembershipID:         m.MembershipID,
		EstablishmentState:   m.EstablishmentState,
		Status:               m.Status,
		NeedsReestablishment: needsReest,
		AllSatisfied:         allSatisfied,
		Identifiers:          idProgress,
		Authenticators:       authProgress,
		Dependencies:         depProgress,
		Terms: models.TermsProgress{
			RequiredVersion: ms.ActiveTermsVersion,
			Accepted:        termsOK,
		},
	}, nil
}

func evaluateIdentifiers(
	reqs []models.IdentifierRequirement,
	ids []*models.MemberIdentifier,
	tasks []*models.IdentifierValidationTask,
	estState models.EstablishmentState,
) ([]models.IdentifierProgress, bool) {
	currentByKey := make(map[string]*models.MemberIdentifier)
	pendingByKey := make(map[string]*models.MemberIdentifier)
	for _, id := range ids {
		switch id.State {
		case models.IdentifierStateCurrent:
			currentByKey[id.IdentifierKey] = id
		case models.IdentifierStatePending:
			pendingByKey[id.IdentifierKey] = id
		}
	}

	tasksByIDAndType := make(map[string]models.IdentifierValidationTask)
	for _, t := range tasks {
		tasksByIDAndType[t.MemberIdentifierID+"::"+string(t.ValidatorType)] = *t
	}

	allOK := true
	out := make([]models.IdentifierProgress, 0, len(reqs))

	for _, req := range reqs {
		cur := currentByKey[req.IdentifierKey]
		pend := pendingByKey[req.IdentifierKey]

		// For compliance: an established member satisfies the identifier via its current value;
		// a pending member satisfies it via its pending value (or current if already promoted).
		var activeID *models.MemberIdentifier
		if cur != nil {
			activeID = cur
		} else if estState == models.EstablishmentStatePending && pend != nil {
			activeID = pend
		}

		ip := models.IdentifierProgress{
			IdentifierKey: req.IdentifierKey,
			Category:      req.Category,
			HasValue:      activeID != nil,
		}
		if cur != nil {
			ip.CurrentValue = cur.DisplayValue
		}
		if pend != nil {
			ip.PendingValue = pend.DisplayValue
		}

		validatorsOK := activeID != nil
		for _, v := range req.Validators {
			var task models.IdentifierValidationTask
			if activeID != nil {
				if existing, ok := tasksByIDAndType[activeID.ID+"::"+string(v.Type)]; ok &&
					existing.BoundNormalizedValue == activeID.NormalizedValue {
					task = existing
				} else {
					task = models.IdentifierValidationTask{
						MembershipID:       req.MembershipID,
						IdentifierKey:      req.IdentifierKey,
						MemberIdentifierID: activeID.ID,
						ValidatorType:      v.Type,
						Status:             models.ValidationTaskPending,
					}
				}
			} else {
				task = models.IdentifierValidationTask{
					MembershipID:  req.MembershipID,
					IdentifierKey: req.IdentifierKey,
					ValidatorType: v.Type,
					Status:        models.ValidationTaskPending,
				}
			}
			if task.Status != models.ValidationTaskSucceeded {
				validatorsOK = false
			}
			ip.Validators = append(ip.Validators, task)
		}

		ip.AllValidatorsOK = validatorsOK
		if !validatorsOK {
			allOK = false
		}
		out = append(out, ip)
	}

	return out, allOK
}

func evaluateAuthenticators(
	reqs []models.AuthenticatorRequirement,
	enrollments []*models.MemberAuthenticatorEnrollment,
) ([]models.AuthenticatorProgress, bool) {
	enrolled := make(map[string]*models.MemberAuthenticatorEnrollment)
	for _, e := range enrollments {
		if e.Status == models.EnrollmentStatusEnrolled {
			enrolled[e.IdentifierKey+"::"+string(e.AuthenticatorType)] = e
		}
	}

	allOK := true
	out := make([]models.AuthenticatorProgress, 0, len(reqs))
	for _, req := range reqs {
		e := enrolled[req.IdentifierKey+"::"+string(req.AuthenticatorType)]
		ap := models.AuthenticatorProgress{
			IdentifierKey:     req.IdentifierKey,
			AuthenticatorType: req.AuthenticatorType,
			Status:            models.EnrollmentStatusPending,
			Enrolled:          e != nil,
		}
		if e != nil {
			ap.Status = e.Status
		} else {
			allOK = false
		}
		out = append(out, ap)
	}
	return out, allOK
}

func (s *Service) evaluateDependencies(
	ctx context.Context,
	deps []models.MembershipDependency,
	ids []*models.MemberIdentifier,
) ([]models.DependencyProgress, bool, error) {
	if len(deps) == 0 {
		return nil, true, nil
	}

	allOK := true
	out := make([]models.DependencyProgress, 0, len(deps))

	for _, dep := range deps {
		dp := models.DependencyProgress{
			DependencyMembershipID: dep.DependencyMembershipID,
			Satisfied:              false,
		}

		// Find matching member in the dependency membership via any current/pending identifier
		var depMember *models.Member
		for _, id := range ids {
			if id.State == models.IdentifierStateHistorical {
				continue
			}
			if id.Category == models.IdentifierCategoryMembership {
				m, err := s.members.FindByID(ctx, id.NormalizedValue)
				if err == nil && m.MembershipID == dep.DependencyMembershipID {
					depMember = m
					break
				}
			}
			match, err := s.identifiers.FindByMembershipAndValue(ctx, dep.DependencyMembershipID, id.IdentifierKey, id.NormalizedValue)
			if err == nil && match.State == models.IdentifierStateCurrent {
				m, err := s.members.FindByID(ctx, match.MemberID)
				if err == nil {
					depMember = m
					break
				}
			}
		}

		if depMember == nil {
			dp.Reason = "member does not belong to dependency membership"
			allOK = false
			out = append(out, dp)
			continue
		}
		if depMember.EstablishmentState != models.EstablishmentStateEstablished {
			dp.Reason = "dependency membership is not established"
			allOK = false
			out = append(out, dp)
			continue
		}
		if depMember.Status != models.MemberStatusActive {
			dp.Reason = fmt.Sprintf("dependency membership is %s", depMember.Status)
			allOK = false
			out = append(out, dp)
			continue
		}

		dp.Satisfied = true
		out = append(out, dp)
	}

	return out, allOK, nil
}
