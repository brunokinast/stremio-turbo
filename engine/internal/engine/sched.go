package engine

import (
	"sync"
	"time"
)

// The manager's periodic work, in one table: each job runs on its own
// goroutine, every `every` and whenever kicked, never twice at once. Kicks
// while a run is in progress coalesce into one more run. Jobs stop when the
// manager closes.
//
//	job          every   kicked by
//	downloads    30 s    a record added, removed or resumed; exit-when-done
//	sampler      1 s     (idle: does nothing between 10 s samples)
//	janitor      30 s    -
//	limits       5 s     -   (from the first SetLimitFn / SetSoftLimitFn)
const (
	jobDownloads = "downloads"
	jobSampler   = "sampler"
	jobJanitor   = "janitor"
	jobLimits    = "limits"
)

type schedJob struct {
	every time.Duration
	run   func()
	kick  chan struct{}
}

type scheduler struct {
	mu   sync.Mutex
	jobs map[string]*schedJob
	done <-chan struct{}
}

func newScheduler(done <-chan struct{}) *scheduler {
	return &scheduler{jobs: map[string]*schedJob{}, done: done}
}

// add starts a job; a name already added is left as it is.
func (s *scheduler) add(name string, every time.Duration, run func()) {
	if s == nil { // a bare manager in tests
		return
	}
	s.mu.Lock()
	if _, ok := s.jobs[name]; ok {
		s.mu.Unlock()
		return
	}
	j := &schedJob{every: every, run: run, kick: make(chan struct{}, 1)}
	s.jobs[name] = j
	s.mu.Unlock()
	go func() {
		t := time.NewTicker(j.every)
		defer t.Stop()
		for {
			select {
			case <-t.C:
			case <-j.kick:
			case <-s.done:
				return
			}
			select {
			case <-s.done:
				return
			default:
			}
			j.run()
		}
	}()
}

// kick runs a job soon (coalesced with any kick not yet taken). An unknown
// job is ignored.
func (s *scheduler) kick(name string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	j := s.jobs[name]
	s.mu.Unlock()
	if j == nil {
		return
	}
	select {
	case j.kick <- struct{}{}:
	default:
	}
}
