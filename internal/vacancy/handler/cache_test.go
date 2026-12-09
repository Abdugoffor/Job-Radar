package handler

import (
	"jobradar/internal/vacancy/model"
	"jobradar/internal/vacancy/service"
	"testing"
	"time"
)

func TestCleanup(t *testing.T) {
	h := New(nil, nil, "")
	now := time.Now()
	h.snapshots["old"] = snapshot{Result: model.Result{At: now.Add(-16 * time.Minute)}}
	h.snapshots["new"] = snapshot{Result: model.Result{At: now.Add(-1 * time.Minute)}}
	goFilter := service.Filter{Tech: "Go", Country: model.Russia}
	phpFilter := service.Filter{Tech: "PHP", Country: model.Uzbekistan}
	h.scopes[goFilter] = "old"
	h.scopes[phpFilter] = "new"
	h.seen["expired"] = now.Add(-31 * 24 * time.Hour)
	h.seen["fresh"] = now
	h.Cleanup()
	if len(h.snapshots) != 1 || len(h.scopes) != 1 || len(h.seen) != 1 || h.scopes[phpFilter] != "new" {
		t.Fatal("TTL cleanup failed")
	}
}
