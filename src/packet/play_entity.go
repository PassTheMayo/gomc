package packet

import (
	"main/src/attribute"
	"main/src/item"
	"main/src/protocol"
	"main/src/uuid"
)

// AddEntity spawns an entity on the client.
type AddEntity struct {
	EntityID   int32
	UUID       uuid.UUID
	Type       int32
	X, Y, Z    float64
	VX, VY, VZ float64
	Pitch      float32
	Yaw        float32
	HeadYaw    float32
	Data       int32
}

func (p *AddEntity) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)
	w.UUID(p.UUID)
	w.VarInt(p.Type)
	w.Double(p.X)
	w.Double(p.Y)
	w.Double(p.Z)
	w.LpVec3(p.VX, p.VY, p.VZ)
	w.Angle(p.Pitch)
	w.Angle(p.Yaw)
	w.Angle(p.HeadYaw)
	w.VarInt(p.Data)
}

func (p *AddEntity) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()
	p.UUID = r.UUID()
	p.Type = r.VarInt()
	p.X = r.Double()
	p.Y = r.Double()
	p.Z = r.Double()
	p.VX, p.VY, p.VZ = r.LpVec3()
	p.Pitch = r.Angle()
	p.Yaw = r.Angle()
	p.HeadYaw = r.Angle()
	p.Data = r.VarInt()
}

// moveFlags packs the on-ground flag and the number of interpolation steps of
// a relative move. The server always sends linear moves, which have no steps.
func moveFlags(onGround bool) int32 {
	if onGround {
		return 1
	}

	return 0
}

// decodeMoveFlags reads relative move flags and rejects stepped moves, which
// the server never sends.
func decodeMoveFlags(r *protocol.Reader) bool {
	flags := r.VarInt()

	if flags>>1 != 0 {
		r.Fail(errSteppedMove)
	}

	return flags&1 != 0
}

// MoveEntityPos moves an entity by less than 8 blocks on each axis. Deltas are
// in 1/4096ths of a block.
type MoveEntityPos struct {
	EntityID   int32
	DX, DY, DZ int16
	OnGround   bool
}

func (p *MoveEntityPos) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)
	w.VarInt(moveFlags(p.OnGround))
	w.Short(p.DX)
	w.Short(p.DY)
	w.Short(p.DZ)
}

func (p *MoveEntityPos) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()
	p.OnGround = decodeMoveFlags(r)
	p.DX = r.Short()
	p.DY = r.Short()
	p.DZ = r.Short()
}

// MoveEntityPosRot moves and rotates an entity.
type MoveEntityPosRot struct {
	EntityID   int32
	DX, DY, DZ int16
	Yaw        float32
	Pitch      float32
	OnGround   bool
}

func (p *MoveEntityPosRot) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)
	w.VarInt(moveFlags(p.OnGround))
	w.Short(p.DX)
	w.Short(p.DY)
	w.Short(p.DZ)
	w.Angle(p.Yaw)
	w.Angle(p.Pitch)
}

func (p *MoveEntityPosRot) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()
	p.OnGround = decodeMoveFlags(r)
	p.DX = r.Short()
	p.DY = r.Short()
	p.DZ = r.Short()
	p.Yaw = r.Angle()
	p.Pitch = r.Angle()
}

// MoveEntityRot rotates an entity.
type MoveEntityRot struct {
	EntityID int32
	Yaw      float32
	Pitch    float32
	OnGround bool
}

func (p *MoveEntityRot) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)
	w.Bool(p.OnGround)
	w.Angle(p.Yaw)
	w.Angle(p.Pitch)
}

func (p *MoveEntityRot) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()
	p.OnGround = r.Bool()
	p.Yaw = r.Angle()
	p.Pitch = r.Angle()
}

// RotateHead sets the head yaw of an entity.
type RotateHead struct {
	EntityID int32
	HeadYaw  float32
}

func (p *RotateHead) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)
	w.Angle(p.HeadYaw)
}

func (p *RotateHead) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()
	p.HeadYaw = r.Angle()
}

// EntityPositionSync teleports an entity to an absolute position. It is used
// for moves too large for MoveEntityPos and to correct accumulated drift.
type EntityPositionSync struct {
	EntityID int32
	X, Y, Z  float64
	Yaw      float32
	Pitch    float32
	OnGround bool
}

// positionPathLinear is the PositionPath type of a plain target position.
const positionPathLinear int32 = 0

func (p *EntityPositionSync) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)
	w.VarInt(positionPathLinear)
	w.Double(p.X)
	w.Double(p.Y)
	w.Double(p.Z)
	w.Float(p.Yaw)
	w.Float(p.Pitch)
	w.Bool(p.OnGround)
}

func (p *EntityPositionSync) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()

	if r.VarInt() != positionPathLinear {
		r.Fail(errSteppedMove)
	}

	p.X = r.Double()
	p.Y = r.Double()
	p.Z = r.Double()
	p.Yaw = r.Float()
	p.Pitch = r.Float()
	p.OnGround = r.Bool()
}

// RemoveEntities despawns entities on the client.
type RemoveEntities struct {
	EntityIDs []int32
}

func (p *RemoveEntities) Encode(w *protocol.Writer) {
	protocol.WriteList(w, p.EntityIDs, w.VarInt)
}

func (p *RemoveEntities) Decode(r *protocol.Reader) {
	p.EntityIDs = protocol.ReadList(r, r.Remaining(), r.VarInt)
}

// Entity data serializer IDs.
const (
	DataTypeByte      int32 = 0
	DataTypeInt       int32 = 1
	DataTypeFloat     int32 = 3
	DataTypeItemStack int32 = 7
	DataTypeBlockPos  int32 = 10
	DataTypePose      int32 = 20
)

// Entity data indices. Living entities, like players, keep their flags and
// health at DataLivingFlags and DataHealth; falling blocks keep where they
// started at DataFallingBlockStart, and experience orbs their worth at
// DataExperienceValue.
const (
	DataSharedFlags             uint8 = 0
	DataPose                    uint8 = 6
	DataItem                    uint8 = 8
	DataExperienceValue         uint8 = 8
	DataFallingBlockStart       uint8 = 8
	DataLivingFlags             uint8 = 8
	DataHealth                  uint8 = 9
	DataPlayerModeCustomisation uint8 = 16
)

// Shared entity flags stored at DataSharedFlags.
const (
	FlagCrouching int8 = 0x02
	FlagSprinting int8 = 0x08
)

// Living entity flags stored at DataLivingFlags: whether the entity is using
// an item, like eating, and whether it uses the one in its off hand.
const (
	LivingUsingItem int8 = 0x01
	LivingOffHand   int8 = 0x02
)

// Poses stored at DataPose.
const (
	PoseStanding  int32 = 0
	PoseCrouching int32 = 5
)

// EntityDataValue is one synchronized entity data entry. The byte, int,
// float, pose, item stack and block position serializers are supported,
// which is what players, dropped items, experience orbs and falling blocks
// use.
type EntityDataValue struct {
	Index uint8
	Type  int32
	Byte  int8
	Int   int32
	Float float32
	Pose  int32
	Item  item.Stack
	Pos   BlockPos
}

// Equal reports whether two entries hold the same value.
func (v EntityDataValue) Equal(o EntityDataValue) bool {
	if v.Index != o.Index || v.Type != o.Type || v.Byte != o.Byte || v.Int != o.Int || v.Float != o.Float || v.Pose != o.Pose || v.Pos != o.Pos {
		return false
	}

	return item.Equal(v.Item, o.Item)
}

// SetEntityData updates synchronized entity data.
type SetEntityData struct {
	EntityID int32
	Values   []EntityDataValue
}

func (p *SetEntityData) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)

	for _, v := range p.Values {
		w.UByte(v.Index)
		w.VarInt(v.Type)

		switch v.Type {
		case DataTypeByte:
			w.Byte(v.Byte)
		case DataTypeInt:
			w.VarInt(v.Int)
		case DataTypeFloat:
			w.Float(v.Float)
		case DataTypePose:
			w.VarInt(v.Pose)
		case DataTypeItemStack:
			writeStack(w, v.Item)
		case DataTypeBlockPos:
			v.Pos.encode(w)
		}
	}

	w.UByte(0xFF)
}

func (p *SetEntityData) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()

	for r.Err() == nil {
		index := r.UByte()

		if index == 0xFF {
			return
		}

		v := EntityDataValue{Index: index, Type: r.VarInt()}

		switch v.Type {
		case DataTypeByte:
			v.Byte = r.Byte()
		case DataTypeInt:
			v.Int = r.VarInt()
		case DataTypeFloat:
			v.Float = r.Float()
		case DataTypePose:
			v.Pose = r.VarInt()
		case DataTypeItemStack:
			v.Item = readStack(r)
		case DataTypeBlockPos:
			v.Pos.decode(r)
		default:
			r.Fail(errUnsupportedDataType)
		}

		p.Values = append(p.Values, v)
	}
}

// Entity events, which play an animation or effect of an entity.
// EntityEventReducedDebugInfo and EntityEventFullDebugInfo, sent to a
// player about itself, hide or show coordinates in its debug screen, and
// EntityEventPermissionLevel plus a level from 0 to 4 tells it its
// permission level.
const (
	EntityEventDeath            int8 = 3
	EntityEventUseItemComplete  int8 = 9
	EntityEventReducedDebugInfo int8 = 22
	EntityEventFullDebugInfo    int8 = 23
	EntityEventPermissionLevel  int8 = 24
	EntityEventTeleport         int8 = 46
	EntityEventPoof             int8 = 60
)

// EntityEventItemBroke holds the entity events that show an item in an
// equipment slot breaking, with its sound and particles, by slot.
var EntityEventItemBroke = [...]int8{
	item.SlotMainHand: 47,
	item.SlotOffHand:  48,
	item.SlotFeet:     52,
	item.SlotLegs:     51,
	item.SlotChest:    50,
	item.SlotHead:     49,
	item.SlotBody:     65,
	item.SlotSaddle:   68,
}

// EntityEvent plays an entity event, like a death animation.
type EntityEvent struct {
	EntityID int32
	Event    int8
}

func (p *EntityEvent) Encode(w *protocol.Writer) {
	w.Int(p.EntityID)
	w.Byte(p.Event)
}

func (p *EntityEvent) Decode(r *protocol.Reader) {
	p.EntityID = r.Int()
	p.Event = r.Byte()
}

// SetEntityMotion sets an entity's velocity, in blocks per tick.
type SetEntityMotion struct {
	EntityID   int32
	VX, VY, VZ float64
}

func (p *SetEntityMotion) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)
	w.LpVec3(p.VX, p.VY, p.VZ)
}

func (p *SetEntityMotion) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()
	p.VX, p.VY, p.VZ = r.LpVec3()
}

// TakeItemEntity shows an entity picking up a dropped item. Amount is the
// item's count before the pickup, even when only part of it fit.
type TakeItemEntity struct {
	ItemID      int32
	CollectorID int32
	Amount      int32
}

func (p *TakeItemEntity) Encode(w *protocol.Writer) {
	w.VarInt(p.ItemID)
	w.VarInt(p.CollectorID)
	w.VarInt(p.Amount)
}

func (p *TakeItemEntity) Decode(r *protocol.Reader) {
	p.ItemID = r.VarInt()
	p.CollectorID = r.VarInt()
	p.Amount = r.VarInt()
}

// Equipment is an item an entity holds or wears in a slot.
type Equipment struct {
	Slot  item.EquipmentSlot
	Stack item.Stack
}

// SetEquipment shows what an entity holds and wears.
type SetEquipment struct {
	EntityID int32
	Slots    []Equipment
}

// equipmentContinues is set in an equipment slot's byte when another follows.
const equipmentContinues uint8 = 0x80

func (p *SetEquipment) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)

	for i, e := range p.Slots {
		slot := uint8(e.Slot)

		if i < len(p.Slots)-1 {
			slot |= equipmentContinues
		}

		w.UByte(slot)
		writeStack(w, e.Stack)
	}
}

func (p *SetEquipment) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()

	for r.Err() == nil {
		slot := r.UByte()
		p.Slots = append(p.Slots, Equipment{Slot: item.EquipmentSlot(slot &^ equipmentContinues), Stack: readStack(r)})

		if slot&equipmentContinues == 0 {
			return
		}
	}
}

// AttributeSnapshot is an attribute's base value and every modifier on it,
// which replace what the client had.
type AttributeSnapshot struct {
	Attribute int32
	Base      float64
	Modifiers []attribute.Modifier
}

// maxAttributeSnapshots bounds the attributes of one UpdateAttributes.
const maxAttributeSnapshots = 128

// UpdateAttributes updates attributes of an entity that clients use, like the
// armor shown above the hotbar and the attack speed the attack indicator
// fills at.
type UpdateAttributes struct {
	EntityID   int32
	Attributes []AttributeSnapshot
}

func (p *UpdateAttributes) Encode(w *protocol.Writer) {
	w.VarInt(p.EntityID)
	protocol.WriteList(w, p.Attributes, func(a AttributeSnapshot) {
		w.VarInt(a.Attribute)
		w.Double(a.Base)
		protocol.WriteList(w, a.Modifiers, func(m attribute.Modifier) {
			w.String(m.ID)
			w.Double(m.Amount)
			w.VarInt(int32(m.Operation))
		})
	})
}

func (p *UpdateAttributes) Decode(r *protocol.Reader) {
	p.EntityID = r.VarInt()
	p.Attributes = protocol.ReadList(r, maxAttributeSnapshots, func() AttributeSnapshot {
		a := AttributeSnapshot{Attribute: r.VarInt(), Base: r.Double()}
		a.Modifiers = protocol.ReadList(r, r.Remaining(), func() attribute.Modifier {
			return attribute.Modifier{ID: r.String(32767), Amount: r.Double(), Operation: attribute.Operation(r.VarInt())}
		})

		return a
	})
}
