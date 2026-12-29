package play

import (
	"strings"
	"sync"
)

// Test downloads have owners. A page's race, a download job and a player's
// races can test the same file (a temporary record keyed by file), so a
// test goes only when the last race using it lets go: before this, a page
// that closed deleted the tests a download job was measuring, and the job
// kept a source it never measured (finding 55).

// testOwners is who uses each test, by file.
type testOwners struct {
	mu     sync.Mutex
	owners map[string]map[string]bool // sourceKey -> owners
	// files has a lock per file (sourceKey -> *sync.Mutex), held while its
	// test is claimed and started, or let go and deleted: one step each, or a
	// cancelled race deletes the test the next one just claimed, which then
	// never measures it. Never taken with the service's lock held.
	files sync.Map
}

// lock takes src's file lock and returns its unlock.
func (t *testOwners) lock(src *RankedSource) func() {
	l, _ := t.files.LoadOrStore(sourceKey(src), &sync.Mutex{})
	mu := l.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// add records owner on src's test.
func (t *testOwners) add(src *RankedSource, owner string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.owners == nil {
		t.owners = map[string]map[string]bool{}
	}
	k := sourceKey(src)
	if t.owners[k] == nil {
		t.owners[k] = map[string]bool{}
	}
	t.owners[k][owner] = true
}

// release removes owner from src's test and reports whether nobody uses it
// anymore.
func (t *testOwners) release(src *RankedSource, owner string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	k := sourceKey(src)
	delete(t.owners[k], owner)
	if len(t.owners[k]) > 0 {
		return false
	}
	delete(t.owners, k)
	return true
}

// forget removes owner from every test without deleting any: its races are
// over, and what it kept (a played or downloaded file) isn't a test anymore.
func (t *testOwners) forget(owner string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, set := range t.owners {
		delete(set, owner)
		if len(set) == 0 {
			delete(t.owners, k)
		}
	}
}

// forgetSession forgets every owner of a session: its runs (id#n) and its
// next-episode and swap races.
func (t *testOwners) forgetSession(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, set := range t.owners {
		for owner := range set {
			if strings.HasPrefix(owner, id+"#") || owner == id || owner == "next:"+id || owner == "swap:"+id {
				delete(set, owner)
			}
		}
		if len(set) == 0 {
			delete(t.owners, k)
		}
	}
}

// ownedHost is the engine as one owner's races see it: its tests are shared.
type ownedHost struct {
	Host
	tests *testOwners
	owner string
}

func (h ownedHost) Test(src *RankedSource, startFraction float64) {
	defer h.tests.lock(src)()
	h.tests.add(src, h.owner)
	h.Host.Test(src, startFraction)
}

func (h ownedHost) Drop(src *RankedSource) {
	defer h.tests.lock(src)()
	if h.tests.release(src, h.owner) {
		h.Host.Drop(src)
	}
}

// owned is the host for owner's races and tests.
func (s *Service) owned(owner string) ownedHost {
	return ownedHost{Host: s.host, tests: &s.tests, owner: owner}
}
