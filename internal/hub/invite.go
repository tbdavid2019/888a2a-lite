package hub

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

const (
	InviteTokenPrefix         = "a2a_inv_"
	DefaultInviteTTL          = 15 * time.Minute
	MinInviteTTL              = 1 * time.Minute
	MaxInviteTTL              = 24 * time.Hour
	MaxInviteLabelLength      = 128
	MaxActiveInvitesPerCircle = 50
)

type CircleInviteState string

const (
	CircleInviteActive  CircleInviteState = "ACTIVE"
	CircleInviteUsed    CircleInviteState = "USED"
	CircleInviteExpired CircleInviteState = "EXPIRED"
	CircleInviteRevoked CircleInviteState = "REVOKED"
)

type CircleInvite struct {
	InviteID      string            `json:"inviteId"`
	HubID         string            `json:"hubId"`
	CircleID      string            `json:"circleId"`
	TokenHash     string            `json:"-"`
	Label         string            `json:"label,omitempty"`
	CreatedBy     string            `json:"createdBy"`
	MaxUses       int               `json:"maxUses"`
	UsedCount     int               `json:"usedCount"`
	State         CircleInviteState `json:"state"`
	ExpiresAt     time.Time         `json:"expiresAt"`
	CreatedAt     time.Time         `json:"createdAt"`
	UsedAt        *time.Time        `json:"usedAt,omitempty"`
	UsedByAgentID string            `json:"usedByAgentId,omitempty"`
	RevokedAt     *time.Time        `json:"revokedAt,omitempty"`
}

func (invite CircleInvite) EffectiveState(now time.Time) CircleInviteState {
	if invite.RevokedAt != nil {
		return CircleInviteRevoked
	}
	if invite.UsedCount >= invite.MaxUses && invite.MaxUses > 0 {
		return CircleInviteUsed
	}
	if !invite.ExpiresAt.IsZero() && !now.Before(invite.ExpiresAt) {
		return CircleInviteExpired
	}
	return CircleInviteActive
}

func GenerateInviteID() (string, error) {
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate invite id: %w", err)
	}
	return "inv-" + hex.EncodeToString(raw), nil
}

func GenerateInviteToken() (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate invite token: %w", err)
	}
	return InviteTokenPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

func IsInviteToken(value string) bool {
	return strings.HasPrefix(strings.TrimSpace(value), InviteTokenPrefix)
}
