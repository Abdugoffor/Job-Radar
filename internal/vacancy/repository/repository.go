package repository

import (
	"context"
	"fmt"
	"io"
	"jobradar/internal/vacancy/model"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type Job = model.Job
type Repository struct {
	client   *http.Client
	ua       string
	sem      chan struct{}
	ctx      context.Context
	hosts    *sync.Map
	brave    *braveGate
	telegram *sync.Map
}

type braveGate struct {
	mu   sync.Mutex
	next time.Time
}

const HTTPPerHost = 8

func New(ua string) *Repository {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConns = 64
	tr.MaxIdleConnsPerHost = HTTPPerHost
	tr.MaxConnsPerHost = HTTPPerHost
	client := &http.Client{
		Transport: tr, Timeout: 20 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("too many redirects")
			}
			if req.URL.Host != "api.search.brave.com" || req.URL.Scheme != "https" {
				req.Header.Del("X-Subscription-Token")
			}
			return nil
		},
	}
	return &Repository{
		client: client,
		ua:     ua, sem: make(chan struct{}, 32), ctx: context.Background(), hosts: &sync.Map{}, brave: &braveGate{},
		telegram: &sync.Map{},
	}
}
func (a *Repository) WithContext(ctx context.Context) *Repository { b := *a; b.ctx = ctx; return &b }

type statusError int

func (e statusError) Error() string { return fmt.Sprintf("HTTP %d", e) }

func (a *Repository) fetch(raw string) ([]byte, error) {
	b, _, err := a.fetchPage(raw)
	return b, err
}

func (a *Repository) fetchPage(raw string) ([]byte, *url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, nil, err
	}
	host, ok := a.hosts.Load(u.Hostname())
	if !ok {
		host, _ = a.hosts.LoadOrStore(u.Hostname(), make(chan struct{}, HTTPPerHost))
	}
	hostSlots := host.(chan struct{})
	select {
	case hostSlots <- struct{}{}:
	case <-a.ctx.Done():
		return nil, nil, a.ctx.Err()
	}
	defer func() { <-hostSlots }()
	select {
	case a.sem <- struct{}{}:
	case <-a.ctx.Done():
		return nil, nil, a.ctx.Err()
	}
	defer func() { <-a.sem }()
	ctx, cancel := context.WithTimeout(a.ctx, 18*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if e != nil {
		return nil, nil, e
	}
	req.Header.Set("User-Agent", a.ua)
	if req.URL.Host == "api.hh.ru" {
		req.Header.Set("HH-User-Agent", a.ua)
		if token := strings.TrimSpace(os.Getenv("HH_API_TOKEN")); token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	if req.URL.Host == "api.search.brave.com" {
		req.Header.Set("X-Subscription-Token", strings.TrimSpace(os.Getenv("BRAVE_API_KEY")))
		req.Header.Set("Accept", "application/json")
	}
	res, e := a.client.Do(req)
	if e != nil {
		return nil, nil, e
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, nil, statusError(res.StatusCode)
	}
	const limit = 16 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, nil, err
	}
	if len(b) > limit {
		return nil, nil, fmt.Errorf("response exceeds 16 MiB")
	}
	if res.Request != nil {
		u = res.Request.URL
	}
	return b, u, nil
}
func Channels() []string {
	return strings.FieldsFunc(env("TG_CHANNELS", "uzdev_jobs,tasdev,php_jobs_uz,golangjobsit,godevjob,Gollang_Jobs,phpdevjob,exadelglobal"), func(r rune) bool { return r == ',' || r == ' ' })
}
