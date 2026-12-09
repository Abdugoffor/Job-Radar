package repository

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type mockTransport func(*http.Request) (*http.Response, error)

func (m mockTransport) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }
func TestHHAllPages(t *testing.T) {
	t.Setenv("HH_API_TOKEN", "test")
	a := New("test")
	a.client.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		p, _ := strconv.Atoi(r.URL.Query().Get("page"))
		items := []string{}
		for i := 0; i < 100; i++ {
			items = append(items, fmt.Sprintf(`{"id":"%d","name":"Golang Developer","employer":{"name":"Company"}}`, p*100+i+1))
		}
		body := fmt.Sprintf(`{"pages":7,"found":700,"items":[%s]}`, strings.Join(items, ","))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	jobs, err := a.HH("97", "Go")
	if err != nil || len(jobs) != 700 {
		t.Fatalf("jobs=%d err=%v", len(jobs), err)
	}
}
func TestHHSplit(t *testing.T) {
	t.Setenv("HH_API_TOKEN", "test")
	a := New("test")
	a.client.Transport = mockTransport(func(r *http.Request) (*http.Response, error) {
		q := r.URL.Query()
		body := `{"pages":20,"found":2001,"items":[]}`
		if q.Get("date_from") != "" {
			id := "1"
			if !strings.HasPrefix(q.Get("date_from"), "1990") {
				id = "2"
			}
			body = fmt.Sprintf(`{"pages":1,"found":1,"items":[{"id":"%s","name":"Golang Developer"}]}`, id)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	jobs, err := a.HH("97", "Go")
	if err != nil || len(jobs) != 2 || jobs[0].ID == jobs[1].ID {
		t.Fatalf("jobs=%v err=%v", jobs, err)
	}
}
