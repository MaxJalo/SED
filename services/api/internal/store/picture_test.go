package store

import "testing"

func TestPictureConditionsFollowFlags(t *testing.T) {
	doc := Document{ProtocolData: map[string]any{
		"picture": map[string]any{
			"has_funding":    true,
			"act_quality":    true,
			"budget_changed": false,
		},
	}}
	if !conditionMet("has_funding", doc) {
		t.Fatal("инвестор должен войти в маршрут, когда финансирование отмечено")
	}
	if !conditionMet("act_quality", doc) {
		t.Fatal("шаг качества должен войти, когда флаг акта включён")
	}
	if conditionMet("in_portfolio", doc) {
		t.Fatal("портфельный шаг не должен появляться без флага")
	}
	if conditionMet("budget_changed", doc) {
		t.Fatal("финансовое согласование приказа об изменении не должно появляться без изменения бюджета")
	}
	if conditionMet("has_reserve", Document{}) {
		t.Fatal("резерв не должен появляться на пустой карточке")
	}
	if !conditionMet("", doc) {
		t.Fatal("шаг без условия выполняется всегда")
	}
}

func TestProjectNumberCodes(t *testing.T) {
	codes := map[string]string{
		"график_запуска":        "ГЗ",
		"распоряжение_о_начале": "РН",
		"приказ_о_начале":       "ПН",
		"приказ_об_изменении":   "ПИ",
		"акт_проекта":           "АП",
		"бддс":                  "БД",
		"заключение_фс":         "ФС",
	}
	for typeCode, want := range codes {
		got, _ := numberCode(typeCode, "")
		if got != want {
			t.Fatalf("%s: номер %s, ожидался %s", typeCode, got, want)
		}
	}
}
