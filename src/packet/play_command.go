package packet

import (
	"errors"
	"math"

	"main/src/protocol"
)

// ChatCommand is a command typed by the player, without the leading slash.
type ChatCommand struct {
	Command string
}

func (p *ChatCommand) Encode(w *protocol.Writer) { w.String(p.Command) }
func (p *ChatCommand) Decode(r *protocol.Reader) { p.Command = r.String(32767) }

// maxArgumentSignatures is how many signed arguments a command may carry.
const maxArgumentSignatures = 8

// ArgumentSignature is the signature of a command's message argument.
type ArgumentSignature struct {
	Name      string
	Signature []byte
}

// ChatCommandSigned is a command with message arguments, like /msg, which
// clients send this way even without a chat session to sign them with.
// Timestamp, Salt, Signatures and LastSeen take part in secure chat, which
// the server doesn't verify.
type ChatCommandSigned struct {
	Command    string
	Timestamp  int64
	Salt       int64
	Signatures []ArgumentSignature
	LastSeen   LastSeenUpdate
}

func (p *ChatCommandSigned) Encode(w *protocol.Writer) {
	w.String(p.Command)
	w.Long(p.Timestamp)
	w.Long(p.Salt)
	protocol.WriteList(w, p.Signatures, func(s ArgumentSignature) {
		w.String(s.Name)
		w.Raw(s.Signature)
	})
	w.VarInt(p.LastSeen.Offset)
	w.Raw(p.LastSeen.Acknowledged[:])
	w.UByte(p.LastSeen.Checksum)
}

func (p *ChatCommandSigned) Decode(r *protocol.Reader) {
	p.Command = r.String(32767)
	p.Timestamp = r.Long()
	p.Salt = r.Long()
	p.Signatures = protocol.ReadList(r, maxArgumentSignatures, func() ArgumentSignature {
		return ArgumentSignature{Name: r.String(16), Signature: r.Raw(signatureLength)}
	})
	p.LastSeen.Offset = r.VarInt()
	copy(p.LastSeen.Acknowledged[:], r.Raw(len(p.LastSeen.Acknowledged)))
	p.LastSeen.Checksum = r.UByte()
}

// Command node types.
const (
	NodeRoot     uint8 = 0
	NodeLiteral  uint8 = 1
	NodeArgument uint8 = 2
)

// Command node flags, combined with the node type in the first byte.
const (
	nodeTypeMask    uint8 = 0x03
	nodeExecutable  uint8 = 0x04
	nodeRedirect    uint8 = 0x08
	nodeSuggestions uint8 = 0x10
	nodeRestricted  uint8 = 0x20
)

// Argument parser IDs from the minecraft:command_argument_type registry.
const (
	ParserBool        int32 = 0
	ParserFloat       int32 = 1
	ParserInteger     int32 = 3
	ParserString      int32 = 5
	ParserEntity      int32 = 6
	ParserGameProfile int32 = 7
	ParserMessage     int32 = 20
	ParserGameMode    int32 = 42
	ParserTime        int32 = 43
	ParserUUID        int32 = 61
)

// String argument modes, a string parser's only property.
const (
	StringWord int32 = iota
	StringQuotable
	StringGreedy
)

// Number parser flags marking which bounds follow.
const (
	numberHasMin uint8 = 0x01
	numberHasMax uint8 = 0x02
)

// Entity argument flags, its only property: EntitySingle when it accepts
// one entity and EntityPlayersOnly when it only accepts players.
const (
	EntitySingle      uint8 = 0x01
	EntityPlayersOnly uint8 = 0x02
)

var errUnsupportedNode = errors.New("packet: unsupported command node")

// parserProperties reads the properties of each supported argument parser.
// Decoding needs them to find where a node ends; encoding writes the bytes
// the argument produced.
var parserProperties = map[int32]func(r *protocol.Reader){
	ParserBool: func(*protocol.Reader) {},
	ParserFloat: func(r *protocol.Reader) {
		bounds := r.UByte()

		if bounds&numberHasMin != 0 {
			r.Float()
		}

		if bounds&numberHasMax != 0 {
			r.Float()
		}
	},
	ParserInteger: func(r *protocol.Reader) {
		bounds := r.UByte()

		if bounds&numberHasMin != 0 {
			r.Int()
		}

		if bounds&numberHasMax != 0 {
			r.Int()
		}
	},
	ParserString:      func(r *protocol.Reader) { r.VarInt() },
	ParserEntity:      func(r *protocol.Reader) { r.UByte() },
	ParserGameProfile: func(*protocol.Reader) {},
	ParserMessage:     func(*protocol.Reader) {},
	ParserGameMode:    func(*protocol.Reader) {},
	ParserTime:        func(r *protocol.Reader) { r.Int() },
	ParserUUID:        func(*protocol.Reader) {},
}

// IntegerProperties encodes the bounds of an integer argument. math.MinInt32
// and math.MaxInt32 mean unbounded.
func IntegerProperties(min, max int32) []byte {
	w := protocol.NewWriter()
	var bounds uint8

	if min != math.MinInt32 {
		bounds |= numberHasMin
	}

	if max != math.MaxInt32 {
		bounds |= numberHasMax
	}

	w.UByte(bounds)

	if bounds&numberHasMin != 0 {
		w.Int(min)
	}

	if bounds&numberHasMax != 0 {
		w.Int(max)
	}

	return w.Bytes()
}

// FloatProperties encodes the bounds of a float argument. -math.MaxFloat32
// and math.MaxFloat32 mean unbounded.
func FloatProperties(min, max float32) []byte {
	w := protocol.NewWriter()
	var bounds uint8

	if min != -math.MaxFloat32 {
		bounds |= numberHasMin
	}

	if max != math.MaxFloat32 {
		bounds |= numberHasMax
	}

	w.UByte(bounds)

	if bounds&numberHasMin != 0 {
		w.Float(min)
	}

	if bounds&numberHasMax != 0 {
		w.Float(max)
	}

	return w.Bytes()
}

// StringProperties encodes the mode of a string argument.
func StringProperties(mode int32) []byte {
	w := protocol.NewWriter()
	w.VarInt(mode)

	return w.Bytes()
}

// TimeProperties encodes the fewest ticks a time argument accepts.
func TimeProperties(min int32) []byte {
	w := protocol.NewWriter()
	w.Int(min)

	return w.Bytes()
}

// CommandNode is a node of the command tree the client uses to suggest and
// validate commands. Argument nodes name their parser and carry its encoded
// properties.
type CommandNode struct {
	Type       uint8
	Executable bool
	Restricted bool
	Children   []int32
	Name       string
	Parser     int32
	Properties []byte
}

// Commands sends the commands the player may use.
type Commands struct {
	Nodes []CommandNode
	Root  int32
}

func (p *Commands) Encode(w *protocol.Writer) {
	protocol.WriteList(w, p.Nodes, func(n CommandNode) {
		flags := n.Type

		if n.Executable {
			flags |= nodeExecutable
		}

		if n.Restricted {
			flags |= nodeRestricted
		}

		w.UByte(flags)
		protocol.WriteList(w, n.Children, w.VarInt)

		if n.Type == NodeRoot {
			return
		}

		w.String(n.Name)

		if n.Type == NodeArgument {
			w.VarInt(n.Parser)
			w.Raw(n.Properties)
		}
	})
	w.VarInt(p.Root)
}

func (p *Commands) Decode(r *protocol.Reader) {
	p.Nodes = protocol.ReadList(r, r.Remaining(), func() CommandNode {
		flags := r.UByte()
		n := CommandNode{
			Type:       flags & nodeTypeMask,
			Executable: flags&nodeExecutable != 0,
			Restricted: flags&nodeRestricted != 0,
			Children:   protocol.ReadList(r, r.Remaining(), r.VarInt),
		}

		if flags&(nodeRedirect|nodeSuggestions) != 0 {
			r.Fail(errUnsupportedNode)
			return n
		}

		if n.Type == NodeRoot {
			return n
		}

		n.Name = r.String(32767)

		if n.Type == NodeArgument {
			n.Parser = r.VarInt()
			readProperties, ok := parserProperties[n.Parser]

			if !ok {
				r.Fail(errUnsupportedNode)
				return n
			}

			start := r.Unread()
			readProperties(r)

			if size := len(start) - len(r.Unread()); size > 0 {
				n.Properties = start[:size]
			}
		}

		return n
	})
	p.Root = r.VarInt()
}
