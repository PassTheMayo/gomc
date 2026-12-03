package packet

import (
	"errors"

	"main/src/protocol"
	"main/src/text"
	"main/src/uuid"
)

const (
	// maxChatLength is the longest chat message clients may send.
	maxChatLength = 256

	// signatureLength is the size of a chat message signature.
	signatureLength = 256

	// filterPassThrough marks a message shown without filtering.
	filterPassThrough int32 = 0
)

var (
	errSignedChat     = errors.New("packet: signed and filtered chat messages are not supported")
	errInlineChatType = errors.New("packet: inline chat types are not supported")
)

// LastSeenUpdate acknowledges the signed chat messages a client has seen:
// Acknowledged is a 20-bit set of the last messages, from Offset on.
type LastSeenUpdate struct {
	Offset       int32
	Acknowledged [3]byte
	Checksum     byte
}

// Chat is a chat message a player sends. Timestamp is in Unix milliseconds.
// Signature, nil for an unsigned message, and LastSeen take part in secure
// chat, which the server doesn't verify.
type Chat struct {
	Message   string
	Timestamp int64
	Salt      int64
	Signature []byte
	LastSeen  LastSeenUpdate
}

func (p *Chat) Encode(w *protocol.Writer) {
	w.String(p.Message)
	w.Long(p.Timestamp)
	w.Long(p.Salt)
	writeSignature(w, p.Signature)
	w.VarInt(p.LastSeen.Offset)
	w.Raw(p.LastSeen.Acknowledged[:])
	w.UByte(p.LastSeen.Checksum)
}

func (p *Chat) Decode(r *protocol.Reader) {
	p.Message = r.String(maxChatLength)
	p.Timestamp = r.Long()
	p.Salt = r.Long()
	p.Signature = readSignature(r)
	p.LastSeen.Offset = r.VarInt()
	copy(p.LastSeen.Acknowledged[:], r.Raw(len(p.LastSeen.Acknowledged)))
	p.LastSeen.Checksum = r.UByte()
}

func writeSignature(w *protocol.Writer, signature []byte) {
	w.Bool(signature != nil)

	if signature != nil {
		w.Raw(signature)
	}
}

func readSignature(r *protocol.Reader) []byte {
	if !r.Bool() {
		return nil
	}

	return append([]byte(nil), r.Raw(signatureLength)...)
}

// PlayerChat shows a player's chat message. The server relays messages
// unsigned, so they carry no signature, previous messages or filtering.
// GlobalIndex numbers every chat message sent to a client, which checks that
// none is missing. The message is decorated by the chat_type registry entry
// ChatType with the sender's Name and, for whispers, a TargetName.
type PlayerChat struct {
	GlobalIndex int32
	Sender      uuid.UUID
	Index       int32
	Message     string
	Timestamp   int64
	Salt        int64
	ChatType    int32
	Name        text.Component
	TargetName  *text.Component
}

func (p *PlayerChat) Encode(w *protocol.Writer) {
	w.VarInt(p.GlobalIndex)
	w.UUID(p.Sender)
	w.VarInt(p.Index)
	writeSignature(w, nil)
	w.String(p.Message)
	w.Long(p.Timestamp)
	w.Long(p.Salt)
	w.VarInt(0)
	w.Bool(false)
	w.VarInt(filterPassThrough)
	w.VarInt(p.ChatType + 1)
	writeComponent(w, p.Name)
	writeOptionalComponent(w, p.TargetName)
}

func (p *PlayerChat) Decode(r *protocol.Reader) {
	p.GlobalIndex = r.VarInt()
	p.Sender = r.UUID()
	p.Index = r.VarInt()

	signed := readSignature(r) != nil
	p.Message = r.String(maxChatLength)
	p.Timestamp = r.Long()
	p.Salt = r.Long()

	if signed || r.VarInt() != 0 || r.Bool() || r.VarInt() != filterPassThrough {
		r.Fail(errSignedChat)
		return
	}

	// Chat types are sent as registry IDs plus one; zero would be an inline
	// chat type, which the server never sends.
	if p.ChatType = r.VarInt() - 1; p.ChatType < 0 {
		r.Fail(errInlineChatType)
		return
	}

	p.Name = readComponent(r)
	p.TargetName = readOptionalComponent(r)
}

func writeOptionalComponent(w *protocol.Writer, c *text.Component) {
	w.Bool(c != nil)

	if c != nil {
		writeComponent(w, *c)
	}
}

func readOptionalComponent(r *protocol.Reader) *text.Component {
	if !r.Bool() {
		return nil
	}

	c := readComponent(r)

	return &c
}

// Size limits of a chat session's profile key.
const (
	maxPublicKeySize    = 512
	maxKeySignatureSize = 4096
)

// ChatSessionUpdate starts a player's chat session: the key its client signs
// chat with, which Mojang signed for the player's profile, and when the key
// expires, in Unix milliseconds.
type ChatSessionUpdate struct {
	SessionID    uuid.UUID
	ExpiresAt    int64
	PublicKey    []byte
	KeySignature []byte
}

func (p *ChatSessionUpdate) Encode(w *protocol.Writer) {
	w.UUID(p.SessionID)
	w.Long(p.ExpiresAt)
	w.ByteArray(p.PublicKey)
	w.ByteArray(p.KeySignature)
}

func (p *ChatSessionUpdate) Decode(r *protocol.Reader) {
	p.SessionID = r.UUID()
	p.ExpiresAt = r.Long()
	p.PublicKey = r.ByteArray(maxPublicKeySize)
	p.KeySignature = r.ByteArray(maxKeySignatureSize)
}
