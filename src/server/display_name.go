package server

import "main/src/text"

// displayName returns the player's name as vanilla shows it in chat and
// death messages: shift-clicking inserts it, clicking suggests a private
// message to the player and hovering shows its tooltip.
func (p *Player) displayName() text.Component {
	name := text.Text(p.Profile.Name)
	name.Click = &text.ClickEvent{Command: "/tell " + p.Profile.Name + " "}
	name.Hover = &text.HoverEvent{EntityType: "minecraft:player", EntityID: p.Profile.ID, Name: text.Text(p.Profile.Name)}
	name.Insertion = p.Profile.Name

	return name
}
