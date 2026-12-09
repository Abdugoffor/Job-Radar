package repository

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTelegramRefreshReusesOlderHistory(t *testing.T) {
	t.Setenv("TG_LOOKBACK_DAYS", "60")
	a := New("test")
	stamp := time.Now().UTC().Format(time.RFC3339)
	requests := 0
	updated := false
	a.client.Transport = mockTransport(func(req *http.Request) (*http.Response, error) {
		requests++
		var ids []int
		switch {
		case req.URL.RawQuery == "" && updated:
			ids = []int{5, 3} // A new post appeared and post 4 was removed.
		case req.URL.RawQuery == "":
			ids = []int{4, 3}
		case req.URL.Query().Get("before") == "3" && !updated:
			ids = []int{2, 1}
		default:
			t.Fatalf("unexpected history request: %s", req.URL)
		}
		var html strings.Builder
		for _, id := range ids {
			fmt.Fprintf(&html, "<div data-post=\"example_jobs/%d\"><time datetime=\"%s\"></time><div class=\"tgme_widget_message_text\">Go Developer, vacancy in Tashkent</div></div>", id, stamp)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(html.String()))}, nil
	})
	read := func(wantJobs, wantRequests int) []Job {
		t.Helper()
		jobs, err := a.Telegram("example_jobs")
		if err != nil || len(jobs) != wantJobs || requests != wantRequests {
			t.Fatalf("jobs=%d requests=%d err=%v", len(jobs), requests, err)
		}
		return jobs
	}
	read(4, 2)
	read(4, 2) // A repeated search makes no requests during the refresh interval.
	a.telegram.Range(func(_, value any) bool {
		value.(*telegramHistory).checkedAt = time.Now().Add(-2 * telegramRefresh)
		return false
	})
	updated = true
	jobs := read(4, 3) // Only the newest page is needed after refreshing.
	foundNew := false
	for _, j := range jobs {
		if strings.HasSuffix(j.URL, "/4") {
			t.Fatal("deleted post was kept in the refreshed results")
		}
		foundNew = foundNew || strings.HasSuffix(j.URL, "/5")
	}
	if !foundNew {
		t.Fatal("new vacancy was not added")
	}
}
