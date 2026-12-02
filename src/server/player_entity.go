package server

import (
	"main/src/entity"
	"main/src/packet"
	"main/src/physics"
	"main/src/registry"
	"main/src/uuid"
	"main/src/world"
)

var playerEntityType = registry.MustGet(registry.EntityType).MustID("minecraft:player")

// ID implements entity.Entity and entity.Viewer.
func (p *Player) ID() int32 {
	return p.EntityID
}

// UUID implements entity.Entity.
func (p *Player) UUID() uuid.UUID {
	return p.Profile.ID
}

// Type implements entity.Entity.
func (p *Player) Type() int32 {
	return playerEntityType
}

// State implements entity.Entity: the player's position, rotation, sneaking
// and sprinting, the item it uses, its health, which clients show it dying
// at, skin layers, what it holds and wears, and its attributes.
func (p *Player) State() entity.State {
	snap := p.snapshot()
	crouching := snap.crouching()

	p.mu.Lock()
	equipment := p.equipment()
	attributes := attributeSnapshots(p.attributes.Modified())
	p.mu.Unlock()

	var flags int8
	pose := packet.PoseStanding

	if crouching {
		flags |= packet.FlagCrouching
		pose = packet.PoseCrouching
	}

	if snap.Sprinting {
		flags |= packet.FlagSprinting
	}

	return entity.State{
		X: snap.X, Y: snap.Y, Z: snap.Z,
		Yaw: snap.Yaw, Pitch: snap.Pitch, HeadYaw: snap.Yaw,
		OnGround: snap.OnGround,
		Metadata: []packet.EntityDataValue{
			{Index: packet.DataSharedFlags, Type: packet.DataTypeByte, Byte: flags},
			{Index: packet.DataPose, Type: packet.DataTypePose, Pose: pose},
			{Index: packet.DataLivingFlags, Type: packet.DataTypeByte, Byte: snap.LivingFlags},
			{Index: packet.DataHealth, Type: packet.DataTypeFloat, Float: snap.Health},
			{Index: packet.DataPlayerModeCustomisation, Type: packet.DataTypeByte, Byte: int8(snap.SkinParts)},
		},
		Equipment:  equipment,
		Attributes: attributes,
	}
}

// View implements entity.Viewer.
func (p *Player) View() (world.ChunkPos, int) {
	snap := p.snapshot()

	return snap.chunkPos(), snap.ViewDistance
}

// registerEntityTracking shows players and the entities features add with
// trackEntities to the players that can see them, and relays their movement
// every tick. Dead players keep seeing the world, but others stop seeing them
// once their death animation ends.
func (s *Server) registerEntityTracking() {
	s.ticks.every(1, func(t *tick) {
		entities := make([]entity.Entity, 0, len(t.players))
		viewers := make([]entity.Viewer, len(t.players))

		for i, p := range t.players {
			viewers[i] = p

			if !p.snapshot().Gone {
				entities = append(entities, p)
			}
		}

		for _, source := range s.entitySources {
			entities = append(entities, source()...)
		}

		s.entities.Update(entities, viewers)
	})
}

// trackEntities adds a source of entities to show players. It is called on
// the game loop, after the tasks of features registered before entity
// tracking.
func (s *Server) trackEntities(source func() []entity.Entity) {
	s.entitySources = append(s.entitySources, source)
}

// crouching reports whether the player crouches, which it doesn't while
// flying.
func (s snapshot) crouching() bool {
	return s.Sneaking && !s.Flying
}

// eyeHeight returns how far above its feet the player's eyes are, which is
// lower while crouching.
func (s snapshot) eyeHeight() float64 {
	if s.crouching() {
		return crouchingEyeHeight
	}

	return eyeHeight
}

// box returns the player's bounding box, which is shorter while crouching.
func (s snapshot) box() physics.AABB {
	height := playerHeight

	if s.crouching() {
		height = crouchingHeight
	}

	return physics.Box(physics.Vec3{X: s.X, Y: s.Y, Z: s.Z}, playerWidth, height)
}
