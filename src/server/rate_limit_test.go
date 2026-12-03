package server

import (
	"testing"

	"main/src/packet"
)

func TestRateLimit(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.RateLimit = 50
	_, addr := startServer(t, conf)

	a := dial(t, addr)
	a.login("Alice")

	for range 1000 {
		a.send(&packet.ClientTickEnd{})
	}

	if d := waitFor[*packet.Disconnect](a, nil); d.Reason.Translate != "disconnect.exceeded_packet_rate" {
		t.Fatalf("Alice was kicked with %+v", d.Reason)
	}

	// Clients that send few packets stay.
	b := dial(t, addr)
	b.login("Bob")
	b.waitTicks(30)
	b.send(&packet.ChatCommand{Command: "list"})
	waitFor[*packet.SystemChat](b, isSystemChat("commands.list.players"))
}
