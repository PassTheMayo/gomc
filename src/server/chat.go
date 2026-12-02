package server

import (
	"time"

	"main/src/packet"
	"main/src/registry"
	"main/src/text"
)

// Chat visibility settings, which players choose in their chat options. In
// between the two, players who show only commands see no player chat.
const (
	chatShown  int32 = 0
	chatHidden int32 = 2
)

var (
	// chatType is the chat_type entry that decorates players' messages as
	// "<name> message".
	chatType = registry.MustGet(registry.ChatType).MustID("minecraft:chat")

	errIllegalChat = &kickError{reason: text.Translatable("multiplayer.disconnect.illegal_characters")}
)

// registerChat relays players' chat messages to everyone who shows chat.
// Messages go out unsigned, so clients mark them as not secure, like on a
// vanilla server that doesn't enforce secure chat.
func (s *Server) registerChat() {
	onChecked(&s.router, s.handleChat)
}

// handleChat broadcasts a player's chat message, like vanilla's handleChat.
// Players who hid their chat can't send messages, and messages with
// formatting codes or control characters get their sender kicked.
func (s *Server) handleChat(p *Player, pk *packet.Chat) error {
	if !validChat(pk.Message) {
		return errIllegalChat
	}

	p.mu.Lock()
	hidden := p.chatVisibility == chatHidden
	p.mu.Unlock()

	if hidden {
		p.Reply(text.Translatable("chat.disabled.options").Colored(text.Red))
		return nil
	}

	p.session.log.Info("Player sent a chat message", "message", pk.Message)

	msg := packet.PlayerChat{
		Sender:    p.Profile.ID,
		Message:   pk.Message,
		Timestamp: time.Now().UnixMilli(),
		ChatType:  chatType,
		Name:      p.displayName(),
	}

	for _, other := range s.joinedPlayers() {
		other.sendChat(msg)
	}

	return nil
}

// sendChat sends a player's chat message to a player who shows chat from
// players, numbering it after the last one the client got.
func (p *Player) sendChat(msg packet.PlayerChat) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.chatVisibility != chatShown {
		return
	}

	msg.GlobalIndex = p.chatIndex
	p.chatIndex++
	p.Send(&msg)
}

// validChat reports whether a chat message is free of the formatting
// character and control characters, like vanilla's isAllowedChatCharacter.
func validChat(msg string) bool {
	for _, c := range msg {
		if c == '§' || c < ' ' || c == 0x7F {
			return false
		}
	}

	return true
}
