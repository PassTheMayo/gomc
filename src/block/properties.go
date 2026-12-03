package block

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// properties.json holds what vanilla's Blocks class gives every block: its
// class, the block properties the server reads and the constructor arguments
// of doors, buttons, fence gates, flower pots, plants that grow on a tag of
// blocks and ores that drop experience. It also holds the superclass of every
// block class, and the rules and sounds of the block set types and wood types
// those arguments name.
//
//go:embed properties.json
var propertiesJSON []byte

// baseClass is the class every block class descends from.
const baseClass = "Block"

// SetType is the material of a door, trapdoor or button: whether players can
// open it by hand and the sounds it makes.
type SetType struct {
	CanOpenByHand  bool   `json:"can_open_by_hand"`
	DoorClose      string `json:"door_close"`
	DoorOpen       string `json:"door_open"`
	TrapdoorClose  string `json:"trapdoor_close"`
	TrapdoorOpen   string `json:"trapdoor_open"`
	ButtonClickOff string `json:"button_click_off"`
	ButtonClickOn  string `json:"button_click_on"`
}

// WoodType is the wood of a fence gate, with the sounds it makes.
type WoodType struct {
	FenceGateClose string `json:"fence_gate_close"`
	FenceGateOpen  string `json:"fence_gate_open"`
}

// blockProperties is a block's entry in properties.json.
type blockProperties struct {
	Class        string  `json:"class"`
	Replaceable  bool    `json:"replaceable"`
	ForceSolid   string  `json:"force_solid"`
	DynamicShape bool    `json:"dynamic_shape"`
	NoOcclusion  bool    `json:"no_occlusion"`
	Liquid       bool    `json:"liquid"`
	Conductor    string  `json:"conductor"`
	SetType      string  `json:"set_type"`
	WoodType     string  `json:"wood_type"`
	TicksPressed int     `json:"ticks_pressed"`
	SupportTag   string  `json:"support_tag"`
	Content      string  `json:"content"`
	Experience   []int32 `json:"experience"`
}

// classParents maps every block class but the base class to its superclass.
var classParents map[string]string

func initProperties() {
	var data struct {
		Blocks    map[string]blockProperties `json:"blocks"`
		Parents   map[string]string          `json:"parents"`
		SetTypes  map[string]*SetType        `json:"set_types"`
		WoodTypes map[string]*WoodType       `json:"wood_types"`
	}

	if err := json.Unmarshal(propertiesJSON, &data); err != nil {
		panic(fmt.Errorf("block: decoding properties.json: %w", err))
	}

	classParents = data.Parents

	for _, b := range blocks {
		p, ok := data.Blocks[b.Name[len("minecraft:"):]]

		if !ok {
			panic(fmt.Errorf("block: properties.json has no entry for %s", b.Name))
		}

		if !knownClass(p.Class) {
			panic(fmt.Errorf("block: properties.json gives %s the unknown class %s", b.Name, p.Class))
		}

		b.Class = p.Class
		b.replaceable = p.Replaceable
		b.forceSolid = p.ForceSolid
		b.dynamicShape = p.DynamicShape
		b.noOcclusion = p.NoOcclusion
		b.liquid = p.Liquid
		b.conductor = p.Conductor
		b.TicksPressed = p.TicksPressed

		if len(p.Experience) == 2 {
			b.experience = [2]int32(p.Experience)
		}

		if p.SupportTag != "" {
			b.supportTag = newTag(p.SupportTag)
		}

		if p.Content != "" {
			if b.content = byName["minecraft:"+p.Content]; b.content == nil {
				panic(fmt.Errorf("block: properties.json gives %s the unknown content %s", b.Name, p.Content))
			}
		}

		if p.SetType != "" {
			if b.SetType = data.SetTypes[p.SetType]; b.SetType == nil {
				panic(fmt.Errorf("block: properties.json gives %s the unknown set type %s", b.Name, p.SetType))
			}
		}

		if p.WoodType != "" {
			if b.WoodType = data.WoodTypes[p.WoodType]; b.WoodType == nil {
				panic(fmt.Errorf("block: properties.json gives %s the unknown wood type %s", b.Name, p.WoodType))
			}
		}
	}
}

// knownClass reports whether a block class exists.
func knownClass(class string) bool {
	_, ok := classParents[class]

	return ok || class == baseClass
}

// Is reports whether the block is of a vanilla block class or one of its
// subclasses, like vanilla's instanceof checks: every door is a "DoorBlock",
// including copper doors, which are "WeatheringCopperDoorBlock"s.
func (b *Block) Is(class string) bool {
	for c := b.Class; ; c = classParents[c] {
		if c == class {
			return true
		}

		if c == baseClass || c == "" {
			return false
		}
	}
}

// classDistance returns how many superclasses lie between the block's class
// and class, or -1 if the block isn't of that class.
func (b *Block) classDistance(class string) int {
	for c, d := b.Class, 0; ; c, d = classParents[c], d+1 {
		if c == class {
			return d
		}

		if c == baseClass || c == "" {
			return -1
		}
	}
}
