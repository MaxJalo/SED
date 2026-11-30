package store

import "testing"

func TestOpenByRoleKeepsGeneralContourCardsClosed(t *testing.T) {
	worker := Actor{UserID: "eva", OrganizationCode: "ORG", Roles: []string{"author", "executor"}}
	doc := Document{
		OrganizationCode: "ORG",
		BusinessDomain:   "общий",
		AuthorUserID:     "someone-else",
		Body:             "текст письма",
	}
	if openByRole(worker, doc) {
		t.Fatal("сотрудник без роли руководителя видит реестр общего контура, но не открывает чужую карточку")
	}
	if !openByRole(Actor{UserID: "clerk", OrganizationCode: "ORG", Roles: []string{"clerk"}}, doc) {
		t.Fatal("канцелярия открывает карточки юрлица")
	}
	admin := Actor{UserID: "admin", OrganizationCode: "ORG", Roles: []string{"admin"}}
	if !openByRole(admin, doc) {
		t.Fatal("администратор открывает любую карточку своего юрлица")
	}
	hr := doc
	hr.BusinessDomain = "кадры"
	hr.TypeCode = "личное_дело"
	hr.IsConfidential = true
	if !openByRole(admin, hr) {
		t.Fatal("администратор открывает кадровые и конфиденциальные карточки")
	}
	if openByRole(Actor{UserID: "admin", OrganizationCode: "OTHER", Roles: []string{"admin"}}, doc) {
		t.Fatal("администратор не открывает карточки другого юрлица")
	}
	if !admin.CanCreateType("входящий") || !admin.CanCreateType("протокол") || !admin.CanCreateType("личное_дело") {
		t.Fatal("администратор может создавать любой вид документа")
	}
	if !admin.canEdit() {
		t.Fatal("администратор может изменять карточки")
	}
	viewer := Actor{
		UserID:           "eva",
		OrganizationCode: "ORG",
		Roles:            []string{"author"},
		ContourLevels:    map[string]string{"общий": ContourLevelView},
	}
	if openByRole(viewer, doc) {
		t.Fatal("уровень «просмотр» не открывает карточку")
	}
	viewer.ContourLevels["общий"] = ContourLevelCards
	if !openByRole(viewer, doc) {
		t.Fatal("уровень «карточки» открывает карточку контура")
	}
	own := doc
	own.AuthorUserID = "eva"
	if !openByRole(worker, own) {
		t.Fatal("автор открывает свою карточку")
	}
	sales := doc
	sales.BusinessDomain = "продажи"
	if openByRole(worker, sales) {
		t.Fatal("чужой контур продаж не открывается вместе с общим")
	}
}
