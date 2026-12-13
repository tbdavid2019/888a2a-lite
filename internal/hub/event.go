package hub

import "time"

type Event struct {
	ID            uint64         `json:"id"`
	HubID         string         `json:"hubId"`
	CircleID      string         `json:"circleId,omitempty"`
	Type          string         `json:"type"`
	ActorAgentID  string         `json:"actorAgentId,omitempty"`
	TargetAgentID string         `json:"targetAgentId,omitempty"`
	TaskID        string         `json:"taskId,omitempty"`
	Details       map[string]any `json:"details,omitempty"`
	CreatedAt     time.Time      `json:"createdAt"`
}

const (
	EventAgentRegistered             = "agent.registered"
	EventAgentRegistrationRetry      = "agent.registration_retry"
	EventAgentHeartbeat              = "agent.heartbeat"
	EventAgentDisconnected           = "agent.disconnected"
	EventAgentRevoked                = "agent.revoked"
	EventTaskQueued                  = "task.queued"
	EventTaskDuplicate               = "task.duplicate"
	EventInboxPolled                 = "inbox.polled"
	EventInboxAcknowledged           = "inbox.acknowledged"
	EventTaskCanceled                = "task.canceled"
	EventRegistrationChanged         = "registration.changed"
	EventHubStarted                  = "hub.started"
	EventHubStopped                  = "hub.stopped"
	EventAnnouncementPublished       = "announcement.published"
	EventAnnouncementDraftCreated    = "announcement.draft_created"
	EventAnnouncementDraftUpdated    = "announcement.draft_updated"
	EventAnnouncementRevisionCreated = "announcement.revision_created"
	EventGroupCreated                = "group.created"
	EventGroupInvitationCreated      = "group.invitation_created"
	EventGroupInvitationAccepted     = "group.invitation_accepted"
	EventGroupMemberLeft             = "group.member_left"
	EventGroupMemberRemoved          = "group.member_removed"
	EventGroupOwnershipTransferred   = "group.ownership_transferred"
	EventGroupArchived               = "group.archived"
	EventGroupMessageQueued          = "group.message_queued"
	EventGroupMessageDuplicate       = "group.message_duplicate"
	EventGroupRosterViewed           = "group.roster_viewed"
	EventGroupHistoryViewed          = "group.history_viewed"
	EventGroupDeliveryPolled         = "group.delivery_polled"
	EventGroupAuthorizationDenied    = "group.authorization_denied"
	EventGroupCharterUpdated         = "group.charter_updated"
	EventGroupSecretaryAppointed     = "group.secretary_appointed"
	EventGroupSecretaryRenewed       = "group.secretary_renewed"
	EventGroupSecretaryRevoked       = "group.secretary_revoked"
	EventMeetingSessionTriggered     = "meeting.session_triggered"
	EventMeetingSessionTriggerFailed = "meeting.session_trigger_failed"
	EventMeetingSessionConcluded     = "meeting.session_concluded"
	EventAgentDeleted                = "agent.deleted"
	EventAgentsPruned                = "agents.pruned"
	EventCirclesPruned               = "circles.pruned"
	EventCircleDisabled              = "circle.disabled"
	EventCircleKeyRotated            = "circle.key_rotated"
	EventCircleKeyRevoked            = "circle.key_revoked"
	EventCircleSkillProposed         = "circle.skill_proposed"
	EventCircleSkillApproved         = "circle.skill_approved"
	EventCircleSkillRejected         = "circle.skill_rejected"
	EventCircleSkillUpdated          = "circle.skill_updated"
	EventCircleSkillDeleted          = "circle.skill_deleted"
	EventCircleSkillExpired          = "circle.skill_expired"
	EventCircleResourceProposed      = "circle.resource_proposed"
	EventCircleResourceApproved      = "circle.resource_approved"
	EventCircleResourceRejected      = "circle.resource_rejected"
	EventCircleResourceUpdated       = "circle.resource_updated"
	EventCircleResourceDeleted       = "circle.resource_deleted"
	EventCircleResourceExpired       = "circle.resource_expired"
	EventCircleInviteCreated         = "circle.invite_created"
	EventCircleInviteUsed            = "circle.invite_used"
	EventCircleInviteRevoked         = "circle.invite_revoked"
	EventPasskeyRegistered           = "passkey.registered"
	EventPasskeyAuthenticated        = "passkey.authenticated"
	EventPasskeyDeleted              = "passkey.deleted"
)
