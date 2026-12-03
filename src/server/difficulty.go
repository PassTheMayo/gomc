package server

import (
	"main/src/command"
	"main/src/difficulty"
	"main/src/food"
	"main/src/gamerule"
	"main/src/packet"
	"main/src/text"
)

// Peaceful worlds heal players every peacefulHealTicks and feed them every
// peacefulFeedTicks, like vanilla's Player.tickRegeneration.
const (
	peacefulHealTicks = 20
	peacefulFeedTicks = 10
)

// registerDifficulty adds /difficulty, lets operators change and lock the
// difficulty from their options screen, tells clients the difficulty, and
// heals and feeds players on peaceful.
func (s *Server) registerDifficulty() {
	s.router.onJoin(func(p *Player) { p.Send(s.difficultyPacket()) })

	on(&s.router, func(p *Player, pk *packet.ChangeDifficulty) {
		if s.mayChangeDifficulty(p) {
			s.setDifficulty(difficulty.Difficulty(pk.Difficulty), false)
		}
	})

	on(&s.router, func(p *Player, pk *packet.LockDifficulty) {
		if s.mayChangeDifficulty(p) {
			s.difficultyLocked.Store(pk.Locked)
			s.broadcast(s.difficultyPacket())
		}
	})

	choices := make([]*command.Node, len(difficulty.All))

	for i, d := range difficulty.All {
		choices[i] = command.Literal(d.Name()).Executes(func(ctx *command.Context) { s.difficultyCommand(ctx, d) })
	}

	s.commands.Register(command.Literal("difficulty", choices...).Executes(func(ctx *command.Context) {
		ctx.Success(text.Translatable("commands.difficulty.query", difficultyName(s.currentDifficulty())), false)
	}), command.LevelGamemasters)

	s.ticks.every(1, func(t *tick) {
		if s.currentDifficulty() == difficulty.Peaceful && s.rules.Bool(gamerule.NaturalHealthRegeneration) {
			for _, p := range t.players {
				p.regeneratePeacefully(t.number)
			}
		}
	})
}

// mayChangeDifficulty reports whether a player may change or lock the
// difficulty from its options screen: gamemasters and above may, and others'
// requests are ignored, like vanilla.
func (s *Server) mayChangeDifficulty(p *Player) bool {
	if p.permission >= command.LevelGamemasters {
		return true
	}

	p.session.log.Warn("Player tried to change the difficulty without permission")

	return false
}

// difficultyCommand handles /difficulty <difficulty>.
func (s *Server) difficultyCommand(ctx *command.Context, d difficulty.Difficulty) {
	if s.currentDifficulty() == d {
		ctx.Fail(text.Translatable("commands.difficulty.failure", difficultyName(d)))
		return
	}

	s.setDifficulty(d, true)
	ctx.Success(text.Translatable("commands.difficulty.success", difficultyName(d)), true)
}

// setDifficulty changes the difficulty, unless it is locked and the change
// isn't forced, and tells every player, like vanilla's
// MinecraftServer.setDifficulty. Hardcore worlds stay hard.
func (s *Server) setDifficulty(d difficulty.Difficulty, forced bool) {
	if !forced && s.difficultyLocked.Load() {
		return
	}

	if s.level.Hardcore {
		d = difficulty.Hard
	}

	s.difficulty.Store(int32(d))
	s.broadcast(s.difficultyPacket())
}

// difficultyPacket returns the packet telling clients the difficulty and
// whether it is locked.
func (s *Server) difficultyPacket() *packet.ChangeDifficultyUpdate {
	return &packet.ChangeDifficultyUpdate{Difficulty: int32(s.currentDifficulty()), Locked: s.difficultyLocked.Load()}
}

// difficultyName returns the name of a difficulty as players see it.
func difficultyName(d difficulty.Difficulty) text.Component {
	return text.Translatable(d.TranslationKey())
}

// regeneratePeacefully heals a hurt player and feeds a hungry one on
// peaceful, like vanilla's Player.tickRegeneration.
func (p *Player) regeneratePeacefully(tick int64) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.health.Dead() {
		return
	}

	if tick%peacefulHealTicks == 0 {
		if p.health.Current < p.health.Max {
			p.health.Heal(1)
		}

		if p.food.Saturation < food.MaxLevel {
			p.food.Saturation++
		}
	}

	if tick%peacefulFeedTicks == 0 && p.food.NeedsFood() {
		p.food.Level++
	}
}
