package server

import (
	"main/src/damage"
	"main/src/entity"
	"main/src/food"
	"main/src/packet"
)

// registerRespawn brings dead players back when they click Respawn.
func (s *Server) registerRespawn() {
	on(&s.router, func(p *Player, pk *packet.ClientCommand) {
		if pk.Action == packet.ClientCommandRespawn {
			s.respawn(p)
		}
	})
}

// respawn brings a dead player back to life at the world spawn, healthy and
// fed, like vanilla's PlayerList.respawn. It keeps its game mode, and others
// see it reappear there.
func (s *Server) respawn(p *Player) {
	mode := p.GameMode()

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
	p.loading, p.awaitingRespawn = clientLoadTicks, false
	p.sneaking, p.sprinting, p.flying = false, false, mode == packet.GameModeSpectator
	held := p.inventory.Selected()
	p.mu.Unlock()

	p.Send(&packet.Respawn{Spawn: s.spawnInfo(p)})
	p.teleport(s.spawn.X, s.spawn.Y, s.spawn.Z, s.spawn.Yaw, s.spawn.Pitch)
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
}
