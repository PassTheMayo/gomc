package server

import (
	"sync"
	"sync/atomic"
	"time"

	"main/src/attribute"
	"main/src/block"
	"main/src/damage"
	"main/src/entity"
	"main/src/experience"
	"main/src/food"
	"main/src/inventory"
	"main/src/item"
	"main/src/packet"
	"main/src/physics"
	"main/src/profile"
	"main/src/storage"
	"main/src/text"
	"main/src/world"
)

// Player is a player in the world. Fields guarded by mu are written by the
// player's session goroutine and read by the tick goroutine.
type Player struct {
	session  *session
	Profile  profile.GameProfile
	EntityID int32

	// gameMode is the player's game mode and previousGameMode the one it
	// had before, or -1, which the game mode switcher offers first.
	gameMode         atomic.Int32
	previousGameMode atomic.Int32

	joined atomic.Bool
	chunks *chunkView

	// permission is the player's permission level, from command.LevelAll up.
	permission int

	// tickTimesWanted reports that the player asked to be sent the server's
	// tick times, which it gets while it is an operator.
	tickTimesWanted atomic.Bool

	// lastAction is when the player last did something, in Unix
	// milliseconds, for the idle timeout.
	lastAction atomic.Int64

	mu               sync.Mutex
	x, y, z          float64
	yaw, pitch       float32
	onGround         bool
	sneaking         bool
	sprinting        bool
	flying           bool
	skinParts        uint8
	viewDistance     int
	chatVisibility   int32
	chatIndex        int32
	latency          int32
	teleportID       int32
	awaitingTeleport bool
	keepAliveID      int64
	keepAliveSent    time.Time
	inventory        *inventory.Player
	dropThrottle     throttle
	swing            entity.Swing
	using            itemUse
	cooldowns        map[string]int64

	// editingSign is the sign whose editor the player was last shown, while
	// it may still write on it.
	editingSign *block.Pos

	// chatKey is the chat key Mojang signed for the player that its client
	// last started a chat session with, or nil.
	chatKey *chatKey

	// Experience: the player's points and levels, whether its client must
	// be told them, when it last heard the level up sound, and how many ticks
	// until it can collect the next experience orb.
	experience     experience.Data
	syncExperience bool
	levelUpTime    int64
	orbDelay       int32

	// digMu guards dig, which the player's session and the game loop both
	// change. It is taken before any other lock.
	digMu sync.Mutex
	dig   digging

	// Survival state: health and hunger with what the client was last told
	// about them, how far the player has fallen and the climbable block it
	// last fell from, its recent damage, and where it last died. The player
	// can't be hurt while its client loads the world, for loading more ticks,
	// or while it waits to respawn.
	health          entity.Health
	food            food.Data
	sentVitals      vitals
	fallDistance    float64
	lastClimbable   string
	combat          damage.CombatTracker
	deathLocation   *packet.GlobalPos
	loading         int32
	awaitingRespawn bool

	// Combat state: the player's attributes and the equipment they were last
	// brought up to date with, the ticks since it last attacked or switched
	// weapons, which charge its attacks, the velocity knockback gives it,
	// whether the client must be told that velocity, how far the client moved
	// in its last tick, and the entity ID of the player that last hurt it,
	// remembered for a while to credit its death to.
	attributes       *attribute.Map
	lastEquipment    map[item.EquipmentSlot]item.Stack
	attackStrength   int32
	lastMainHand     item.Stack
	velocity         physics.Vec3
	syncVelocity     bool
	knownMovement    physics.Vec3
	movedThisTick    bool
	lastHurtBy       int32
	lastHurtByMemory int32
}

// snapshot is a consistent copy of the state other players can observe.
// LivingFlags holds the living entity flags of the item the player uses, and
// Gone reports that the player died and its body has disappeared.
type snapshot struct {
	X, Y, Z      float64
	Yaw, Pitch   float32
	OnGround     bool
	Sneaking     bool
	Sprinting    bool
	Flying       bool
	SkinParts    uint8
	ViewDistance int
	Latency      int32
	Health       float32
	LivingFlags  int8
	Gone         bool
}

func (p *Player) snapshot() snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()

	return snapshot{
		X: p.x, Y: p.y, Z: p.z, Yaw: p.yaw, Pitch: p.pitch, OnGround: p.onGround,
		Sneaking: p.sneaking, Sprinting: p.sprinting, Flying: p.flying,
		SkinParts: p.skinParts, ViewDistance: p.viewDistance, Latency: p.latency,
		Health: p.health.Current, LivingFlags: p.using.flags(), Gone: p.health.Gone(),
	}
}

// chunkPos returns the chunk the player is in.
func (s snapshot) chunkPos() world.ChunkPos {
	return world.ChunkPosAt(s.X, s.Z)
}

// savedData returns the state persisted between sessions.
func (p *Player) savedData() storage.PlayerData {
	p.mu.Lock()
	defer p.mu.Unlock()

	data := storage.PlayerData{
		X: p.x, Y: p.y, Z: p.z, Yaw: p.yaw, Pitch: p.pitch,
		HeldSlot: p.inventory.Selected(), Inventory: p.inventory.Save(),
		Vitals:     &storage.Vitals{Health: p.health.Current, Food: p.food},
		Experience: p.experience,
		GameMode:   p.gameMode.Load(), PreviousGameMode: p.previousGameMode.Load(),
	}

	if l := p.deathLocation; l != nil {
		data.DeathLocation = &storage.Location{Dimension: l.Dimension, X: l.X, Y: l.Y, Z: l.Z}
	}

	return data
}

// GameMode returns the player's game mode.
func (p *Player) GameMode() int32 {
	return p.gameMode.Load()
}

// Send sends a packet to the player. Packets for a player that already left
// the world, as when its client went back to the configuration phase, are
// dropped.
func (p *Player) Send(pk packet.Packet) {
	if p.session.player.Load() == p {
		p.session.send(pk)
	}
}

// SendBundle implements entity.Viewer: the player's client applies the
// packets together.
func (p *Player) SendBundle(pks []packet.Packet) {
	if p.session.player.Load() == p {
		p.session.sendBundle(pks)
	}
}

// Reply implements command.Source by showing the message in chat.
func (p *Player) Reply(msg text.Component) {
	p.Send(&packet.SystemChat{Content: msg})
}

// updateClientInformation applies changed client settings.
func (p *Player) updateClientInformation(info packet.ClientInformation, serverViewDistance int) {
	radius := max(2, min(int(info.ViewDistance), serverViewDistance))

	p.mu.Lock()
	p.skinParts = info.ModelCustomisation
	p.viewDistance = radius
	p.chatVisibility = info.ChatVisibility
	p.mu.Unlock()

	p.chunks.setRadius(radius)
}

// registerClientInformation applies the settings clients send when they
// change them in play.
func (s *Server) registerClientInformation() {
	on(&s.router, func(p *Player, pk *packet.ClientInformation) {
		p.updateClientInformation(*pk, s.conf.ViewDistance)
	})
}
