package server

import "main/src/packet"

// clientLoadTicks is how long a client may take to load the world after
// joining or respawning before the server treats it as loaded anyway.
const clientLoadTicks = 60

// registerClientLoading tracks when clients finish loading the world, which
// they report once their loading screen closes. Until then, players can't be
// hurt or use items.
func (s *Server) registerClientLoading() {
	on(&s.router, func(p *Player, _ *packet.PlayerLoaded) {
		p.mu.Lock()
		p.loading = 0
		p.mu.Unlock()
	})

	s.ticks.every(1, func(t *tick) {
		for _, p := range t.players {
			p.mu.Lock()
			p.loading = max(0, p.loading-1)
			p.mu.Unlock()
		}
	})
}

// loaded reports whether the client finished loading the world and isn't
// waiting to respawn. The caller holds p.mu.
func (p *Player) loaded() bool {
	return !p.awaitingRespawn && p.loading <= 0
}
