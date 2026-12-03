package server

import (
	"main/src/attribute"
	"main/src/damage"
	"main/src/entity"
	"main/src/experience"
	"main/src/food"
	"main/src/gamerule"
	"main/src/item"
	"main/src/packet"
	"main/src/physics"
)

// registerRespawn brings dead players back when they click Respawn.
func (s *Server) registerRespawn() {
	on(&s.router, func(p *Player, pk *packet.ClientCommand) {
		if pk.Action == packet.ClientCommandRespawn {
			s.respawn(p)
		}
	})
}

// respawn brings a dead player back to life near the world spawn, healthy
// and fed, like vanilla's PlayerList.respawn. It keeps its game mode, and
// others see it reappear there. Its attributes start over, and the client
// keeps none of their modifiers, so what it wears and holds applies anew.
// Its experience is gone, unless keep_inventory is on or it is a spectator.
// In hardcore worlds, it comes back as a spectator.
func (s *Server) respawn(p *Player) {
	mode := p.GameMode()
	keepExperience := s.rules.Bool(gamerule.KeepInventory) || mode == packet.GameModeSpectator

	p.mu.Lock()

	if !p.health.Dead() {
		p.mu.Unlock()
		return
	}

	p.health = entity.NewHealth(maxHealth)
	p.food = food.New()
	p.fallDistance, p.lastClimbable = 0, ""
	p.combat = damage.CombatTracker{}
	p.cooldowns = nil
	p.attributes = attribute.NewMap(attribute.PlayerAttributes)
	p.lastEquipment = make(map[item.EquipmentSlot]item.Stack)
	p.attackStrength, p.lastMainHand = 0, item.Stack{}
	p.velocity, p.syncVelocity, p.knownMovement = physics.Vec3{}, false, physics.Vec3{}
	p.lastHurtBy, p.lastHurtByMemory = 0, 0
	p.loading, p.awaitingRespawn = clientLoadTicks, false
	p.sneaking, p.sprinting, p.flying = false, false, mode == packet.GameModeSpectator
	p.syncExperience, p.levelUpTime, p.orbDelay = true, s.tickCount.Load(), 0

	if !keepExperience {
		p.experience = experience.Data{}
	}

	held := p.inventory.Selected()
	p.mu.Unlock()

	at := s.spawnPoint()

	p.Send(&packet.Respawn{Spawn: s.spawnInfo(p)})
	p.teleport(at.X, at.Y, at.Z, s.spawn.Yaw, s.spawn.Pitch)
	p.Send(s.spawnPositionPacket())
	p.Send(s.timePacket())
	p.Send(&packet.GameEvent{Event: packet.GameEventLevelChunksLoadStart})
	p.Send(&packet.PlayerAbilitiesUpdate{
		Flags:        abilityFlags(mode, mode == packet.GameModeSpectator),
		FlyingSpeed:  packet.DefaultFlyingSpeed,
		WalkingSpeed: packet.DefaultWalkingSpeed,
	})
	p.Send(&packet.SetHeldSlot{Slot: int32(held)})
	p.sendInventory()

	s.entities.Forget(p.EntityID)
	p.session.log.Info("Player respawned")

	if s.level.Hardcore {
		s.setGameMode(p, packet.GameModeSpectator)
	}
}
