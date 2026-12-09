package repository

import (
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"time"
)

type braveResult struct {
	Title, URL, Description string
}

type braveResponse struct {
	Query struct {
		More bool `json:"more_results_available"`
	}
	Web struct{ Results []braveResult }
}

func BraveEnabled() bool { return strings.TrimSpace(os.Getenv("BRAVE_API_KEY")) != "" }

func (a *Repository) braveSearch(query url.Values) (braveResponse, error) {
	a.brave.mu.Lock()
	defer a.brave.mu.Unlock()
	if wait := time.Until(a.brave.next); wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-a.ctx.Done():
			return braveResponse{}, a.ctx.Err()
		}
	}
	a.brave.next = time.Now().Add(time.Second)
	body, err := a.fetch("https://api.search.brave.com/res/v1/web/search?" + query.Encode())
	if err != nil {
		return braveResponse{}, err
	}
	var response braveResponse
	err = json.Unmarshal(body, &response)
	return response, err
}
