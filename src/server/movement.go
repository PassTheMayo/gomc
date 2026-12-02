package server

import (
	"math"

	"main/src/attribute"
	"main/src/packet"
	"main/src/physics"
	"main/src/text"
	"main/src/world"
)

// maxCoordinate bounds accepted positions, like the vanilla world border.
const maxCoordinate = 3.0e7

var errInvalidMove = &kickError{reason: text.Translatable("multiplayer.disconnect.invalid_player_movement")}

// playerMove is an accepted movement packet's change to a player: where it
// moved from and to, the same place if the packet only turned it, and
// whether it stood on the ground before and after.
type playerMove struct {
	from, to              physics.Vec3
	wasOnGround, onGround bool
}

// registerMovement handles player movement, teleports and the movement state
// other players see, and places joining players at their position. Features
// react to movement with onMove.
func (s *Server) registerMovement() {
	r := &s.router

	r.onJoin(func(p *Player) {
		snap := p.snapshot()
		p.teleport(snap.X, snap.Y, snap.Z, snap.Yaw, snap.Pitch)
		p.Send(s.spawnPositionPacket())
	})

	on(r, func(p *Player, pk *packet.AcceptTeleportation) { p.acceptTeleport(pk.TeleportID) })

	onChecked(r, func(p *Player, pk *packet.MovePlayerPos) error {
		return s.move(p, &[3]float64{pk.X, pk.Y, pk.Z}, nil, pk.OnGround)
	})

	onChecked(r, func(p *Player, pk *packet.MovePlayerPosRot) error {
		return s.move(p, &[3]float64{pk.X, pk.Y, pk.Z}, &[2]float32{pk.Yaw, pk.Pitch}, pk.OnGround)
	})

	onChecked(r, func(p *Player, pk *packet.MovePlayerRot) error {
		return s.move(p, nil, &[2]float32{pk.Yaw, pk.Pitch}, pk.OnGround)
	})

	onChecked(r, func(p *Player, pk *packet.MovePlayerStatusOnly) error {
		return s.move(p, nil, nil, pk.OnGround)
	})

	on(r, func(p *Player, pk *packet.PlayerInput) { p.setSneaking(pk.Flags&packet.InputSneak != 0) })
	on(r, func(p *Player, pk *packet.PlayerAbilities) { p.setFlying(pk.Flags&packet.AbilityFlying != 0) })

	on(r, func(p *Player, pk *packet.PlayerCommand) {
		switch pk.Action {
		case packet.CommandStartSprinting:
			p.setSprinting(true)
		case packet.CommandStopSprinting:
			p.setSprinting(false)
		}
	})
}

// spawnPositionPacket returns the world spawn, which compasses point to.
func (s *Server) spawnPositionPacket() *packet.SetDefaultSpawnPosition {
	return &packet.SetDefaultSpawnPosition{Spawn: packet.GlobalPos{
		Dimension: s.world.Dim.Name,
		X:         int32(s.spawn.X),
		Y:         int32(s.spawn.Y),
		Z:         int32(s.spawn.Z),
	}}
}

// teleport moves the player, recentering the chunks it is sent, and ignores
// its movement until the client confirms the teleport.
func (p *Player) teleport(x, y, z float64, yaw, pitch float32) {
	p.mu.Lock()
	p.teleportID++
	id := p.teleportID
	p.awaitingTeleport = true
	p.x, p.y, p.z, p.yaw, p.pitch = x, y, z, yaw, pitch
	p.mu.Unlock()

	p.Send(&packet.PlayerPosition{TeleportID: id, X: x, Y: y, Z: z, Yaw: yaw, Pitch: pitch})
	p.chunks.moveTo(world.ChunkPosAt(x, z))
}

// move applies a movement packet and runs the features' move steps.
func (s *Server) move(p *Player, pos *[3]float64, rot *[2]float32, onGround bool) error {
	m, moved, err := p.move(pos, rot, onGround)

	if moved {
		s.router.moved(p, m)
	}

	return err
}

func (p *Player) acceptTeleport(id int32) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if id == p.teleportID {
		p.awaitingTeleport = false
	}
}

// move applies a movement packet. A nil position or rotation means it did
// not change. The client is authoritative over its own movement; the server
// only rejects values that cannot be valid. It reports what changed and
// whether the move was accepted, which it isn't while a teleport awaits
// confirmation.
func (p *Player) move(pos *[3]float64, rot *[2]float32, onGround bool) (playerMove, bool, error) {
	if pos != nil {
		for i, v := range pos {
			limit := maxCoordinate

			if i == 1 {
				limit = 2.0e7
			}

			if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > limit {
				return playerMove{}, false, errInvalidMove
			}
		}
	}

	if rot != nil && (math.IsNaN(float64(rot[0])) || math.IsInf(float64(rot[0]), 0) || math.IsNaN(float64(rot[1])) || math.IsInf(float64(rot[1]), 0)) {
		return playerMove{}, false, errInvalidMove
	}

	p.mu.Lock()

	if p.awaitingTeleport {
		p.mu.Unlock()
		return playerMove{}, false, nil
	}

	m := playerMove{from: physics.Vec3{X: p.x, Y: p.y, Z: p.z}, wasOnGround: p.onGround, onGround: onGround}
	before := world.ChunkPosAt(p.x, p.z)

	if pos != nil {
		p.x, p.y, p.z = pos[0], pos[1], pos[2]
	}

	if rot != nil {
		p.yaw, p.pitch = rot[0], max(-90, min(rot[1], 90))
	}

	p.onGround = onGround
	m.to = physics.Vec3{X: p.x, Y: p.y, Z: p.z}
	after := world.ChunkPosAt(p.x, p.z)
	p.mu.Unlock()

	if after != before {
		p.chunks.moveTo(after)
	}

	return m, true, nil
}

func (p *Player) setSneaking(v bool) {
	p.mu.Lock()
	p.sneaking = v
	p.mu.Unlock()
}

// sprintingSpeed is how much faster sprinting players move, like vanilla's
// LivingEntity.SPEED_MODIFIER_SPRINTING.
var sprintingSpeed = attribute.Modifier{ID: "minecraft:sprinting", Amount: 0.30000001192092896, Operation: attribute.AddMultipliedTotal}

// setSprinting starts or stops the player sprinting, which speeds it up.
func (p *Player) setSprinting(v bool) {
	p.mu.Lock()
	p.sprinting = v
	p.attributes.RemoveModifier(attribute.MovementSpeed, sprintingSpeed.ID)

	if v {
		p.attributes.AddModifier(attribute.MovementSpeed, sprintingSpeed)
	}

	p.mu.Unlock()
}

func (p *Player) setFlying(v bool) {
	p.mu.Lock()
	p.flying = v
	p.mu.Unlock()
}
