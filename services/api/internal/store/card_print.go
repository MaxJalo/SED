package store

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

func (s *Store) BuildCardPrintHTML(ctx context.Context, actor Actor, docID string, names map[string]string) ([]byte, error) {
	doc, err := loadDocument(ctx, s.pool, docID, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return nil, err
	}
	if err := s.ensureRead(ctx, s.pool, actor, doc); err != nil {
		return nil, err
	}
	if doc.OrgSnapshot == nil {
		if prof, pErr := loadOrganizationProfile(ctx, s.pool, doc.OrganizationCode); pErr == nil && (prof.ShortName != "" || prof.FullName != "") {
			doc.OrgSnapshot = &prof
		}
	}
	return RenderCardPrintHTML(doc, names), nil
}

func (s *Store) BuildCardPrintDocx(ctx context.Context, actor Actor, docID string, names map[string]string) ([]byte, string, error) {
	doc, err := loadDocument(ctx, s.pool, docID, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return nil, "", err
	}
	if err := s.ensureRead(ctx, s.pool, actor, doc); err != nil {
		return nil, "", err
	}
	if doc.OrgSnapshot == nil {
		if prof, pErr := loadOrganizationProfile(ctx, s.pool, doc.OrganizationCode); pErr == nil && (prof.ShortName != "" || prof.FullName != "") {
			doc.OrgSnapshot = &prof
		}
	}
	shortID := doc.ID
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}
	return RenderCardPrintDocx(doc, names), fmt.Sprintf("card-%s.docx", shortID), nil
}

func ruStepKind(kind string) string {
	switch kind {
	case "approval":
		return "Согласование"
	case "signing":
		return "Подписание"
	case "execution":
		return "Исполнение"
	case "acknowledgment":
		return "Ознакомление"
	case "resolution":
		return "Резолюция"
	case "review":
		return "Рассмотрение"
	default:
		return kind
	}
}

func stepCheckLabel(step RouteStepView) string {
	switch step.TaskState {
	case "согласовано":
		return "✓ Согласовано"
	case "подписано":
		return "✓ Подписано"
	case "исполнено":
		return "✓ Исполнено"
	case "ознакомлен":
		return "✓ Ознакомлен"
	case "отклонено":
		return "✗ Отклонено"
	case "замечания":
		return "! На доработку (замечания)"
	case "ожидает_подтверждения":
		return "⏳ Ожидает подтверждения"
	case "назначена":
		if step.StageState == "предстоит" {
			return "— Предстоит"
		}
		return "⏳ В работе"
	case "пропущен":
		return "— Пропущен"
	default:
		if step.StageState == "пропущен" {
			return "— Пропущен"
		}
		return "— Предстоит"
	}
}

func stepDateLabel(step RouteStepView) string {
	if step.DecidedAt != nil && !step.DecidedAt.IsZero() {
		return step.DecidedAt.Local().Format("02.01.2006 15:04")
	}
	if step.PlanDueAt != nil && !step.PlanDueAt.IsZero() {
		return "срок: " + step.PlanDueAt.Local().Format("02.01.2006")
	}
	return "—"
}

func cardRequisitePairs(v printView) [][2]string {
	d := v.doc
	typeLabel := d.TypeName
	if typeLabel == "" {
		typeLabel = d.TypeCode
	}
	if d.SubtypeName != "" {
		typeLabel += " (" + d.SubtypeName + ")"
	}
	accessLabel := "Общий"
	if d.IsConfidential {
		accessLabel = "Конфиденциальный"
	}
	if d.IsClaim {
		accessLabel += " · ПРЕТЕНЗИЯ"
	}
	pairs := [][2]string{
		{"Вид документа", typeLabel},
		{"Статус и важность", d.Status + " / " + d.Importance},
		{"Гриф доступа", accessLabel},
		{"Контур", d.BusinessDomain},
		{"Автор", v.who(d.AuthorUserID)},
	}
	if dir := firstNonEmpty(d.DirectionName, d.DirectionCode); dir != "" {
		pairs = append(pairs, [2]string{"Направление", dir})
	}
	if d.AddresseeUserID != "" {
		pairs = append(pairs, [2]string{"Адресат", v.who(d.AddresseeUserID)})
	} else if d.AddresseeDepartment != "" {
		pairs = append(pairs, [2]string{"Подразделение-адресат", d.AddresseeDepartment})
	}
	if d.InstructedByUserID != "" {
		pairs = append(pairs, [2]string{"По поручению", v.who(d.InstructedByUserID)})
	}
	if d.ServiceName != "" {
		pairs = append(pairs, [2]string{"Служба", d.ServiceName})
	}
	if d.CounterpartyName != "" || d.CounterpartyINN != "" {
		cp := d.CounterpartyName
		if d.CounterpartyINN != "" {
			if cp != "" {
				cp += " (ИНН " + d.CounterpartyINN + ")"
			} else {
				cp = "ИНН " + d.CounterpartyINN
			}
		}
		pairs = append(pairs, [2]string{"Контрагент", cp})
	}
	if d.ExternalNumber != "" || d.ExternalDate != nil {
		ext := d.ExternalNumber
		if d.ExternalDate != nil && *d.ExternalDate != "" {
			if ext != "" {
				ext += " от " + ruDate(*d.ExternalDate)
			} else {
				ext = "от " + ruDate(*d.ExternalDate)
			}
		}
		pairs = append(pairs, [2]string{"Исх./Вх. № контрагента", ext})
	}
	if d.DeliveryChannel != "" {
		pairs = append(pairs, [2]string{"Канал доставки", d.DeliveryChannel})
	}
	if d.TopicText != "" {
		pairs = append(pairs, [2]string{"Тема", d.TopicText})
	}
	if d.Amount != nil && *d.Amount > 0 {
		pairs = append(pairs, [2]string{"Сумма", strconv.FormatFloat(*d.Amount, 'f', 2, 64) + " руб."})
	}
	if d.DueDate != nil && *d.DueDate != "" {
		pairs = append(pairs, [2]string{"Срок исполнения", ruDate(*d.DueDate)})
	}
	if d.ValidUntil != nil && *d.ValidUntil != "" {
		pairs = append(pairs, [2]string{"Действует до", ruDate(*d.ValidUntil)})
	}
	if d.PeriodStart != nil || d.PeriodEnd != nil {
		pairs = append(pairs, [2]string{"Период", v.period()})
	}
	return pairs
}

func renderProtocolDataHTML(v printView) string {
	p := v.doc.ProtocolData
	if len(p) == 0 {
		return ""
	}
	var b strings.Builder
	chairID := strVal(p["chairperson_user_id"])
	chairName := strVal(p["chairperson_name"])
	if chairName == "" && chairID != "" {
		chairName = v.who(chairID)
	}
	nextDate := strVal(p["next_meeting_date"])
	if chairName != "" || nextDate != "" {
		b.WriteString(`<p>`)
		if chairName != "" {
			b.WriteString(`<strong>Председатель:</strong> ` + e(chairName) + ` `)
		}
		if nextDate != "" {
			b.WriteString(`<strong>Следующее совещание:</strong> ` + e(ruDate(nextDate)))
		}
		b.WriteString(`</p>`)
	}

	var attendees []string
	for _, key := range []string{"attendees", "participants"} {
		if arr, ok := p[key].([]any); ok {
			for _, raw := range arr {
				switch val := raw.(type) {
				case string:
					if strings.TrimSpace(val) != "" {
						attendees = append(attendees, val)
					}
				case map[string]any:
					label := firstNonEmpty(strVal(val["name"]), strVal(val["person"]))
					if label == "" && strVal(val["user_id"]) != "" {
						label = v.who(strVal(val["user_id"]))
					}
					if label != "" {
						attendees = append(attendees, label)
					}
				}
			}
		}
	}
	if len(attendees) > 0 {
		b.WriteString(`<p><strong>Присутствовали:</strong> ` + e(strings.Join(attendees, ", ")) + `</p>`)
	}

	if decisions, ok := p["decisions"].([]any); ok && len(decisions) > 0 {
		b.WriteString(`<p><strong>Решения совещания:</strong></p><table><tr><th>№</th><th>Дата</th><th>Решение</th></tr>`)
		for i, raw := range decisions {
			if m, ok := raw.(map[string]any); ok {
				b.WriteString(fmt.Sprintf(
					`<tr><td>%d</td><td>%s</td><td>%s</td></tr>`,
					i+1, e(ruDate(strVal(m["date"]))), e(firstNonEmpty(strVal(m["text"]), strVal(m["decision"]))),
				))
			} else if s := strVal(raw); s != "" {
				b.WriteString(fmt.Sprintf(`<tr><td>%d</td><td>—</td><td>%s</td></tr>`, i+1, e(s)))
			}
		}
		b.WriteString(`</table>`)
	}

	for _, key := range []string{"permanent_tasks", "recurring_tasks"} {
		if perm, ok := p[key].([]any); ok && len(perm) > 0 {
			b.WriteString(`<p><strong>Постоянные задачи:</strong></p><ul>`)
			for _, raw := range perm {
				if m, ok := raw.(map[string]any); ok {
					b.WriteString(`<li>` + e(firstNonEmpty(strVal(m["text"]), strVal(m["title"]))) + `</li>`)
				} else if s := strVal(raw); s != "" {
					b.WriteString(`<li>` + e(s) + `</li>`)
				}
			}
			b.WriteString(`</ul>`)
			break
		}
	}

	for _, key := range []string{"tasks", "items"} {
		if items, ok := p[key].([]any); ok && len(items) > 0 {
			b.WriteString(`<p><strong>Задачи протокола:</strong></p><table><tr><th>№</th><th>Пункт / задача</th><th>Ответственные и сроки</th><th>Статус</th></tr>`)
			for i, raw := range items {
				m, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				txt := firstNonEmpty(strVal(m["text"]), strVal(m["decision"]))
				var respParts []string
				if asg, ok := m["assignees"].([]any); ok && len(asg) > 0 {
					for _, ar := range asg {
						if am, ok := ar.(map[string]any); ok {
							who := firstNonEmpty(strVal(am["name"]), v.who(strVal(am["user_id"])))
							due := ruDate(firstNonEmpty(strVal(am["due_date"]), strVal(am["due_at"])))
							if due != "" {
								who += " (до " + due + ")"
							}
							respParts = append(respParts, who)
						}
					}
				} else if uid := strVal(m["assignee_user_id"]); uid != "" || strVal(m["assignee_name"]) != "" {
					who := firstNonEmpty(strVal(m["assignee_name"]), v.who(uid))
					due := ruDate(firstNonEmpty(strVal(m["due_date"]), strVal(m["due_at"])))
					if due != "" {
						who += " (до " + due + ")"
					}
					respParts = append(respParts, who)
				}
				st := strVal(m["status"])
				if st == "" {
					if m["done"] == true {
						st = "✓ Выполнена"
					} else if m["sent"] == true {
						st = "Отправлена"
					} else {
						st = "В работе"
					}
				}
				b.WriteString(fmt.Sprintf(
					`<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td></tr>`,
					i+1, e(txt), e(strings.Join(respParts, "; ")), e(st),
				))
			}
			b.WriteString(`</table>`)
			break
		}
	}
	return b.String()
}

func RenderCardPrintHTML(doc Document, names map[string]string) []byte {
	v := printView{doc: doc, names: names}
	var b strings.Builder
	b.WriteString(headBlock(v))
	b.WriteString(`<h1>КАРТОЧКА ДОКУМЕНТА</h1>`)
	b.WriteString(`<p><strong>` + e(doc.Title) + `</strong></p>`)

	b.WriteString(`<table>`)
	for _, pair := range cardRequisitePairs(v) {
		b.WriteString(`<tr><th style="width:36%">` + e(pair[0]) + `</th><td>` + e(pair[1]) + `</td></tr>`)
	}
	b.WriteString(`</table>`)

	if strings.TrimSpace(doc.Body) != "" {
		b.WriteString(`<p style="margin-top:14pt"><strong>Содержание документа:</strong></p>`)
		b.WriteString(`<div class="body">` + e(doc.Body) + `</div>`)
	}

	if protoHTML := renderProtocolDataHTML(v); protoHTML != "" {
		b.WriteString(protoHTML)
	}

	b.WriteString(`<p style="margin-top:14pt"><strong>Ход согласования и исполнения (маршрут):</strong></p>`)
	if len(doc.RoutePath) == 0 {
		b.WriteString(`<p>Этапы маршрута не заданы.</p>`)
	} else {
		b.WriteString(`<table><tr><th>№</th><th>Этап</th><th>Участник</th><th>Отметка</th><th>Дата</th><th>Комментарий</th></tr>`)
		for _, step := range doc.RoutePath {
			kindLabel := ruStepKind(step.Kind)
			if step.Caption != "" {
				kindLabel += " («" + step.Caption + "»)"
			}
			who := v.who(step.AssigneeUserID)
			if step.AssigneeUserID == "" && step.AssigneeRole != "" {
				who = "Роль: " + step.AssigneeRole
			}
			b.WriteString(fmt.Sprintf(
				`<tr><td>%d</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>`,
				step.OrderNo,
				e(kindLabel),
				e(who),
				e(stepCheckLabel(step)),
				e(stepDateLabel(step)),
				e(step.Comment),
			))
		}
		b.WriteString(`</table>`)
	}

	page := printPage("Карточка документа", doc.Title, b.String())
	return []byte(page)
}

func docxCell(text string, bold bool) string {
	bTag := ""
	if bold {
		bTag = `<w:b/>`
	}
	run := fmt.Sprintf(
		`<w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman" w:cs="Times New Roman"/>%s<w:sz w:val="22"/><w:szCs w:val="22"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r>`,
		bTag, docxEsc(blank(text)),
	)
	return `<w:tc><w:tcPr><w:tcBorders>` +
		`<w:top w:val="single" w:sz="4" w:space="0" w:color="000000"/>` +
		`<w:left w:val="single" w:sz="4" w:space="0" w:color="000000"/>` +
		`<w:bottom w:val="single" w:sz="4" w:space="0" w:color="000000"/>` +
		`<w:right w:val="single" w:sz="4" w:space="0" w:color="000000"/>` +
		`</w:tcBorders></w:tcPr><w:p><w:pPr><w:spacing w:before="40" w:after="40"/></w:pPr>` + run + `</w:p></w:tc>`
}

func RenderCardPrintDocx(doc Document, names map[string]string) []byte {
	v := printView{doc: doc, names: names}
	var parts []string
	parts = append(parts,
		docxP("center", 0, 40, docxRun(v.orgName(), 28, false)),
		docxP("center", 160, 160, docxRun("КАРТОЧКА ДОКУМЕНТА", 32, false)),
		docxP("", 0, 120, docxRun("№ "+v.reg()+" от "+v.when(), 26, false)),
		docxP("", 0, 160, docxRun(doc.Title, 28, false)),
	)

	var reqRows strings.Builder
	reqRows.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/></w:tblPr>`)
	for _, pair := range cardRequisitePairs(v) {
		reqRows.WriteString(`<w:tr>` + docxCell(pair[0], true) + docxCell(pair[1], false) + `</w:tr>`)
	}
	reqRows.WriteString(`</w:tbl>`)
	parts = append(parts, reqRows.String())

	if strings.TrimSpace(doc.Body) != "" {
		parts = append(parts, docxP("", 200, 80, docxRun("Содержание документа:", 26, false)))
		parts = append(parts, docxBody(doc.Body))
	}

	parts = append(parts, docxP("", 220, 80, docxRun("Ход согласования и исполнения (маршрут):", 26, false)))
	if len(doc.RoutePath) == 0 {
		parts = append(parts, docxP("", 0, 80, docxRun("Этапы маршрута не заданы.", 24, false)))
	} else {
		var routeTbl strings.Builder
		routeTbl.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/></w:tblPr>`)
		routeTbl.WriteString(`<w:tr>` +
			docxCell("№", true) +
			docxCell("Этап", true) +
			docxCell("Участник", true) +
			docxCell("Отметка", true) +
			docxCell("Дата", true) +
			docxCell("Комментарий", true) +
			`</w:tr>`)
		for _, step := range doc.RoutePath {
			kindLabel := ruStepKind(step.Kind)
			if step.Caption != "" {
				kindLabel += " (" + step.Caption + ")"
			}
			who := v.who(step.AssigneeUserID)
			if step.AssigneeUserID == "" && step.AssigneeRole != "" {
				who = "Роль: " + step.AssigneeRole
			}
			routeTbl.WriteString(`<w:tr>` +
				docxCell(strconv.Itoa(step.OrderNo), false) +
				docxCell(kindLabel, false) +
				docxCell(who, false) +
				docxCell(stepCheckLabel(step), false) +
				docxCell(stepDateLabel(step), false) +
				docxCell(firstNonEmpty(step.Comment, "—"), false) +
				`</w:tr>`)
		}
		routeTbl.WriteString(`</w:tbl>`)
		parts = append(parts, routeTbl.String())
	}

	return packDocx(strings.Join(parts, ""))
}
