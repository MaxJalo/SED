package store

import (
	"fmt"
	"strings"
)

func renderExactHRDocx(layout string, v printView) string {
	h := newHRFormView(v)
	switch layout {
	case "t1":
		return renderT1Docx(h)
	case "t5":
		return renderT5Docx(h)
	case "t8":
		return renderT8Docx(h)
	case "consent_pdn":
		return renderConsentPDNDocx(h)
	case "consent_spread":
		return renderConsentSpreadDocx(h)
	case "app_payslip":
		return renderAppPayslipDocx(h)
	case "app_bank":
		return renderAppBankDocx(h)
	case "nda":
		return renderNDADocx(h)
	case "military_f10":
		return renderMilitaryF10Docx(h)
	case "lna_sheet":
		return renderLNASheetDocx(h)
	default:
		return ""
	}
}

func dxRun(text string, hp int, bold, underline bool) string {
	var pr strings.Builder
	pr.WriteString(`<w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman" w:cs="Times New Roman"/>`)
	if bold {
		pr.WriteString(`<w:b/><w:bCs/>`)
	}
	if underline {
		pr.WriteString(`<w:u w:val="single"/>`)
	}
	fmt.Fprintf(&pr, `<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, hp, hp)
	return `<w:r><w:rPr>` + pr.String() + `</w:rPr><w:t xml:space="preserve">` + docxEsc(text) + `</w:t></w:r>`
}

func dxP(align string, before, after, firstLine int, runs string) string {
	var ppr strings.Builder
	fmt.Fprintf(&ppr, `<w:spacing w:before="%d" w:after="%d"/>`, before, after)
	if firstLine > 0 {
		fmt.Fprintf(&ppr, `<w:ind w:firstLine="%d"/>`, firstLine)
	}
	if align != "" {
		ppr.WriteString(`<w:jc w:val="` + align + `"/>`)
	}
	if runs == "" {
		runs = dxRun(" ", 20, false, false)
	}
	return `<w:p><w:pPr>` + ppr.String() + `</w:pPr>` + runs + `</w:p>`
}

func dxLineCap(val, caption, align string, hp int) string {
	txt := strings.TrimSpace(val)
	if txt == "" {
		txt = " "
	}
	jc := ""
	if align != "" {
		jc = `<w:jc w:val="` + align + `"/>`
	}
	out := `<w:p><w:pPr><w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="000000"/></w:pBdr><w:spacing w:before="40" w:after="0"/>` + jc + `</w:pPr>` + dxRun(txt, hp, false, false) + `</w:p>`
	if caption != "" {
		out += dxP("center", 0, 40, 0, dxRun(caption, 16, false, false))
	}
	return out
}

func dxFill(val string, pad int, hp int) string {
	txt := strings.TrimSpace(val)
	if txt == "" {
		txt = strings.Repeat("_", pad)
		return dxRun(txt, hp, false, false)
	}
	return dxRun(" "+txt+" ", hp, false, true)
}

func dxPageBreak() string {
	return `<w:p><w:r><w:br w:type="page"/></w:r></w:p>`
}

func dxTblOpen(bordered bool) string {
	bdr := `<w:tblBorders><w:top w:val="none"/><w:left w:val="none"/><w:bottom w:val="none"/><w:right w:val="none"/><w:insideH w:val="none"/><w:insideV w:val="none"/></w:tblBorders>`
	if bordered {
		bdr = `<w:tblBorders>` +
			`<w:top w:val="single" w:sz="4" w:space="0" w:color="000000"/>` +
			`<w:left w:val="single" w:sz="4" w:space="0" w:color="000000"/>` +
			`<w:bottom w:val="single" w:sz="4" w:space="0" w:color="000000"/>` +
			`<w:right w:val="single" w:sz="4" w:space="0" w:color="000000"/>` +
			`<w:insideH w:val="single" w:sz="4" w:space="0" w:color="000000"/>` +
			`<w:insideV w:val="single" w:sz="4" w:space="0" w:color="000000"/>` +
			`</w:tblBorders>`
	}
	return `<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/>` + bdr + `<w:tblCellMar><w:top w:w="40" w:type="dxa"/><w:left w:w="80" w:type="dxa"/><w:bottom w:w="40" w:type="dxa"/><w:right w:w="80" w:type="dxa"/></w:tblCellMar></w:tblPr>`
}

func dxCell(pct5000 int, content string) string {
	if content == "" {
		content = `<w:p/>`
	}
	return fmt.Sprintf(`<w:tc><w:tcPr><w:tcW w:w="%d" w:type="pct"/></w:tcPr>%s</w:tc>`, pct5000, content)
}

func dxCellSpan(pct5000, span int, vmerge, content string) string {
	if content == "" {
		content = `<w:p/>`
	}
	extra := ""
	if span > 1 {
		extra += fmt.Sprintf(`<w:gridSpan w:val="%d"/>`, span)
	}
	if vmerge == "restart" {
		extra += `<w:vMerge w:val="restart"/>`
	} else if vmerge == "cont" {
		extra += `<w:vMerge/>`
	}
	return fmt.Sprintf(`<w:tc><w:tcPr><w:tcW w:w="%d" w:type="pct"/>%s</w:tcPr>%s</w:tc>`, pct5000, extra, content)
}

func dxGoskomstatHead(formCode, okud, okpo, orgName string) string {
	stamp := dxP("right", 0, 0, 0, dxRun("Унифицированная форма № "+formCode, 17, false, false)) +
		dxP("right", 0, 0, 0, dxRun("Утверждена Постановлением Госкомстата", 17, false, false)) +
		dxP("right", 0, 60, 0, dxRun("России от 05.01.2004 № 1", 17, false, false))

	codesTbl := dxTblOpen(true) + `<w:tr>` +
		dxCell(2800, dxP("right", 0, 0, 0, dxRun(" ", 18, false, false))) +
		dxCell(2200, dxP("center", 0, 0, 0, dxRun("Код", 18, true, false))) +
		`</w:tr><w:tr>` +
		dxCell(2800, dxP("right", 0, 0, 0, dxRun("Форма по ОКУД", 18, false, false))) +
		dxCell(2200, dxP("center", 0, 0, 0, dxRun(okud, 18, true, false))) +
		`</w:tr><w:tr>` +
		dxCell(2800, dxP("right", 0, 0, 0, dxRun("по ОКПО", 18, false, false))) +
		dxCell(2200, dxP("center", 0, 0, 0, dxRun(blank(okpo), 18, false, false))) +
		`</w:tr></w:tbl>`

	row := dxTblOpen(false) + `<w:tr>` +
		dxCell(3500, dxLineCap(orgName, "наименование организации", "center", 22)) +
		dxCell(1500, codesTbl) +
		`</w:tr></w:tbl>`
	return stamp + row
}

func dxOrderTitleAndNum(subtitle, regNum, docDate string) string {
	numTbl := dxTblOpen(true) + `<w:tr>` +
		dxCell(2500, dxP("center", 0, 0, 0, dxRun("Номер документа", 18, true, false))) +
		dxCell(2500, dxP("center", 0, 0, 0, dxRun("Дата составления", 18, true, false))) +
		`</w:tr><w:tr>` +
		dxCell(2500, dxP("center", 0, 0, 0, dxRun(blank(regNum), 20, true, false))) +
		dxCell(2500, dxP("center", 0, 0, 0, dxRun(blank(docDate), 20, false, false))) +
		`</w:tr></w:tbl>`
	left := dxP("center", 40, 0, 0, dxRun("ПРИКАЗ", 26, true, false)) +
		dxP("center", 0, 0, 0, dxRun("(распоряжение)", 20, false, false)) +
		dxP("center", 0, 40, 0, dxRun(subtitle, 22, true, false))
	return dxTblOpen(false) + `<w:tr>` + dxCell(3000, left) + dxCell(2000, numTbl) + `</w:tr></w:tbl>`
}

func dxOrderPeriodRow(actionLabel, fromDate, toDate string) string {
	dtTbl := dxTblOpen(true) +
		`<w:tr>` + dxCell(1500, dxP("center", 0, 0, 0, dxRun("с", 20, false, false))) + dxCell(3500, dxP("center", 0, 0, 0, dxRun(blank(fromDate), 20, false, false))) + `</w:tr>` +
		`<w:tr>` + dxCell(1500, dxP("center", 0, 0, 0, dxRun("по", 20, false, false))) + dxCell(3500, dxP("center", 0, 0, 0, dxRun(blank(toDate), 20, false, false))) + `</w:tr></w:tbl>`
	return dxTblOpen(false) + `<w:tr>` +
		dxCell(3200, dxP("", 80, 0, 0, dxRun(actionLabel, 22, true, false))) +
		dxCell(1800, dtTbl) +
		`</w:tr></w:tbl>`
}

func dxOrderEmployeeRow(empName string) string {
	tabTbl := dxTblOpen(true) +
		`<w:tr>` + dxCell(5000, dxP("center", 0, 0, 0, dxRun("Табельный номер", 18, true, false))) + `</w:tr>` +
		`<w:tr>` + dxCell(5000, dxP("center", 0, 0, 0, dxRun(" ", 20, false, false))) + `</w:tr></w:tbl>`
	return dxTblOpen(false) + `<w:tr>` +
		dxCell(3700, dxLineCap(empName, "фамилия, имя, отчество", "center", 22)) +
		dxCell(1300, tabTbl) +
		`</w:tr></w:tbl>`
}

func dxOrderSignAndAck(directorPos, directorName string) string {
	signTbl := dxTblOpen(false) + `<w:tr>` +
		dxCell(1400, dxP("", 120, 0, 0, dxRun("Руководитель организации", 20, true, false))) +
		dxCell(1200, dxLineCap(directorPos, "должность", "center", 20)) +
		dxCell(1000, dxLineCap("", "личная подпись", "center", 20)) +
		dxCell(1400, dxLineCap(directorName, "расшифровка подписи", "center", 20)) +
		`</w:tr></w:tbl>`
	ackTbl := dxTblOpen(false) + `<w:tr>` +
		dxCell(2200, dxP("", 80, 0, 0, dxRun("С приказом (распоряжением) работник ознакомлен", 20, false, false))) +
		dxCell(1300, dxLineCap("", "личная подпись", "center", 20)) +
		dxCell(1500, dxP("right", 80, 0, 0, dxRun(`"____" ______________ 20___ г.`, 20, false, false))) +
		`</w:tr></w:tbl>`
	return signTbl + ackTbl
}

func renderT1Docx(h hrFormView) string {
	fromDate := h.periodStart
	if fromDate == "" {
		fromDate = h.docDate
	}
	basis := `Трудовой договор от "____" ______________ 20___ г. № ________`
	if h.bodyText != "" {
		basis = h.bodyText
	}
	return dxGoskomstatHead("Т-1", "0301001", "", h.orgShort) +
		dxOrderTitleAndNum("о приеме работника на работу", h.regNum, h.docDate) +
		dxOrderPeriodRow("Принять на работу", fromDate, h.periodEnd) +
		dxOrderEmployeeRow(h.empName) +
		dxLineCap("в "+strings.TrimSpace(h.empDept), "структурное подразделение", "center", 22) +
		dxLineCap(h.empPos, "должность (специальность, профессия), разряд, класс (категория) квалификации", "center", 22) +
		dxLineCap("", "условия приема на работу, характер работы", "center", 22) +
		dxP("", 60, 0, 0, dxRun("с тарифной ставкой (окладом) _____________ руб. ____ коп. (цифрами)", 20, false, false)) +
		dxP("", 40, 0, 0, dxRun("надбавкой _________________________________ руб. ____ коп.", 20, false, false)) +
		dxP("", 60, 40, 0, dxRun("с испытанием на срок ____________ месяца (ев)", 20, false, false)) +
		dxP("", 80, 20, 0, dxRun("Основание:", 20, true, false)) +
		dxP("", 0, 80, 0, dxRun(basis, 20, false, false)) +
		dxOrderSignAndAck(h.directorPos, h.directorName)
}

func renderT5Docx(h hrFormView) string {
	return dxLineCap(h.orgShort, "наименование организации", "center", 22) +
		dxOrderTitleAndNum("о переводе работника на другую работу", h.regNum, h.docDate) +
		dxOrderPeriodRow("Перевести на другую работу", h.periodStart, h.periodEnd) +
		dxOrderEmployeeRow(h.empName) +
		dxLineCap("", "вид перевода (постоянно, временно)", "center", 20) +
		dxP("", 60, 20, 0, dxRun("Прежнее место работы", 20, true, false)) +
		dxLineCap("", "структурное подразделение", "center", 20) +
		dxLineCap("", "должность (специальность, профессия), разряд, класс (категория) квалификации", "center", 20) +
		dxLineCap("", "причина перевода", "center", 20) +
		dxP("", 60, 20, 0, dxRun("Новое место работы", 20, true, false)) +
		dxLineCap(h.empDept, "структурное подразделение", "center", 20) +
		dxLineCap(h.empPos, "должность (специальность, профессия), разряд, класс (категория) квалификации", "center", 20) +
		dxP("", 60, 0, 0, dxRun("тарифная ставка (оклад) _____________ руб. ____ коп. (цифрами)", 20, false, false)) +
		dxP("", 40, 40, 0, dxRun("надбавка _________________________________________", 20, false, false)) +
		dxP("", 60, 20, 0, dxRun("Основание:", 20, true, false)) +
		dxP("", 0, 20, 0, dxRun(`Изменение к трудовому договору от "____" ______________ 20___ г. № ________`, 20, false, false)) +
		dxLineCap("другой документ: "+h.bodyText, "заявление, медицинское заключение и т.д.", "", 20) +
		dxOrderSignAndAck(h.directorPos, h.directorName)
}

func renderT8Docx(h hrFormView) string {
	dismissDate := `"____" ______________ 20___ г.`
	if h.periodStartQuot != "" {
		dismissDate = h.periodStartQuot
	}
	return dxGoskomstatHead("Т-8", "0301006", h.orgOKPO, h.orgShort) +
		dxOrderTitleAndNum("о прекращении (расторжении) трудового договора с работником (увольнении)", h.regNum, h.docDate) +
		dxP("", 80, 0, 0, dxRun(`Прекратить действие трудового договора от "____" ______________ 20___ г. № ________,`, 20, false, false)) +
		dxP("", 20, 0, 0, dxRun("уволить "+dismissDate, 20, false, false)) +
		dxP("", 0, 40, 0, dxRun("(ненужное зачеркнуть)", 16, false, false)) +
		dxOrderEmployeeRow(h.empName) +
		dxLineCap(h.empDept, "структурное подразделение", "center", 20) +
		dxLineCap(h.empPos, "должность (специальность, профессия), разряд, класс (категория) квалификации", "center", 20) +
		dxLineCap(h.bodyText, "основание прекращения (расторжения) трудового договора (увольнения), статья ТК РФ", "center", 20) +
		dxLineCap("Основание (документ, номер, дата): ", "заявление работника, служебная записка, медицинское заключение и т.д.", "", 20) +
		dxOrderSignAndAck(h.directorPos, h.directorName) +
		dxP("", 100, 0, 0, dxRun("Мотивированное мнение выборного профсоюзного органа в письменной форме", 18, false, false)) +
		dxP("", 0, 0, 0, dxRun(`(от "____" _______________ 20____ года № __________) рассмотрено`, 18, false, false))
}

func dxConsentTail(empName, yearMask string) string {
	var b strings.Builder
	b.WriteString(dxP("both", 80, 40, 0, dxRun("Даю согласие на обработку указанных персональных данных, как на материальных носителях (документах), так и в информационных системах Оператора в течение:", 20, false, false)))
	for i, it := range consentDurationItems {
		b.WriteString(dxP("both", 20, 20, 360, dxRun(fmt.Sprintf("%d. %s", i+1, it), 20, false, false)))
	}
	b.WriteString(dxP("both", 60, 40, 0, dxRun(`Настоящее согласие в любой его части может быть отозвано путем направления письменного заявления на адрес: 344068, г.Ростов-на-Дону, а/я 797 ООО НПО «Организация». Для оперативного исключения последующей обработки персональных данных данный отзыв также необходимо направить по электронной почте: kadr@turbo-don.ru`, 20, false, false)))
	b.WriteString(dxP("both", 40, 80, 0, dxRun("Обязуюсь сообщать в трехдневный срок об изменении местожительства, контактных телефонов, паспортных, документных и иных персональных данных. Об ответственности за достоверность представленных персональных сведений предупрежден(а).", 20, false, false)))
	b.WriteString(dxTblOpen(false) + `<w:tr>` +
		dxCell(1900, dxLineCap(empName, "(Ф.И.О. субъекта)", "center", 20)) +
		dxCell(1600, dxLineCap("", "(подпись субъекта)", "center", 20)) +
		dxCell(1500, dxP("right", 40, 0, 0, dxRun(`«_______»_________________ `+yearMask+` г.`, 20, false, false))) +
		`</w:tr></w:tbl>`)
	return b.String()
}

func renderConsentPDNDocx(h hrFormView) string {
	var b strings.Builder
	b.WriteString(dxP("center", 0, 0, 0, dxRun("СОГЛАСИЕ", 24, true, false)))
	b.WriteString(dxP("center", 0, 120, 0, dxRun("НА ПОЛУЧЕНИЕ И ОБРАБОТКУ ПЕРСОНАЛЬНЫХ ДАННЫХ", 24, true, false)))
	b.WriteString(dxP("both", 40, 40, 0, dxRun("Я, ", 20, false, false)+dxFill(h.empName, 55, 20)+dxRun(", (фамилия, имя, отчество)", 20, false, false)))
	b.WriteString(dxP("both", 20, 0, 0, dxRun("паспорт серии __________ № _________________, выдан ____________________________________________", 20, false, false)))
	b.WriteString(dxLineCap("", "(дата, кем выдан)", "center", 20))
	b.WriteString(dxP("both", 60, 60, 0, dxRun(
		`(далее Субъект), разрешаю уполномоченным должностным лицам `+h.orgShort+
			`, ОГРН `+h.orgOGRN+`, ИНН `+h.orgINN+`, адрес (место нахождения): `+h.orgAddress+
			` (далее Оператор), в связи с заключением трудового договора, обрабатывать и передавать, в целях обеспечения соблюдения в отношении меня законодательства Российской Федерации в сфере трудовых и непосредственно связанных с ними отношений (налоговый, статистический учет, страховое, пенсионное и медицинское обеспечение, миграционный и воинский учет, исполнительное производство по судебным решениям, предоставление льгот и гарантий, обеспечение безопасных условий труда), а также разрешаю обрабатывать, в том числе: принимать, а также хранить, систематизировать, уточнять (обновлять, изменять), комбинировать, блокировать, распространять, уничтожать следующие мои персональные данные в целях соблюдения всех необходимых процедур/этапов/действий в процессе трудовых отношений:`,
		20, false, false)))
	for i, it := range consentPDNItems {
		b.WriteString(dxP("both", 10, 10, 360, dxRun(fmt.Sprintf("%d. %s", i+1, it), 19, false, false)))
	}
	b.WriteString(dxConsentTail(h.empName, "202__"))
	return b.String()
}

func renderConsentSpreadDocx(h hrFormView) string {
	addr := "Москва г, вн.тер.г. Мещанский, Щепкина ул, дом 47, строение 1, офис V, ком. 11."
	if v := strings.TrimSpace(h.orgAddress); v != "" && !strings.HasPrefix(v, "346815,") {
		addr = v
	}
	var b strings.Builder
	rightHead := dxLineCap(h.orgFull, "(полное и сокращенное (при наличии) наименование оператора)", "center", 18) +
		dxP("", 20, 20, 0, dxRun("адрес: "+addr, 18, false, false)) +
		dxP("", 0, 40, 0, dxRun("ОГРН "+h.orgOGRN+", ИНН "+h.orgINN, 18, false, false)) +
		dxLineCap("от "+h.empName, "(Ф.И.О. субъекта персональных данных)", "", 18) +
		dxP("", 20, 0, 0, dxRun("Контактные данные:", 18, false, false)) +
		dxP("", 0, 0, 0, dxRun("телефон: _________________________________________,", 18, false, false)) +
		dxP("", 0, 0, 0, dxRun("адрес электронной почты: __________________________", 18, false, false)) +
		dxP("", 0, 40, 0, dxRun("или почтовый адрес: _______________________________", 18, false, false))
	b.WriteString(dxTblOpen(false) + `<w:tr>` + dxCell(1800, `<w:p/>`) + dxCell(3200, rightHead) + `</w:tr></w:tbl>`)

	b.WriteString(dxP("center", 80, 0, 0, dxRun("Согласие", 22, true, false)))
	b.WriteString(dxP("center", 0, 0, 0, dxRun("на обработку персональных данных,", 22, true, false)))
	b.WriteString(dxP("center", 0, 80, 0, dxRun("разрешенных субъектом персональных данных для распространения", 22, true, false)))

	b.WriteString(dxP("both", 40, 40, 0,
		dxRun("Я ", 19, false, false)+dxFill(h.empName, 40, 19)+
			dxRun(` (Ф.И.О полностью), являясь субъектом персональных данных, руководствуясь ст. 10.1 Федерального закона от 27.07.2006 N 152-ФЗ "О персональных данных", заявляю о согласии на распространение (действия, направленные на раскрытие персональных данных неопределенному кругу лиц) оператором - `, 19, false, false)+
			dxFill(h.orgShort, 35, 19)+dxRun(" (наименование) с целью:", 19, false, false)))

	for i, g := range consentSpreadGoals {
		b.WriteString(dxP("both", 10, 10, 360, dxRun(fmt.Sprintf("%d. %s", i+1, g), 18, false, false)))
	}
	b.WriteString(dxP("both", 40, 40, 0, dxRun("Следующих моих персональных данных, с учетом указанных ниже запретов и условий распространения:", 19, false, false)))

	b.WriteString(dxTblOpen(true) + `<w:tr>` +
		dxCell(650, dxP("center", 0, 0, 0, dxRun("Категория персональных данных", 16, true, false))) +
		dxCell(950, dxP("center", 0, 0, 0, dxRun("Перечень персональных данных", 16, true, false))) +
		dxCell(600, dxP("center", 0, 0, 0, dxRun("Разрешение к распространению (да/нет)", 16, true, false))) +
		dxCell(850, dxP("center", 0, 0, 0, dxRun("Данные могут передаваться только по внутренней сети оператора, обеспечивающей доступ к информации лишь для строго определенных сотрудников", 15, true, false))) +
		dxCell(750, dxP("center", 0, 0, 0, dxRun("Данные могут передаваться с использованием информационно-телекоммуникационных сетей", 15, true, false))) +
		dxCell(600, dxP("center", 0, 0, 0, dxRun("Запрет на передачу полученных персональных данных", 15, true, false))) +
		dxCell(600, dxP("center", 0, 0, 0, dxRun("Другие условия и запреты", 15, true, false))) +
		`</w:tr>`)
	for i, r := range consentSpreadRows {
		b.WriteString(`<w:tr>`)
		if i == 0 {
			b.WriteString(dxCellSpan(650, 1, "restart", dxP("", 0, 0, 0, dxRun("Общие", 17, false, false))))
		} else if r.category == "" {
			b.WriteString(dxCellSpan(650, 1, "cont", `<w:p/>`))
		} else {
			b.WriteString(dxCell(650, dxP("", 0, 0, 0, dxRun(r.category, 17, false, false))))
		}
		b.WriteString(dxCell(950, dxP("", 0, 0, 0, dxRun(r.item, 17, false, false))))
		b.WriteString(dxCell(600, `<w:p/>`) + dxCell(850, `<w:p/>`) + dxCell(750, `<w:p/>`) + dxCell(600, `<w:p/>`) + dxCell(600, `<w:p/>`))
		b.WriteString(`</w:tr>`)
	}
	b.WriteString(`</w:tbl>`)

	b.WriteString(dxP("both", 60, 40, 0, dxRun("Сведения об информационных ресурсах оператора, посредством которых будет осуществляться предоставление доступа неограниченному кругу лиц и иные действия с персональными данными субъекта персональных данных:", 18, false, false)))
	b.WriteString(dxTblOpen(true) + `<w:tr>` +
		dxCell(2200, dxP("center", 0, 0, 0, dxRun("Информационный ресурс (адрес, состоящий из наименования протокола (http или https), сервера (www), домена, имени каталога на сервере и имя файла веб-страницы)", 16, true, false))) +
		dxCell(2800, dxP("center", 0, 0, 0, dxRun("Действия с персональными данными", 16, true, false))) +
		`</w:tr>`)
	for _, res := range consentSpreadResources {
		b.WriteString(`<w:tr>` +
			dxCell(2200, dxP("", 0, 0, 0, dxRun(res[0], 17, false, false))) +
			dxCell(2800, dxP("", 0, 0, 0, dxRun(res[1], 17, false, false))) +
			`</w:tr>`)
	}
	b.WriteString(`</w:tbl>`)
	b.WriteString(dxConsentTail(h.empName, "20___"))
	return b.String()
}

func renderAppPayslipDocx(h hrFormView) string {
	dirLine := h.directorName
	if dirLine == "" {
		dirLine = "А.Е. Донцовой"
	}
	deptPos := strings.TrimSpace(strings.Trim(h.empDept+", "+h.empPos, ", "))
	right := dxP("", 0, 0, 0, dxRun(h.directorToPos, 26, false, false)) +
		dxP("", 0, 0, 0, dxRun(h.orgShort, 26, false, false)) +
		dxP("", 0, 80, 0, dxRun(dirLine, 26, false, false)) +
		dxLineCap(h.empName, "Ф.И.О.", "center", 24) +
		dxLineCap(deptPos, "Подразделение, должность", "center", 24)
	head := dxTblOpen(false) + `<w:tr>` + dxCell(2400, `<w:p/>`) + dxCell(2600, right) + `</w:tr></w:tbl>`
	return head +
		dxP("center", 360, 240, 0, dxRun("Заявление", 28, true, false)) +
		dxP("both", 40, 80, 709, dxRun("В соответствии со статьей 136 ТК РФ прошу направлять расчетные листки о моей заработной плате посредством электронной почты на электронный адрес ", 26, false, false)+dxFill(h.bodyText, 26, 26)) +
		dxP("both", 40, 60, 0, dxRun("От получения расчетного листка на бумажном носителе отказываюсь.", 26, false, false)) +
		dxP("both", 40, 60, 0, dxRun("В случае изменения адреса электронной почты обязуюсь сообщить работодателю новый адрес.", 26, false, false)) +
		dxP("both", 40, 240, 0, dxRun("Даю свое согласие на обработку моих персональных данных.", 26, false, false)) +
		dxTblOpen(false) + `<w:tr>` +
		dxCell(2700, dxP("", 120, 0, 0, dxRun("«____» _________________ 202__ г.", 24, false, false))) +
		dxCell(2300, dxLineCap("", "Подпись", "center", 24)) +
		`</w:tr></w:tbl>`
}

func dxBankApplicantHead(h hrFormView) string {
	dirLine := h.directorName
	if dirLine == "" {
		dirLine = "А.Е. Донцовой"
	}
	right := dxP("", 0, 0, 0, dxRun(h.directorToPos, 22, false, false)) +
		dxP("", 0, 0, 0, dxRun(h.orgShort, 22, false, false)) +
		dxP("", 0, 60, 0, dxRun(dirLine, 22, false, false)) +
		dxLineCap("от "+h.empName, "(фамилия, имя, отчество)", "", 22) +
		dxLineCap("зарегистрированного по адресу: ", "(адрес регистрации указывается с почтовым индексом)", "", 22) +
		dxLineCap("", "", "", 22) +
		dxP("", 20, 0, 0, dxRun("паспорт серия, номер ____________________", 22, false, false)) +
		dxLineCap("выдан ", "(дата выдачи и наименование органа, выдавшего документ)", "", 22)
	return dxTblOpen(false) + `<w:tr>` + dxCell(2100, `<w:p/>`) + dxCell(2900, right) + `</w:tr></w:tbl>`
}

func renderAppBankDocx(h hrFormView) string {
	var b strings.Builder
	b.WriteString(dxBankApplicantHead(h))
	b.WriteString(dxP("center", 220, 160, 0, dxRun("З А Я В Л Е Н И Е", 24, true, false)))
	b.WriteString(dxP("both", 40, 80, 709, dxRun("На основании статьи 136 ТК РФ прошу Вас производить перечисление моей заработной платы ________________________________________________ на банковскую карту по следующим реквизитам:", 22, false, false)))
	if h.bodyText != "" {
		b.WriteString(dxP("", 20, 40, 0, dxRun("Указанные реквизиты: "+h.bodyText, 22, false, false)))
	}
	b.WriteString(dxP("", 20, 20, 0, dxRun("Банк ______________________________________", 22, false, false)))
	b.WriteString(dxP("", 20, 20, 0, dxRun("р/с, ___________________________________________", 22, false, false)))
	b.WriteString(dxP("", 20, 20, 0, dxRun("к/с ____________________________________________", 22, false, false)))
	b.WriteString(dxP("", 20, 120, 0, dxRun("БИК ___________________________________________", 22, false, false)))
	b.WriteString(dxTblOpen(false) + `<w:tr>` +
		dxCell(2700, dxP("", 80, 0, 0, dxRun(`"___"________________ 202___ г.`, 22, false, false))) +
		dxCell(2300, dxLineCap("", "(подпись)", "center", 22)) +
		`</w:tr></w:tbl>`)

	b.WriteString(dxPageBreak())
	b.WriteString(dxBankApplicantHead(h))
	b.WriteString(dxP("center", 180, 120, 0, dxRun("Даю согласие", 24, true, false)))
	b.WriteString(dxP("both", 40, 60, 0, dxRun(
		h.orgShort+`, ОГРН `+h.orgOGRN+`, ИНН `+h.orgINN+
			`, адрес (место нахождения): Ростовская область, Мясниковский район, 1-ый км трассы Ростов-Новошахтинск, здание 6/8 (далее Оператор), для перечисления заработной платы ____________________________ на мой расчетный счет, и на предоставление и обработку в ____________________________________________________ следующих моих персональных данных:`,
		22, false, false)))
	for _, it := range bankConsentPDNItems {
		b.WriteString(dxP("both", 15, 15, 360, dxRun("- "+it, 22, false, false)))
	}
	b.WriteString(dxP("both", 80, 120, 0, dxRun("Настоящее согласие действительно в течение периода трудовых отношений.", 22, false, false)))
	b.WriteString(dxTblOpen(false) + `<w:tr>` +
		dxCell(2700, dxP("", 80, 0, 0, dxRun(`"___"________________ 202___ г.`, 22, false, false))) +
		dxCell(2300, dxLineCap("", "(подпись)", "center", 22)) +
		`</w:tr></w:tbl>`)
	return b.String()
}

func renderNDADocx(h hrFormView) string {
	basis := h.authorityBasis
	if basis == "" {
		basis = "Устава"
	}
	dirFull := strings.TrimSpace(h.directorPos + " " + h.directorName)
	empLine := h.empName
	if empLine == "" {
		empLine = "____________________________________________"
	} else if h.empPos != "" {
		empLine += ", " + h.empPos
	}
	var b strings.Builder
	b.WriteString(dxP("center", 0, 0, 0, dxRun("СОГЛАШЕНИЕ", 24, true, false)))
	b.WriteString(dxP("center", 0, 0, 0, dxRun("о неразглашении коммерческой тайны", 22, true, false)))
	b.WriteString(dxP("center", 0, 100, 0, dxRun("(иной тайны и конфиденциальной информации)", 22, true, false)))
	b.WriteString(dxTblOpen(false) + `<w:tr>` +
		dxCell(2500, dxP("", 0, 0, 0, dxRun("Мясниковский район,", 20, false, false))+dxP("", 0, 60, 0, dxRun("Ростовская область", 20, false, false))) +
		dxCell(2500, dxP("right", 0, 60, 0, dxRun(h.docDate+" г.", 20, false, false))) +
		`</w:tr></w:tbl>`)
	b.WriteString(dxP("both", 40, 40, 567, dxRun(
		h.orgFull+" ("+h.orgShort+`), именуемое в дальнейшем «Работодатель», в лице `+dirFull+`, действующей(его) на основании `+basis+`, с одной стороны, и `+empLine+`, именуемый "Работник", с другой стороны, заключили настоящее соглашение о нижеследующем:`,
		19, false, false)))
	for _, p := range ndaParagraphsBeforeBullets {
		b.WriteString(dxP("both", 20, 20, 567, dxRun(p, 19, false, false)))
	}
	for _, it := range ndaClause5Bullets {
		b.WriteString(dxP("both", 15, 15, 360, dxRun("- "+it, 19, false, false)))
	}
	for _, p := range ndaParagraphsAfterBullets {
		b.WriteString(dxP("both", 20, 20, 567, dxRun(p, 19, false, false)))
	}
	dirSignName := h.directorName
	if dirSignName == "" {
		dirSignName = "А.Е. Донцова"
	}
	leftCol := dxP("", 0, 20, 0, dxRun("Работодатель: "+h.orgShort, 18, true, false)) +
		dxP("", 0, 10, 0, dxRun("Адрес: "+h.orgAddress, 18, false, false)) +
		dxP("", 0, 10, 0, dxRun("ИНН: "+h.orgINN+", КПП: "+h.orgKPP, 18, false, false)) +
		dxP("", 0, 10, 0, dxRun("Р/с "+h.orgRS, 18, false, false)) +
		dxP("", 0, 10, 0, dxRun("в "+h.orgBank, 18, false, false)) +
		dxP("", 0, 10, 0, dxRun("К/с "+h.orgKS, 18, false, false)) +
		dxP("", 0, 80, 0, dxRun("БИК "+h.orgBIK, 18, false, false)) +
		dxP("", 60, 0, 0, dxRun("__________________ ("+dirSignName+")", 18, false, false)) +
		dxP("", 0, 0, 0, dxRun("подпись", 16, false, false))

	rightCol := dxP("", 0, 20, 0, dxRun("Работник: "+h.empName, 18, true, false)) +
		dxP("", 0, 10, 0, dxRun("Паспорт: серия ________ № ____________,", 18, false, false)) +
		dxP("", 0, 10, 0, dxRun("выдан ____________________________________", 18, false, false)) +
		dxP("", 0, 80, 0, dxRun("Адрес регистрации: ________________________", 18, false, false)) +
		dxP("", 60, 0, 0, dxRun("_____________________ (_____________________)", 18, false, false)) +
		dxP("", 0, 0, 0, dxRun("подпись                               ФИО", 16, false, false))

	b.WriteString(dxTblOpen(true) + `<w:tr>` + dxCell(2500, leftCol) + dxCell(2500, rightCol) + `</w:tr></w:tbl>`)
	b.WriteString(dxP("", 120, 0, 0, dxRun("Второй экземпляр соглашения получил (а) ______________________ «___» ___________ 20__ г.", 19, false, false)))
	return b.String()
}

func renderMilitaryF10Docx(h hrFormView) string {
	var b strings.Builder
	b.WriteString(dxP("right", 0, 0, 0, dxRun("Приложение № 22", 17, false, false)))
	b.WriteString(dxP("right", 0, 40, 0, dxRun("к Инструкции (пп. 31 – 34)", 17, false, false)))
	b.WriteString(dxTblOpen(false) + `<w:tr>` +
		dxCell(2500, dxP("", 0, 20, 0, dxRun("Формат 210 × 297 мм", 18, false, false))) +
		dxCell(2500, dxP("right", 0, 20, 0, dxRun("Форма № 10", 18, true, false))) +
		`</w:tr></w:tbl>`)
	b.WriteString(dxP("center", 20, 20, 0, dxRun("Лицевая сторона", 18, false, false)))
	b.WriteString(dxP("center", 20, 0, 0, dxRun("КАРТОЧКА", 22, true, false)))
	b.WriteString(dxP("center", 0, 20, 0, dxRun("гражданина, подлежащего воинскому учету в", 20, true, false)))
	b.WriteString(dxLineCap(strings.ToUpper(h.orgFull), "(наименование организации)", "center", 18))

	b.WriteString(dxTblOpen(true) +
		`<w:tr>` + dxCell(1800, dxP("", 0, 0, 0, dxRun("Сверка с документами воинского учета", 17, false, false))) +
		dxCell(3200, dxLineCap("", "(дата, подпись, инициал имени, фамилия лица, проводившего сверку)", "center", 17)) + `</w:tr>` +
		`<w:tr>` + dxCell(1800, dxP("", 0, 0, 0, dxRun("Сверка с военным комиссариатом", 17, false, false))) +
		dxCell(3200, dxLineCap("", "(дата, подпись, инициал имени, фамилия лица, проводившего сверку, или номер исходящего письма со списком для сверки)", "center", 17)) + `</w:tr></w:tbl>`)

	b.WriteString(dxP("center", 60, 40, 0, dxRun("I. Общие сведения", 20, true, false)))
	b.WriteString(dxTblOpen(true) +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("1. Фамилия", 18, false, false))) + dxCell(3400, dxP("", 0, 0, 0, dxRun(blank(h.empLast), 18, true, false))) + `</w:tr>` +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("Имя", 18, false, false))) + dxCell(3400, dxP("", 0, 0, 0, dxRun(blank(h.empFirst), 18, true, false))) + `</w:tr>` +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("Отчество (при наличии)", 18, false, false))) + dxCell(3400, dxP("", 0, 0, 0, dxRun(blank(h.empMiddle), 18, true, false))) + `</w:tr>` +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("2. Дата рождения", 18, false, false))) + dxCell(3400, `<w:p/>`) + `</w:tr>` +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("3. Место рождения", 18, false, false))) + dxCell(3400, `<w:p/>`) + `</w:tr>` +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("4. Образование", 18, false, false))) +
		dxCell(3400, dxP("", 0, 0, 0, dxRun("(уровень образования, наименование образовательной организации, квалификация, специальность, серия и номер диплома, год окончания)", 16, false, false))) + `</w:tr>` +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("5. Профессия", 18, false, false))) + dxCell(3400, dxP("", 0, 0, 0, dxRun("основная ___________________ дополнительная ___________________", 17, false, false))) + `</w:tr>` +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("6. Семейное положение", 18, false, false))) + dxCell(3400, dxP("", 0, 0, 0, dxRun("(холост, женат, разведен)", 16, false, false))) + `</w:tr>` +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("7. Состав семьи", 18, false, false))) + dxCell(3400, dxP("", 0, 0, 0, dxRun("(степень родства — фамилия, имя, отчество (при наличии), год рождения)", 16, false, false))+dxLineCap("", "", "", 17)+dxLineCap("", "", "", 17)) + `</w:tr>` +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("8. Знание иностранных языков", 18, false, false))) + dxCell(3400, dxP("", 0, 0, 0, dxRun("(наименование, степень знания)", 16, false, false))) + `</w:tr>` +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("9. Паспорт", 18, false, false))) + dxCell(3400, dxP("", 0, 0, 0, dxRun("серия ________ номер ____________ дата выдачи ____________ кем выдан ________________________", 17, false, false))) + `</w:tr>` +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("10. Водительское удостоверение", 18, false, false))) + dxCell(3400, dxP("", 0, 0, 0, dxRun("серия ________ номер ____________ категории ТС ________ дата выдачи ____________", 17, false, false))) + `</w:tr>` +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("11. Адрес места жительства (места пребывания)", 18, false, false))) + dxCell(3400, dxLineCap("", "(в соответствии с регистрацией, дата регистрации)", "", 17)+dxLineCap("", "(фактический, дата начала проживания)", "", 17)) + `</w:tr>` +
		`<w:tr>` + dxCell(1600, dxP("", 0, 0, 0, dxRun("12. Номера телефонов", 18, false, false))) + dxCell(3400, dxP("", 0, 0, 0, dxRun("рабочий ______________________ сотовый ______________________", 17, false, false))) + `</w:tr></w:tbl>`)

	b.WriteString(dxPageBreak())
	b.WriteString(dxP("center", 20, 20, 0, dxRun("Оборотная сторона", 18, false, false)))
	b.WriteString(dxP("center", 20, 40, 0, dxRun("II. Сведения о воинском учете", 20, true, false)))
	b.WriteString(dxTblOpen(true))
	for _, it := range militarySection2Items {
		b.WriteString(`<w:tr>` + dxCell(2600, dxP("", 0, 0, 0, dxRun(it, 17, false, false))) + dxCell(2400, `<w:p/>`) + `</w:tr>`)
	}
	b.WriteString(`</w:tbl>`)

	b.WriteString(dxP("center", 60, 20, 0, dxRun("III. Дополнительные сведения", 20, true, false)))
	b.WriteString(dxLineCap(h.bodyText, "", "", 18) + dxLineCap("", "", "", 18) + dxLineCap("", "", "", 18))

	b.WriteString(dxP("center", 60, 20, 0, dxRun("IV. Сведения о приеме и увольнении (переводе)", 20, true, false)))
	b.WriteString(dxTblOpen(true) + `<w:tr>` +
		dxCell(1150, dxP("center", 0, 0, 0, dxRun("Дата и номер приказа (распоряжения)", 16, true, false))) +
		dxCell(1550, dxP("center", 0, 0, 0, dxRun("Наименование должности, на которую принят (переведен) или с которой уволен", 16, true, false))) +
		dxCell(1200, dxP("center", 0, 0, 0, dxRun("В какой военный комиссариат направлены сведения", 16, true, false))) +
		dxCell(1100, dxP("center", 0, 0, 0, dxRun("Дата и исходящий номер сведений гражданина", 16, true, false))) +
		`</w:tr><w:tr>` +
		dxCell(1150, dxP("center", 0, 0, 0, dxRun("1", 16, false, false))) +
		dxCell(1550, dxP("center", 0, 0, 0, dxRun("2", 16, false, false))) +
		dxCell(1200, dxP("center", 0, 0, 0, dxRun("3", 16, false, false))) +
		dxCell(1100, dxP("center", 0, 0, 0, dxRun("4", 16, false, false))) +
		`</w:tr><w:tr>` +
		dxCell(1150, `<w:p/>`) + dxCell(1550, dxP("", 0, 0, 0, dxRun(blank(h.empPos), 17, false, false))) + dxCell(1200, `<w:p/>`) + dxCell(1100, `<w:p/>`) +
		`</w:tr>`)
	for i := 0; i < 3; i++ {
		b.WriteString(`<w:tr>` + dxCell(1150, `<w:p/>`) + dxCell(1550, `<w:p/>`) + dxCell(1200, `<w:p/>`) + dxCell(1100, `<w:p/>`) + `</w:tr>`)
	}
	b.WriteString(`</w:tbl>`)

	b.WriteString(dxTblOpen(false) +
		`<w:tr>` + dxCell(1800, dxP("", 60, 0, 0, dxRun("Работник, осуществляющий воинский учет", 17, false, false))) +
		dxCell(1100, dxLineCap("", "(должность)", "center", 17)) +
		dxCell(900, dxLineCap("", "(подпись)", "center", 17)) +
		dxCell(1200, dxLineCap("", "(расшифровка подписи)", "center", 17)) + `</w:tr>` +
		`<w:tr>` + dxCell(1800, dxP("", 60, 0, 0, dxRun("Гражданин, подлежащий воинскому учету", 17, false, false))) +
		dxCell(1100, `<w:p/>`) +
		dxCell(900, dxLineCap("", "(подпись)", "center", 17)) +
		dxCell(1200, dxLineCap(h.empName, "(расшифровка подписи)", "center", 17)) + `</w:tr></w:tbl>`)
	b.WriteString(dxP("", 40, 40, 0, dxRun(h.docDateQuoted, 18, false, false)))
	b.WriteString(dxTblOpen(false) + `<w:tr>` +
		dxCell(1400, dxP("", 40, 0, 0, dxRun("Отметка о снятии с воинского учета", 17, false, false))) +
		dxCell(1000, dxLineCap("", "(дата)", "center", 17)) +
		dxCell(1200, dxLineCap("", "(причина)", "center", 17)) +
		dxCell(1400, dxLineCap("", "(подпись работника, осуществляющего воинский учет)", "center", 17)) +
		`</w:tr></w:tbl>`)
	return b.String()
}

func renderLNASheetDocx(h hrFormView) string {
	var b strings.Builder
	b.WriteString(dxP("center", 0, 20, 0, dxRun("ЛИСТ ОЗНАКОМЛЕНИЯ С ЛОКАЛЬНО-НОРМАТИВНЫМИ АКТАМИ", 24, true, false)))
	b.WriteString(dxP("center", 0, 100, 0, dxRun("("+h.orgShort+")", 22, true, false)))
	b.WriteString(dxP("", 40, 20, 0, dxRun("До подписания трудового договора гражданин ", 22, false, false)+dxFill(h.empName, 36, 22)))
	b.WriteString(dxP("", 0, 80, 0, dxRun("ознакомился со следующими документами:", 22, false, false)))
	b.WriteString(dxTblOpen(true) + `<w:tr>` +
		dxCell(3100, dxP("center", 0, 0, 0, dxRun("Наименование локального нормативного акта", 20, true, false))) +
		dxCell(950, dxP("center", 0, 0, 0, dxRun("Дата ознакомления", 20, true, false))) +
		dxCell(950, dxP("center", 0, 0, 0, dxRun("Подпись", 20, true, false))) +
		`</w:tr>`)
	for _, title := range lnaSheetDocumentTitles {
		b.WriteString(`<w:tr>` +
			dxCell(3100, dxP("", 20, 20, 0, dxRun(title, 20, false, false))) +
			dxCell(950, `<w:p/>`) +
			dxCell(950, `<w:p/>`) +
			`</w:tr>`)
	}
	b.WriteString(`</w:tbl>`)
	return b.String()
}
