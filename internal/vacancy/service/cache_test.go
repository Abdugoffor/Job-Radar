package service

import (
	"jobradar/internal/vacancy/model"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSourceJobsSharesInFlightSearchAndRefreshesExpiredResults(t *testing.T) {
	svc := New(nil)
	var calls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	scan := func() ([]model.Job, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		return []model.Job{{ID: "1"}}, nil
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			jobs, err := svc.sourceJobs("common", scan)
			if err != nil || len(jobs) != 1 || jobs[0].ID != "1" {
				t.Errorf("jobs=%v err=%v", jobs, err)
			}
		}()
	}
	<-started
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("concurrent lookups made %d source calls", calls.Load())
	}
	svc.sources["common"].expires = time.Now().Add(-time.Second)
	if _, err := svc.sourceJobs("common", scan); err != nil || calls.Load() != 2 {
		t.Fatalf("expired cache calls=%d err=%v", calls.Load(), err)
	}
}
