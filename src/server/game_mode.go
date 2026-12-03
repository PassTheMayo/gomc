package server

import "main/src/packet"

// setGameMode switches the player to mode, updates the abilities it grants
// and shows the change in everyone's tab list. It reports false and does
// nothing if the player is already in mode.
func (s *Server) setGameMode(p *Player, mode int32) bool {
	previous := p.gameMode.Swap(mode)

	if previous == mode {
		return false
	}

	p.previousGameMode.Store(previous)

	// Like vanilla, creative players keep flying and spectators always fly.
	p.mu.Lock()

	switch mode {
	case packet.GameModeSurvival, packet.GameModeAdventure:
		p.flying = false
	case packet.GameModeSpectator:
		p.flying = true
	}

	flying := p.flying
	p.mu.Unlock()

	p.Send(&packet.GameEvent{Event: packet.GameEventChangeGameMode, Value: float32(mode)})
	p.Send(&packet.PlayerAbilitiesUpdate{
		Flags:        abilityFlags(mode, flying),
		FlyingSpeed:  packet.DefaultFlyingSpeed,
		WalkingSpeed: packet.DefaultWalkingSpeed,
	})

	s.broadcast(&packet.PlayerInfoUpdate{
		Actions: packet.InfoUpdateGameMode,
		Entries: []packet.PlayerInfoEntry{p.infoEntry(p.snapshot())},
	})

	return true
}

// canFly reports whether a game mode lets players fly, which also spares them
// fall damage.
func canFly(mode int32) bool {
	return abilityFlags(mode, false)&packet.AbilityCanFly != 0
}

// isInvulnerable reports whether a game mode protects players from hunger and
// from damage that doesn't bypass invulnerability.
func isInvulnerable(mode int32) bool {
	return abilityFlags(mode, false)&packet.AbilityInvulnerable != 0
}

// abilityFlags returns the abilities a game mode grants a player that is or
// is not flying.
func abilityFlags(mode int32, flying bool) uint8 {
	var flags uint8

	switch mode {
	case packet.GameModeCreative:
		flags = packet.AbilityInvulnerable | packet.AbilityCanFly | packet.AbilityInstabuild
	case packet.GameModeSpectator:
		flags = packet.AbilityInvulnerable | packet.AbilityCanFly
	}

	if flying {
		flags |= packet.AbilityFlying
	}

	return flags
}
