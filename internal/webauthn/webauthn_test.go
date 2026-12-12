package webauthn

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"
	"time"
)

func encodeCBORHead(buf *bytes.Buffer, major byte, arg uint64) {
	switch {
	case arg < 24:
		buf.WriteByte((major << 5) | byte(arg))
	case arg <= 0xff:
		buf.WriteByte((major << 5) | 24)
		buf.WriteByte(byte(arg))
	case arg <= 0xffff:
		buf.WriteByte((major << 5) | 25)
		var b [2]byte
		binary.BigEndian.PutUint16(b[:], uint16(arg))
		buf.Write(b[:])
	default:
		buf.WriteByte((major << 5) | 26)
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(arg))
		buf.Write(b[:])
	}
}

func encodeCBORBytes(buf *bytes.Buffer, data []byte) {
	encodeCBORHead(buf, 2, uint64(len(data)))
	buf.Write(data)
}

func encodeCBORText(buf *bytes.Buffer, s string) {
	encodeCBORHead(buf, 3, uint64(len(s)))
	buf.WriteString(s)
}

func encodeCBORInt(buf *bytes.Buffer, v int64) {
	if v >= 0 {
		encodeCBORHead(buf, 0, uint64(v))
		return
	}
	encodeCBORHead(buf, 1, uint64(-1-v))
}

func buildTestES256Attestation(t *testing.T, rpID string, credID []byte, priv *ecdsa.PrivateKey, flags byte, signCount uint32) []byte {
	t.Helper()
	var cose bytes.Buffer
	encodeCBORHead(&cose, 5, 5)
	encodeCBORInt(&cose, 1)
	encodeCBORInt(&cose, 2)
	encodeCBORInt(&cose, 3)
	encodeCBORInt(&cose, AlgES256)
	encodeCBORInt(&cose, -1)
	encodeCBORInt(&cose, 1)
	xBytes := make([]byte, 32)
	yBytes := make([]byte, 32)
	priv.X.FillBytes(xBytes)
	priv.Y.FillBytes(yBytes)
	encodeCBORInt(&cose, -2)
	encodeCBORBytes(&cose, xBytes)
	encodeCBORInt(&cose, -3)
	encodeCBORBytes(&cose, yBytes)

	rpHash := sha256.Sum256([]byte(rpID))
	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(flags)
	var sc [4]byte
	binary.BigEndian.PutUint32(sc[:], signCount)
	authData.Write(sc[:])
	authData.Write(make([]byte, 16))
	var idLen [2]byte
	binary.BigEndian.PutUint16(idLen[:], uint16(len(credID)))
	authData.Write(idLen[:])
	authData.Write(credID)
	authData.Write(cose.Bytes())

	var att bytes.Buffer
	encodeCBORHead(&att, 5, 3)
	encodeCBORText(&att, "fmt")
	encodeCBORText(&att, "none")
	encodeCBORText(&att, "attStmt")
	encodeCBORHead(&att, 5, 0)
	encodeCBORText(&att, "authData")
	encodeCBORBytes(&att, authData.Bytes())
	return att.Bytes()
}

func TestVerifyRegistrationAndAssertionES256(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	now := time.Now().UTC()
	store := NewChallengeStore(5 * time.Minute)
	regChallenge, err := store.Create("register", "agent-1", "circle-1", "a2a.david888.com", "https://a2a.david888.com", false, now)
	if err != nil {
		t.Fatalf("create challenge: %v", err)
	}
	credID := []byte("cred-test-0123456789")
	attObj := buildTestES256Attestation(t, "a2a.david888.com", credID, priv, flagUP|flagAT|flagBE|flagBS, 1)
	regClientData, _ := json.Marshal(map[string]any{
		"type":      "webauthn.create",
		"challenge": regChallenge.Challenge,
		"origin":    "https://a2a.david888.com",
	})
	verifiedReg, err := VerifyRegistration(RegistrationCredential{
		ID:   base64.RawURLEncoding.EncodeToString(credID),
		Type: "public-key",
		Response: RegistrationResponseJSON{
			ClientDataJSON:    base64.RawURLEncoding.EncodeToString(regClientData),
			AttestationObject: base64.RawURLEncoding.EncodeToString(attObj),
			Transports:        []string{"internal", "hybrid"},
		},
	}, regChallenge)
	if err != nil {
		t.Fatalf("verify registration: %v", err)
	}
	if verifiedReg.DeviceType != "multiDevice" || !verifiedReg.BackedUp {
		t.Fatalf("expected multiDevice backedUp passkey, got %+v", verifiedReg)
	}

	loginChallenge, err := store.Create("login", "", "", "a2a.david888.com", "https://a2a.david888.com", false, now)
	if err != nil {
		t.Fatalf("create login challenge: %v", err)
	}
	loginClientData, _ := json.Marshal(map[string]any{
		"type":      "webauthn.get",
		"challenge": loginChallenge.Challenge,
		"origin":    "https://a2a.david888.com",
	})
	rpHash := sha256.Sum256([]byte("a2a.david888.com"))
	authData := make([]byte, 37)
	copy(authData[:32], rpHash[:])
	authData[32] = flagUP | flagBS
	binary.BigEndian.PutUint32(authData[33:37], 2)
	clientHash := sha256.Sum256(loginClientData)
	signed := append(append([]byte(nil), authData...), clientHash[:]...)
	digest := sha256.Sum256(signed)
	sig, err := ecdsa.SignASN1(rand.Reader, priv, digest[:])
	if err != nil {
		t.Fatalf("sign assertion: %v", err)
	}

	verifiedLogin, err := VerifyAssertion(AssertionCredential{
		ID:   verifiedReg.CredentialID,
		Type: "public-key",
		Response: AssertionResponseJSON{
			ClientDataJSON:    base64.RawURLEncoding.EncodeToString(loginClientData),
			AuthenticatorData: base64.RawURLEncoding.EncodeToString(authData),
			Signature:         base64.RawURLEncoding.EncodeToString(sig),
		},
	}, loginChallenge, verifiedReg.PublicKeySPKI, verifiedReg.Algorithm, verifiedReg.SignCount)
	if err != nil {
		t.Fatalf("verify assertion: %v", err)
	}
	if verifiedLogin.SignCount != 2 {
		t.Fatalf("expected signCount 2, got %d", verifiedLogin.SignCount)
	}

	if _, err := VerifyAssertion(AssertionCredential{
		ID:   verifiedReg.CredentialID,
		Type: "public-key",
		Response: AssertionResponseJSON{
			ClientDataJSON:    base64.RawURLEncoding.EncodeToString(loginClientData),
			AuthenticatorData: base64.RawURLEncoding.EncodeToString(authData),
			Signature:         base64.RawURLEncoding.EncodeToString(sig),
		},
	}, loginChallenge, verifiedReg.PublicKeySPKI, verifiedReg.Algorithm, 2); err == nil {
		t.Fatalf("expected signCount rollback rejection")
	}
}
