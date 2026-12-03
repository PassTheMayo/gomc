package server

import (
	"testing"

	"main/src/packet"
)

// Operators who ask for the server's tick times get them every tick; others
// get nothing.
func TestDebugSamples(t *testing.T) {
	conf := testConfig(t.TempDir())
	conf.Operators = operators("alice")
	_, addr := startServer(t, conf)

	a := dial(t, addr)
	a.login("Alice")
	a.send(&packet.DebugSubscriptionRequest{Subscriptions: []int32{packet.DebugSubscriptionTickTime}})

	sample := waitFor[*packet.DebugSample](a, nil)

	if len(sample.Sample) != 4 || sample.Type != packet.DebugSampleTickTime || sample.Sample[0] < sample.Sample[1] || sample.Sample[0] <= 0 {
		t.Fatalf("tick time sample %+v", sample)
	}

	b := dial(t, addr)
	b.login("Bob")
	b.send(&packet.DebugSubscriptionRequest{Subscriptions: []int32{packet.DebugSubscriptionTickTime}})

	for times := 0; times < 2; {
		switch b.next().(type) {
		case *packet.DebugSample:
			t.Fatal("a player who isn't an operator got tick times")
		case *packet.SetTime:
			times++
		}
	}
}
