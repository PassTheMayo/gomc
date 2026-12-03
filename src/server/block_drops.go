package server

import (
	"math/rand/v2"

	"main/src/block"
	"main/src/enchantment"
	"main/src/gamerule"
	"main/src/item"
	"main/src/loot"
	"main/src/packet"
)

// dropBlockLoot rolls a block's loot table and drops the items from it. tool
// is what broke it, empty for a block destroyed along with another, and
// byEntity reports whether a player broke it.
func (s *Server) dropBlockLoot(pos packet.BlockPos, state block.StateID, tool item.Stack, byEntity bool) {
	var breaker *loot.Entity

	if byEntity {
		breaker = &loot.Entity{Type: playerEntityType}
	}

	ctx := &loot.Context{
		State: state,
		Tool:  tool,
		This:  breaker,
		BlockAt: func(dx, dy, dz int) block.StateID {
			s, _ := s.world.Block(int(pos.X)+dx, int(pos.Y)+dy, int(pos.Z)+dz)

			return s
		},
		Rand: rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
	}

	for _, stack := range loot.BlockDrops(ctx) {
		s.dropFromBlock(pos, stack)
	}
}

// dropBlockExperience drops the experience a harvested block gives, like
// vanilla's tryDropExperience: enchantments like silk touch change it, unless
// the block's is fixed, as a spawner's is. Like the items, it drops only
// while the block_drops game rule is on. It runs with the world's blocks
// locked.
func (s *Server) dropBlockExperience(pos block.Pos, state block.StateID, tool item.Stack) {
	if !s.rules.Bool(gamerule.BlockDrops) {
		return
	}

	xp, enchantable := block.Experience(state, s.blocks.rand)

	if enchantable {
		xp = enchantment.ModifyBlockExperience(tool, xp, s.blocks.rand)
	}

	s.awardExperience(center(pos), xp)
}

// harvests reports whether breaking a block with a tool drops its loot:
// blocks like stone and ores need a tool whose rules mark it correct.
func harvests(tool item.Stack, state block.StateID) bool {
	return !block.RequiresCorrectTool(state) || !tool.IsEmpty() && item.PropertiesOf(tool.Item).CorrectForDrops(block.ByState(state).ID)
}
