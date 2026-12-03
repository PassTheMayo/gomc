package server

import (
	"testing"

	"main/src/gamerule"
	"main/src/packet"
)

// Players squeezed in with more others than max_entity_cramming allows get
// hurt.
func TestCramming(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.GameMode = "survival"
	srv, addr := startServer(t, conf)
	srv.rules.Set(gamerule.MaxEntityCramming, 1)

	a, alice := joinLoaded(t, addr, "Alice")
	joinLoaded(t, addr, "Bob")
	cramming := damageTypes.MustID("minecraft:cramming")

	waitFor[*packet.DamageEvent](a, func(p *packet.DamageEvent) bool { return p.EntityID == alice && p.DamageType == cramming })
}
