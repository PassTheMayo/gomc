package server

import (
	"fmt"
	"math"
	"time"

	"main/src/command"
	"main/src/packet"
	"main/src/text"
)

// minActiveMovement is the smallest squared distance a move must cover to
// count as activity, like vanilla's handlePlayerKnownMovement; turning
// around doesn't count.
const minActiveMovement = 1e-5

// registerIdleTimeout kicks players who stay idle longer than the idle
// timeout, like vanilla's player-idle-timeout, and adds /setidletimeout,
// which changes it and saves it to the configuration file. Moving, using
// items and blocks, attacking, clicking in inventories, chatting and running
// commands count as activity.
func (s *Server) registerIdleTimeout() {
	s.router.onJoin(func(p *Player) { p.markActive(time.Now()) })

	s.router.onMove(func(p *Player, m playerMove) {
		if m.to.Sub(m.from).LengthSqr() > minActiveMovement {
			p.markActive(time.Now())
		}
	})

	active := func(p *Player) { p.markActive(time.Now()) }

	on(&s.router, func(p *Player, _ *packet.PlayerInput) { active(p) })
	on(&s.router, func(p *Player, _ *packet.PlayerAction) { active(p) })
	on(&s.router, func(p *Player, _ *packet.PlayerCommand) { active(p) })
	on(&s.router, func(p *Player, _ *packet.UseItemOn) { active(p) })
	on(&s.router, func(p *Player, _ *packet.UseItem) { active(p) })
	on(&s.router, func(p *Player, _ *packet.SetCarriedItem) { active(p) })
	on(&s.router, func(p *Player, _ *packet.Punch) { active(p) })
	on(&s.router, func(p *Player, _ *packet.Attack) { active(p) })
	on(&s.router, func(p *Player, _ *packet.ClientCommand) { active(p) })
	on(&s.router, func(p *Player, _ *packet.ContainerClick) { active(p) })
	on(&s.router, func(p *Player, _ *packet.SignUpdate) { active(p) })
	on(&s.router, func(p *Player, _ *packet.Chat) { active(p) })
	on(&s.router, func(p *Player, _ *packet.ChatCommand) { active(p) })

	s.ticks.every(1, func(t *tick) {
		timeout := time.Duration(s.idleTimeout.Load()) * time.Minute

		if timeout <= 0 {
			return
		}

		// Kicked players count as active again, so they are kicked once.
		for _, p := range t.players {
			last := p.lastAction.Load()

			if t.now.Sub(time.UnixMilli(last)) > timeout && p.lastAction.CompareAndSwap(last, t.now.UnixMilli()) {
				p.session.disconnect(text.Translatable("multiplayer.disconnect.idling"))
			}
		}
	})

	s.commands.Register(command.Literal("setidletimeout",
		command.Integer("minutes", 0, math.MaxInt32).Executes(s.setIdleTimeout),
	), command.LevelAdmins)
}

// setIdleTimeout handles /setidletimeout <minutes>, where 0 turns the
// timeout off.
func (s *Server) setIdleTimeout(ctx *command.Context) {
	minutes := ctx.Int("minutes")
	s.idleTimeout.Store(minutes)

	if err := s.conf.Persist("player_idle_timeout", fmt.Sprint(minutes)); err != nil {
		s.log.Error("Couldn't save the idle timeout to the configuration file", "error", err)
	}

	if minutes > 0 {
		ctx.Success(text.Translatable("commands.setidletimeout.success", text.Text(fmt.Sprint(minutes))), true)
	} else {
		ctx.Success(text.Translatable("commands.setidletimeout.success.disabled"), true)
	}
}

// markActive records that the player did something at a time.
func (p *Player) markActive(now time.Time) {
	p.lastAction.Store(now.UnixMilli())
}
