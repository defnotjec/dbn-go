// Copyright (c) 2024 Neomantra Corp

package dbn_live

import (
	"bytes"
	"fmt"
	"time"

	"github.com/NimbleMarkets/dbn-go"
	"github.com/NimbleMarkets/dbn-go/internal/version"
)

// Returns a string key/value map from a Databento control message
// The format is: "k1=v1|k2=v2|k3=v3\n"
func parseControlMessage(b []byte) map[string]string {
	m := make(map[string]string)
	if len(b) == 0 {
		return m
	}
	if b[len(b)-1] == '\n' {
		b = b[:len(b)-1]
	}
	if len(b) == 0 {
		return m
	}
	kvs := bytes.Split(b, []byte{'|'})
	for _, kv := range kvs {
		equals := bytes.IndexByte(kv, '=')
		if equals == -1 {
			continue
		}
		k := string(kv[:equals])
		v := string(kv[equals+1:])
		m[k] = v
	}
	return m
}

// GreetingMsg is a greeting message sent by the gateway upon connection.
type GreetingMsg struct {
	LsgVersion string // key: lsg_version
}

// NewGreetingMsgFromBytes parses a control message and returns a GreetingMsg
// Returns nil if required fields are missing.
func NewGreetingMsgFromBytes(b []byte) *GreetingMsg {
	m := parseControlMessage(b)
	version, ok := m["lsg_version"]
	if !ok {
		return nil // required
	}
	return &GreetingMsg{LsgVersion: version}
}

// ChallengeRequestMsg is sent by the gateway upon connection.
type ChallengeRequestMsg struct {
	Cram string // key: cram
}

// NewChallengeRequestMsgFromBytes parses a control message and returns a ChallengeRequestMsg
// Returns nil if required fields are missing.
func NewChallengeRequestMsgFromBytes(b []byte) *ChallengeRequestMsg {
	m := parseControlMessage(b)
	cram, ok := m["cram"]
	if !ok {
		return nil // required
	}
	return &ChallengeRequestMsg{Cram: cram}
}

// AuthenticationResponseMsg is an authentication response is sent by the gateway after a valid
// authentication request is sent to the gateway.
// https://databento.com/docs/api-reference-live/gateway-control-messages/authentication-response
type AuthenticationResponseMsg struct {
	Success   string // key: success
	Error     string // key: error
	SessionID string // key: session_id
}

// NewAuthenticationResponseMsgFromBytes parses a control message and returns a AuthenticationResponseMsg
// Returns nil if required fields are missing.
func NewAuthenticationResponseMsgFromBytes(b []byte) *AuthenticationResponseMsg {
	m := parseControlMessage(b)
	success, ok := m["success"]
	if !ok {
		return nil // required
	}
	return &AuthenticationResponseMsg{
		Success:   success,
		Error:     m["error"],
		SessionID: m["session_id"],
	}
}

// AuthenticationRequestMsg is an authentication request is sent to the gateway after a challenge response is received.
// This is required to authenticate a user.
// https://databento.com/docs/api-reference-live/client-control-messages/authentication-request
type AuthenticationRequestMsg struct {
	Auth               string                 // key: auth, required
	Dataset            string                 // key: dataset, required
	Client             string                 // key: client
	Encoding           dbn.Encoding           // key: encoding
	Compression        dbn.Compression        // key: compression
	TsOut              bool                   // key: ts_out
	PrettyPx           bool                   // key: pretty_px
	PrettyTs           bool                   // key: pretty_ts
	HeartbeatIntervalS uint32                 // key: heartbeat_interval_s (in seconds); 0 means use server default
	SlowReaderBehavior dbn.SlowReaderBehavior // key: slow_reader_behavior, default "warn"
}

// NewAuthenticationRequestMsg parses a control message and returns a AuthenticationRequestMsg
// Returns nil if required fields are missing.
func NewAuthenticationRequestMsg() AuthenticationRequestMsg {
	return AuthenticationRequestMsg{
		Encoding: dbn.Encoding_Dbn,
		Client:   "dbn-go_" + version.Get(),
	}
}

const defaultGatewayEncoding = dbn.Encoding_Dbn
const defaultGatewayCompression = dbn.Compress_None
const defaultGatewaySlowReaderBehavior = dbn.SlowReaderBehavior_Warn

// Encode converts AuthenticationRequestMsg to its line protocol representation.
//
// Field-order + always-emit choices below mirror databento-python's
// AuthenticationRequest serialization (databento/live/gateway.py:65-72
// __str__ with field order auth, dataset, encoding, details, ts_out,
// heartbeat_interval_s, client; ALL non-None fields emit). Upstream
// dbn-go omitted encoding/ts_out when they matched its struct's Go
// zero-value defaults, producing different wire bytes than Python for
// otherwise-identical configs. The Databento Live gateway has been
// observed to behave differently against the two wire forms on the
// Railway egress path (4-corner matrix testing 2026-05-27 — see
// the fork's parent issue at bkochuba/sg-tas#95). This Encode always
// emits encoding and ts_out so the wire matches Python byte-for-byte.
func (m *AuthenticationRequestMsg) Encode() []byte {
	// Field order matches databento-python's dataclass declaration order:
	// auth, dataset, encoding, ts_out, client (heartbeat_interval_s
	// inserted in its dataclass position; client last).
	b := fmt.Appendf(nil, "auth=%s|dataset=%s", m.Auth, m.Dataset)
	// Always emit encoding (Python sends `encoding=dbn` even at default).
	encStr := m.Encoding.String()
	if encStr == "" {
		encStr = defaultGatewayEncoding.String()
	}
	b = fmt.Appendf(b, "|encoding=%s", encStr)
	// Compression remains opt-in (Python's dataclass has no compression
	// field). Only emit if non-default.
	if m.Compression != defaultGatewayCompression {
		if str := m.Compression.String(); str != "" {
			b = fmt.Appendf(b, "|compression=%s", str)
		}
	}
	// Always emit ts_out (Python sends `ts_out=0` even at default).
	if m.TsOut {
		b = fmt.Appendf(b, "|ts_out=1")
	} else {
		b = fmt.Appendf(b, "|ts_out=0")
	}
	if m.PrettyPx {
		b = fmt.Appendf(b, "|pretty_px=1")
	}
	if m.PrettyTs {
		b = fmt.Appendf(b, "|pretty_ts=1")
	}
	if m.HeartbeatIntervalS != 0 {
		b = fmt.Appendf(b, "|heartbeat_interval_s=%d", m.HeartbeatIntervalS)
	}
	b = fmt.Appendf(b, "|client=%s", m.Client)
	if m.SlowReaderBehavior != defaultGatewaySlowReaderBehavior {
		if str := m.SlowReaderBehavior.String(); str != "" {
			b = fmt.Appendf(b, "|slow_reader_behavior=%s", str)
		}
	}
	b = append(b, '\n')
	return b
}

// A subscription request is sent to the gateway upon request from the client.
type SubscriptionRequestMsg struct {
	Schema   string    // key: schema
	StypeIn  dbn.SType // key: stype_in
	Symbols  []string  // key: symbols (comma separated)
	Start    time.Time // key: time (nanoseconds since epoch)
	Snapshot bool      // key: snapshot (int)
	// IsLast signals to the gateway that no further subscribe requests
	// will follow this one — i.e., the subscription set is complete and
	// streaming can commit. Mirrors the `is_last` field that
	// databento-python's `SubscriptionRequest` always emits (see
	// databento/live/gateway.py:136 `is_last: int = 1`). When false,
	// is_last is omitted from the wire (gateway treats subscribe as
	// part of an ongoing batch).
	IsLast bool
}

// Encode converts SubscriptionRequestMsg to its line protocol representation.
//
// Always emits snapshot (0 or 1) and is_last (0 or 1) so the wire
// matches databento-python's SubscriptionRequest serialization
// (databento/live/gateway.py:130-136 — `snapshot: int = 0`,
// `is_last: int = 1`; both emit as int defaults via __str__).
// Upstream dbn-go omitted snapshot when false; this caused a wire
// divergence from Python that may matter to the gateway.
func (m *SubscriptionRequestMsg) Encode() []byte {
	b := fmt.Appendf(nil, "schema=%s|stype_in=%s", m.Schema, m.StypeIn.String())

	if !m.Start.IsZero() {
		b = fmt.Appendf(b, "|start=%d", m.Start.UnixNano())
	}

	b = append(b, "|symbols="...)
	isFirst := true
	for _, symbol := range m.Symbols {
		if !isFirst {
			b = append(b, ',')
		}
		b = append(b, symbol...)
		isFirst = false
	}
	// Always emit snapshot (Python sends snapshot=0 even at default).
	if m.Snapshot {
		b = append(b, "|snapshot=1"...)
	} else {
		b = append(b, "|snapshot=0"...)
	}
	// Always emit is_last (Python's int default is 1, always serialized).
	if m.IsLast {
		b = append(b, "|is_last=1"...)
	} else {
		b = append(b, "|is_last=0"...)
	}
	b = append(b, '\n')
	return b
}

// A session start message is sent to the gateway upon request from the client.
type SessionStartMsg struct {
	StartSession string // key: start_session
}

// Encode converts SessionStartMsg to its line protocol representation.
func (m *SessionStartMsg) Encode() []byte {
	return fmt.Appendf(nil, "start_session=%s\n", m.StartSession)
}
