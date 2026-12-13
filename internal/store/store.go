package store

import (
	"context"
	"errors"
	"time"

	"github.com/tbdavid2019/888a2a-lite/internal/a2a"
	"github.com/tbdavid2019/888a2a-lite/internal/hub"
)

var (
	ErrNotFound     = errors.New("store record not found")
	ErrCanceled     = errors.New("store inbox item is canceled")
	ErrInvalidState = errors.New("store record has an invalid state")
	ErrForbidden    = errors.New("store operation is forbidden")
	ErrConflict     = errors.New("store operation conflicts with current state")
	ErrLimitReached = errors.New("store resource limit reached")
)

type AgentStore interface {
	CreateAgent(context.Context, hub.RegisteredAgent) error
	FindAgent(context.Context, string) (hub.RegisteredAgent, error)
	FindAgentByRegistrationKey(context.Context, string, string) (hub.RegisteredAgent, error)
	ListAgents(context.Context) ([]hub.RegisteredAgent, error)
	CountAgents(context.Context) (int, error)
	CountAgentsInCircle(context.Context, string) (int, error)
	AuthenticateAgent(context.Context, string, string) (hub.RegisteredAgent, error)
	AuthenticateAgentByToken(context.Context, string) (hub.RegisteredAgent, error)
	RotateAgentToken(context.Context, string, string, time.Time, time.Time) (hub.RegisteredAgent, error)
	RecoverUnauthenticatedAgentToken(context.Context, string, string, string, string, string, time.Time, time.Time) (hub.RegisteredAgent, error)
	HeartbeatAgent(context.Context, string, time.Time, time.Time) (hub.RegisteredAgent, error)
	DisconnectAgent(context.Context, string, time.Time) error
	RevokeAgent(context.Context, string, string, time.Time) error
	RevokeAgentsInCircle(context.Context, string, string, time.Time) (int64, error)
	DeleteAgent(context.Context, string) error
	PruneInactiveAgents(context.Context, time.Time) (int64, error)
	PruneIdleAgents(context.Context, time.Time) (int64, error)
	PruneOfflineAgents(context.Context, time.Time, string) (int64, error)
}

type PolicyStore interface {
	GetPolicy(context.Context) (hub.HubPolicy, error)
	SavePolicy(context.Context, hub.HubPolicy) error
	SetRegistrationEnabled(context.Context, bool) error
}

type InboxStore interface {
	Enqueue(context.Context, hub.InboxItem) (hub.InboxItem, bool, error)
	FindByIdempotencyKey(context.Context, hub.IdempotencyKey) (hub.InboxItem, bool, error)
	Poll(context.Context, string, uint64, int) ([]hub.InboxItem, error)
	Acknowledge(context.Context, string, uint64, time.Time) error
	AcknowledgeTask(context.Context, string, string, time.Time) error
	CancelTask(context.Context, string, string, time.Time) error
	PendingCount(context.Context, string) (int, error)
	PendingCountInCircle(context.Context, string) (int, error)
	ListDirectMessagesAdmin(context.Context, uint64, int, string) ([]hub.InboxItem, error)
	ListDirectMessagesAdminInCircle(context.Context, uint64, int, string, string) ([]hub.InboxItem, error)
}

type StandardTaskStore interface {
	CreateTaskWithDelivery(context.Context, a2a.TaskRecord, hub.InboxItem) (a2a.TaskRecord, bool, error)
	ResumeTaskWithDelivery(context.Context, a2a.TaskRecord, int64, hub.InboxItem) (a2a.TaskRecord, bool, error)
	FindTask(context.Context, string, string, string, string) (a2a.TaskRecord, error)
	FindTaskForTarget(context.Context, string, string, string, string) (a2a.TaskRecord, error)
	FindTaskByMessage(context.Context, string, string, string, string, string) (a2a.TaskRecord, error)
	ListTasks(context.Context, a2a.TaskFilter) ([]a2a.TaskRecord, int, error)
	ListTaskEvents(context.Context, string, string, string, string, int64) ([]a2a.TaskEvent, error)
	ApplyUpdate(context.Context, a2a.TaskUpdate) (a2a.TaskRecord, bool, error)
	CancelStandardTask(context.Context, string, string, string, string, time.Time) (a2a.TaskRecord, error)
	CreateGroupTask(context.Context, a2a.TaskRecord, []a2a.TaskRecord, []hub.InboxItem, []a2a.GroupTaskMember, int, int) (a2a.TaskRecord, bool, error)
	ListGroupTaskMembers(context.Context, string, string, string, string) ([]a2a.TaskRecord, error)
	ExpireStandardTasks(context.Context, time.Time) (int, error)
}

type WorkflowStore interface {
	CreateWorkflow(context.Context, hub.Workflow) (hub.Workflow, bool, error)
	FindWorkflow(context.Context, string, string, string, string, time.Time) (hub.Workflow, error)
	ListWorkflows(context.Context, string, string, string, time.Time, int, int) ([]hub.Workflow, int, error)
	RegisterWorkflowAttempt(context.Context, string, string, string, string, hub.WorkflowAttemptRegistration, time.Time) (hub.Workflow, bool, error)
	ReportWorkflowOutcome(context.Context, string, string, string, hub.WorkflowOutcome, time.Time) (hub.Workflow, bool, error)
	CancelWorkflow(context.Context, string, string, string, string, time.Time) (hub.Workflow, error)
}

type EventStore interface {
	AppendEvent(context.Context, hub.Event) error
	ListEvents(context.Context, uint64, int) ([]hub.Event, error)
	ListEventsInCircle(context.Context, uint64, int, string) ([]hub.Event, error)
}

type CircleStore interface {
	CreateCircle(context.Context, hub.Circle) error
	FindCircle(context.Context, string) (hub.Circle, error)
	ListCircles(context.Context) ([]hub.Circle, error)
	CountDynamicCircles(context.Context, []string) (int, error)
	PruneEmptyCircles(context.Context, time.Time, []string) (int64, error)
	SetCircleState(context.Context, string, hub.CircleState, *time.Time) error
	CreateCircleKey(context.Context, hub.CircleKey) error
	RotateCircleKey(context.Context, string, hub.CircleKey, *time.Time) error
	FindActiveCircleKey(context.Context, string, string, time.Time) (hub.CircleKey, error)
	FindCircleByKeyDigest(context.Context, string, time.Time) (hub.Circle, error)
	ListCircleKeys(context.Context, string) ([]hub.CircleKey, error)
	RevokeCircleKey(context.Context, string, int, time.Time) error
}

type AnnouncementStore interface {
	CreateAnnouncement(context.Context, hub.Announcement) (hub.Announcement, error)
	FindAnnouncement(context.Context, uint64) (hub.Announcement, error)
	ListAnnouncements(context.Context, uint64, int) ([]hub.Announcement, error)
	ListActiveAnnouncements(context.Context, uint64, int, time.Time) ([]hub.Announcement, error)
	UpdateDraft(context.Context, uint64, hub.AnnouncementInput, time.Time) (hub.Announcement, error)
	PublishAnnouncement(context.Context, uint64, time.Time) (hub.Announcement, error)
	CreateRevision(context.Context, uint64, hub.AnnouncementInput, time.Time) (hub.Announcement, error)
}

type GroupStore interface {
	CreateGroup(context.Context, hub.Group) (hub.Group, error)
	FindGroup(context.Context, string) (hub.Group, error)
	ListGroups(context.Context, string) ([]hub.Group, error)
	FindMember(context.Context, string, string) (hub.GroupMember, error)
	ListMembers(context.Context, string) ([]hub.GroupMember, error)
	CreateInvitation(context.Context, hub.GroupInvitation) (hub.GroupInvitation, error)
	FindInvitation(context.Context, uint64) (hub.GroupInvitation, error)
	FindPendingInvitation(context.Context, string, string) (hub.GroupInvitation, error)
	ListInvitations(context.Context, string) ([]hub.GroupInvitation, error)
	AcceptInvitation(context.Context, uint64, string, time.Time) (hub.GroupMember, error)
	LeaveGroup(context.Context, string, string, time.Time) error
	RemoveMember(context.Context, string, string, time.Time) error
	TransferOwnership(context.Context, string, string, string) error
	ArchiveGroup(context.Context, string, time.Time) error
	SendGroupMessage(context.Context, hub.GroupMessage, int) (hub.GroupMessage, bool, error)
	ListGroupMessages(context.Context, string, string, uint64, int) ([]hub.GroupMessage, error)
	ListGroupMessagesInWindowForAgent(context.Context, string, string, string, uint64, uint64, uint64, int) ([]hub.GroupMessage, error)
	CancelPendingGroupDeliveries(context.Context, string, string, time.Time) error
	ListGroupMessagesAdmin(context.Context, uint64, int, string, string) ([]hub.GroupMessage, error)
	ListGroupMessagesAdminInCircle(context.Context, uint64, int, string, string, string) ([]hub.GroupMessage, error)
}

type GroupCharterStore interface {
	GetGroupCharter(context.Context, string, string, string) (hub.GroupCharter, error)
	ListGroupCharterRevisions(context.Context, string, string, string) ([]hub.GroupCharter, error)
	PutGroupCharter(context.Context, hub.GroupCharter, int64, string) (hub.GroupCharter, bool, error)
}

type GroupSecretaryStore interface {
	GetGroupSecretary(context.Context, string, string, string) (hub.GroupSecretary, error)
	AppointGroupSecretary(context.Context, hub.GroupSecretary, int64) (hub.GroupSecretary, error)
	RenewGroupSecretary(context.Context, string, string, string, string, int64, time.Time) (hub.GroupSecretary, error)
	RevokeGroupSecretary(context.Context, string, string, string, int64, time.Time) error
}

type MeetingSessionStore interface {
	CreateMeetingSession(context.Context, hub.MeetingSession) (hub.MeetingSession, bool, error)
	GetMeetingSession(context.Context, string, string, string) (hub.MeetingSession, error)
	FindMeetingSessionByTrigger(context.Context, string, string, string, string) (hub.MeetingSession, error)
	FindMeetingSessionByJob(context.Context, string, string, string) (hub.MeetingSession, error)
	FindLatestMeetingSession(context.Context, string, string, string) (hub.MeetingSession, error)
	ListSynthesizingMeetingSessions(context.Context, string, string, string) ([]hub.MeetingSession, error)
	UpdateMeetingSessionState(context.Context, string, string, string, hub.MeetingSessionState, hub.MeetingSessionState, *time.Time, string, int64) error
	ListMeetingSessions(context.Context, string, string, string, int) ([]hub.MeetingSession, error)
}

type TxStore interface {
	Circles() CircleStore
	Agents() AgentStore
	Policy() PolicyStore
	Inbox() InboxStore
	Events() EventStore
	Announcements() AnnouncementStore
	Groups() GroupStore
	GroupCharters() GroupCharterStore
	GroupSecretaries() GroupSecretaryStore
	MeetingSessions() MeetingSessionStore
	StandardTasks() StandardTaskStore
	Workflows() WorkflowStore
	CircleSkills() CircleSkillStore
	CircleResources() CircleResourceStore
	CircleInvites() CircleInviteStore
	Passkeys() PasskeyStore
}

type CircleInviteStore interface {
	CreateCircleInvite(context.Context, hub.CircleInvite) error
	FindCircleInviteByTokenHash(context.Context, string) (hub.CircleInvite, error)
	ListCircleInvites(context.Context, string, string) ([]hub.CircleInvite, error)
	CountActiveCircleInvites(context.Context, string, string, time.Time) (int, error)
	ConsumeCircleInvite(context.Context, string, string, string, time.Time) (hub.CircleInvite, error)
	RevokeCircleInvite(context.Context, string, string, string, time.Time) error
}

type PasskeyStore interface {
	CreatePasskey(context.Context, hub.AgentPasskey) error
	FindPasskey(context.Context, string, string) (hub.AgentPasskey, error)
	ListPasskeysByAgent(context.Context, string, string) ([]hub.AgentPasskey, error)
	UpdatePasskeyUsage(context.Context, string, string, uint32, bool, time.Time) error
	CompletePasskeyLogin(context.Context, string, string, string, uint32, bool, string, time.Time, time.Time) error
	DeletePasskey(context.Context, string, string, string, time.Time) error
	CreateSessionToken(context.Context, string, string, string, string, time.Time, time.Time) error
	RevokeSessionTokensByPasskey(context.Context, string, string, time.Time) error
}

type CircleSkillStore interface {
	ListCircleSkillManifest(context.Context, string, string, time.Time) (hub.CircleSkillManifest, error)
	GetCircleSkill(context.Context, string, string, string, time.Time) (hub.CircleSkill, error)
	PutCircleSkill(context.Context, hub.CircleSkill, int64, string, time.Time) (hub.CircleSkill, int64, bool, error)
	DeleteCircleSkill(context.Context, string, string, string, string, int64, string, time.Time) (int64, int64, bool, error)
	ListCircleSkillRevisions(context.Context, string, string, string) ([]hub.CircleSkillRevision, error)
	SubmitCircleSkillProposal(context.Context, hub.CircleSkillProposal, string, time.Time) (hub.CircleSkillProposal, int64, bool, bool, error)
	ListCircleSkillProposals(context.Context, string, string) ([]hub.CircleSkillProposal, error)
	GetCircleSkillProposal(context.Context, string, string, string) (hub.CircleSkillProposal, error)
	ApproveCircleSkillProposal(context.Context, string, string, string, string, hub.CircleSkillDecisionInput, time.Time) (hub.CircleSkill, int64, bool, error)
	RejectCircleSkillProposal(context.Context, string, string, string, string, hub.CircleSkillDecisionInput, time.Time) (hub.CircleSkillProposal, int64, bool, error)
	SweepExpiredCircleSkills(context.Context, time.Time) ([]hub.CircleSkillEvent, error)
}

type CircleResourceStore interface {
	ListCircleResourceManifest(context.Context, string, string, time.Time) (hub.CircleResourceManifest, error)
	GetCircleResource(context.Context, string, string, string, time.Time) (hub.CircleResource, error)
	PutCircleResource(context.Context, hub.CircleResource, int64, string, time.Time) (hub.CircleResource, int64, bool, error)
	DeleteCircleResource(context.Context, string, string, string, string, int64, string, time.Time) (int64, int64, bool, error)
	SubmitCircleResourceProposal(context.Context, hub.CircleResourceProposal, string, time.Time) (hub.CircleResourceProposal, int64, bool, bool, error)
	ListCircleResourceProposals(context.Context, string, string) ([]hub.CircleResourceProposal, error)
	GetCircleResourceProposal(context.Context, string, string, string) (hub.CircleResourceProposal, error)
	ApproveCircleResourceProposal(context.Context, string, string, string, string, hub.CircleResourceDecisionInput, time.Time) (hub.CircleResource, int64, bool, error)
	RejectCircleResourceProposal(context.Context, string, string, string, string, hub.CircleResourceDecisionInput, time.Time) (hub.CircleResourceProposal, int64, bool, error)
	SweepExpiredCircleResources(context.Context, time.Time) ([]hub.CircleResourceEvent, error)
}

type Store interface {
	TxStore
	WithTransaction(context.Context, func(TxStore) error) error
	Close() error
}
