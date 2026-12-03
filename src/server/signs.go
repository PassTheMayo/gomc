package server

import (
	"main/src/block"
	"main/src/blockentity"
	"main/src/packet"
	"main/src/text"
	"main/src/uuid"
)

// signEditRange is how much further than it can reach a player may walk
// from a sign whose editor is open before it may no longer edit the sign.
const signEditRange = 4

// registerSigns lets players write on signs: block behaviour opens the sign
// editor, and what the player typed comes back when it closes. A player
// keeps the right to write on a sign until it does so, leaves, or walks out
// of range, like vanilla's SignBlockEntity ticker.
func (s *Server) registerSigns() {
	on(&s.router, s.handleSignUpdate)

	s.ticks.every(1, func(t *tick) {
		for _, p := range t.players {
			p.mu.Lock()
			pos := p.editingSign
			p.mu.Unlock()

			if pos != nil && !p.withinSignRange(*pos) {
				s.stopEditingSign(p)
			}
		}
	})

	s.router.onLeave(s.stopEditingSign)
}

// openSignEditor shows a player the editor of one side of a sign, like
// vanilla's ServerPlayer.openTextEdit: the sign's block comes first, so the
// client has it to edit. Block behaviour calls it with the world's blocks
// locked, after making the player the sign's editor; a sign the player
// didn't write on before is free for others again.
func (s *Server) openSignEditor(p *Player, pos block.Pos, front bool) {
	p.mu.Lock()
	previous := p.editingSign
	p.editingSign = &pos
	p.mu.Unlock()

	if previous != nil && *previous != pos {
		releaseSign(block.Level{Store: &s.blocks}, *previous, p.Profile.ID)
	}

	state, _ := s.world.Block(pos.X, pos.Y, pos.Z)
	p.Send(&packet.BlockUpdate{Pos: packetPos(pos), State: int32(state)})
	p.Send(&packet.OpenSignEditor{Pos: packetPos(pos), Front: front})
}

// handleSignUpdate writes what a player typed in a sign editor on the sign,
// like vanilla's updateSignText, without formatting codes. Only the player
// the sign's editor was opened for may write on it, and only while it isn't
// waxed.
func (s *Server) handleSignUpdate(p *Player, pk *packet.SignUpdate) {
	pos := blockPos(pk.Pos)

	p.mu.Lock()

	if p.editingSign != nil && *p.editingSign == pos {
		p.editingSign = nil
	}

	p.mu.Unlock()

	if _, loaded := s.world.Block(pos.X, pos.Y, pos.Z); !loaded {
		return
	}

	var lines [blockentity.SignLines]string

	for i, line := range pk.Lines {
		lines[i] = text.StripFormatting(line)
	}

	s.changeBlocks(func(level block.Level) {
		sign, ok := level.BlockEntity(pos).(blockentity.Sign)

		if !ok {
			return
		}

		if edited, ok := sign.Edited(p.Profile.ID, pk.Front, lines); ok {
			level.SetBlockEntity(pos, edited)
		} else {
			s.log.Warn("Player tried to change a sign it may not edit", "player", p.Profile.Name)
		}
	})
}

// stopEditingSign takes away a player's right to write on the sign whose
// editor it was last shown.
func (s *Server) stopEditingSign(p *Player) {
	p.mu.Lock()
	pos := p.editingSign
	p.editingSign = nil
	p.mu.Unlock()

	if pos != nil {
		s.changeBlocks(func(level block.Level) { releaseSign(level, *pos, p.Profile.ID) })
	}
}

// releaseSign lets anyone edit the sign at a position again, if the player
// may still edit it.
func releaseSign(w block.World, pos block.Pos, player uuid.UUID) {
	if sign, ok := w.BlockEntity(pos).(blockentity.Sign); ok && sign.Editor == player {
		sign.Editor = uuid.UUID{}
		w.SetBlockEntity(pos, sign)
	}
}

// withinSignRange reports whether a player is close enough to a sign to
// keep editing it, like vanilla's playerIsTooFarAwayToEdit.
func (p *Player) withinSignRange(pos block.Pos) bool {
	return p.withinBlockInteractionRange(pos, signEditRange)
}
