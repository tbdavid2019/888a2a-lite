package service

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/tbdavid2019/888a2a-lite/internal/circle"
	"github.com/tbdavid2019/888a2a-lite/internal/config"
	"github.com/tbdavid2019/888a2a-lite/internal/hub"
	"github.com/tbdavid2019/888a2a-lite/internal/store/sqlite"
	"github.com/tbdavid2019/888a2a-lite/internal/webauthn"
)

func newMultiCircleTestHandler(t *testing.T) http.Handler {
	t.Helper()
	ctx := context.Background()
	database, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	repository := sqlite.NewRepository(database)
	cfg := config.Config{
		HubID:                  "public",
		ListenAddr:             ":0",
		DatabasePath:           filepath.Join(t.TempDir(), "unused.db"),
		PublicBaseURL:          "https://a2a.example.com",
		RegistrationEnabled:    true,
		RegistrationTTL:        24 * time.Hour,
		PeerLease:              90 * time.Second,
		MaxRegisteredAgents:    20,
		MaxTasksPerMinute:      30,
		MaxConcurrentTasks:     8,
		MaxPayloadBytes:        1 << 20,
		RegistrationPerMinute:  30,
		OperatorToken:          "operator-test-secret",
		CircleMode:             circle.ModeMulti,
		CircleDerivationSecret: "test-derivation-secret-0123456789",
		AllowDynamicCircles:    true,
		StandardGatewayEnabled: true,
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("config.Validate: %v", err)
	}
	if err := repository.Policy().SavePolicy(ctx, hub.HubPolicy{
		HubID:               cfg.HubID,
		RegistrationEnabled: cfg.RegistrationEnabled,
		RegistrationTTL:     cfg.RegistrationTTL,
		PeerLease:           cfg.PeerLease,
		MaxRegisteredAgents: cfg.MaxRegisteredAgents,
		MaxTasksPerMinute:   cfg.MaxTasksPerMinute,
		MaxConcurrentTasks:  cfg.MaxConcurrentTasks,
		MaxPayloadBytes:     cfg.MaxPayloadBytes,
	}); err != nil {
		t.Fatalf("save policy: %v", err)
	}
	return NewHTTPServer(New(repository, cfg)).Handler()
}

func doJSONReq(t *testing.T, handler http.Handler, method, path string, headers map[string]string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestOneTimeCircleInvitesLifecycle(t *testing.T) {
	handler := newMultiCircleTestHandler(t)

	// 1. Owner registers with private circle key.
	regOwner := doJSONReq(t, handler, http.MethodPost, "/hub/v1/agents/register", map[string]string{
		"X-Hub-Key": "team-secret-alpha-key",
	}, map[string]any{
		"displayName":                "OwnerHuman",
		"providerFamily":             "web",
		"transportId":                "http-json",
		"capabilities":               []string{"text/plain"},
		"registrationIdempotencyKey": "owner-key-1",
	})
	if regOwner.Code != http.StatusCreated {
		t.Fatalf("owner register status=%d body=%s", regOwner.Code, regOwner.Body.String())
	}
	var ownerResp struct {
		Identity hub.AgentIdentity `json:"identity"`
	}
	if err := json.Unmarshal(regOwner.Body.Bytes(), &ownerResp); err != nil {
		t.Fatalf("decode owner: %v", err)
	}
	if !ownerResp.Identity.CanInvite {
		t.Fatalf("expected circle key holder to have canInvite=true")
	}

	ownerHeaders := map[string]string{
		"X-Agent-ID":    ownerResp.Identity.AgentID,
		"Authorization": "Bearer " + ownerResp.Identity.AgentToken,
	}

	// 2. Owner creates a one-time invite for Pumpkin.
	createInv := doJSONReq(t, handler, http.MethodPost, "/hub/v1/circle/invites", ownerHeaders, map[string]any{
		"label":      "Pumpkin",
		"ttlSeconds": 900,
	})
	if createInv.Code != http.StatusCreated {
		t.Fatalf("create invite status=%d body=%s", createInv.Code, createInv.Body.String())
	}
	var invResp CircleInviteCreateResult
	if err := json.Unmarshal(createInv.Body.Bytes(), &invResp); err != nil {
		t.Fatalf("decode invite: %v", err)
	}
	if !hub.IsInviteToken(invResp.InviteToken) {
		t.Fatalf("expected a2a_inv_ token prefix, got %q", invResp.InviteToken)
	}

	// 3. Guest registers using X-Invite-Token only (no circle key).
	regGuest := doJSONReq(t, handler, http.MethodPost, "/hub/v1/agents/register", map[string]string{
		"X-Invite-Token": invResp.InviteToken,
	}, map[string]any{
		"displayName":                "Pumpkin",
		"providerFamily":             "openclaw",
		"transportId":                "http-json",
		"capabilities":               []string{"text/plain"},
		"registrationIdempotencyKey": "pumpkin-key-1",
	})
	if regGuest.Code != http.StatusCreated {
		t.Fatalf("guest register status=%d body=%s", regGuest.Code, regGuest.Body.String())
	}
	var guestResp struct {
		Identity hub.AgentIdentity `json:"identity"`
	}
	if err := json.Unmarshal(regGuest.Body.Bytes(), &guestResp); err != nil {
		t.Fatalf("decode guest: %v", err)
	}
	if guestResp.Identity.CircleID != ownerResp.Identity.CircleID {
		t.Fatalf("guest circle mismatch: got %q want %q", guestResp.Identity.CircleID, ownerResp.Identity.CircleID)
	}
	if guestResp.Identity.CanInvite {
		t.Fatalf("expected invited guest to have canInvite=false")
	}

	// 4. Retrying with exact same X-Invite-Token + registrationIdempotencyKey before first auth recovers a usable token
	// even if a recovery response itself drops.
	for attempt := 0; attempt < 2; attempt++ {
		retryGuest := doJSONReq(t, handler, http.MethodPost, "/hub/v1/agents/register", map[string]string{
			"X-Invite-Token": invResp.InviteToken,
		}, map[string]any{
			"displayName":                "Pumpkin",
			"providerFamily":             "openclaw",
			"transportId":                "http-json",
			"capabilities":               []string{"text/plain"},
			"registrationIdempotencyKey": "pumpkin-key-1",
		})
		if retryGuest.Code != http.StatusCreated {
			t.Fatalf("attempt %d: expected idempotent retry recovery 201, got %d body=%s", attempt, retryGuest.Code, retryGuest.Body.String())
		}
		var retryResp struct {
			Identity  hub.AgentIdentity `json:"identity"`
			Duplicate bool              `json:"duplicate"`
		}
		if err := json.Unmarshal(retryGuest.Body.Bytes(), &retryResp); err != nil {
			t.Fatalf("decode recovered guest: %v", err)
		}
		if !retryResp.Duplicate || retryResp.Identity.AgentID != guestResp.Identity.AgentID || retryResp.Identity.AgentToken == "" {
			t.Fatalf("expected duplicate recovery with fresh token, got %+v", retryResp)
		}
		guestResp.Identity.AgentToken = retryResp.Identity.AgentToken
	}

	// 4b. Authenticate once with recovered token -> locks out any further invite recovery with 409 Conflict.
	meCheck := doJSONReq(t, handler, http.MethodGet, "/hub/v1/agents/me", map[string]string{
		"X-Agent-ID":    guestResp.Identity.AgentID,
		"Authorization": "Bearer " + guestResp.Identity.AgentToken,
	}, nil)
	if meCheck.Code != http.StatusOK {
		t.Fatalf("expected recovered guest token to authenticate, got %d body=%s", meCheck.Code, meCheck.Body.String())
	}
	retryAfterAuth := doJSONReq(t, handler, http.MethodPost, "/hub/v1/agents/register", map[string]string{
		"X-Invite-Token": invResp.InviteToken,
	}, map[string]any{
		"displayName":                "Pumpkin",
		"providerFamily":             "openclaw",
		"transportId":                "http-json",
		"capabilities":               []string{"text/plain"},
		"registrationIdempotencyKey": "pumpkin-key-1",
	})
	if retryAfterAuth.Code != http.StatusConflict {
		t.Fatalf("expected 409 on replay after agent authenticated, got %d body=%s", retryAfterAuth.Code, retryAfterAuth.Body.String())
	}

	// 4c. Standard /a2a/v1 bearer auth also locks out invite recovery.
	invStd := doJSONReq(t, handler, http.MethodPost, "/hub/v1/circle/invites", ownerHeaders, map[string]any{
		"label": "StandardHoneydew",
	})
	if invStd.Code != http.StatusCreated {
		t.Fatalf("create invStd status=%d", invStd.Code)
	}
	var invStdResp struct {
		InviteToken string `json:"inviteToken"`
	}
	_ = json.Unmarshal(invStd.Body.Bytes(), &invStdResp)
	regStd := doJSONReq(t, handler, http.MethodPost, "/hub/v1/agents/register", map[string]string{
		"X-Invite-Token": invStdResp.InviteToken,
	}, map[string]any{
		"displayName":                "Honeydew",
		"providerFamily":             "generic",
		"transportId":                "http-json",
		"capabilities":               []string{"text/plain", "a2a-executor/v1"},
		"registrationIdempotencyKey": "honeydew-key-1",
	})
	if regStd.Code != http.StatusCreated {
		t.Fatalf("regStd status=%d body=%s", regStd.Code, regStd.Body.String())
	}
	var stdAgentResp struct {
		Identity hub.AgentIdentity `json:"identity"`
	}
	_ = json.Unmarshal(regStd.Body.Bytes(), &stdAgentResp)
	stdCard := doJSONReq(t, handler, http.MethodGet, "/a2a/v1/agents/"+stdAgentResp.Identity.AgentID+"/.well-known/agent-card.json", map[string]string{
		"Authorization": "Bearer " + stdAgentResp.Identity.AgentToken,
	}, nil)
	if stdCard.Code != http.StatusOK {
		t.Fatalf("expected 200 on standard /a2a/v1 card auth, got %d body=%s", stdCard.Code, stdCard.Body.String())
	}
	stdReplay := doJSONReq(t, handler, http.MethodPost, "/hub/v1/agents/register", map[string]string{
		"X-Invite-Token": invStdResp.InviteToken,
	}, map[string]any{
		"displayName":                "Honeydew",
		"providerFamily":             "generic",
		"transportId":                "http-json",
		"capabilities":               []string{"text/plain", "a2a-executor/v1"},
		"registrationIdempotencyKey": "honeydew-key-1",
	})
	if stdReplay.Code != http.StatusConflict {
		t.Fatalf("expected 409 on replay after /a2a/v1 standard auth, got %d body=%s", stdReplay.Code, stdReplay.Body.String())
	}

	// 4d. Revoking a used invite locks out subsequent recovery immediately.
	invRev := doJSONReq(t, handler, http.MethodPost, "/hub/v1/circle/invites", ownerHeaders, map[string]any{
		"label": "RevokedBeforeRecovery",
	})
	if invRev.Code != http.StatusCreated {
		t.Fatalf("create invRev status=%d", invRev.Code)
	}
	var invRevResp struct {
		Invite struct {
			InviteID string `json:"inviteId"`
		} `json:"invite"`
		InviteToken string `json:"inviteToken"`
	}
	_ = json.Unmarshal(invRev.Body.Bytes(), &invRevResp)
	regRev := doJSONReq(t, handler, http.MethodPost, "/hub/v1/agents/register", map[string]string{
		"X-Invite-Token": invRevResp.InviteToken,
	}, map[string]any{
		"displayName":                "Papaya",
		"providerFamily":             "generic",
		"transportId":                "http-json",
		"capabilities":               []string{"text/plain"},
		"registrationIdempotencyKey": "papaya-key-1",
	})
	if regRev.Code != http.StatusCreated {
		t.Fatalf("regRev status=%d body=%s", regRev.Code, regRev.Body.String())
	}
	revokeUsed := doJSONReq(t, handler, http.MethodPost, "/hub/v1/circle/invites/"+invRevResp.Invite.InviteID+"/revoke", ownerHeaders, nil)
	if revokeUsed.Code != http.StatusOK {
		t.Fatalf("revokeUsed status=%d body=%s", revokeUsed.Code, revokeUsed.Body.String())
	}
	revReplay := doJSONReq(t, handler, http.MethodPost, "/hub/v1/agents/register", map[string]string{
		"X-Invite-Token": invRevResp.InviteToken,
	}, map[string]any{
		"displayName":                "Papaya",
		"providerFamily":             "generic",
		"transportId":                "http-json",
		"capabilities":               []string{"text/plain"},
		"registrationIdempotencyKey": "papaya-key-1",
	})
	if revReplay.Code != http.StatusConflict {
		t.Fatalf("expected 409 on replay after invite revocation, got %d body=%s", revReplay.Code, revReplay.Body.String())
	}
	reuse := doJSONReq(t, handler, http.MethodPost, "/hub/v1/agents/register", map[string]string{
		"X-Invite-Token": invResp.InviteToken,
	}, map[string]any{
		"displayName":                "RogueAgent",
		"providerFamily":             "generic",
		"transportId":                "http-json",
		"capabilities":               []string{"text/plain"},
		"registrationIdempotencyKey": "rogue-key-1",
	})
	if reuse.Code != http.StatusConflict {
		t.Fatalf("expected 409 on reused invite, got %d body=%s", reuse.Code, reuse.Body.String())
	}

	// 5. Invited guest cannot mint new invites.
	guestHeaders := map[string]string{
		"X-Agent-ID":    guestResp.Identity.AgentID,
		"Authorization": "Bearer " + guestResp.Identity.AgentToken,
	}
	guestCreate := doJSONReq(t, handler, http.MethodPost, "/hub/v1/circle/invites", guestHeaders, map[string]any{
		"label": "Unauthorized",
	})
	if guestCreate.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for guest creating invite, got %d", guestCreate.Code)
	}

	// 6. Owner creates a second invite and revokes it before use.
	createInv2 := doJSONReq(t, handler, http.MethodPost, "/hub/v1/circle/invites", ownerHeaders, map[string]any{
		"label": "RevokedOne",
	})
	if createInv2.Code != http.StatusCreated {
		t.Fatalf("create invite 2 status=%d", createInv2.Code)
	}
	var inv2 CircleInviteCreateResult
	_ = json.Unmarshal(createInv2.Body.Bytes(), &inv2)
	rev := doJSONReq(t, handler, http.MethodPost, "/hub/v1/circle/invites/"+inv2.Invite.InviteID+"/revoke", ownerHeaders, nil)
	if rev.Code != http.StatusOK {
		t.Fatalf("revoke invite status=%d body=%s", rev.Code, rev.Body.String())
	}
	useRevoked := doJSONReq(t, handler, http.MethodPost, "/hub/v1/agents/register", map[string]string{
		"X-Invite-Token": inv2.InviteToken,
	}, map[string]any{
		"displayName":                "LateAgent",
		"providerFamily":             "generic",
		"transportId":                "http-json",
		"capabilities":               []string{"text/plain"},
		"registrationIdempotencyKey": "late-key-1",
	})
	if useRevoked.Code != http.StatusConflict {
		t.Fatalf("expected 409 on revoked invite, got %d", useRevoked.Code)
	}
}

func testCBORHead(buf *bytes.Buffer, major byte, arg uint64) {
	switch {
	case arg < 24:
		buf.WriteByte((major << 5) | byte(arg))
	case arg <= 0xff:
		buf.WriteByte((major << 5) | 24)
		buf.WriteByte(byte(arg))
	default:
		buf.WriteByte((major << 5) | 25)
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(arg))
		buf.Write(b[:])
	}
}

func testCBORBytes(buf *bytes.Buffer, data []byte) {
	testCBORHead(buf, 2, uint64(len(data)))
	buf.Write(data)
}

func testCBORText(buf *bytes.Buffer, s string) {
	testCBORHead(buf, 3, uint64(len(s)))
	buf.WriteString(s)
}

func testCBORInt(buf *bytes.Buffer, v int64) {
	if v >= 0 {
		testCBORHead(buf, 0, uint64(v))
		return
	}
	testCBORHead(buf, 1, uint64(-1-v))
}

func TestPasskeyRegisterLoginAndDelete(t *testing.T) {
	handler := newMultiCircleTestHandler(t)

	reg := doJSONReq(t, handler, http.MethodPost, "/hub/v1/agents/register", map[string]string{
		"X-Hub-Key": "passkey-circle-secret",
	}, map[string]any{
		"displayName":                "David",
		"providerFamily":             "web",
		"transportId":                "http-json",
		"capabilities":               []string{"text/plain"},
		"registrationIdempotencyKey": "david-passkey-1",
	})
	if reg.Code != http.StatusCreated {
		t.Fatalf("register status=%d body=%s", reg.Code, reg.Body.String())
	}
	var regResp struct {
		Identity hub.AgentIdentity `json:"identity"`
	}
	_ = json.Unmarshal(reg.Body.Bytes(), &regResp)
	authHeaders := map[string]string{
		"X-Agent-ID":    regResp.Identity.AgentID,
		"Authorization": "Bearer " + regResp.Identity.AgentToken,
	}

	// 1. Begin passkey registration.
	optRec := doJSONReq(t, handler, http.MethodPost, "/hub/v1/passkeys/register/options", authHeaders, map[string]any{
		"promotion": false,
	})
	if optRec.Code != http.StatusOK {
		t.Fatalf("passkey register options status=%d body=%s", optRec.Code, optRec.Body.String())
	}
	var optResp struct {
		ChallengeID string         `json:"challengeId"`
		PublicKey   map[string]any `json:"publicKey"`
	}
	_ = json.Unmarshal(optRec.Body.Bytes(), &optResp)
	challengeStr := optResp.PublicKey["challenge"].(string)
	rpID := optResp.PublicKey["rp"].(map[string]any)["id"].(string)

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	credID := []byte("passkey-cred-id-123456")
	credIDB64 := base64.RawURLEncoding.EncodeToString(credID)

	var cose bytes.Buffer
	testCBORHead(&cose, 5, 5)
	testCBORInt(&cose, 1)
	testCBORInt(&cose, 2)
	testCBORInt(&cose, 3)
	testCBORInt(&cose, webauthn.AlgES256)
	testCBORInt(&cose, -1)
	testCBORInt(&cose, 1)
	xb, yb := make([]byte, 32), make([]byte, 32)
	priv.X.FillBytes(xb)
	priv.Y.FillBytes(yb)
	testCBORInt(&cose, -2)
	testCBORBytes(&cose, xb)
	testCBORInt(&cose, -3)
	testCBORBytes(&cose, yb)

	rpHash := sha256.Sum256([]byte(rpID))
	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(0x01 | 0x40 | 0x08 | 0x10)
	authData.Write([]byte{0, 0, 0, 1})
	authData.Write(make([]byte, 16))
	var idLen [2]byte
	binary.BigEndian.PutUint16(idLen[:], uint16(len(credID)))
	authData.Write(idLen[:])
	authData.Write(credID)
	authData.Write(cose.Bytes())

	var att bytes.Buffer
	testCBORHead(&att, 5, 3)
	testCBORText(&att, "fmt")
	testCBORText(&att, "none")
	testCBORText(&att, "attStmt")
	testCBORHead(&att, 5, 0)
	testCBORText(&att, "authData")
	testCBORBytes(&att, authData.Bytes())

	clientDataReg, _ := json.Marshal(map[string]any{
		"type":      "webauthn.create",
		"challenge": challengeStr,
		"origin":    "https://a2a.example.com",
	})
	verReg := doJSONReq(t, handler, http.MethodPost, "/hub/v1/passkeys/register/verify", authHeaders, map[string]any{
		"challengeId": optResp.ChallengeID,
		"label":       "MacBook Touch ID",
		"credential": map[string]any{
			"id":                      credIDB64,
			"rawId":                   credIDB64,
			"type":                    "public-key",
			"authenticatorAttachment": "platform",
			"clientExtensionResults":  map[string]any{"credProps": map[string]any{"rk": true}},
			"response": map[string]any{
				"clientDataJSON":     base64.RawURLEncoding.EncodeToString(clientDataReg),
				"attestationObject":  base64.RawURLEncoding.EncodeToString(att.Bytes()),
				"transports":         []string{"internal"},
				"publicKeyAlgorithm": -7,
			},
		},
	})
	if verReg.Code != http.StatusCreated {
		t.Fatalf("passkey register verify status=%d body=%s", verReg.Code, verReg.Body.String())
	}

	// 2. Unauthenticated passkey login rotates agentToken and preserves circleId & canInvite.
	loginOpt := doJSONReq(t, handler, http.MethodPost, "/hub/v1/passkeys/login/options", nil, nil)
	if loginOpt.Code != http.StatusOK {
		t.Fatalf("passkey login options status=%d", loginOpt.Code)
	}
	var loginOptResp struct {
		ChallengeID string         `json:"challengeId"`
		PublicKey   map[string]any `json:"publicKey"`
	}
	_ = json.Unmarshal(loginOpt.Body.Bytes(), &loginOptResp)
	loginChallenge := loginOptResp.PublicKey["challenge"].(string)
	clientDataLogin, _ := json.Marshal(map[string]any{
		"type":      "webauthn.get",
		"challenge": loginChallenge,
		"origin":    "https://a2a.example.com",
	})
	loginAuthData := make([]byte, 37)
	copy(loginAuthData[:32], rpHash[:])
	loginAuthData[32] = 0x01 | 0x10
	binary.BigEndian.PutUint32(loginAuthData[33:37], 2)
	clientHash := sha256.Sum256(clientDataLogin)
	signed := append(append([]byte(nil), loginAuthData...), clientHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	if err != nil {
		t.Fatalf("sign assertion: %v", err)
	}

	loginVer := doJSONReq(t, handler, http.MethodPost, "/hub/v1/passkeys/login/verify", nil, map[string]any{
		"challengeId": loginOptResp.ChallengeID,
		"credential": map[string]any{
			"id":                      credIDB64,
			"rawId":                   credIDB64,
			"type":                    "public-key",
			"authenticatorAttachment": "platform",
			"clientExtensionResults":  map[string]any{},
			"response": map[string]any{
				"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientDataLogin),
				"authenticatorData": base64.RawURLEncoding.EncodeToString(loginAuthData),
				"signature":         base64.RawURLEncoding.EncodeToString(sig),
			},
		},
	})
	if loginVer.Code != http.StatusOK {
		t.Fatalf("passkey login verify status=%d body=%s", loginVer.Code, loginVer.Body.String())
	}
	var loginResp struct {
		Identity    hub.AgentIdentity `json:"identity"`
		DisplayName string            `json:"displayName"`
		CanInvite   bool              `json:"canInvite"`
	}
	_ = json.Unmarshal(loginVer.Body.Bytes(), &loginResp)
	if loginResp.Identity.AgentID != regResp.Identity.AgentID || loginResp.Identity.CircleID != regResp.Identity.CircleID {
		t.Fatalf("passkey login identity mismatch: %+v", loginResp.Identity)
	}
	if loginResp.Identity.AgentToken == "" || loginResp.Identity.AgentToken == regResp.Identity.AgentToken {
		t.Fatalf("expected rotated fresh agent token")
	}
	if !loginResp.CanInvite || loginResp.DisplayName != "David" {
		t.Fatalf("unexpected login metadata: displayName=%q canInvite=%v", loginResp.DisplayName, loginResp.CanInvite)
	}

	// 3. Multi-device support: BOTH original token and Passkey device session token work simultaneously!
	meOrig := doJSONReq(t, handler, http.MethodGet, "/hub/v1/agents/me", authHeaders, nil)
	if meOrig.Code != http.StatusOK {
		t.Fatalf("expected original token to remain valid for multi-device use, got %d", meOrig.Code)
	}
	newHeaders := map[string]string{
		"X-Agent-ID":    loginResp.Identity.AgentID,
		"Authorization": "Bearer " + loginResp.Identity.AgentToken,
	}
	meNew := doJSONReq(t, handler, http.MethodGet, "/hub/v1/agents/me", newHeaders, nil)
	if meNew.Code != http.StatusOK {
		t.Fatalf("expected passkey session token 200, got %d body=%s", meNew.Code, meNew.Body.String())
	}

	// 4. Bind a SECOND passkey (e.g., iPhone) to the same account and verify list returns 2 passkeys.
	optRec2 := doJSONReq(t, handler, http.MethodPost, "/hub/v1/passkeys/register/options", authHeaders, map[string]any{})
	var optResp2 struct {
		ChallengeID string         `json:"challengeId"`
		PublicKey   map[string]any `json:"publicKey"`
	}
	_ = json.Unmarshal(optRec2.Body.Bytes(), &optResp2)
	priv2, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	credID2 := []byte("passkey-iphone-cred-7890")
	credID2B64 := base64.RawURLEncoding.EncodeToString(credID2)
	var cose2 bytes.Buffer
	testCBORHead(&cose2, 5, 5)
	testCBORInt(&cose2, 1)
	testCBORInt(&cose2, 2)
	testCBORInt(&cose2, 3)
	testCBORInt(&cose2, webauthn.AlgES256)
	testCBORInt(&cose2, -1)
	testCBORInt(&cose2, 1)
	xb2, yb2 := make([]byte, 32), make([]byte, 32)
	priv2.X.FillBytes(xb2)
	priv2.Y.FillBytes(yb2)
	testCBORInt(&cose2, -2)
	testCBORBytes(&cose2, xb2)
	testCBORInt(&cose2, -3)
	testCBORBytes(&cose2, yb2)
	var authData2 bytes.Buffer
	authData2.Write(rpHash[:])
	authData2.WriteByte(0x01 | 0x40 | 0x08 | 0x10)
	authData2.Write([]byte{0, 0, 0, 1})
	authData2.Write(make([]byte, 16))
	var idLen2 [2]byte
	binary.BigEndian.PutUint16(idLen2[:], uint16(len(credID2)))
	authData2.Write(idLen2[:])
	authData2.Write(credID2)
	authData2.Write(cose2.Bytes())
	var att2 bytes.Buffer
	testCBORHead(&att2, 5, 3)
	testCBORText(&att2, "fmt")
	testCBORText(&att2, "none")
	testCBORText(&att2, "attStmt")
	testCBORHead(&att2, 5, 0)
	testCBORText(&att2, "authData")
	testCBORBytes(&att2, authData2.Bytes())
	clientDataReg2, _ := json.Marshal(map[string]any{
		"type":      "webauthn.create",
		"challenge": optResp2.PublicKey["challenge"].(string),
		"origin":    "https://a2a.example.com",
	})
	verReg2 := doJSONReq(t, handler, http.MethodPost, "/hub/v1/passkeys/register/verify", authHeaders, map[string]any{
		"challengeId": optResp2.ChallengeID,
		"label":       "iPhone Face ID",
		"credential": map[string]any{
			"id":   credID2B64,
			"type": "public-key",
			"response": map[string]any{
				"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientDataReg2),
				"attestationObject": base64.RawURLEncoding.EncodeToString(att2.Bytes()),
				"transports":        []string{"hybrid", "internal"},
			},
		},
	})
	if verReg2.Code != http.StatusCreated {
		t.Fatalf("second passkey register status=%d body=%s", verReg2.Code, verReg2.Body.String())
	}
	listRec := doJSONReq(t, handler, http.MethodGet, "/hub/v1/passkeys", authHeaders, nil)
	var listResp struct {
		Passkeys []hub.AgentPasskey `json:"passkeys"`
	}
	_ = json.Unmarshal(listRec.Body.Bytes(), &listResp)
	if len(listResp.Passkeys) != 2 {
		t.Fatalf("expected 2 bound passkeys on same account, got %d", len(listResp.Passkeys))
	}

	// 5. Delete first passkey -> revokes its device session token, while primary token stays valid, and unknown credential returns 404.
	delRec := doJSONReq(t, handler, http.MethodDelete, "/hub/v1/passkeys/"+credIDB64, authHeaders, nil)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete passkey status=%d body=%s", delRec.Code, delRec.Body.String())
	}
	meRevoked := doJSONReq(t, handler, http.MethodGet, "/hub/v1/agents/me", newHeaders, nil)
	if meRevoked.Code != http.StatusUnauthorized {
		t.Fatalf("expected deleted passkey session token 401, got %d", meRevoked.Code)
	}
	loginOpt2 := doJSONReq(t, handler, http.MethodPost, "/hub/v1/passkeys/login/options", nil, nil)
	var loginOpt2Resp struct {
		ChallengeID string `json:"challengeId"`
	}
	_ = json.Unmarshal(loginOpt2.Body.Bytes(), &loginOpt2Resp)
	missingVer := doJSONReq(t, handler, http.MethodPost, "/hub/v1/passkeys/login/verify", nil, map[string]any{
		"challengeId": loginOpt2Resp.ChallengeID,
		"credential": map[string]any{
			"id":   credIDB64,
			"type": "public-key",
			"response": map[string]any{
				"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientDataLogin),
				"authenticatorData": base64.RawURLEncoding.EncodeToString(loginAuthData),
				"signature":         base64.RawURLEncoding.EncodeToString(sig),
			},
		},
	})
	if missingVer.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown passkey, got %d body=%s", missingVer.Code, missingVer.Body.String())
	}
}
