package attribute

// Operation is how a modifier changes an attribute, numbered like vanilla's
// AttributeModifier.Operation.
type Operation int32

// Operations, applied in this order: every added value, then every multiple
// of the sum, then every multiple of the running total.
const (
	AddValue Operation = iota
	AddMultipliedBase
	AddMultipliedTotal
)

var operationNames = map[string]Operation{
	"add_value":            AddValue,
	"add_multiplied_base":  AddMultipliedBase,
	"add_multiplied_total": AddMultipliedTotal,
}

// ParseOperation returns the operation with a vanilla name, such as
// add_value.
func ParseOperation(name string) (Operation, bool) {
	op, ok := operationNames[name]

	return op, ok
}

// Modifier changes an attribute's value. An attribute holds at most one
// modifier with an ID, like minecraft:armor.chestplate.
type Modifier struct {
	ID        string
	Amount    float64
	Operation Operation
}
