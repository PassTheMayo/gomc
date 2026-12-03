package command

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"main/src/packet"
	"main/src/text"
	"main/src/uuid"
)

// Argument parses one argument of a command and describes it to the client.
// New argument types implement it without changes to the dispatcher.
type Argument interface {
	// Parse reads the argument's value from r. On failure it returns the
	// message shown to whoever ran the command.
	Parse(r *Reader) (any, *text.Component)

	// Parser returns the brigadier parser ID and its encoded properties for
	// the command tree sent to clients.
	Parser() (id int32, properties []byte)
}

// integerArgument is a whole number in [min, max].
type integerArgument struct {
	min, max int32
}

// Integer returns an argument node accepting whole numbers in [min, max],
// readable from the context with Context.Int.
func Integer(name string, min, max int32, children ...*Node) *Node {
	return Arg(name, integerArgument{min: min, max: max}, children...)
}

func (a integerArgument) Parse(r *Reader) (any, *text.Component) {
	word := r.ReadWord()
	v, err := strconv.ParseInt(word, 10, 32)

	var msg text.Component

	switch {
	case err != nil:
		msg = text.Translatable("parsing.int.invalid", text.Text(word))
	case v < int64(a.min):
		msg = text.Translatable("argument.integer.low", text.Text(fmt.Sprint(a.min)), text.Text(word))
	case v > int64(a.max):
		msg = text.Translatable("argument.integer.big", text.Text(fmt.Sprint(a.max)), text.Text(word))
	default:
		return int32(v), nil
	}

	return nil, &msg
}

func (a integerArgument) Parser() (int32, []byte) {
	return packet.ParserInteger, packet.IntegerProperties(a.min, a.max)
}

// gameModeArgument is the name of a game mode.
type gameModeArgument struct{}

// GameMode returns an argument node accepting a game mode name, readable from
// the context with Context.GameMode.
func GameMode(name string, children ...*Node) *Node {
	return Arg(name, gameModeArgument{}, children...)
}

func (gameModeArgument) Parse(r *Reader) (any, *text.Component) {
	word := r.ReadWord()

	if mode, ok := packet.ParseGameMode(word); ok {
		return mode, nil
	}

	msg := text.Translatable("argument.gamemode.invalid", text.Text(word))

	return nil, &msg
}

func (gameModeArgument) Parser() (int32, []byte) {
	return packet.ParserGameMode, nil
}

// playersArgument is the name of an online player. Target selectors are not
// supported yet. With single, it stands for one player, otherwise for any
// number.
type playersArgument struct {
	single bool
}

// Players returns an argument node accepting a player's name, readable from the
// context with Context.String. Clients complete it like vanilla's player
// targets.
func Players(name string, children ...*Node) *Node {
	return Arg(name, playersArgument{}, children...)
}

// Player returns an argument node like Players for commands that act on a
// single player.
func Player(name string, children ...*Node) *Node {
	return Arg(name, playersArgument{single: true}, children...)
}

func (playersArgument) Parse(r *Reader) (any, *text.Component) {
	return parsePlayerName(r)
}

func (a playersArgument) Parser() (int32, []byte) {
	flags := packet.EntityPlayersOnly

	if a.single {
		flags |= packet.EntitySingle
	}

	return packet.ParserEntity, []byte{flags}
}

// parsePlayerName reads a player's name for an argument that will accept
// target selectors once they exist.
func parsePlayerName(r *Reader) (any, *text.Component) {
	word := r.ReadWord()

	if strings.HasPrefix(word, "@") {
		msg := text.Translatable("argument.entity.selector.not_allowed")

		return nil, &msg
	}

	return word, nil
}

// boolArgument is true or false.
type boolArgument struct{}

// Bool returns an argument node accepting true or false, readable from the
// context with Context.Bool.
func Bool(name string, children ...*Node) *Node {
	return Arg(name, boolArgument{}, children...)
}

func (boolArgument) Parse(r *Reader) (any, *text.Component) {
	var msg text.Component

	switch word := r.ReadWord(); word {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "":
		msg = text.Translatable("parsing.bool.expected")
	default:
		msg = text.Translatable("parsing.bool.invalid", text.Text(word))
	}

	return nil, &msg
}

func (boolArgument) Parser() (int32, []byte) {
	return packet.ParserBool, nil
}

// floatArgument is a number in [min, max].
type floatArgument struct {
	min, max float32
}

// Float returns an argument node accepting numbers in [min, max], readable
// from the context with Context.Float.
func Float(name string, min, max float32, children ...*Node) *Node {
	return Arg(name, floatArgument{min: min, max: max}, children...)
}

func (a floatArgument) Parse(r *Reader) (any, *text.Component) {
	v, msg := parseFloat(r.ReadWord())

	switch {
	case msg != nil:
		return nil, msg
	case v < a.min:
		m := text.Translatable("argument.float.low", text.Text(javaFloat(a.min)), text.Text(javaFloat(v)))
		return nil, &m
	case v > a.max:
		m := text.Translatable("argument.float.big", text.Text(javaFloat(a.max)), text.Text(javaFloat(v)))
		return nil, &m
	}

	return v, nil
}

func (a floatArgument) Parser() (int32, []byte) {
	return packet.ParserFloat, packet.FloatProperties(a.min, a.max)
}

// timeUnits holds the ticks in each unit a time argument may be written in.
var timeUnits = map[string]float32{"d": 24000, "s": 20, "t": 1, "": 1}

// timeArgument is a number of ticks, written as a number with an optional
// unit, of at least min.
type timeArgument struct {
	min int32
}

// Time returns an argument node accepting a duration like 20, 5s or 1d, of
// at least min ticks, readable from the context in ticks with Context.Int.
func Time(name string, min int32, children ...*Node) *Node {
	return Arg(name, timeArgument{min: min}, children...)
}

func (a timeArgument) Parse(r *Reader) (any, *text.Component) {
	word := r.ReadWord()
	unitStart := strings.IndexFunc(word, notNumberChar)

	if unitStart < 0 {
		unitStart = len(word)
	}

	v, msg := parseFloat(word[:unitStart])

	if msg != nil {
		return nil, msg
	}

	factor, ok := timeUnits[word[unitStart:]]

	if !ok {
		m := text.Translatable("argument.time.invalid_unit")
		return nil, &m
	}

	// Like vanilla, the message lists the ticks before the minimum.
	ticks := int32(math.Floor(float64(v*factor) + 0.5))

	if ticks < a.min {
		m := text.Translatable("argument.time.tick_count_too_low", text.Text(fmt.Sprint(ticks)), text.Text(fmt.Sprint(a.min)))
		return nil, &m
	}

	return ticks, nil
}

func (a timeArgument) Parser() (int32, []byte) {
	return packet.ParserTime, packet.TimeProperties(a.min)
}

// parseFloat reads a number like brigadier's readFloat.
func parseFloat(s string) (float32, *text.Component) {
	if s == "" {
		msg := text.Translatable("parsing.float.expected")
		return 0, &msg
	}

	v, err := strconv.ParseFloat(s, 32)

	if err != nil || strings.IndexFunc(s, notNumberChar) >= 0 {
		msg := text.Translatable("parsing.float.invalid", text.Text(s))
		return 0, &msg
	}

	return float32(v), nil
}

// notNumberChar reports whether c can't be part of a number brigadier reads.
func notNumberChar(c rune) bool {
	return (c < '0' || c > '9') && c != '.' && c != '-'
}

// javaFloat formats a number the way Java's Float.toString does for the
// values commands show, with at least one decimal.
func javaFloat(v float32) string {
	s := strconv.FormatFloat(float64(v), 'f', -1, 32)

	if !strings.Contains(s, ".") {
		s += ".0"
	}

	return s
}

// wordArgument is a single word, like an address.
type wordArgument struct{}

// Word returns an argument node accepting a single word, readable from the
// context with Context.String.
func Word(name string, children ...*Node) *Node {
	return Arg(name, wordArgument{}, children...)
}

func (wordArgument) Parse(r *Reader) (any, *text.Component) {
	return r.ReadWord(), nil
}

func (wordArgument) Parser() (int32, []byte) {
	return packet.ParserString, packet.StringProperties(packet.StringWord)
}

// stringArgument is a word or a quoted phrase.
type stringArgument struct{}

// String returns an argument node accepting a word or a phrase in quotes,
// like a host name, readable from the context with Context.String.
func String(name string, children ...*Node) *Node {
	return Arg(name, stringArgument{}, children...)
}

func (stringArgument) Parse(r *Reader) (any, *text.Component) {
	s, msg := r.ReadQuotable()

	if msg != nil {
		return nil, msg
	}

	return s, nil
}

func (stringArgument) Parser() (int32, []byte) {
	return packet.ParserString, packet.StringProperties(packet.StringQuotable)
}

// messageArgument is the rest of the command, like the reason for a ban.
// Target selectors in it are not supported yet.
type messageArgument struct{}

// Message returns an argument node accepting the rest of the command,
// readable from the context with Context.String. Clients send commands with
// message arguments as signed commands.
func Message(name string) *Node {
	return Arg(name, messageArgument{})
}

func (messageArgument) Parse(r *Reader) (any, *text.Component) {
	return r.ReadRest(), nil
}

func (messageArgument) Parser() (int32, []byte) {
	return packet.ParserMessage, nil
}

// gameProfileArgument is the name of a player, online or not. Target
// selectors are not supported yet.
type gameProfileArgument struct{}

// GameProfile returns an argument node accepting a player's name, whether
// or not the player is online, readable from the context with
// Context.String.
func GameProfile(name string, children ...*Node) *Node {
	return Arg(name, gameProfileArgument{}, children...)
}

func (gameProfileArgument) Parse(r *Reader) (any, *text.Component) {
	return parsePlayerName(r)
}

func (gameProfileArgument) Parser() (int32, []byte) {
	return packet.ParserGameProfile, nil
}

// uuidArgument is a UUID.
type uuidArgument struct{}

// UUID returns an argument node accepting a UUID, readable from the context
// with Context.UUID.
func UUID(name string, children ...*Node) *Node {
	return Arg(name, uuidArgument{}, children...)
}

func (uuidArgument) Parse(r *Reader) (any, *text.Component) {
	id, err := uuid.Parse(r.ReadWord())

	if err != nil {
		msg := text.Translatable("argument.uuid.invalid")
		return nil, &msg
	}

	return id, nil
}

func (uuidArgument) Parser() (int32, []byte) {
	return packet.ParserUUID, nil
}
