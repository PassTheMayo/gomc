package server

import (
	"errors"
	"time"

	"main/src/attribute"
	"main/src/entity"
	"main/src/food"
	"main/src/gamerule"
	"main/src/inventory"
	"main/src/item"
	"main/src/packet"
	"main/src/registry"
	"main/src/storage"
	"main/src/text"
	"main/src/uuid"
	"main/src/world"
	"main/src/worldgen"
)

// play runs the play state with a new player in the world. It returns true
// when the client goes back to the configuration phase, and false when the
// connection ends.
func (s *session) play() bool {
	s.startQueue()
	s.reconfiguring.Store(false)

	p := s.srv.newPlayer(s)
	s.player.Store(p)

	s.srv.join(p)

	defer func() {
		s.srv.leave(p)
		s.player.Store(nil)
	}()

	for {
		_ = s.conn.SetReadDeadline(time.Now().Add(readTimeout))

		pk, err := s.read(true)

		if err != nil {
			return false
		}

		// Vanilla clients only acknowledge a return to the configuration
		// phase the server asked for.
		if _, ok := pk.(*packet.ConfigurationAcknowledged); ok {
			if !s.reconfiguring.Load() {
				s.disconnect(text.Translatable("disconnect.packetError"))
				return false
			}

			s.setState(stateConfiguration, packet.ConfigurationServerbound, packet.ConfigurationClientbound)

			return true
		}

		if err = s.srv.router.dispatch(p, pk); err != nil {
			reason := text.Translatable("disconnect.packetError")

			if kick, ok := errors.AsType[*kickError](err); ok {
				reason = kick.reason
			}

			s.disconnect(reason)

			return false
		}
	}
}

// newPlayer creates the player of a session at its saved position, or near
// the world spawn if it never played here before.
func (s *Server) newPlayer(sess *session) *Player {
	saved, found, err := s.store.LoadPlayer(sess.profile.ID)

	if err != nil {
		sess.log.Error("Failed to load player data, using the spawn point", "error", err)
	}

	if !found {
		at := s.spawnPoint()
		saved = storage.PlayerData{X: at.X, Y: at.Y, Z: at.Z, Yaw: s.spawn.Yaw, Pitch: s.spawn.Pitch, GameMode: -1, PreviousGameMode: -1}
	}

	p := &Player{
		session:    sess,
		Profile:    sess.profile,
		EntityID:   s.nextEntityID.Add(1),
		permission: s.permissionLevel(sess.profile.Name),
		x:          saved.X,
		y:          saved.Y,
		z:          saved.Z,
		yaw:        saved.Yaw,
		pitch:      saved.Pitch,
		inventory:  inventory.NewPlayer(),
		health:     entity.NewHealth(maxHealth),
		food:       food.New(),
		loading:    clientLoadTicks,

		attributes:    attribute.NewMap(attribute.PlayerAttributes),
		lastEquipment: make(map[item.EquipmentSlot]item.Stack),

		// Vanilla allows 74 quick drops, then one a second.
		dropThrottle: throttle{cost: 20, limit: 1480},
	}

	if v := saved.Vitals; v != nil {
		p.health.Current, p.food = max(0, min(v.Health, maxHealth)), v.Food
	}

	if l := saved.DeathLocation; l != nil {
		p.deathLocation = &packet.GlobalPos{Dimension: l.Dimension, X: l.X, Y: l.Y, Z: l.Z}
	}

	p.experience, p.syncExperience, p.levelUpTime = saved.Experience, true, s.tickCount.Load()

	p.gameMode.Store(s.joinGameMode(saved.GameMode))
	p.previousGameMode.Store(saved.PreviousGameMode)
	p.inventory.Load(saved.HeldSlot, saved.Inventory)

	radius := max(2, min(int(sess.clientInfo.ViewDistance), s.conf.ViewDistance))
	p.viewDistance = radius
	p.skinParts = sess.clientInfo.ModelCustomisation
	p.chatVisibility = sess.clientInfo.ChatVisibility
	p.chunks = newChunkView(p, s.world, world.ChunkPosAt(saved.X, saved.Z), radius)

	return p
}

// joinGameMode returns the game mode a player joins in, like vanilla's
// calculateGameModeForNewPlayer: the one it left in, unless it has none or
// force_game_mode makes everyone join in the configured game mode.
func (s *Server) joinGameMode(saved int32) int32 {
	if s.conf.ForceGameMode || saved < packet.GameModeSurvival || saved > packet.GameModeSpectator {
		return s.gameMode
	}

	return saved
}

// spawnInfo describes the world a player spawns into, for the login and
// respawn packets.
func (s *Server) spawnInfo(p *Player) packet.SpawnInfo {
	p.mu.Lock()
	deathLocation := p.deathLocation
	p.mu.Unlock()

	return packet.SpawnInfo{
		DimensionType:    registry.MustGet(registry.DimensionType).MustID(s.world.Dim.Type),
		Dimension:        s.world.Dim.Name,
		HashedSeed:       s.hashedSeed,
		GameMode:         p.GameMode(),
		PreviousGameMode: p.previousGameMode.Load(),
		Flat:             s.level.Generator == worldgen.NameFlat,
		DeathLocation:    deathLocation,
		SeaLevel:         int32(s.world.Dim.SeaLevel),
	}
}

// join puts the player into the world: it sends the login packet and every
// feature's join steps, adds the player to everyone's tab list and starts
// streaming chunks.
func (s *Server) join(p *Player) {
	s.mu.Lock()
	previous := s.players[p.Profile.ID]
	s.players[p.Profile.ID] = p
	s.mu.Unlock()

	if previous != nil {
		previous.session.disconnect(text.Translatable("multiplayer.disconnect.duplicate_login"))
	}

	snap := p.snapshot()

	p.Send(&packet.Login{
		EntityID:           p.EntityID,
		Hardcore:           s.level.Hardcore,
		Dimensions:         []string{s.world.Dim.Name},
		MaxPlayers:         int32(s.conf.MaxPlayers),
		ViewDistance:       int32(s.conf.ViewDistance),
		SimulationDistance: int32(s.conf.SimulationDistance),
		ReducedDebugInfo:   s.rules.Bool(gamerule.ReducedDebugInfo),
		ShowDeathScreen:    !s.rules.Bool(gamerule.ImmediateRespawn),
		LimitedCrafting:    s.rules.Bool(gamerule.LimitedCrafting),
		Spawn:              s.spawnInfo(p),
		OnlineMode:         s.authenticatesPlayers(),
	})

	s.router.join(p)

	// The tab list update for everyone else is sent while holding the join
	// lock so concurrent joins agree on who is online.
	s.joinMu.Lock()
	entries := []packet.PlayerInfoEntry{p.infoEntry(snap)}

	for _, other := range s.onlinePlayers() {
		if other != p && other.joined.Load() {
			entries = append(entries, other.infoEntry(other.snapshot()))
			other.Send(&packet.PlayerInfoUpdate{Actions: tabListAdd, Entries: entries[:1]})
		}
	}

	p.Send(&packet.PlayerInfoUpdate{Actions: tabListAdd, Entries: entries})
	s.joinMu.Unlock()

	p.Send(&packet.GameEvent{Event: packet.GameEventLevelChunksLoadStart})
	p.chunks.start()
	p.joined.Store(true)

	s.broadcast(&packet.SystemChat{Content: text.Translatable("multiplayer.player.joined", text.Text(p.Profile.Name)).Colored(text.Yellow)})
	p.session.log.Info("Player joined", "uuid", p.Profile.ID.String(), "entity_id", p.EntityID)

	s.cacheProfile(p.Profile)
}

// leave removes the player from the world and saves it.
func (s *Server) leave(p *Player) {
	s.router.leave(p)
	p.chunks.stop()

	if err := s.store.SavePlayer(p.Profile.ID, p.savedData()); err != nil {
		p.session.log.Error("Failed to save player data", "error", err)
	}

	s.joinMu.Lock()
	defer s.joinMu.Unlock()

	s.mu.Lock()
	current := s.players[p.Profile.ID] == p

	if current {
		delete(s.players, p.Profile.ID)
	}

	s.mu.Unlock()

	// A player replaced by a newer login of the same account keeps its tab
	// list entry, which now belongs to the new session.
	if current {
		s.broadcast(&packet.PlayerInfoRemove{UUIDs: []uuid.UUID{p.Profile.ID}})
		s.broadcast(&packet.SystemChat{Content: text.Translatable("multiplayer.player.left", text.Text(p.Profile.Name)).Colored(text.Yellow)})
	}

	p.session.log.Info("Player left")
}
