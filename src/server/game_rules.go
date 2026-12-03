package server

import (
	"math"

	"main/src/command"
	"main/src/gamerule"
	"main/src/packet"
	"main/src/text"
)

// registerGameRules adds /gamerule, lets operators see and change the game
// rules from their game rule screen, and keeps clients up to date with the
// rules they act on themselves; joining players learn those from the login
// packet.
func (s *Server) registerGameRules() {
	var nodes []*command.Node

	// Like vanilla, each rule can be named with or without its namespace.
	for _, rule := range gamerule.All() {
		for _, name := range []string{rule.Name, rule.ID()} {
			value := command.Integer("value", math.MinInt32, math.MaxInt32)

			if rule.Type == gamerule.Bool {
				value = command.Bool("value")
			}

			nodes = append(nodes, command.Literal(name,
				value.Executes(func(ctx *command.Context) { s.setGameRuleCommand(ctx, rule) }),
			).Executes(func(ctx *command.Context) {
				ctx.Success(text.Translatable("commands.gamerule.query", text.Text(rule.Name), text.Text(s.rules.String(rule))), false)
			}))
		}
	}

	s.commands.Register(command.Literal("gamerule", nodes...), command.LevelGamemasters)

	on(&s.router, func(p *Player, pk *packet.ClientCommand) {
		if pk.Action == packet.ClientCommandRequestGameRuleValues && s.mayEditGameRules(p) {
			p.Send(s.gameRuleValues())
		}
	})

	on(&s.router, func(p *Player, pk *packet.SetGameRule) {
		if !s.mayEditGameRules(p) {
			return
		}

		for _, e := range pk.Entries {
			rule, ok := gamerule.ByName(e.Rule)

			if !ok {
				p.session.log.Warn("Player tried to set an unknown game rule", "rule", e.Rule)
				continue
			}

			if v, ok := rule.Parse(e.Value); ok {
				s.setGameRule(rule, v)
			}
		}
	})
}

// setGameRuleCommand handles /gamerule <rule> <value>.
func (s *Server) setGameRuleCommand(ctx *command.Context, rule *gamerule.Rule) {
	var v int32

	if rule.Type == gamerule.Bool {
		v = gamerule.FromBool(ctx.Bool("value"))
	} else {
		v = ctx.Int("value")
	}

	if s.rules.Get(rule) == v {
		ctx.Fail(text.Translatable("commands.gamerule.not_set", text.Text(rule.Name), text.Text(rule.Format(v))))
		return
	}

	s.setGameRule(rule, v)
	ctx.Success(text.Translatable("commands.gamerule.set", text.Text(rule.Name), text.Text(rule.Format(v))), true)
}

// mayEditGameRules reports whether a player may see and change the game
// rules from its game rule screen: gamemasters and above may, and others'
// requests are ignored, like vanilla.
func (s *Server) mayEditGameRules(p *Player) bool {
	if p.permission >= command.LevelGamemasters {
		return true
	}

	p.session.log.Warn("Player tried to use the game rules without permission")

	return false
}

// gameRuleValues returns the packet with every rule's value for the game
// rule screen.
func (s *Server) gameRuleValues() *packet.GameRuleValues {
	rules := gamerule.All()
	values := make([]packet.GameRuleValue, len(rules))

	for i, rule := range rules {
		values[i] = packet.GameRuleValue{Rule: rule.ID(), Value: s.rules.String(rule)}
	}

	return &packet.GameRuleValues{Values: values}
}

// setGameRule changes a rule and, if it changed, tells clients about the
// rules they act on, like vanilla's MinecraftServer.onGameRuleChanged.
func (s *Server) setGameRule(rule *gamerule.Rule, v int32) {
	if !s.rules.Set(rule, v) {
		return
	}

	switch rule {
	case gamerule.ReducedDebugInfo:
		event := packet.EntityEventFullDebugInfo

		if v != 0 {
			event = packet.EntityEventReducedDebugInfo
		}

		for _, p := range s.joinedPlayers() {
			p.Send(&packet.EntityEvent{EntityID: p.EntityID, Event: event})
		}
	case gamerule.ImmediateRespawn:
		s.broadcast(&packet.GameEvent{Event: packet.GameEventImmediateRespawn, Value: float32(v)})
	case gamerule.LimitedCrafting:
		s.broadcast(&packet.GameEvent{Event: packet.GameEventLimitedCrafting, Value: float32(v)})
	case gamerule.AdvanceTime:
		s.broadcast(s.timePacket())
	}
}
