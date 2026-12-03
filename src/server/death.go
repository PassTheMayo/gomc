package server

import (
	"math"

	"main/src/gamerule"
	"main/src/packet"
	"main/src/physics"
	"main/src/text"
)

// die kills a player whose health ran out, like vanilla's ServerPlayer.die:
// the death message shows on its death screen and in everyone's chat while
// the show_death_messages game rule is on, it drops everything it carried
// and some of its experience unless it is a spectator or keep_inventory is
// on, and others see it fall over. The player stays dead until it respawns.
func (s *Server) die(p *Player, message text.Component) {
	if s.rules.Bool(gamerule.ShowDeathMessages) {
		p.Send(&packet.PlayerCombatKill{PlayerID: p.EntityID, Message: message})
		s.broadcast(&packet.SystemChat{Content: message})
	} else {
		p.Send(&packet.PlayerCombatKill{PlayerID: p.EntityID, Message: text.Text("")})
	}

	if p.GameMode() != packet.GameModeSpectator && !s.rules.Bool(gamerule.KeepInventory) {
		s.dropInventory(p)

		snap := p.snapshot()

		p.mu.Lock()
		reward := p.experience.DeathReward()
		p.mu.Unlock()

		s.awardExperience(physics.Vec3{X: snap.X, Y: snap.Y, Z: snap.Z}, reward)
	}

	death := &packet.EntityEvent{EntityID: p.EntityID, Event: packet.EntityEventDeath}
	s.entities.SendToViewers(p.EntityID, death)
	p.Send(death)

	p.mu.Lock()
	p.combat.Recheck(s.tickCount.Load(), false)
	p.deathLocation = &packet.GlobalPos{
		Dimension: s.world.Dim.Name,
		X:         int32(math.Floor(p.x)),
		Y:         int32(math.Floor(p.y)),
		Z:         int32(math.Floor(p.z)),
	}
	p.awaitingRespawn = true
	p.using = itemUse{}
	p.mu.Unlock()

	p.session.log.Info("Player died", "message", message.PlainText())
}

// dropInventory scatters everything a dead player carried around it, after
// putting its cursor and crafting grid back into its inventory.
func (s *Server) dropInventory(p *Player) {
	p.mu.Lock()
	_, overflow := p.inventory.CloseMenu()
	dropped := append(overflow, p.inventory.DropAll()...)
	p.mu.Unlock()

	p.sendInventory()

	for _, stack := range dropped {
		s.scatterFromPlayer(p, stack)
	}
}
