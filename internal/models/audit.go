package models

import (
	"strings"
	"time"
)

// ActorType identifies the kind of actor that performed an audited operation.
type ActorType string

const (
	ActorTypeCreator ActorType = "creator"
	ActorTypeSystem  ActorType = "system"
	ActorTypeMember  ActorType = "member"
)

// AuditOperation names a meaningful business operation recorded in the immutable audit log.
type AuditOperation string

const (
	AuditOpCreatorCreated              AuditOperation = "creator.created"
	AuditOpCreatorCredentialIssued     AuditOperation = "creator_credential.issued"
	AuditOpCreatorCredentialRotated    AuditOperation = "creator_credential.rotated"
	AuditOpCreatorCredentialRevoked    AuditOperation = "creator_credential.revoked"
	AuditOpMembershipCreated           AuditOperation = "membership.created"
	AuditOpMembershipUpdated           AuditOperation = "membership.updated"
	AuditOpMembershipDeleted           AuditOperation = "membership.deleted"
	AuditOpMembershipRestored          AuditOperation = "membership.restored"
	AuditOpEstablishmentConfigUpdated  AuditOperation = "membership.establishment_config_updated"
	AuditOpAuthenticationConfigUpdated AuditOperation = "membership.authentication_config_updated"
	AuditOpCredentialConfigUpdated     AuditOperation = "membership.credential_issuance_config_updated"
	AuditOpCredentialConfigRemoved     AuditOperation = "membership.credential_issuance_config_removed"
	AuditOpContactIdentifierUpdated    AuditOperation = "membership.contact_identifier_updated"
	AuditOpTermsVersionPublished       AuditOperation = "membership.terms_version_published"

	// Phase 2: Member Establishment & Lifecycle
	AuditOpEstablishmentInitiated       AuditOperation = "member.establishment_initiated"
	AuditOpMemberCreated                AuditOperation = "member.created"
	AuditOpIdentifierSubmitted          AuditOperation = "member.identifier_submitted"
	AuditOpIdentifierDiscarded          AuditOperation = "member.identifier_discarded"
	AuditOpIdentifierReplacementStarted AuditOperation = "member.identifier_replacement_started"
	AuditOpIdentifierReplaced           AuditOperation = "member.identifier_replaced"
	AuditOpValidatorExecuted            AuditOperation = "member.validator_executed"
	AuditOpValidatorChallengeIssued     AuditOperation = "member.validator_challenge_issued"
	AuditOpAuthenticatorEnrolled        AuditOperation = "member.authenticator_enrolled"
	AuditOpAuthenticatorReplaced        AuditOperation = "member.authenticator_replaced"
	AuditOpTermsAccepted                AuditOperation = "member.terms_accepted"
	AuditOpEstablishmentCompleted       AuditOperation = "member.establishment_completed"
	AuditOpReestablishmentURLIssued     AuditOperation = "member.reestablishment_url_issued"
	AuditOpReestablishmentCompleted     AuditOperation = "member.reestablishment_completed"
	AuditOpMemberSuspended              AuditOperation = "member.suspended"
	AuditOpMemberRestored               AuditOperation = "member.restored"
	AuditOpMemberRevoked                AuditOperation = "member.revoked"
	AuditOpMemberDeleted                AuditOperation = "member.deleted"

	// Phase 3: Member Authentication & Credentials
	AuditOpAuthAttemptInitiated     AuditOperation = "auth.attempt_initiated"
	AuditOpAuthChallengeIssued      AuditOperation = "auth.challenge_issued"
	AuditOpAuthTaskVerified         AuditOperation = "auth.task_verified"
	AuditOpAuthTaskFailed           AuditOperation = "auth.task_failed"
	AuditOpAuthSucceeded            AuditOperation = "auth.succeeded"
	AuditOpAuthBlocked              AuditOperation = "auth.blocked"
	AuditOpAuthCancelled            AuditOperation = "auth.cancelled"
	AuditOpAuthExpired              AuditOperation = "auth.expired"
	AuditOpCredentialIssued         AuditOperation = "credential.issued"
	AuditOpCredentialIssuanceFailed AuditOperation = "credential.issuance_failed"
	AuditOpCredentialValidated      AuditOperation = "credential.validated"
	AuditOpCredentialRejected       AuditOperation = "credential.rejected"
	AuditOpCredentialRevoked        AuditOperation = "credential.revoked"

	// Phase 4: Discovery & Establishment URLs
	AuditOpDiscoverySearched             AuditOperation = "discovery.searched"
	AuditOpEstablishmentURLGenerated     AuditOperation = "establishment_url.generated"
	AuditOpEstablishmentURLRegenerated   AuditOperation = "establishment_url.regenerated"
	AuditOpEstablishmentURLDisabled      AuditOperation = "establishment_url.disabled"
	AuditOpEstablishmentURLEnabled       AuditOperation = "establishment_url.enabled"
	AuditOpEstablishmentURLRevoked       AuditOperation = "establishment_url.revoked"
	AuditOpPublicEstablishmentAccessed   AuditOperation = "establishment_url.accessed"
	AuditOpPublicEstablishmentRejected   AuditOperation = "establishment_url.access_rejected"
	AuditOpPublicEstablishmentContinued  AuditOperation = "establishment_url.continued_pending"
)

// AuditEvent is an immutable record of a meaningful business operation.
type AuditEvent struct {
	ID           string         `json:"id"`
	CreatorID    *string        `json:"creator_id,omitempty"`
	MembershipID *string        `json:"membership_id,omitempty"`
	ResourceType string         `json:"resource_type"`
	ResourceID   *string        `json:"resource_id,omitempty"`
	Operation    AuditOperation `json:"operation"`
	ActorType    ActorType      `json:"actor_type"`
	ActorID      string         `json:"actor_id"`
	Metadata     map[string]any `json:"metadata"`
	CreatedAt    time.Time      `json:"created_at"`
}

var forbiddenAuditKeys = []string{
	"password",
	"secret",
	"token",
	"otp",
	"api_key",
	"apikey",
	"key_hash",
	"plaintext",
	"credential_secret",
}

// SanitizeAuditMetadata strips any keys that could contain sensitive credential material.
func SanitizeAuditMetadata(input map[string]any) map[string]any {
	if len(input) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(input))
	for k, v := range input {
		lower := strings.ToLower(k)
		sensitive := false
		for _, bad := range forbiddenAuditKeys {
			if strings.Contains(lower, bad) {
				sensitive = true
				break
			}
		}
		if sensitive {
			continue
		}
		if nested, ok := v.(map[string]any); ok {
			out[k] = SanitizeAuditMetadata(nested)
		} else {
			out[k] = v
		}
	}
	return out
}
