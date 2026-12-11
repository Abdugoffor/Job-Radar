package handler

import (
	"fmt"
	"html"
	"jobradar/internal/telegram"
	"jobradar/internal/vacancy/model"
	"jobradar/internal/vacancy/repository"
	"jobradar/internal/vacancy/service"
	"log"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Handler struct {
	bot       *telegram.Client
	svc       *service.Service
	owner     string
	mu        sync.Mutex
	pageMu    sync.Mutex
	pending   map[service.Filter]bool
	snapshots map[string]snapshot
	seq       int
	seen      map[string]time.Time
	baseline  bool
	scopes    map[service.Filter]string
}

type snapshot struct {
	model.Result
	filter service.Filter
}

func New(bot *telegram.Client, svc *service.Service, owner string) *Handler {
	return &Handler{
		bot: bot, svc: svc, owner: owner, snapshots: map[string]snapshot{}, seen: map[string]time.Time{},
		scopes: map[service.Filter]string{}, pending: map[service.Filter]bool{},
	}
}
func menu() [][]telegram.Button {
	return [][]telegram.Button{
		{{Text: "Go", Data: "go"}, {Text: "PHP / Laravel", Data: "php"}},
		{{Text: "⭐ Top kompaniyalar", Data: "top"}, {Text: "Manbalar", Data: "sources"}},
	}
}
func (h *Handler) send(text string, buttons [][]telegram.Button) {
	if e := h.bot.Send(h.owner, text, buttons); e != nil {
		log.Print(e)
	}
}
func (h *Handler) authorized(id int64) bool {
	chat := strconv.FormatInt(id, 10)
	if h.owner == "" && id > 0 {
		_ = h.bot.Send(chat, "Chat ID: "+chat+" — OWNER_CHAT_ID ga yozing va botni restart qiling.", nil)
		return false
	}
	return id > 0 && chat == h.owner
}
func (h *Handler) Run() {
	var offset int64
	for {
		var updates []telegram.Update
		e := h.bot.Call("getUpdates", map[string]any{"offset": offset, "timeout": 30, "allowed_updates": []string{"message", "callback_query"}}, &updates)
		if e != nil {
			log.Print(e)
			time.Sleep(5 * time.Second)
			continue
		}
		for _, u := range updates {
			offset = u.ID + 1
			if u.Message != nil && h.authorized(u.Message.Chat.ID) {
				switch strings.TrimSpace(u.Message.Text) {
				case "/go":
					h.chooseCountry("Go")
				case "/php":
					h.chooseCountry("PHP")
				case "/top":
					h.chooseCompany()
				case "/sources":
					h.sources()
				default:
					h.send("Go va PHP vakansiyalari", menu())
				}
			}
			if c := u.Callback; c != nil {
				_ = h.bot.Call("answerCallbackQuery", map[string]string{"callback_query_id": c.ID}, nil)
				if c.Message == nil || !h.authorized(c.Message.Chat.ID) {
					continue
				}
				switch c.Data {
				case "go":
					h.chooseCountry("Go")
				case "php":
					h.chooseCountry("PHP")
				case "top":
					h.chooseCompany()
				case "sources":
					h.sources()
				case "menu":
					h.send("Go va PHP vakansiyalari", menu())
				default:
					h.handleSelection(c.Data)
				}
			}
		}
	}
}

func (h *Handler) chooseCountry(tech string) {
	h.send(tech+" uchun davlatni tanlang", [][]telegram.Button{
		{{Text: "🇺🇿 O‘zbekiston", Data: "country:" + tech + ":uz"}},
		{{Text: "🇷🇺 Rossiya · faqat onlayn", Data: "country:" + tech + ":ru"}},
		{{Text: "Menyu", Data: "menu"}},
	})
}

func (h *Handler) chooseCompany() {
	var rows [][]telegram.Button
	for i := 0; i < len(repository.Companies); i += 2 {
		var row []telegram.Button
		for _, company := range repository.Companies[i:min(i+2, len(repository.Companies))] {
			row = append(row, telegram.Button{Text: company.Name, Data: "company:" + company.ID})
		}
		rows = append(rows, row)
	}
	h.send("Kompaniyani tanlang\nGo va PHP · O‘zbekiston · Rossiya (faqat onlayn)", append(rows, []telegram.Button{{Text: "Menyu", Data: "menu"}}))
}

func (h *Handler) handleSelection(data string) {
	p := strings.Split(data, ":")
	switch {
	case len(p) == 3 && p[0] == "country":
		tech, country := p[1], model.Country(p[2])
		if (tech == "Go" || tech == "PHP") && (country == model.Uzbekistan || country == model.Russia) {
			title := tech + " · " + country.Label()
			if country == model.Russia {
				title += " · onlayn"
			}
			h.start(service.Filter{Tech: tech, Country: country}, title)
		}
	case len(p) == 2 && p[0] == "company":
		if company, ok := repository.FindCompany(p[1]); ok {
			h.start(service.Filter{Company: company.ID}, company.Name+" · Go va PHP")
		}
	case len(p) == 3 && p[0] == "page":
		if n, err := strconv.Atoi(p[2]); err == nil {
			go h.page(p[1], n)
		}
	}
}

const snapshotTTL = 15 * time.Minute
const reuseTTL = 2 * time.Minute
const seenTTL = 30 * 24 * time.Hour

// Cleanup releases references to expired results; the Go GC can reclaim them.
func (h *Handler) Cleanup() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cleanupLocked(time.Now())
}
func (h *Handler) cleanupLocked(now time.Time) {
	for id, r := range h.snapshots {
		if now.Sub(r.At) >= snapshotTTL {
			delete(h.snapshots, id)
		}
	}
	for scope, id := range h.scopes {
		if _, ok := h.snapshots[id]; !ok {
			delete(h.scopes, scope)
		}
	}
	for id, t := range h.seen {
		if now.Sub(t) >= seenTTL {
			delete(h.seen, id)
		}
	}
}
func (h *Handler) start(filter service.Filter, title string) {
	h.mu.Lock()
	h.cleanupLocked(time.Now())
	if id, ok := h.scopes[filter]; ok {
		if r, ok := h.snapshots[id]; ok && time.Since(r.At) < reuseTTL {
			h.mu.Unlock()
			go h.page(id, 0)
			return
		}
	}

	if h.pending[filter] {
		h.mu.Unlock()
		h.send(title+" bo‘yicha qidiruv davom etmoqda.", nil)
		return
	}
	h.pending[filter] = true
	h.mu.Unlock()
	h.send("🔎 "+title+"\nVakansiyalar qidirilmoqda…", nil)
	go func() {
		r := h.svc.Search(filter)
		r.Title = title
		for _, warning := range r.Warnings {
			log.Print(warning)
		}
		h.mu.Lock()
		h.seq++
		id := strconv.Itoa(h.seq)
		h.snapshots[id] = snapshot{Result: r, filter: filter}
		h.scopes[filter] = id
		delete(h.pending, filter)
		h.cleanupLocked(time.Now())
		h.mu.Unlock()
		h.page(id, 0)
	}()
}
func field(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "–"
	}
	return html.EscapeString(cut(s, limit))
}
func cut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
func location(j model.Job, countryFilter model.Country) string {
	country := j.Country.Label()
	if j.Location == "" || j.Location == country {
		return country
	}
	if countryFilter == j.Country {
		return j.Location
	}
	return country + " · " + j.Location
}

const pageSize = 10

func resultSummary(r snapshot, n, pages int) string {
	var message strings.Builder
	fmt.Fprintf(&message, "<b>%s</b>\n<b>%d ta sayt tekshirildi · %d ta vakansiya topildi</b>",
		field(r.Title, 120), r.SitesChecked, len(r.Jobs))
	if pages > 1 {
		fmt.Fprintf(&message, "\n%d/%d-sahifa", n+1, pages)
	}
	if n == 0 && len(r.Warnings) > 0 {
		message.WriteString("\nAyrim manbalar to‘liq tekshirilmadi.")
	}
	if n == 0 && len(r.LinkedInQueries) > 0 {
		message.WriteString("\n\n<b>LinkedIn Jobs · Brave Search so‘rovlari</b>")
		for _, query := range r.LinkedInQueries {
			fmt.Fprintf(&message, "\n<code>%s</code>", html.EscapeString(query))
		}
	}
	return message.String()
}

func vacancyText(j model.Job, number int, country model.Country) string {
	source := field(j.Source, 85)
	if u, err := url.Parse(j.URL); err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil {
		source = fmt.Sprintf("<a href=\"%s\">%s</a>", html.EscapeString(u.String()), source)
	}
	text := fmt.Sprintf("<b>%d. %s — %s</b>\nTil: %s\n%s · %s · Oylik: %s\nKontakt: %s\nManba: %s",
		number, field(j.Title, 160), field(j.Company, 90), field(strings.ReplaceAll(j.Lang, "+", " va "), 24),
		field(location(j, country), 85), field(j.Format, 30), field(j.Salary, 90), field(j.Contact, 120), source)
	if service.Rank(j) == 2 {
		text += " · faolligi tasdiqlanmagan"
	}
	return text
}

type resultMessage struct {
	text    string
	buttons [][]telegram.Button
}

func resultMessages(id string, n int, r snapshot) []resultMessage {
	pages := max(1, (len(r.Jobs)+pageSize-1)/pageSize)
	if n < 0 || n >= pages {
		return nil
	}
	messages := []resultMessage{{text: resultSummary(r, n, pages)}}
	start := n * pageSize
	for i := start; i < min(start+pageSize, len(r.Jobs)); i++ {
		messages = append(messages, resultMessage{text: vacancyText(r.Jobs[i], i+1, r.filter.Country)})
	}
	nav := []telegram.Button{}
	if n > 0 {
		nav = append(nav, telegram.Button{Text: "◀ Oldingi", Data: fmt.Sprintf("page:%s:%d", id, n-1)})
	}
	if n+1 < pages {
		nav = append(nav, telegram.Button{Text: "Keyingi ▶", Data: fmt.Sprintf("page:%s:%d", id, n+1)})
	}
	nav = append(nav, telegram.Button{Text: "Menyu", Data: "menu"})
	if n == 0 {
		company, _ := repository.FindCompany(r.filter.Company)
		messages[0].text += "\n\n<b>LinkedIn Jobs’da ochish</b>"
		for _, tech := range r.filter.Technologies() {
			messages[0].text += "\n<code>" + html.EscapeString(repository.LinkedInKeywords(tech, company)) + "</code>"
			var links []telegram.Button
			for _, country := range []model.Country{model.Uzbekistan, model.Russia} {
				if r.filter.Country != "" && country != r.filter.Country {
					continue
				}
				label := tech + " · " + country.Label()
				if country == model.Russia {
					label += " · Remote"
				}
				links = append(links, telegram.Button{Text: label,
					URL: repository.LinkedInSearchURL(country, tech, company)})
			}
			if len(links) > 0 {
				messages[0].buttons = append(messages[0].buttons, links)
			}
		}
	}
	last := &messages[len(messages)-1]
	last.buttons = append(last.buttons, nav)
	return messages
}

func (h *Handler) page(id string, n int) {
	h.pageMu.Lock()
	defer h.pageMu.Unlock()

	h.mu.Lock()
	h.cleanupLocked(time.Now())
	r, ok := h.snapshots[id]
	h.mu.Unlock()
	if !ok {
		h.send("Natija eskirgan. Qayta qidiring.", menu())
		return
	}
	for i, m := range resultMessages(id, n, r) {
		if i > 0 {
			time.Sleep(time.Second)
		}
		if err := h.bot.SendHTML(h.owner, m.text, m.buttons); err != nil {
			log.Print(err)
		}
	}
}
func (h *Handler) sources() {
	sites := []string{"hh.uz", "hh.ru", "Exadel / Greenhouse"}
	seen := map[string]bool{}
	for _, v := range repository.Sites {
		if !seen[v.Name] {
			seen[v.Name] = true
			sites = append(sites, v.Name)
		}
	}
	channels := repository.Channels()
	var brave string
	if repository.BraveEnabled() {
		sites = append(sites, repository.LinkedInSource)
		brave = "\n\nLinkedIn Jobs ochiq e’lonlari Brave Search indeksi orqali qidiriladi."
	} else {
		brave = "\n\nLinkedIn avtomatik qidiruvi BRAVE_API_KEY bilan ishlaydi."
	}
	text := fmt.Sprintf("%d ta vakansiya sayti\n%s\nAlif hh.uz orqali qidiriladi.\n\n%d ta Telegram kanali\n@%s%s",
		len(sites), strings.Join(sites, "\n"), len(channels), strings.Join(channels, "\n@"), brave)
	h.send(text, menu())
}

// First successful scan is a baseline, not a fabricated new-job count. RAM only.
func (h *Handler) Report() {
	if h.owner == "" {
		return
	}
	r := h.svc.Search(service.Filter{})
	h.mu.Lock()
	h.cleanupLocked(time.Now())
	now := time.Now()
	first := !h.baseline
	g, p, u, ag, ap := 0, 0, 0, 0, 0
	for _, j := range r.Jobs {
		rank := service.Rank(j)
		if rank != 0 {
			if h.seen[j.ID].IsZero() {
				u++
			}
			h.seen[j.ID] = now
			continue
		}
		if strings.Contains(j.Lang, "Go") {
			ag++
			if h.seen[j.ID].IsZero() {
				g++
			}
		}
		if strings.Contains(j.Lang, "PHP") {
			ap++
			if h.seen[j.ID].IsZero() {
				p++
			}
		}
		h.seen[j.ID] = now
	}
	if len(r.Jobs) > 0 {
		h.baseline = true
	}
	h.mu.Unlock()
	msg := fmt.Sprintf("📊 Hisobot\nGo: +%d\nPHP: +%d\nYangi, HR/faolligi tekshiriladigan: %d", g, p, u)
	if first {
		msg = fmt.Sprintf("📊 Birinchi RAM tekshiruvi\nMos Go: %d\nMos PHP: %d\nHR/faolligi tekshiriladigan: %d\nKeyingi hisobotdan yangi topilganlar hisoblanadi.", ag, ap, u)
	}
	if len(r.Warnings) > 0 {
		msg += fmt.Sprintf("\n⚠ %d manba/cheklov ogohlantirishi. Natija qisman.", len(r.Warnings))
	}
	h.send(msg, menu())
}
