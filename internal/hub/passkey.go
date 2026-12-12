package hub

import "time"

const (
	MaxPasskeysPerAgent   = 16
	MaxPasskeyLabelLength = 128
)

type AgentPasskey struct {
	CredentialID  string     `json:"credentialId"`
	HubID         string     `json:"hubId"`
	AgentID       string     `json:"agentId"`
	CircleID      string     `json:"circleId"`
	UserHandle    string     `json:"-"`
	PublicKeySPKI string     `json:"-"`
	Algorithm     int        `json:"algorithm"`
	SignCount     uint32     `json:"signCount"`
	AAGUID        string     `json:"aaguid,omitempty"`
	DeviceType    string     `json:"deviceType,omitempty"`
	BackedUp      bool       `json:"backedUp"`
	Transports    []string   `json:"transports,omitempty"`
	Label         string     `json:"label,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	LastUsedAt    *time.Time `json:"lastUsedAt,omitempty"`
}
