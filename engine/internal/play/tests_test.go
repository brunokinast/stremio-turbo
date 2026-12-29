package play

import (
	"testing"
	"time"
)

// slowDrop is a host whose deletion takes a while.
type slowDrop struct {
	*jobHost
	entered, finish chan struct{}
}

func (h slowDrop) Drop(s *RankedSource) {
	close(h.entered)
	<-h.finish
	h.jobHost.Drop(s)
}

// A race cancelled and started again: the old one is deleting its test while
// the new one claims the same file. The new race must end up with a test.
func TestATestClaimedWhileItIsDeleted(t *testing.T) {
	idx := 0
	src := &RankedSource{InfoHash: "a", FileIdx: &idx}
	h := slowDrop{newJobHost(map[string]float64{"a": 1e6}, nil), make(chan struct{}), make(chan struct{})}
	s := NewService(h, Options{})
	defer s.Close()
	s.owned("p1#1").Test(src, 0)
	dropped, claimed := make(chan struct{}), make(chan struct{})
	go func() { s.owned("p1#1").Drop(src); close(dropped) }()
	<-h.entered
	go func() { s.owned("p1#2").Test(src, 0); close(claimed) }()
	time.Sleep(20 * time.Millisecond) // the claim gets as far as it can
	close(h.finish)
	<-dropped
	<-claimed
	if _, ok := h.Downloaded("a"); !ok || len(h.Records()) != 1 {
		t.Fatalf("the new race lost its test: %v", h.Records())
	}
}
