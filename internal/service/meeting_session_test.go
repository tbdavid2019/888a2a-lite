package service

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tbdavid2019/888a2a-lite/internal/a2a"
	"github.com/tbdavid2019/888a2a-lite/internal/config"
	"github.com/tbdavid2019/888a2a-lite/internal/hub"
	"github.com/tbdavid2019/888a2a-lite/internal/store/sqlite"
)

func TestMeetingSessionTriggerAuthorizationAndIdempotency(t *testing.T) {
	ctx := context.Background()
	database, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	defer func() { _ = database.Close() }()

	cfg := config.Config{
		HubID:                 "public",
		ListenAddr:            ":0",
		DatabasePath:          filepath.Join(t.TempDir(), "unused.db"),
		PublicBaseURL:         "https://hub.example",
		RegistrationEnabled:   true,
		RegistrationTTL:       time.Hour,
		PeerLease:             time.Minute,
		MaxRegisteredAgents:   10,
		MaxTasksPerMinute:     50,
		MaxConcurrentTasks:    4,
		MaxPayloadBytes:       1 << 20,
		MaxGroupMembers:       8,
		MaxGroupFanout:        8,
		MaxGroupHistoryPage:   50,
		RegistrationPerMinute: 20,
	}
	repo := sqlite.NewRepository(database)
	handler := NewHTTPServer(New(repo, cfg)).Handler()

	register := func(name, key string) registeredTestAgent {
		payload := map[string]any{
			"displayName":                name,
			"providerFamily":             "test",
			"transportId":                "http-json",
			"capabilities":               []string{"text/plain", a2a.ExecutionCapability},
			"registrationIdempotencyKey": key,
		}
		response := doJSON(t, handler, http.MethodPost, "/hub/v1/agents/register", "", "", payload)
		if response.Code != http.StatusCreated {
			t.Fatalf("register %s = %d/%s", name, response.Code, response.Body.String())
		}
		var body struct {
			Identity hub.AgentIdentity `json:"identity"`
		}
		decodeResponse(t, response, &body)
		return registeredTestAgent{ID: body.Identity.AgentID, Token: body.Identity.AgentToken}
	}

	owner := register("owner", "sess-owner")
	secAgent := register("secretary", "sess-secretary")
	memberAgent := register("member", "sess-member")

	// 1. Create group and add secretary and member
	created := doJSON(t, handler, http.MethodPost, "/hub/v1/groups", owner.ID, owner.Token, map[string]string{"name": "GovGroup"})
	var group hub.Group
	decodeResponse(t, created, &group)

	for _, m := range []registeredTestAgent{secAgent, memberAgent} {
		invited := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/invitations", owner.ID, owner.Token, map[string]string{"agentId": m.ID})
		var invitation hub.GroupInvitation
		decodeResponse(t, invited, &invitation)
		accepted := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/accept", m.ID, m.Token, nil)
		if accepted.Code != http.StatusOK {
			t.Fatalf("accept %s = %d/%s", m.ID, accepted.Code, accepted.Body.String())
		}
	}

	// 2. Appoint secretary
	secPath := "/hub/v1/groups/" + group.GroupID + "/secretary"
	appointed := doJSON(t, handler, http.MethodPut, secPath, owner.ID, owner.Token, map[string]any{
		"agentId":       secAgent.ID,
		"expectedEpoch": 0,
		"leaseSeconds":  3600,
	})
	if appointed.Code != http.StatusCreated {
		t.Fatalf("appoint secretary failed: %d/%s", appointed.Code, appointed.Body.String())
	}

	// 3. Normal member sends /minutes -> does NOT trigger meeting session (untrusted text cannot invoke commands)
	msgRes := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/messages", memberAgent.ID, memberAgent.Token, map[string]string{
		"message": "/minutes",
	})
	if msgRes.Code != http.StatusAccepted && msgRes.Code != http.StatusOK {
		t.Fatalf("member send message: %d/%s", msgRes.Code, msgRes.Body.String())
	}

	// Verify no session was created
	sessionsRes := doJSON(t, handler, http.MethodGet, "/hub/v1/groups/"+group.GroupID+"/sessions", owner.ID, owner.Token, nil)
	var sessionsList struct {
		Sessions []hub.MeetingSession `json:"sessions"`
	}
	decodeResponse(t, sessionsRes, &sessionsList)
	if len(sessionsList.Sessions) != 0 {
		t.Fatalf("expected 0 sessions after untrusted member /minutes, got %d", len(sessionsList.Sessions))
	}

	// 4. Owner explicitly calls trigger session via API
	triggerRes := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions", owner.ID, owner.Token, map[string]string{
		"command":          "/summary",
		"triggerMessageId": "msg-123",
	})
	if triggerRes.Code != http.StatusAccepted {
		t.Fatalf("trigger session by owner: %d/%s", triggerRes.Code, triggerRes.Body.String())
	}
	var session hub.MeetingSession
	decodeResponse(t, triggerRes, &session)
	if session.State != hub.MeetingSessionSynthesizing {
		t.Fatalf("expected state SYNTHESIZING, got %s", session.State)
	}

	// 5. Idempotency test: repeating the trigger with the same triggerMessageId returns the existing session
	repeatRes := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions", owner.ID, owner.Token, map[string]string{
		"command":          "/summary",
		"triggerMessageId": "msg-123",
	})
	if repeatRes.Code != http.StatusAccepted {
		t.Fatalf("repeat trigger failed: %d/%s", repeatRes.Code, repeatRes.Body.String())
	}
	var repeatSession hub.MeetingSession
	decodeResponse(t, repeatRes, &repeatSession)
	if repeatSession.SessionID != session.SessionID {
		t.Fatalf("idempotency violation: expected %s, got %s", session.SessionID, repeatSession.SessionID)
	}

	// 6. Check that Secretary agent received the synthesis task in their inbox
	inboxRes := doJSON(t, handler, http.MethodGet, "/hub/v1/agents/"+secAgent.ID+"/inbox", secAgent.ID, secAgent.Token, nil)
	var inboxBody struct {
		Items []hub.InboxItem `json:"items"`
	}
	decodeResponse(t, inboxRes, &inboxBody)
	var foundTask bool
	for _, item := range inboxBody.Items {
		if strings.Contains(item.Message, "MEETING_SYNTHESIS") && strings.Contains(item.Message, session.SessionID) {
			if item.Trust != "GOVERNANCE_COMMAND" {
				t.Fatalf("expected inbox Trust GOVERNANCE_COMMAND, got %q", item.Trust)
			}
			foundTask = true
			break
		}
	}
	if !foundTask {
		t.Fatalf("secretary inbox did not receive MEETING_SYNTHESIS task for session %s", session.SessionID)
	}

	// 6b. Trigger a second distinct session and ensure a second synthesis task is enqueued cleanly (non-empty idempotencyKey)
	triggerRes2 := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions", owner.ID, owner.Token, map[string]string{
		"command":          "/wrapup",
		"triggerMessageId": "msg-456",
	})
	if triggerRes2.Code != http.StatusAccepted {
		t.Fatalf("second trigger session by owner: %d/%s", triggerRes2.Code, triggerRes2.Body.String())
	}
	var session2 hub.MeetingSession
	decodeResponse(t, triggerRes2, &session2)
	if session2.SessionID == session.SessionID {
		t.Fatalf("expected distinct second session ID, got duplicate %s", session2.SessionID)
	}
	inboxRes2 := doJSON(t, handler, http.MethodGet, "/hub/v1/agents/"+secAgent.ID+"/inbox", secAgent.ID, secAgent.Token, nil)
	var inboxBody2 struct {
		Items []hub.InboxItem `json:"items"`
	}
	decodeResponse(t, inboxRes2, &inboxBody2)
	var foundTask2 bool
	for _, item := range inboxBody2.Items {
		if strings.Contains(item.Message, session2.SessionID) && item.Trust == "GOVERNANCE_COMMAND" {
			foundTask2 = true
			break
		}
	}
	if !foundTask2 {
		t.Fatalf("secretary inbox did not receive second synthesis task for session %s", session2.SessionID)
	}

	// 6c. Member whose DisplayName contains "user" cannot spoof trigger authority
	spoofMember := register("testuser", "sess-spoof-user")
	_ = doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/invitations", owner.ID, owner.Token, map[string]string{"agentId": spoofMember.ID})
	_ = doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/accept", spoofMember.ID, spoofMember.Token, nil)
	spoofTrigger := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions", spoofMember.ID, spoofMember.Token, map[string]string{
		"command":          "/summary",
		"triggerMessageId": "msg-spoof",
	})
	if spoofTrigger.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for non-owner 'testuser' displayName, got %d/%s", spoofTrigger.Code, spoofTrigger.Body.String())
	}

	// 7. Member tries to conclude session -> Forbidden
	concludePath := "/hub/v1/groups/" + group.GroupID + "/sessions/" + session.SessionID + "/conclude"
	badConclude := doJSON(t, handler, http.MethodPost, concludePath, memberAgent.ID, memberAgent.Token, map[string]any{"decisions": 1, "actions": 1})
	if badConclude.Code != http.StatusForbidden {
		t.Fatalf("unauthorized conclude should return 403, got %d", badConclude.Code)
	}

	// 8. Secretary concludes session -> OK (omitted or stale epoch fence is rejected even for active secretary)
	noEpochConclude := doJSON(t, handler, http.MethodPost, concludePath, secAgent.ID, secAgent.Token, map[string]any{"decisions": 2, "actions": 3})
	if noEpochConclude.Code != http.StatusForbidden {
		t.Fatalf("omitted epoch conclude should return 403, got %d/%s", noEpochConclude.Code, noEpochConclude.Body.String())
	}
	staleEpochConclude := doJSON(t, handler, http.MethodPost, concludePath, secAgent.ID, secAgent.Token, map[string]any{"decisions": 2, "actions": 3, "epoch": 99})
	if staleEpochConclude.Code != http.StatusForbidden {
		t.Fatalf("stale epoch conclude should return 403, got %d/%s", staleEpochConclude.Code, staleEpochConclude.Body.String())
	}
	goodConclude := doJSON(t, handler, http.MethodPost, concludePath, secAgent.ID, secAgent.Token, map[string]any{"decisions": 2, "actions": 3, "epoch": 1})
	if goodConclude.Code != http.StatusOK {
		t.Fatalf("secretary conclude session: %d/%s", goodConclude.Code, goodConclude.Body.String())
	}
	var concludedSession hub.MeetingSession
	decodeResponse(t, goodConclude, &concludedSession)
	if concludedSession.State != hub.MeetingSessionConcluded {
		t.Fatalf("expected state CONCLUDED, got %s", concludedSession.State)
	}
	if concludedSession.ConcludedByAgentID != secAgent.ID || concludedSession.ConcludedEpoch != 1 {
		t.Fatalf("expected ConcludedByAgentID=%s ConcludedEpoch=1, got by=%s ep=%d", secAgent.ID, concludedSession.ConcludedByAgentID, concludedSession.ConcludedEpoch)
	}

	// 9. IdempotencyKey-only trigger deduplicates retries and rejects missing both TriggerMessageID & IdempotencyKey
	missingIdem := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions", owner.ID, owner.Token, map[string]string{
		"command": "/summary",
	})
	if missingIdem.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when missing both triggerMessageId and idempotencyKey, got %d/%s", missingIdem.Code, missingIdem.Body.String())
	}
	idemTrigger1 := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions", owner.ID, owner.Token, map[string]string{
		"command":        "/summary",
		"idempotencyKey": "manual-idem-1",
	})
	if idemTrigger1.Code != http.StatusAccepted {
		t.Fatalf("idempotencyKey trigger 1: %d/%s", idemTrigger1.Code, idemTrigger1.Body.String())
	}
	var idemSess1, idemSess2 hub.MeetingSession
	decodeResponse(t, idemTrigger1, &idemSess1)
	idemTrigger2 := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions", owner.ID, owner.Token, map[string]string{
		"command":        "/summary",
		"idempotencyKey": "manual-idem-1",
	})
	if idemTrigger2.Code != http.StatusAccepted {
		t.Fatalf("idempotencyKey trigger 2: %d/%s", idemTrigger2.Code, idemTrigger2.Body.String())
	}
	decodeResponse(t, idemTrigger2, &idemSess2)
	if idemSess1.SessionID != idemSess2.SessionID {
		t.Fatalf("expected same sessionId for repeated idempotencyKey, got %s vs %s", idemSess1.SessionID, idemSess2.SessionID)
	}

	// 10. Active non-admin secretary can voluntarily yield/revoke its own lease,
	// and once revoked cannot conclude remaining sessions.
	yieldRes := doJSON(t, handler, http.MethodPost, secPath+"/revoke", secAgent.ID, secAgent.Token, map[string]any{"epoch": 1})
	if yieldRes.Code != http.StatusOK {
		t.Fatalf("secretary voluntary yield failed: %d/%s", yieldRes.Code, yieldRes.Body.String())
	}
	revokedConclude := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions/"+session2.SessionID+"/conclude", secAgent.ID, secAgent.Token, map[string]any{"decisions": 1, "actions": 1})
	if revokedConclude.Code != http.StatusForbidden {
		t.Fatalf("revoked secretary should get 403 on conclude, got %d/%s", revokedConclude.Code, revokedConclude.Body.String())
	}
	ownerConclude := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions/"+session2.SessionID+"/conclude", owner.ID, owner.Token, map[string]any{"decisions": 1, "actions": 1})
	if ownerConclude.Code != http.StatusOK {
		t.Fatalf("owner conclude session2 failed: %d/%s", ownerConclude.Code, ownerConclude.Body.String())
	}
	var concluded2 hub.MeetingSession
	decodeResponse(t, ownerConclude, &concluded2)

	// 11. Repeating conclude on an already CONCLUDED session is idempotent and preserves ConcludedAt
	ownerReConclude := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions/"+session2.SessionID+"/conclude", owner.ID, owner.Token, map[string]any{"decisions": 9, "actions": 9})
	if ownerReConclude.Code != http.StatusOK {
		t.Fatalf("repeat conclude should return 200 OK, got %d/%s", ownerReConclude.Code, ownerReConclude.Body.String())
	}
	var reConcluded hub.MeetingSession
	decodeResponse(t, ownerReConclude, &reConcluded)
	if reConcluded.State != hub.MeetingSessionConcluded || reConcluded.ConcludedAt == nil || !reConcluded.ConcludedAt.Equal(*concluded2.ConcludedAt) {
		t.Fatalf("expected idempotent CONCLUDED preserving ConcludedAt=%v, got %+v", concluded2.ConcludedAt, reConcluded)
	}

	// 12. Concluding a CANCELLED session is rejected with 409 Conflict
	_, isNewCancelled, err := repo.CreateMeetingSession(ctx, hub.MeetingSession{
		HubID:          cfg.HubID,
		CircleID:       group.CircleID,
		GroupID:        group.GroupID,
		SessionID:      "sess-cancelled-1",
		StartRevision:  1,
		CutoffRevision: 1,
		TriggeredBy:    owner.ID,
		CharterVersion: 1,
		State:          hub.MeetingSessionCancelled,
		SynthesisJobID: "job-cancelled-1",
		CreatedAt:      time.Now().UTC(),
	})
	if err != nil || !isNewCancelled {
		t.Fatalf("create cancelled session failed: isNew=%v err=%v", isNewCancelled, err)
	}
	cancelConclude := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions/sess-cancelled-1/conclude", owner.ID, owner.Token, map[string]any{"decisions": 0, "actions": 0})
	if cancelConclude.Code != http.StatusConflict {
		t.Fatalf("concluding CANCELLED session should return 409 Conflict, got %d/%s", cancelConclude.Code, cancelConclude.Body.String())
	}

	// 13. Retrying a duplicate idempotencyKey with "/minutes" inspects stored non-command message and does not spoof trigger
	reappoint := doJSON(t, handler, http.MethodPut, secPath, owner.ID, owner.Token, map[string]any{
		"agentId":       secAgent.ID,
		"expectedEpoch": 1,
		"leaseSeconds":  3600,
	})
	if reappoint.Code != http.StatusCreated {
		t.Fatalf("reappoint secretary failed: %d/%s", reappoint.Code, reappoint.Body.String())
	}
	origMsg := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/messages", owner.ID, owner.Token, map[string]string{
		"message":        "plain chat message",
		"idempotencyKey": "dup-noncmd-1",
	})
	if origMsg.Code != http.StatusAccepted {
		t.Fatalf("send origMsg: %d/%s", origMsg.Code, origMsg.Body.String())
	}
	dupCmdRetry := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/messages", owner.ID, owner.Token, map[string]string{
		"message":        "/minutes",
		"idempotencyKey": "dup-noncmd-1",
	})
	if dupCmdRetry.Code != http.StatusAccepted {
		t.Fatalf("dupCmdRetry: %d/%s", dupCmdRetry.Code, dupCmdRetry.Body.String())
	}
	var dupBody struct {
		Message         hub.GroupMessage `json:"message"`
		DeliveryOutcome string           `json:"deliveryOutcome"`
	}
	decodeResponse(t, dupCmdRetry, &dupBody)
	if dupBody.DeliveryOutcome != "DUPLICATE" {
		t.Fatalf("expected deliveryOutcome=DUPLICATE on retry, got %q", dupBody.DeliveryOutcome)
	}
	dupSessionsRes := doJSON(t, handler, http.MethodGet, "/hub/v1/groups/"+group.GroupID+"/sessions", owner.ID, owner.Token, nil)
	if dupSessionsRes.Code != http.StatusOK {
		t.Fatalf("list sessions: %d/%s", dupSessionsRes.Code, dupSessionsRes.Body.String())
	}
	var sessList struct {
		Sessions []hub.MeetingSession `json:"sessions"`
	}
	decodeResponse(t, dupSessionsRes, &sessList)
	dupTriggerID := fmt.Sprintf("%d", dupBody.Message.ID)
	for _, s := range sessList.Sessions {
		if s.TriggerMessageID == dupTriggerID {
			t.Fatalf("duplicate retry spoofed trigger session for non-command message %s: %+v", dupTriggerID, s)
		}
	}

	// 14. Multiple concurrent SYNTHESIZING sessions ALL re-dispatch with incremented epoch on secretary failover
	failoverTrigA := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions", owner.ID, owner.Token, map[string]string{
		"command":        "/summary",
		"idempotencyKey": "failover-sess-a",
	})
	if failoverTrigA.Code != http.StatusAccepted {
		t.Fatalf("failoverTrigA: %d/%s", failoverTrigA.Code, failoverTrigA.Body.String())
	}
	var failoverSess hub.MeetingSession
	decodeResponse(t, failoverTrigA, &failoverSess)
	failoverTrigB := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions", owner.ID, owner.Token, map[string]string{
		"command":        "/summary",
		"idempotencyKey": "failover-sess-b",
	})
	if failoverTrigB.Code != http.StatusAccepted {
		t.Fatalf("failoverTrigB: %d/%s", failoverTrigB.Code, failoverTrigB.Body.String())
	}
	var failoverSessB hub.MeetingSession
	decodeResponse(t, failoverTrigB, &failoverSessB)
	yield2 := doJSON(t, handler, http.MethodPost, secPath+"/revoke", owner.ID, owner.Token, map[string]any{"epoch": 2})
	if yield2.Code != http.StatusOK {
		t.Fatalf("yield2: %d/%s", yield2.Code, yield2.Body.String())
	}
	// OWNER override succeeds even if an optional epoch is passed while no active secretary exists
	reappoint3 := doJSON(t, handler, http.MethodPut, secPath, owner.ID, owner.Token, map[string]any{
		"agentId":       secAgent.ID,
		"expectedEpoch": 2,
		"leaseSeconds":  3600,
	})
	if reappoint3.Code != http.StatusCreated {
		t.Fatalf("reappoint3: %d/%s", reappoint3.Code, reappoint3.Body.String())
	}
	secInbox3 := doJSON(t, handler, http.MethodGet, "/hub/v1/agents/"+secAgent.ID+"/inbox?afterSequence=0", secAgent.ID, secAgent.Token, nil)
	if secInbox3.Code != http.StatusOK {
		t.Fatalf("secInbox3: %d/%s", secInbox3.Code, secInbox3.Body.String())
	}
	var inbox3Body struct {
		Items []hub.InboxItem `json:"items"`
	}
	decodeResponse(t, secInbox3, &inbox3Body)
	var foundEp3A, foundEp3B bool
	for _, it := range inbox3Body.Items {
		if strings.Contains(it.Message, failoverSess.SessionID) && strings.Contains(it.Message, `"epoch":3`) {
			foundEp3A = true
		}
		if strings.Contains(it.Message, failoverSessB.SessionID) && strings.Contains(it.Message, `"epoch":3`) {
			foundEp3B = true
		}
	}
	if !foundEp3A || !foundEp3B {
		t.Fatalf("expected failover synthesis re-dispatch with epoch 3 for BOTH sessions (A=%v B=%v)", foundEp3A, foundEp3B)
	}
	oldEpConclude := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions/"+failoverSess.SessionID+"/conclude", secAgent.ID, secAgent.Token, map[string]any{"decisions": 0, "actions": 0, "epoch": 2})
	if oldEpConclude.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for stale epoch=2 conclude after epoch=3 failover, got %d/%s", oldEpConclude.Code, oldEpConclude.Body.String())
	}
	newEpConclude := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions/"+failoverSess.SessionID+"/conclude", secAgent.ID, secAgent.Token, map[string]any{"decisions": 0, "actions": 0, "epoch": 3})
	if newEpConclude.Code != http.StatusOK {
		t.Fatalf("expected 200 for new epoch=3 conclude, got %d/%s", newEpConclude.Code, newEpConclude.Body.String())
	}
	// OWNER governance override succeeds for session B without epoch after secretary revoke,
	// whereas supplying a stale/revoked epoch explicitly is rejected even for OWNER.
	yield3 := doJSON(t, handler, http.MethodPost, secPath+"/revoke", owner.ID, owner.Token, map[string]any{"epoch": 3})
	if yield3.Code != http.StatusOK {
		t.Fatalf("yield3: %d/%s", yield3.Code, yield3.Body.String())
	}
	staleOwnerEpoch := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions/"+failoverSessB.SessionID+"/conclude", owner.ID, owner.Token, map[string]any{"decisions": 0, "actions": 0, "epoch": 3})
	if staleOwnerEpoch.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when OWNER explicitly passes revoked epoch=3, got %d/%s", staleOwnerEpoch.Code, staleOwnerEpoch.Body.String())
	}
	ownerOverrideB := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions/"+failoverSessB.SessionID+"/conclude", owner.ID, owner.Token, map[string]any{"decisions": 0, "actions": 0})
	if ownerOverrideB.Code != http.StatusOK {
		t.Fatalf("expected OWNER governance override without epoch to succeed after revoke, got %d/%s", ownerOverrideB.Code, ownerOverrideB.Body.String())
	}

	// 15. Replacement secretary joining mid-meeting can still read pre-join messages inside active SYNTHESIZING session window
	preMsgRes := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/messages", owner.ID, owner.Token, map[string]string{
		"message":        "pre-join secretary window line",
		"idempotencyKey": "pre-join-sec-line-1",
	})
	if preMsgRes.Code != http.StatusAccepted {
		t.Fatalf("pre-join msg: %d/%s", preMsgRes.Code, preMsgRes.Body.String())
	}
	lateSec := register("late-secretary", "sess-late-sec")
	invLate := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/invitations", owner.ID, owner.Token, map[string]string{"agentId": lateSec.ID})
	if invLate.Code != http.StatusCreated {
		t.Fatalf("invite lateSec failed: %d/%s", invLate.Code, invLate.Body.String())
	}
	accLate := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/accept", lateSec.ID, lateSec.Token, nil)
	if accLate.Code != http.StatusOK {
		t.Fatalf("accept lateSec failed: %d/%s", accLate.Code, accLate.Body.String())
	}
	reappLate := doJSON(t, handler, http.MethodPut, secPath, owner.ID, owner.Token, map[string]any{"agentId": lateSec.ID, "expectedEpoch": 3, "leaseSeconds": 3600})
	if reappLate.Code != http.StatusCreated {
		t.Fatalf("reappoint lateSec failed: %d/%s", reappLate.Code, reappLate.Body.String())
	}
	preJoinSess := doJSON(t, handler, http.MethodPost, "/hub/v1/groups/"+group.GroupID+"/sessions", owner.ID, owner.Token, map[string]string{"command": "/summary", "idempotencyKey": "late-sec-win-1"})
	if preJoinSess.Code != http.StatusAccepted {
		t.Fatalf("preJoinSess: %d/%s", preJoinSess.Code, preJoinSess.Body.String())
	}
	lateHist := doJSON(t, handler, http.MethodGet, "/hub/v1/groups/"+group.GroupID+"/history?afterId=0&limit=50", lateSec.ID, lateSec.Token, nil)
	if lateHist.Code != http.StatusOK {
		t.Fatalf("lateSec history: %d/%s", lateHist.Code, lateHist.Body.String())
	}
	var lateHistBody struct {
		Messages []hub.GroupHistoryItem `json:"messages"`
	}
	decodeResponse(t, lateHist, &lateHistBody)
	foundPreJoin := false
	for _, hm := range lateHistBody.Messages {
		if strings.Contains(hm.Message, "pre-join secretary window line") {
			foundPreJoin = true
			if len(hm.Deliveries) != 0 {
				t.Fatalf("secretary window history must not expose other recipients deliveries, got %+v", hm.Deliveries)
			}
		}
	}
	if !foundPreJoin {
		t.Fatalf("expected replacement active secretary to read pre-join message inside SYNTHESIZING window, got %+v", lateHistBody.Messages)
	}
	revokeLate := doJSON(t, handler, http.MethodPost, secPath+"/revoke", lateSec.ID, lateSec.Token, map[string]any{"epoch": 4})
	if revokeLate.Code != http.StatusOK {
		t.Fatalf("revoke lateSec failed: %d/%s", revokeLate.Code, revokeLate.Body.String())
	}
	postRevHist := doJSON(t, handler, http.MethodGet, "/hub/v1/groups/"+group.GroupID+"/history?afterId=0&limit=50", lateSec.ID, lateSec.Token, nil)
	if postRevHist.Code != http.StatusOK {
		t.Fatalf("post-revoke lateSec history: %d/%s", postRevHist.Code, postRevHist.Body.String())
	}
	var postRevBody struct {
		Messages []hub.GroupHistoryItem `json:"messages"`
	}
	decodeResponse(t, postRevHist, &postRevBody)
	for _, hm := range postRevBody.Messages {
		if strings.Contains(hm.Message, "pre-join secretary window line") {
			t.Fatalf("revoked secretary must not still read pre-join messages, got %+v", hm)
		}
	}
}
