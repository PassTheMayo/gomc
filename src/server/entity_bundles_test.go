package server

import (
	"testing"

	"main/src/packet"
)

// Like vanilla's addPairing, everything that makes a player appear comes in
// one bundle.
func TestSpawnBundles(t *testing.T) {
	_, addr := startServer(t, testConfig(t.TempDir()))

	a := dial(t, addr)
	alice := a.login("Alice").EntityID

	b := dial(t, addr)
	b.login("Bob")
	waitFor[*packet.BundleDelimiter](b, nil)

	if add, ok := b.next().(*packet.AddEntity); !ok || add.EntityID != alice {
		t.Fatalf("the bundle started with %#v", add)
	}

	var inside []packet.Packet

	for {
		p := b.next()

		if _, ok := p.(*packet.BundleDelimiter); ok {
			break
		}

		inside = append(inside, p)
	}

	if len(inside) == 0 {
		t.Fatal("the bundle held only the spawn")
	}

	for _, p := range inside {
		switch p := p.(type) {
		case *packet.SetEntityData:
			if p.EntityID != alice {
				t.Fatalf("the bundle held %#v", p)
			}
		case *packet.UpdateAttributes, *packet.SetEquipment:
		default:
			t.Fatalf("the bundle held %#v", p)
		}
	}
}
