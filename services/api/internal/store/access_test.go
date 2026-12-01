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
	if worker.CanCreateType("поручение") {
		t.Fatal("обычный исполнитель не должен ставить поручения")
	}
	dontsova := Actor{UserID: "dontsova", OrganizationCode: "ORG", DepartmentCode: "НПО00-006", Roles: []string{"author", "executor", "manager", "signer"}}
	if !dontsova.CanCreateType("поручение") {
		t.Fatal("руководитель может создавать поручения")
	}
	colleagues := []Colleague{
		{UserID: "dontsova", OrganizationCode: "ORG", DepartmentCode: "НПО00-006", Roles: []string{"manager", "signer"}},
		{UserID: "akinina", OrganizationCode: "ORG", DepartmentCode: "НПО00-035", DepartmentParentCode: "НПО00-006", ManagerID: "dontsova", Roles: []string{"author", "executor"}},
		{UserID: "rostovtseva", OrganizationCode: "ORG", DepartmentCode: "НП00-0007", DepartmentParentCode: "НПО00-006", ManagerID: "dontsova", Roles: []string{"manager"}},
		{UserID: "dev1c", OrganizationCode: "ORG", DepartmentCode: "НП00-0007", DepartmentParentCode: "НПО00-006", ManagerID: "rostovtseva", Roles: []string{"executor"}},
	}
	if !personInManagerScope(colleagues, dontsova, "dev1c") || !departmentIsUnder(colleagues, "НП00-0007", "НПО00-006") {
		t.Fatal("Донцова должна видеть отдел сопровождения 1С под собой")
	}
	if personInManagerScope(colleagues, worker, "dev1c") {
		t.Fatal("исполнитель не имеет подчинённых для поручений")
	}
}
