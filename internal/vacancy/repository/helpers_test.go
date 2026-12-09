package repository

import (
	"jobradar/internal/vacancy/model"
	"testing"
)

func TestJobFormat(t *testing.T) {
	for _, v := range []struct {
		s, want string
	}{
		{"remote worldwide", model.Online}, {"удалёнка", model.Online},
		{"удаленно только в россии", model.Online}, {"Гибрид, можно удаленно 2 дня", model.Hybrid},
		{"офис без удаленной работы", model.Office}, {"ofisda", model.Office}, {"on-site", model.Office},
	} {
		if got := workFormat(v.s); got != v.want {
			t.Errorf("%s: %s != %s", v.s, got, v.want)
		}
	}
}
func TestLanguages(t *testing.T) {
	for s, w := range map[string]string{"Senior Golang Developer": "Go", "Junior PHP Laravel": "PHP", "Go + PHP Backend": "Go+PHP", "Django": ""} {
		if got := languages(s); got != w {
			t.Errorf("%s: %s != %s", s, got, w)
		}
	}
}
func TestPriority(t *testing.T) {
	if !Priority("Alif Uzbekistan") || !Priority("Яндекс") || Priority("Unknown LLC") {
		t.Fatal("priority filter")
	}
}
