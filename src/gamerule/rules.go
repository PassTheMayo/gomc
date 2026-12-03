package gamerule

import "sync/atomic"

// Rules holds the values of every game rule of a world. It is safe for
// concurrent use.
type Rules struct {
	values []atomic.Int32
}

// New returns rules at their default values.
func New() *Rules {
	r := &Rules{values: make([]atomic.Int32, len(all))}

	for _, rule := range all {
		r.values[rule.index].Store(rule.Default)
	}

	return r
}

// Get returns the value of a rule.
func (r *Rules) Get(rule *Rule) int32 {
	return r.values[rule.index].Load()
}

// Bool returns the value of a boolean rule.
func (r *Rules) Bool(rule *Rule) bool {
	return r.Get(rule) != 0
}

// Set changes the value of a rule and reports whether it changed.
func (r *Rules) Set(rule *Rule, v int32) bool {
	return r.values[rule.index].Swap(v) != v
}

// String returns the value of a rule as vanilla writes it.
func (r *Rules) String(rule *Rule) string {
	return rule.Format(r.Get(rule))
}

// Save returns every rule's value by name, written like Format writes it.
func (r *Rules) Save() map[string]string {
	out := make(map[string]string, len(all))

	for _, rule := range all {
		out[rule.Name] = r.String(rule)
	}

	return out
}

// Load sets the rules from values saved by Save. Unknown rules and values
// that don't parse are skipped, leaving those rules as they were.
func (r *Rules) Load(saved map[string]string) {
	for name, s := range saved {
		rule, ok := ByName(name)

		if !ok {
			continue
		}

		if v, ok := rule.Parse(s); ok {
			r.Set(rule, v)
		}
	}
}
