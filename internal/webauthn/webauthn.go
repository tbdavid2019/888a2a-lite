package webauthn

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"
)

const (
	AlgES256 = -7
	AlgEdDSA = -8
	AlgRS256 = -257

	flagUP = 0x01
	flagUV = 0x04
	flagBE = 0x08
	flagBS = 0x10
	flagAT = 0x40

	defaultChallengeTTL = 5 * time.Minute
	maxChallenges       = 4096
)

var (
	ErrChallengeNotFound = errors.New("webauthn challenge not found or expired")
	ErrInvalidPayload    = errors.New("invalid webauthn payload")
	ErrVerification      = errors.New("webauthn verification failed")
)

type ChallengeRecord struct {
	ID                      string
	Challenge               string
	Purpose                 string
	AgentID                 string
	CircleID                string
	RPID                    string
	Origin                  string
	RequireUserVerification bool
	ExpiresAt               time.Time
}

type ChallengeStore struct {
	mu      sync.Mutex
	records map[string]ChallengeRecord
	ttl     time.Duration
}

func NewChallengeStore(ttl time.Duration) *ChallengeStore {
	if ttl <= 0 {
		ttl = defaultChallengeTTL
	}
	return &ChallengeStore{
		records: make(map[string]ChallengeRecord),
		ttl:     ttl,
	}
}

func (store *ChallengeStore) Create(purpose, agentID, circleID, rpID, origin string, requireUV bool, now time.Time) (ChallengeRecord, error) {
	idBytes := make([]byte, 16)
	if _, err := rand.Read(idBytes); err != nil {
		return ChallengeRecord{}, err
	}
	challengeBytes := make([]byte, 32)
	if _, err := rand.Read(challengeBytes); err != nil {
		return ChallengeRecord{}, err
	}
	record := ChallengeRecord{
		ID:                      hex.EncodeToString(idBytes),
		Challenge:               base64.RawURLEncoding.EncodeToString(challengeBytes),
		Purpose:                 purpose,
		AgentID:                 agentID,
		CircleID:                circleID,
		RPID:                    rpID,
		Origin:                  origin,
		RequireUserVerification: requireUV,
		ExpiresAt:               now.Add(store.ttl),
	}
	store.mu.Lock()
	defer store.mu.Unlock()
	for k, existing := range store.records {
		if !now.Before(existing.ExpiresAt) {
			delete(store.records, k)
		}
	}
	if len(store.records) >= maxChallenges {
		for k := range store.records {
			delete(store.records, k)
			if len(store.records) < maxChallenges {
				break
			}
		}
	}
	store.records[record.ID] = record
	return record, nil
}

func (store *ChallengeStore) Consume(id, purpose string, now time.Time) (ChallengeRecord, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	record, ok := store.records[id]
	if !ok {
		return ChallengeRecord{}, ErrChallengeNotFound
	}
	delete(store.records, id)
	if record.Purpose != purpose || !now.Before(record.ExpiresAt) {
		return ChallengeRecord{}, ErrChallengeNotFound
	}
	return record, nil
}

type RegistrationCredential struct {
	ID                      string                   `json:"id"`
	RawID                   string                   `json:"rawId"`
	Type                    string                   `json:"type"`
	AuthenticatorAttachment string                   `json:"authenticatorAttachment,omitempty"`
	ClientExtensionResults  map[string]any           `json:"clientExtensionResults,omitempty"`
	Response                RegistrationResponseJSON `json:"response"`
}

type RegistrationResponseJSON struct {
	ClientDataJSON     string   `json:"clientDataJSON"`
	AttestationObject  string   `json:"attestationObject"`
	Transports         []string `json:"transports,omitempty"`
	AuthenticatorData  string   `json:"authenticatorData,omitempty"`
	PublicKey          string   `json:"publicKey,omitempty"`
	PublicKeyAlgorithm int      `json:"publicKeyAlgorithm,omitempty"`
}

type VerifiedRegistration struct {
	CredentialID  string
	PublicKeySPKI string
	Algorithm     int
	SignCount     uint32
	AAGUID        string
	DeviceType    string
	BackedUp      bool
	Transports    []string
}

type AssertionCredential struct {
	ID                      string                `json:"id"`
	RawID                   string                `json:"rawId"`
	Type                    string                `json:"type"`
	AuthenticatorAttachment string                `json:"authenticatorAttachment,omitempty"`
	ClientExtensionResults  map[string]any        `json:"clientExtensionResults,omitempty"`
	Response                AssertionResponseJSON `json:"response"`
}

type AssertionResponseJSON struct {
	ClientDataJSON    string `json:"clientDataJSON"`
	AuthenticatorData string `json:"authenticatorData"`
	Signature         string `json:"signature"`
	UserHandle        string `json:"userHandle,omitempty"`
}

type VerifiedAssertion struct {
	SignCount uint32
	BackedUp  bool
}

type clientData struct {
	Type        string `json:"type"`
	Challenge   string `json:"challenge"`
	Origin      string `json:"origin"`
	CrossOrigin bool   `json:"crossOrigin"`
}

func VerifyRegistration(cred RegistrationCredential, expected ChallengeRecord) (VerifiedRegistration, error) {
	if cred.Type != "" && cred.Type != "public-key" {
		return VerifiedRegistration{}, fmt.Errorf("%w: unsupported credential type", ErrInvalidPayload)
	}
	clientDataBytes, err := decodeBase64URL(cred.Response.ClientDataJSON)
	if err != nil {
		return VerifiedRegistration{}, fmt.Errorf("%w: invalid clientDataJSON", ErrInvalidPayload)
	}
	if err := verifyClientData(clientDataBytes, "webauthn.create", expected); err != nil {
		return VerifiedRegistration{}, err
	}
	attestationBytes, err := decodeBase64URL(cred.Response.AttestationObject)
	if err != nil {
		return VerifiedRegistration{}, fmt.Errorf("%w: invalid attestationObject", ErrInvalidPayload)
	}
	authData, err := extractAuthDataFromAttestation(attestationBytes)
	if err != nil {
		return VerifiedRegistration{}, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	parsed, err := parseAuthData(authData, true)
	if err != nil {
		return VerifiedRegistration{}, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	if err := verifyAuthDataFlags(parsed, expected); err != nil {
		return VerifiedRegistration{}, err
	}
	credIDB64 := base64.RawURLEncoding.EncodeToString(parsed.credentialID)
	if cred.ID != "" && cred.ID != credIDB64 {
		return VerifiedRegistration{}, fmt.Errorf("%w: credential id mismatch", ErrVerification)
	}
	pubKey, alg, err := parseCOSEPublicKey(parsed.coseKeyBytes)
	if err != nil {
		return VerifiedRegistration{}, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	spkiBytes, err := x509.MarshalPKIXPublicKey(pubKey)
	if err != nil {
		return VerifiedRegistration{}, fmt.Errorf("%w: marshal public key", ErrInvalidPayload)
	}
	deviceType := "singleDevice"
	if parsed.flags&flagBE != 0 {
		deviceType = "multiDevice"
	}
	transports := make([]string, 0, len(cred.Response.Transports))
	for _, t := range cred.Response.Transports {
		t = strings.TrimSpace(t)
		if t != "" {
			transports = append(transports, t)
		}
	}
	return VerifiedRegistration{
		CredentialID:  credIDB64,
		PublicKeySPKI: base64.RawURLEncoding.EncodeToString(spkiBytes),
		Algorithm:     alg,
		SignCount:     parsed.signCount,
		AAGUID:        formatUUID(parsed.aaguid),
		DeviceType:    deviceType,
		BackedUp:      parsed.flags&flagBS != 0,
		Transports:    transports,
	}, nil
}

func VerifyAssertion(cred AssertionCredential, expected ChallengeRecord, spkiB64 string, alg int, storedSignCount uint32) (VerifiedAssertion, error) {
	if cred.Type != "" && cred.Type != "public-key" {
		return VerifiedAssertion{}, fmt.Errorf("%w: unsupported credential type", ErrInvalidPayload)
	}
	clientDataBytes, err := decodeBase64URL(cred.Response.ClientDataJSON)
	if err != nil {
		return VerifiedAssertion{}, fmt.Errorf("%w: invalid clientDataJSON", ErrInvalidPayload)
	}
	if err := verifyClientData(clientDataBytes, "webauthn.get", expected); err != nil {
		return VerifiedAssertion{}, err
	}
	authData, err := decodeBase64URL(cred.Response.AuthenticatorData)
	if err != nil {
		return VerifiedAssertion{}, fmt.Errorf("%w: invalid authenticatorData", ErrInvalidPayload)
	}
	parsed, err := parseAuthData(authData, false)
	if err != nil {
		return VerifiedAssertion{}, fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	if err := verifyAuthDataFlags(parsed, expected); err != nil {
		return VerifiedAssertion{}, err
	}
	if (storedSignCount > 0 || parsed.signCount > 0) && parsed.signCount <= storedSignCount {
		return VerifiedAssertion{}, fmt.Errorf("%w: authenticator sign count did not advance", ErrVerification)
	}
	sigBytes, err := decodeBase64URL(cred.Response.Signature)
	if err != nil {
		return VerifiedAssertion{}, fmt.Errorf("%w: invalid signature", ErrInvalidPayload)
	}
	spkiBytes, err := decodeBase64URL(spkiB64)
	if err != nil {
		return VerifiedAssertion{}, fmt.Errorf("%w: invalid stored public key", ErrVerification)
	}
	pubKey, err := x509.ParsePKIXPublicKey(spkiBytes)
	if err != nil {
		return VerifiedAssertion{}, fmt.Errorf("%w: parse stored public key", ErrVerification)
	}
	clientHash := sha256.Sum256(clientDataBytes)
	signedData := make([]byte, len(authData)+len(clientHash))
	copy(signedData, authData)
	copy(signedData[len(authData):], clientHash[:])
	if err := verifySignature(pubKey, alg, signedData, sigBytes); err != nil {
		return VerifiedAssertion{}, err
	}
	return VerifiedAssertion{
		SignCount: parsed.signCount,
		BackedUp:  parsed.flags&flagBS != 0,
	}, nil
}

func verifyClientData(raw []byte, expectedType string, expected ChallengeRecord) error {
	var data clientData
	if err := json.Unmarshal(raw, &data); err != nil {
		return fmt.Errorf("%w: malformed clientDataJSON", ErrInvalidPayload)
	}
	if data.Type != expectedType {
		return fmt.Errorf("%w: unexpected clientData type", ErrVerification)
	}
	if subtle.ConstantTimeCompare([]byte(data.Challenge), []byte(expected.Challenge)) != 1 {
		return fmt.Errorf("%w: challenge mismatch", ErrVerification)
	}
	if data.CrossOrigin {
		return fmt.Errorf("%w: cross-origin assertions are not allowed", ErrVerification)
	}
	if !strings.EqualFold(strings.TrimRight(data.Origin, "/"), strings.TrimRight(expected.Origin, "/")) {
		return fmt.Errorf("%w: origin mismatch", ErrVerification)
	}
	return nil
}

func verifyAuthDataFlags(parsed authDataParsed, expected ChallengeRecord) error {
	expectedHash := sha256.Sum256([]byte(expected.RPID))
	if subtle.ConstantTimeCompare(parsed.rpIDHash[:], expectedHash[:]) != 1 {
		return fmt.Errorf("%w: rpIdHash mismatch", ErrVerification)
	}
	if parsed.flags&flagUP == 0 {
		return fmt.Errorf("%w: user presence flag not set", ErrVerification)
	}
	if expected.RequireUserVerification && parsed.flags&flagUV == 0 {
		return fmt.Errorf("%w: user verification flag not set", ErrVerification)
	}
	return nil
}

func verifySignature(pubKey any, alg int, signedData, sig []byte) error {
	switch alg {
	case AlgES256:
		key, ok := pubKey.(*ecdsa.PublicKey)
		if !ok {
			return fmt.Errorf("%w: expected ECDSA key", ErrVerification)
		}
		digest := sha256.Sum256(signedData)
		if !ecdsa.VerifyASN1(key, digest[:], sig) {
			return fmt.Errorf("%w: invalid ES256 signature", ErrVerification)
		}
		return nil
	case AlgRS256:
		key, ok := pubKey.(*rsa.PublicKey)
		if !ok {
			return fmt.Errorf("%w: expected RSA key", ErrVerification)
		}
		digest := sha256.Sum256(signedData)
		if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
			return fmt.Errorf("%w: invalid RS256 signature", ErrVerification)
		}
		return nil
	case AlgEdDSA:
		key, ok := pubKey.(ed25519.PublicKey)
		if !ok {
			return fmt.Errorf("%w: expected Ed25519 key", ErrVerification)
		}
		if !ed25519.Verify(key, signedData, sig) {
			return fmt.Errorf("%w: invalid EdDSA signature", ErrVerification)
		}
		return nil
	default:
		return fmt.Errorf("%w: unsupported algorithm %d", ErrVerification, alg)
	}
}

type authDataParsed struct {
	rpIDHash     [32]byte
	flags        byte
	signCount    uint32
	aaguid       [16]byte
	credentialID []byte
	coseKeyBytes []byte
}

func parseAuthData(data []byte, expectAttested bool) (authDataParsed, error) {
	if len(data) < 37 {
		return authDataParsed{}, errors.New("authenticatorData too short")
	}
	var out authDataParsed
	copy(out.rpIDHash[:], data[:32])
	out.flags = data[32]
	out.signCount = binary.BigEndian.Uint32(data[33:37])
	if !expectAttested {
		return out, nil
	}
	if out.flags&flagAT == 0 {
		return authDataParsed{}, errors.New("attested credential data flag not set")
	}
	if len(data) < 55 {
		return authDataParsed{}, errors.New("attested credential data too short")
	}
	copy(out.aaguid[:], data[37:53])
	credIDLen := int(binary.BigEndian.Uint16(data[53:55]))
	if credIDLen == 0 || len(data) < 55+credIDLen {
		return authDataParsed{}, errors.New("invalid credential id length")
	}
	out.credentialID = append([]byte(nil), data[55:55+credIDLen]...)
	out.coseKeyBytes = data[55+credIDLen:]
	if len(out.coseKeyBytes) == 0 {
		return authDataParsed{}, errors.New("missing COSE public key")
	}
	return out, nil
}

func extractAuthDataFromAttestation(raw []byte) ([]byte, error) {
	dec := &cborDecoder{data: raw}
	val, err := dec.decodeValue(0)
	if err != nil {
		return nil, err
	}
	obj, ok := val.(map[any]any)
	if !ok {
		return nil, errors.New("attestationObject must be a CBOR map")
	}
	authDataVal, ok := obj["authData"]
	if !ok {
		return nil, errors.New("attestationObject missing authData")
	}
	authData, ok := authDataVal.([]byte)
	if !ok {
		return nil, errors.New("attestationObject authData must be bytes")
	}
	return authData, nil
}

func parseCOSEPublicKey(raw []byte) (any, int, error) {
	dec := &cborDecoder{data: raw}
	val, err := dec.decodeValue(0)
	if err != nil {
		return nil, 0, fmt.Errorf("decode COSE key: %w", err)
	}
	m, ok := val.(map[any]any)
	if !ok {
		return nil, 0, errors.New("COSE key must be a CBOR map")
	}
	kty, ok := intFromMap(m, 1)
	if !ok {
		return nil, 0, errors.New("COSE key missing kty")
	}
	alg, ok := intFromMap(m, 3)
	if !ok {
		return nil, 0, errors.New("COSE key missing alg")
	}
	switch {
	case kty == 2 && alg == AlgES256:
		crv, ok := intFromMap(m, -1)
		if !ok || crv != 1 {
			return nil, 0, errors.New("unsupported EC2 curve")
		}
		xBytes, ok1 := bytesFromMap(m, -2)
		yBytes, ok2 := bytesFromMap(m, -3)
		if !ok1 || !ok2 || len(xBytes) == 0 || len(yBytes) == 0 || len(xBytes) > 32 || len(yBytes) > 32 {
			return nil, 0, errors.New("missing or invalid EC2 coordinates")
		}
		uncompressed := make([]byte, 65)
		uncompressed[0] = 0x04
		copy(uncompressed[1+(32-len(xBytes)):33], xBytes)
		copy(uncompressed[33+(32-len(yBytes)):65], yBytes)
		pubKey, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), uncompressed)
		if err != nil {
			return nil, 0, errors.New("EC2 point is not on P-256")
		}
		return pubKey, AlgES256, nil
	case kty == 3 && alg == AlgRS256:
		nBytes, ok1 := bytesFromMap(m, -1)
		eBytes, ok2 := bytesFromMap(m, -2)
		if !ok1 || !ok2 || len(nBytes) == 0 || len(eBytes) == 0 || len(eBytes) > 8 {
			return nil, 0, errors.New("missing RSA parameters")
		}
		n := new(big.Int).SetBytes(nBytes)
		e := int(new(big.Int).SetBytes(eBytes).Int64())
		if e < 3 || e%2 == 0 || e > (1<<31-1) || n.BitLen() < 2048 {
			return nil, 0, errors.New("invalid RSA key size or exponent")
		}
		return &rsa.PublicKey{N: n, E: e}, AlgRS256, nil
	case kty == 1 && alg == AlgEdDSA:
		crv, ok := intFromMap(m, -1)
		if !ok || crv != 6 {
			return nil, 0, errors.New("unsupported OKP curve")
		}
		xBytes, ok := bytesFromMap(m, -2)
		if !ok || len(xBytes) != ed25519.PublicKeySize {
			return nil, 0, errors.New("invalid Ed25519 key length")
		}
		return ed25519.PublicKey(append([]byte(nil), xBytes...)), AlgEdDSA, nil
	default:
		return nil, 0, fmt.Errorf("unsupported COSE key kty=%d alg=%d", kty, alg)
	}
}

func intFromMap(m map[any]any, key int64) (int, bool) {
	v, ok := m[key]
	if !ok {
		return 0, false
	}
	iv, ok := v.(int64)
	if !ok {
		return 0, false
	}
	return int(iv), true
}

func bytesFromMap(m map[any]any, key int64) ([]byte, bool) {
	v, ok := m[key]
	if !ok {
		return nil, false
	}
	bv, ok := v.([]byte)
	return bv, ok
}

type cborDecoder struct {
	data []byte
	pos  int
}

func (d *cborDecoder) decodeValue(depth int) (any, error) {
	if depth > 16 {
		return nil, errors.New("CBOR nesting too deep")
	}
	if d.pos >= len(d.data) {
		return nil, errors.New("unexpected end of CBOR data")
	}
	initial := d.data[d.pos]
	d.pos++
	major := initial >> 5
	additional := initial & 0x1f
	arg, err := d.readUint(additional)
	if err != nil {
		return nil, err
	}
	switch major {
	case 0:
		if arg > (1<<63 - 1) {
			return nil, errors.New("CBOR uint overflow")
		}
		return int64(arg), nil
	case 1:
		if arg > (1<<63 - 1) {
			return nil, errors.New("CBOR negint overflow")
		}
		return -1 - int64(arg), nil
	case 2:
		if arg > uint64(len(d.data)-d.pos) {
			return nil, errors.New("CBOR byte string out of bounds")
		}
		out := append([]byte(nil), d.data[d.pos:d.pos+int(arg)]...)
		d.pos += int(arg)
		return out, nil
	case 3:
		if arg > uint64(len(d.data)-d.pos) {
			return nil, errors.New("CBOR text string out of bounds")
		}
		out := string(d.data[d.pos : d.pos+int(arg)])
		d.pos += int(arg)
		return out, nil
	case 4:
		if arg > 1024 {
			return nil, errors.New("CBOR array too large")
		}
		arr := make([]any, 0, int(arg))
		for i := uint64(0); i < arg; i++ {
			item, err := d.decodeValue(depth + 1)
			if err != nil {
				return nil, err
			}
			arr = append(arr, item)
		}
		return arr, nil
	case 5:
		if arg > 1024 {
			return nil, errors.New("CBOR map too large")
		}
		m := make(map[any]any, int(arg))
		for i := uint64(0); i < arg; i++ {
			k, err := d.decodeValue(depth + 1)
			if err != nil {
				return nil, err
			}
			v, err := d.decodeValue(depth + 1)
			if err != nil {
				return nil, err
			}
			switch k.(type) {
			case int64, string:
				m[k] = v
			}
		}
		return m, nil
	case 7:
		switch additional {
		case 20:
			return false, nil
		case 21:
			return true, nil
		case 22, 23:
			return nil, nil
		default:
			return arg, nil
		}
	default:
		return nil, fmt.Errorf("unsupported CBOR major type %d", major)
	}
}

func (d *cborDecoder) readUint(additional byte) (uint64, error) {
	if additional < 24 {
		return uint64(additional), nil
	}
	switch additional {
	case 24:
		if d.pos+1 > len(d.data) {
			return 0, errors.New("CBOR truncated 1-byte arg")
		}
		v := uint64(d.data[d.pos])
		d.pos++
		return v, nil
	case 25:
		if d.pos+2 > len(d.data) {
			return 0, errors.New("CBOR truncated 2-byte arg")
		}
		v := uint64(binary.BigEndian.Uint16(d.data[d.pos : d.pos+2]))
		d.pos += 2
		return v, nil
	case 26:
		if d.pos+4 > len(d.data) {
			return 0, errors.New("CBOR truncated 4-byte arg")
		}
		v := uint64(binary.BigEndian.Uint32(d.data[d.pos : d.pos+4]))
		d.pos += 4
		return v, nil
	case 27:
		if d.pos+8 > len(d.data) {
			return 0, errors.New("CBOR truncated 8-byte arg")
		}
		v := binary.BigEndian.Uint64(d.data[d.pos : d.pos+8])
		d.pos += 8
		return v, nil
	default:
		return 0, errors.New("unsupported CBOR additional info")
	}
}

func decodeBase64URL(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, errors.New("empty base64url")
	}
	value = strings.TrimRight(value, "=")
	return base64.RawURLEncoding.DecodeString(value)
}

func formatUUID(raw [16]byte) string {
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
}
