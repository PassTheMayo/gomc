package command

import (
	"main/src/text"
	"main/src/uuid"
)

// Permission levels, which decide the commands a source may use, like
// vanilla's PermissionLevel. Operators have one of the levels from
// LevelModerators up; everyone else has LevelAll.
const (
	LevelAll = iota
	LevelModerators
	LevelGamemasters
	LevelAdmins
	LevelOwners
)

// Source is whoever runs a command: a player, the console or a remote
// console.
type Source interface {
	// Name is how operators see the source when they are told what it did.
	Name() text.Component

	// PermissionLevel returns the source's permission level.
	PermissionLevel() int

	// Reply shows a message to the source.
	Reply(msg text.Component)

	// AcceptsSuccess reports whether the source is shown what its commands
	// did. Failures are always shown.
	AcceptsSuccess() bool

	// InformsAdmins reports whether operators are told what the source's
	// commands did.
	InformsAdmins() bool
}

// Context is a parsed command being executed.
type Context struct {
	Source Source
	values map[string]any
	d      *Dispatcher
}

// Success reports what the command did; see Dispatcher.Report.
func (c *Context) Success(msg text.Component, inform bool) {
	c.d.Report(c.Source, msg, inform)
}

// Fail tells the source why the command failed, in red, like vanilla's
// sendFailure.
func (c *Context) Fail(msg text.Component) {
	c.Source.Reply(msg.Colored(text.Red))
}

// Int returns the value of the integer or time argument called name.
func (c *Context) Int(name string) int32 {
	return c.values[name].(int32)
}

// Float returns the value of the float argument called name.
func (c *Context) Float(name string) float32 {
	return c.values[name].(float32)
}

// Bool returns the value of the boolean argument called name.
func (c *Context) Bool(name string) bool {
	return c.values[name].(bool)
}

// GameMode returns the ID of the game mode argument called name.
func (c *Context) GameMode(name string) int32 {
	return c.values[name].(int32)
}

// UUID returns the value of the UUID argument called name.
func (c *Context) UUID(name string) uuid.UUID {
	return c.values[name].(uuid.UUID)
}

// String returns the value of the text argument called name, such as a
// player's name.
func (c *Context) String(name string) string {
	return c.values[name].(string)
}
