package server

import (
	"main/src/attribute"
	"main/src/packet"
)

// creativeReach is how much further creative players reach, like vanilla's
// updatePlayerAttributes.
var creativeReach = []struct {
	attribute *attribute.Attribute
	modifier  attribute.Modifier
}{
	{attribute.BlockInteractionRange, attribute.Modifier{ID: "minecraft:creative_mode_block_range", Amount: 0.5}},
	{attribute.EntityInteractionRange, attribute.Modifier{ID: "minecraft:creative_mode_entity_range", Amount: 2}},
}

// registerAttributes gives creative players their reach, keeps players'
// health within their max health, and tells players, and everyone who sees
// them, when attributes their clients use change, like the armor shown
// above the hotbar and the attack speed the attack indicator fills at.
func (s *Server) registerAttributes() {
	s.ticks.every(1, func(t *tick) {
		for _, p := range t.players {
			s.syncAttributes(p)
		}
	})
}

// syncAttributes updates the player's creative reach and max health and
// sends the attributes clients use that changed.
func (s *Server) syncAttributes(p *Player) {
	creative := p.GameMode() == packet.GameModeCreative

	p.mu.Lock()

	for _, r := range creativeReach {
		if creative {
			p.attributes.AddModifier(r.attribute, r.modifier)
		} else {
			p.attributes.RemoveModifier(r.attribute, r.modifier.ID)
		}
	}

	// Like vanilla's onAttributeUpdated, health drops to a lowered maximum.
	p.health.Max = float32(p.attributes.Value(attribute.MaxHealth))
	p.health.Current = min(p.health.Current, p.health.Max)

	changed := attributeSnapshots(p.attributes.TakeChanged())
	p.mu.Unlock()

	if len(changed) == 0 {
		return
	}

	update := &packet.UpdateAttributes{EntityID: p.EntityID, Attributes: changed}
	p.Send(update)
	s.entities.SendToViewers(p.EntityID, update)
}

// attributeSnapshots describes attributes for clients.
func attributeSnapshots(instances []*attribute.Instance) []packet.AttributeSnapshot {
	out := make([]packet.AttributeSnapshot, len(instances))

	for i, in := range instances {
		out[i] = packet.AttributeSnapshot{Attribute: in.Attribute.ID, Base: in.Base(), Modifiers: in.Modifiers()}
	}

	return out
}
