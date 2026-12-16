package discovery

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
)

// Protocol constants shared by servers and apps.
const (
	// ProtocolVersion is the "cadenza" field every message carries.
	ProtocolVersion = 1
	// Group is the link-local IPv4 multicast group discovery uses.
	Group = "239.255.77.77"
	// Port is the UDP port discovery uses.
	Port = 53320
	// TTL is the multicast time-to-live: packets never leave the local link.
	TTL = 1
	// MaxDatagram is the largest accepted or sent discovery datagram.
	MaxDatagram = 2048
	// TypeProbe asks servers on the network to announce themselves.
	TypeProbe = "probe"
	// TypeAnnounce is a server's advertisement.
	TypeAnnounce = "announce"
	// AnnounceInterval is how often a server announces itself.
	AnnounceInterval = 10 * time.Second
	// ReplyInterval is the shortest time between two replies to one source.
	ReplyInterval = 500 * time.Millisecond
)

// Field bounds keep every datagram small and reject nonsense early.
const (
	maxServerIDLen = 128
	maxNameLen     = 128
	maxURLLen      = 512
	maxVersionLen  = 64
	maxNonceLen    = 128
)

// Message is one discovery datagram. A probe has TypeProbe and Nonce; an
// announcement has TypeAnnounce and the server's public advertisement.
type Message struct {
	Cadenza  int    `json:"cadenza"`
	Type     string `json:"type"`
	Nonce    string `json:"nonce,omitempty"`
	ServerID string `json:"server_id,omitempty"`
	Name     string `json:"name,omitempty"`
	Mode     string `json:"mode,omitempty"`
	URL      string `json:"url,omitempty"`
	Version  string `json:"version,omitempty"`
}

// Encode validates m and returns its JSON datagram.
func (m Message) Encode() ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("discovery: encode message: %w", err)
	}
	if len(b) > MaxDatagram {
		return nil, fmt.Errorf("discovery: datagram of %d bytes exceeds %d", len(b), MaxDatagram)
	}
	return b, nil
}

// Decode parses and validates one datagram. A malformed message is ignored by
// callers, never answered. Probes ignore unknown fields so a newer phone can
// add one before servers understand it; announces reject them.
func Decode(data []byte) (Message, error) {
	if len(data) == 0 || len(data) > MaxDatagram {
		return Message{}, fmt.Errorf("discovery: datagram must be 1..%d bytes", MaxDatagram)
	}
	var head struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return Message{}, fmt.Errorf("discovery: decode message: %w", err)
	}
	var m Message
	if head.Type == TypeAnnounce {
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&m); err != nil {
			return Message{}, fmt.Errorf("discovery: decode message: %w", err)
		}
		if err := dec.Decode(&struct{}{}); err != io.EOF {
			return Message{}, errors.New("discovery: trailing data after message")
		}
	} else if err := json.Unmarshal(data, &m); err != nil {
		return Message{}, fmt.Errorf("discovery: decode message: %w", err)
	}
	if err := m.Validate(); err != nil {
		return Message{}, err
	}
	return m, nil
}

// Validate checks the shared envelope and the fields of m's type.
func (m Message) Validate() error {
	if m.Cadenza != ProtocolVersion {
		return fmt.Errorf("discovery: cadenza version %d, want %d", m.Cadenza, ProtocolVersion)
	}
	switch m.Type {
	case TypeProbe:
		return validateProbe(m)
	case TypeAnnounce:
		return validateAnnounce(m)
	default:
		return fmt.Errorf("discovery: unknown message type %q", m.Type)
	}
}

func validateProbe(m Message) error {
	if len(m.Nonce) == 0 || len(m.Nonce) > maxNonceLen {
		return fmt.Errorf("discovery: probe nonce must be 1..%d bytes", maxNonceLen)
	}
	if !isBase64URL(m.Nonce) {
		return errors.New("discovery: probe nonce is not base64url")
	}
	return nil
}

func validateAnnounce(m Message) error {
	if m.ServerID == "" || len(m.ServerID) > maxServerIDLen {
		return fmt.Errorf("discovery: announce server_id must be 1..%d bytes", maxServerIDLen)
	}
	if strings.TrimSpace(m.Name) == "" || len(m.Name) > maxNameLen {
		return fmt.Errorf("discovery: announce name must be 1..%d bytes", maxNameLen)
	}
	if m.Mode != "local" && m.Mode != "public" {
		return fmt.Errorf("discovery: announce mode %q must be local or public", m.Mode)
	}
	if m.Version == "" || len(m.Version) > maxVersionLen {
		return fmt.Errorf("discovery: announce version must be 1..%d bytes", maxVersionLen)
	}
	return validateURL(m.URL)
}

func validateURL(raw string) error {
	if raw == "" || len(raw) > maxURLLen {
		return fmt.Errorf("discovery: announce url must be 1..%d bytes", maxURLLen)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return errors.New("discovery: announce url must be an http(s) URL with a host and no userinfo")
	}
	return nil
}

// isBase64URL reports whether s is valid unpadded or padded base64url.
func isBase64URL(s string) bool {
	body := strings.TrimRight(s, "=")
	pad := len(s) - len(body)
	if body == "" || pad > 2 || (pad > 0 && len(body)%4+pad != 4) {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(body)
	return err == nil
}
