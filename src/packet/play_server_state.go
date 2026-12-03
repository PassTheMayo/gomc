package packet

import "main/src/protocol"

// ChangeDifficulty asks to change the world's difficulty, which operators
// may do from their options screen. Like vanilla, difficulties past the last
// wrap around.
type ChangeDifficulty struct {
	Difficulty int32
}

func (p *ChangeDifficulty) Encode(w *protocol.Writer) { w.VarInt(p.Difficulty) }
func (p *ChangeDifficulty) Decode(r *protocol.Reader) { p.Difficulty = (r.VarInt()%4 + 4) % 4 }

// ChangeDifficultyUpdate tells the client the world's difficulty and whether
// it is locked.
type ChangeDifficultyUpdate struct {
	Difficulty int32
	Locked     bool
}

func (p *ChangeDifficultyUpdate) Encode(w *protocol.Writer) {
	w.VarInt(p.Difficulty)
	w.Bool(p.Locked)
}

func (p *ChangeDifficultyUpdate) Decode(r *protocol.Reader) {
	p.Difficulty = r.VarInt()
	p.Locked = r.Bool()
}

// LockDifficulty asks to lock or unlock the world's difficulty.
type LockDifficulty struct {
	Locked bool
}

func (p *LockDifficulty) Encode(w *protocol.Writer) { w.Bool(p.Locked) }
func (p *LockDifficulty) Decode(r *protocol.Reader) { p.Locked = r.Bool() }

// ChangeGameMode asks to switch the player's game mode, which operators do
// with the game mode switcher. Like vanilla, unknown game modes read as
// survival.
type ChangeGameMode struct {
	GameMode int32
}

func (p *ChangeGameMode) Encode(w *protocol.Writer) { w.VarInt(p.GameMode) }

func (p *ChangeGameMode) Decode(r *protocol.Reader) {
	if p.GameMode = r.VarInt(); p.GameMode < GameModeSurvival || p.GameMode > GameModeSpectator {
		p.GameMode = GameModeSurvival
	}
}

// TickingState tells the client the game's tick rate and whether the game
// is frozen, which it runs its own simulation at.
type TickingState struct {
	TickRate float32
	Frozen   bool
}

func (p *TickingState) Encode(w *protocol.Writer) {
	w.Float(p.TickRate)
	w.Bool(p.Frozen)
}

func (p *TickingState) Decode(r *protocol.Reader) {
	p.TickRate = r.Float()
	p.Frozen = r.Bool()
}

// TickingStep tells the client how many ticks a frozen game steps forward.
type TickingStep struct {
	Steps int32
}

func (p *TickingStep) Encode(w *protocol.Writer) { w.VarInt(p.Steps) }
func (p *TickingStep) Decode(r *protocol.Reader) { p.Steps = r.VarInt() }

// GameRuleValue is a game rule and its value, as the game rule screen
// shows and sets them.
type GameRuleValue struct {
	Rule  string
	Value string
}

// GameRuleValues sends an operator the values of every game rule for its
// game rule screen.
type GameRuleValues struct {
	Values []GameRuleValue
}

func (p *GameRuleValues) Encode(w *protocol.Writer) {
	protocol.WriteList(w, p.Values, func(v GameRuleValue) {
		w.String(v.Rule)
		w.String(v.Value)
	})
}

func (p *GameRuleValues) Decode(r *protocol.Reader) {
	p.Values = readGameRuleValues(r)
}

// SetGameRule asks to change game rules from the game rule screen.
type SetGameRule struct {
	Entries []GameRuleValue
}

func (p *SetGameRule) Encode(w *protocol.Writer) {
	protocol.WriteList(w, p.Entries, func(v GameRuleValue) {
		w.String(v.Rule)
		w.String(v.Value)
	})
}

func (p *SetGameRule) Decode(r *protocol.Reader) {
	p.Entries = readGameRuleValues(r)
}

func readGameRuleValues(r *protocol.Reader) []GameRuleValue {
	return protocol.ReadList(r, r.Remaining(), func() GameRuleValue {
		return GameRuleValue{Rule: r.String(32767), Value: r.String(32767)}
	})
}

// Debug samples the server sends, by DebugSample.Type.
const DebugSampleTickTime int32 = 0

// DebugSample sends an operator watching the server's tick times the time
// the last tick took, in nanoseconds, split into the parts its debug chart
// shows.
type DebugSample struct {
	Sample []int64
	Type   int32
}

func (p *DebugSample) Encode(w *protocol.Writer) {
	protocol.WriteList(w, p.Sample, w.Long)
	w.VarInt(p.Type)
}

func (p *DebugSample) Decode(r *protocol.Reader) {
	p.Sample = protocol.ReadList(r, r.Remaining()/8, r.Long)
	p.Type = r.VarInt()
}

// Debug subscriptions from the minecraft:debug_subscription registry.
const DebugSubscriptionTickTime int32 = 0

// DebugSubscriptionRequest names the debug information the client wants,
// replacing what it asked for before.
type DebugSubscriptionRequest struct {
	Subscriptions []int32
}

func (p *DebugSubscriptionRequest) Encode(w *protocol.Writer) {
	protocol.WriteList(w, p.Subscriptions, w.VarInt)
}

func (p *DebugSubscriptionRequest) Decode(r *protocol.Reader) {
	p.Subscriptions = protocol.ReadList(r, 32, r.VarInt)
}
