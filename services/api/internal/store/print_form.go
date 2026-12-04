package store

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"
)

const (
	PrintReady    = "ready"
	PrintExternal = "external"
	PrintAbsent   = "absent"
)

// PrintForm — бланк вида документа.
// Источники сверены с обследованием PayDox (бланки Word там отложены, файлов шаблонов нет)
// и с границей ТЗ: расчётные формы 1С в СЭД не переносятся. Унифицированные бланки
// заложены по открытой структуре, без копирования макета из конфигурации 1С.
type PrintForm struct {
	Status string
	Name   string
	Source string
	Note   string
	layout string
}

func PrintFormFor(typeCode string) PrintForm {
	if form, ok := printForms[typeCode]; ok {
		return form
	}
	return PrintForm{
		Status: PrintAbsent,
		Source: "не найдено",
		Note:   "Для этого вида бланк не найден ни в обследовании PayDox, ни среди форм, которые СЭД имеет право печатать.",
	}
}

func printReady(name, source, layout string) PrintForm {
	return PrintForm{
		Status: PrintReady,
		Name:   name,
		Source: source,
		layout: layout,
		Note:   "Бланк заложен в СЭД. Файла шаблона PayDox и выгрузки макета 1С на диске нет.",
	}
}

func printExternal(name, note string) PrintForm {
	return PrintForm{Status: PrintExternal, Name: name, Source: "1С", Note: note}
}

func printAbsent(note string) PrintForm {
	return PrintForm{Status: PrintAbsent, Source: "нет бланка", Note: note}
}

var printForms = map[string]PrintForm{
	"исходящий":                      printFromGeneral("Письмо (форма 34-18)", "Бланк письма НПО с новым юр.адресом от 23.11.2021 1.doc", "npo_letter"),
	"служебная_записка":              printReady("Служебная записка", "ГОСТ Р 7.0.97-2016", "memo"),
	"приказ":                         printFromGeneral("Приказ", "Приказ НПО.docx", "npo_order"),
	"распоряжение":                   printFromGeneral("Распоряжение (форма 34-17)", "Распоряжение НПО.docx", "npo_disposition"),
	"протокол":                       printReady("Протокол", "ГОСТ Р 7.0.97-2016", "protocol"),
	"акт":                            printReady("Акт", "ГОСТ Р 7.0.97-2016", "act"),
	"приказ_прием":                   printReady("Приказ о приёме (Т-1)", "унифицированная форма Т-1 (ОКУД 0301001)", "t1"),
	"приказ_перевод":                 printReady("Приказ о переводе (Т-5)", "действующая форма предприятия (Т-5)", "t5"),
	"приказ_отпуск":                  printReady("Приказ об отпуске (Т-6)", "унифицированная форма Т-6", "personnel"),
	"приказ_командировка":            printReady("Приказ о командировке (Т-9)", "унифицированная форма Т-9", "personnel"),
	"приказ_увольнение":              printReady("Приказ об увольнении (Т-8)", "унифицированная форма Т-8 (ОКУД 0301006)", "t8"),
	"приказ_поощрение":               printReady("Приказ о поощрении (Т-11)", "унифицированная форма Т-11", "personnel"),
	"приказ_взыскание":               printReady("Приказ о взыскании", "приказ по ГОСТ Р 7.0.97-2016", "order"),
	"приказ_отгул_выходной":          printReady("Приказ о дне отдыха", "приказ по ГОСТ Р 7.0.97-2016", "order"),
	"приказ_отгул_без_сохранения":    printReady("Приказ об отпуске без сохранения зарплаты (Т-6)", "унифицированная форма Т-6", "personnel"),
	"заявление_отпуск":               printReady("Заявление на отпуск", "кадровое заявление", "application"),
	"заявление_отгул_выходной":       printReady("Заявление на день отдыха", "кадровое заявление", "application"),
	"заявление_отгул_без_сохранения": printReady("Заявление на отпуск без сохранения зарплаты", "кадровое заявление", "application"),
	"заявление_увольнение":           printReady("Заявление на увольнение", "кадровое заявление", "application"),
	"заявление_иное":                 printReady("Заявление", "кадровое заявление", "application"),
	"заявление_расчетный_листок":     printReady("Заявление о направлении расчётных листков на e-mail", "действующая форма предприятия (ст. 136 ТК РФ)", "app_payslip"),
	"заявление_банк":                 printReady("Заявление о перечислении зарплаты в банк", "действующая форма предприятия (ст. 136 ТК РФ)", "app_bank"),
	"трудовой_договор":               printReady("Трудовой договор", "реквизиты ст. 57 ТК РФ", "contract"),
	"кадровое_допсоглашение":         printReady("Дополнительное соглашение к трудовому договору", "реквизиты ст. 57 ТК РФ", "contract"),
	"соглашение_конфиденциальность":  printReady("Соглашение о неразглашении коммерческой тайны", "действующая форма предприятия (NDA)", "nda"),
	"стд_р":        printReady("Сведения о трудовой деятельности (СТД-Р)", "форма СТД-Р", "stdr"),
	"согласие_пдн": printReady("Согласие на получение и обработку персональных данных", "действующая форма предприятия (ст. 9 152-ФЗ)", "consent_pdn"),
	"согласие_распространение_пдн": printReady("Согласие на распространение персональных данных", "действующая форма предприятия (ст. 10.1 152-ФЗ)", "consent_spread"),
	"лист_ознакомления_лна":        printReady("Лист ознакомления с локально-нормативными актами", "действующая форма предприятия", "lna_sheet"),
	"штатное_расписание":           printReady("Штатное расписание (Т-3)", "унифицированная форма Т-3", "tabledoc"),
	"график_отпусков":              printReady("График отпусков (Т-7)", "унифицированная форма Т-7", "tabledoc"),
	"медосмотр":                    printReady("Направление на медосмотр", "направление по приказу Минздрава № 29н", "medical"),
	"несчастный_случай":            printReady("Акт о несчастном случае (Н-1)", "форма Н-1", "accident"),
	"воинский_учет":                printReady("Карточка гражданина, подлежащего воинскому учёту (Форма № 10)", "Приложение № 22 к Инструкции (пп. 31–34)", "military_f10"),
	"расчетный_листок":             printExternal("Расчётный листок", "Расчётный листок печатает 1С. По ТЗ расчёт зарплаты в СЭД не переносится."),
	"табель":                       printExternal("Табель (Т-13)", "Унифицированная форма Т-13 ведётся в 1С. Расчётный табель в СЭД не дублируется."),
	"счет":                         printExternal("Счёт на оплату", "Печатная форма счёта остаётся в 1С. В обследовании PayDox отдельного бланка счёта нет."),
	"входящий":                     printAbsent("Входящий — чужой документ. Своего бланка у предприятия для него нет."),
	"поручение":                    printAbsent("Поручение — задача Оркестратора. Бумажного бланка в PayDox и 1С нет."),
	"заявка":                       printAbsent("Заявка в службу. Отдельного бланка в обследовании PayDox и в выгрузке 1С нет."),
	"договор":                      printAbsent("В PayDox файл договора прикладывает автор. Готового бланка в обследовании нет."),
	"допсоглашение":                printAbsent("Дополнительное соглашение прикладывается файлом. Готового бланка в обследовании нет."),
	"лна":                          printAbsent("Локальный акт — текст документа, а не унифицированный бланк."),
	"тз":                           printAbsent("Техническое задание пишется текстом. Унифицированного бланка нет."),
	"ткп":                          printAbsent("Технико-коммерческое предложение пишется текстом. Унифицированного бланка нет."),
	"личное_дело":                  printAbsent("Личное дело — папка документов, отдельного бланка нет."),
	"пвтр":                         printAbsent("ПВТР — текст локального акта, не бланк."),
	"положение_пдн":                printAbsent("Положение — текст локального акта, не бланк."),
	"положение_оплата":             printAbsent("Положение об оплате — текст локального акта, не бланк."),
	"коллективный_договор":         printAbsent("Коллективный договор — текст соглашения, унифицированного бланка нет."),
	"график_сменности":             printAbsent("График сменности составляют текстом. Унифицированной формы нет."),
	"книга_трудовых_книжек":        printAbsent("Книга учёта — журнал, а не бланк карточки. Макета в PayDox и 1С нет."),
	"журнал_трудовых_договоров":    printAbsent("Журнал учёта ведётся книгой. Отдельного бланка карточки нет."),
	"инструкция_от":                printAbsent("Инструкция по охране труда — текст, не бланк."),
	"соут":                         printAbsent("Документы СОУТ прикладываются файлом. Бланка в обследовании нет."),
	"журнал_инструктажей":          printAbsent("Журнал инструктажей — книга учёта. Макета в PayDox и 1С нет."),
	"график_запуска":               printFromFolder("План-график запуска проектов", "1. План -график запуска проектов по подразделению шаблон.xlt", "tabledoc"),
	"распоряжение_о_начале":        printFromFolder("Распоряжение о начале планирования", "2. Распоряжение о начале планирования.doc", "order"),
	"приказ_о_начале":              printFromFolder("Приказ о запуске проекта", "5. Приказ о запуске проекта.doc", "order"),
	"приказ_об_изменении":          printFromFolder("Приказ об изменении сроков и бюджета", "8. Приказ на изменение сроков-бюджета, приостановке.doc", "order"),
	"акт_проекта":                  printFromFolder("Акт выполненных работ по проекту", "10. Акт выполненных работ new.docx", "act"),
	"бддс":                         printFromFolder("График движения денежных средств", "4. График ДДС (прил Г).xlsx", "tabledoc"),
	"заключение_фс":                printAbsent("Отдельного бланка заключения финансовой службы в папке Шаблоны нет. Карточка печатается текстом."),
}

func printFromGeneral(name, file, layout string) PrintForm {
	return PrintForm{
		Status: PrintReady,
		Name:   name,
		Source: "Шаблоны общего/" + file,
		Note:   "Бланк взят из папки Шаблоны общего. Каждое поле бланка заполняется в карточке.",
		layout: layout,
	}
}

func printFromFolder(name, file, layout string) PrintForm {
	return PrintForm{
		Status: PrintReady,
		Name:   name,
		Source: "Шаблоны/" + file,
		Note:   "Бланк взят из папки Шаблоны. Поля карточки печатаются на этой форме.",
		layout: layout,
	}
}

func (s *Store) BuildPrintFormHTML(ctx context.Context, actor Actor, docID string, names map[string]string) ([]byte, error) {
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
	return RenderPrintFormHTML(doc, names)
}

func RenderPrintFormHTML(doc Document, names map[string]string) ([]byte, error) {
	form := PrintFormFor(doc.TypeCode)
	if form.Status != PrintReady {
		return nil, fmt.Errorf("%w: %s", ErrInvalid, form.Note)
	}
	body := renderPrintBody(form, printView{doc: doc, names: names})
	page := printPageOpts(form.Name, doc.Title, body, isExactHRFormLayout(form.layout))
	return []byte(page), nil
}

type printView struct {
	doc   Document
	names map[string]string
}

func (v printView) who(id string) string {
	if strings.TrimSpace(id) == "" {
		return "____________________"
	}
	name, position, _, _ := v.whoParts(id)
	if name == "" {
		if label := strings.TrimSpace(v.names[id]); label != "" {
			return label
		}
		return id
	}
	if position != "" {
		return name + " (" + position + ")"
	}
	return name
}

func (v printView) orgName() string {
	if v.doc.OrgSnapshot != nil {
		if name := strings.TrimSpace(v.doc.OrgSnapshot.ShortName); name != "" {
			return name
		}
		if name := strings.TrimSpace(v.doc.OrgSnapshot.FullName); name != "" {
			return name
		}
	}
	if v.doc.OrganizationCode != "" {
		return v.doc.OrganizationCode
	}
	return "Организация"
}

func (v printView) orgDetails() string {
	if v.doc.OrgSnapshot == nil {
		return ""
	}
	p := v.doc.OrgSnapshot
	parts := []string{}
	if p.LegalAddress != "" {
		parts = append(parts, p.LegalAddress)
	}
	if p.INN != "" {
		parts = append(parts, "ИНН "+p.INN)
	}
	if p.KPP != "" {
		parts = append(parts, "КПП "+p.KPP)
	}
	if p.OGRN != "" {
		parts = append(parts, "ОГРН "+p.OGRN)
	}
	if p.Phone != "" {
		parts = append(parts, p.Phone)
	}
	if p.Email != "" {
		parts = append(parts, p.Email)
	}
	return strings.Join(parts, ", ")
}

func (v printView) director() string {
	if v.doc.OrgSnapshot == nil {
		return "____________________"
	}
	p := v.doc.OrgSnapshot
	name := strings.TrimSpace(p.DirectorName)
	if name == "" {
		name = v.who(p.DirectorUserID)
	}
	pos := strings.TrimSpace(p.DirectorPosition)
	if pos == "" {
		pos = "Руководитель"
	}
	if name == "" || name == "____________________" {
		return pos
	}
	return pos + " " + name
}

func (v printView) reg() string {
	if v.doc.RegNumber != nil && strings.TrimSpace(*v.doc.RegNumber) != "" {
		return *v.doc.RegNumber
	}
	return "________"
}

func (v printView) when() string {
	if v.doc.RegDate != nil && !v.doc.RegDate.IsZero() {
		return v.doc.RegDate.Format("02.01.2006")
	}
	if !v.doc.CreatedAt.IsZero() {
		return v.doc.CreatedAt.Format("02.01.2006")
	}
	return time.Now().Format("02.01.2006")
}

func (v printView) period() string {
	start, end := "", ""
	if v.doc.PeriodStart != nil {
		start = ruDate(*v.doc.PeriodStart)
	}
	if v.doc.PeriodEnd != nil {
		end = ruDate(*v.doc.PeriodEnd)
	}
	if start != "" && end != "" {
		return start + " — " + end
	}
	if start != "" {
		return start
	}
	return "____________________"
}

func ruDate(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if t, err := time.Parse("2006-01-02", value); err == nil {
		return t.Format("02.01.2006")
	}
	return value
}

func e(value string) string {
	if strings.TrimSpace(value) == "" {
		return "—"
	}
	return html.EscapeString(value)
}

func printPage(formName, title, body string) string {
	return printPageOpts(formName, title, body, false)
}

func printPageOpts(formName, title, body string, omitFooterNote bool) string {
	footer := `<p class="note">Лист согласования печатается отдельно и подпись на этом бланке не заменяет отметку в карточке.</p>`
	if omitFooterNote {
		footer = ""
	}
	return `<!DOCTYPE html>
<html lang="ru"><head><meta charset="utf-8"><title>` + e(formName+" — "+title) + `</title>
<style>
@page { size: A4; margin: 15mm 15mm 15mm 25mm; }
html, body { margin: 0; padding: 0; }
body { font-family: "Times New Roman", Times, serif; color: #111; font-size: 14pt; line-height: 1.15; }
.page { box-sizing: border-box; width: 210mm; min-height: 297mm; padding: 15mm 15mm 15mm 25mm; }
h1 { text-align: center; font-size: 16pt; letter-spacing: .04em; margin: 16pt 0 12pt; }
.org { text-align: center; font-size: 14pt; font-weight: 700; margin: 0; }
.details { text-align: center; font-size: 12pt; margin: 4pt 0 0; }
.rule { border-top: 1.5px solid #111; margin: 8pt 0 12pt; }
.meta { display: flex; justify-content: space-between; gap: 16px; margin: 0 0 12pt; }
.right { margin-left: 50%; }
.body { white-space: pre-wrap; margin: 12pt 0; text-align: justify; text-indent: 1.25cm; }
.sign { margin-top: 28pt; display: flex; justify-content: space-between; gap: 24px; }
table { width: 100%; border-collapse: collapse; margin-top: 8pt; font-size: 12pt; }
td, th { border: 1px solid #111; padding: 4pt 6pt; vertical-align: top; text-align: left; }
.note { font-size: 10pt; color: #444; margin-top: 24pt; }
.app-to { margin-left: 46%; font-size: 14pt; line-height: 1.2; }
.app-line { border-bottom: 1px solid #111; min-height: 1.2em; }
.app-cap { font-size: 9pt; text-align: center; margin: 0 0 6pt; }
.app-title { text-align: center; font-size: 14pt; font-weight: 400; letter-spacing: 0; margin: 28pt 0 18pt; }
.app-signs { margin-top: 36pt; }
.app-ul { display: inline-block; min-width: 32mm; margin-right: 12mm; border-bottom: 1px solid #111; }
.app-row { margin: 28pt 0 0; }
.app-fill { display: inline-block; min-width: 55mm; border-bottom: 1px solid #111; }
.hr-doc { font-size: 11pt; line-height: 1.2; }
.hr-doc-sm { font-size: 10pt; line-height: 1.15; }
.hr-stamp { text-align: right; font-size: 8.5pt; line-height: 1.15; margin-bottom: 4pt; }
.hr-line { border-bottom: 1px solid #111; min-height: 1.15em; text-align: center; padding: 0 4pt; }
.hr-line-left { border-bottom: 1px solid #111; min-height: 1.15em; text-align: left; padding: 0 4pt; }
.hr-cap { font-size: 8pt; text-align: center; margin: 1pt 0 4pt; color: #111; }
.hr-inl { display: inline-block; border-bottom: 1px solid #111; min-width: 35mm; padding: 0 3pt; text-align: center; }
.hr-tbl { width: 100%; border-collapse: collapse; font-size: 10pt; margin: 4pt 0; }
.hr-tbl td, .hr-tbl th { border: 1px solid #111; padding: 3pt 4pt; vertical-align: middle; }
.hr-nobdr, .hr-nobdr > tbody > tr > td { border: none !important; padding: 1pt 2pt; vertical-align: bottom; }
.hr-center { text-align: center; }
.hr-right { text-align: right; }
.hr-just { text-align: justify; }
.hr-bold { font-weight: 700; }
.hr-break { page-break-before: always; break-before: page; margin-top: 18pt; padding-top: 12pt; border-top: 1px dashed #aaa; }
@media print {
  .page { width: auto; min-height: 0; padding: 0; }
  .hr-break { border-top: none; margin-top: 0; padding-top: 0; }
}
@media screen {
  body { background: #d5d8de; }
  .page { margin: 16px auto; background: #fff; box-shadow: 0 10px 28px rgba(20, 21, 31, 0.18); }
}
</style></head><body><article class="page">
` + body + footer + `
</article></body></html>`
}

func renderPrintBody(form PrintForm, v printView) string {
	if isExactHRFormLayout(form.layout) {
		return renderExactHRBody(form.layout, v)
	}
	switch form.layout {
	case "letter":
		return letterBody(v, "исходящее письмо")
	case "npo_letter":
		return npoLetterBody(v)
	case "npo_order":
		return npoOrderBody(v, "ПРИКАЗ", "ПРИКАЗЫВАЮ:", "")
	case "npo_disposition":
		return npoOrderBody(v, "РАСПОРЯЖЕНИЕ", "РАСПОРЯЖАЮСЬ:", "Форма 34-17")
	case "memo":
		return letterBody(v, "служебная записка")
	case "order":
		return orderBody(v, form.Name)
	case "protocol":
		return protocolBody(v)
	case "act":
		return actBody(v)
	case "personnel":
		return personnelBody(v, form.Name)
	case "application":
		return applicationBody(v)
	case "contract":
		return contractBody(v, form.Name)
	case "stdr":
		return stdrBody(v)
	case "consent":
		return consentBody(v)
	case "tabledoc":
		return tableDocBody(v, form.Name)
	case "medical":
		return medicalBody(v)
	case "accident":
		return accidentBody(v)
	default:
		return orderBody(v, form.Name)
	}
}

func headBlock(v printView) string {
	details := v.orgDetails()
	block := `<p class="org">` + e(v.orgName()) + `</p>`
	if details != "" {
		block += `<p class="details">` + e(details) + `</p>`
	}
	block += `<div class="rule"></div><p class="meta"><span>№ ` + e(v.reg()) + `</span><span>` + e(v.when()) + `</span></p>`
	return block
}

const npoPlaceDefault = "Ростовская обл., Мясниковский м.р-н, Краснокрымское с.п."

func pictureText(doc Document, key string) string {
	if doc.ProtocolData == nil {
		return ""
	}
	raw, ok := doc.ProtocolData["picture"]
	if !ok || raw == nil {
		return ""
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return ""
	}
	return strings.TrimSpace(strVal(m[key]))
}

func npoShown(value, blank string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return blank
	}
	return html.EscapeString(value)
}

func npoDate(v printView) string {
	raw := pictureText(v.doc, "npo_date")
	if raw != "" {
		if t, err := time.Parse("2006-01-02", raw); err == nil {
			return t.Format("02.01.2006")
		}
		return html.EscapeString(raw)
	}
	return v.when()
}

func npoQuoted(title string) string {
	title = strings.TrimSpace(title)
	title = strings.Trim(title, "«»\"")
	if title == "" {
		return "«________________________________»"
	}
	return "«" + html.EscapeString(title) + "»"
}

func npoLetterBody(v printView) string {
	pos := pictureText(v.doc, "npo_sign_pos")
	name := pictureText(v.doc, "npo_sign_name")
	if pos == "" && name == "" {
		pos = "Директор"
	}
	pos2 := pictureText(v.doc, "npo_sign2_pos")
	name2 := pictureText(v.doc, "npo_sign2_name")
	execPos := pictureText(v.doc, "npo_exec_pos")
	execName := pictureText(v.doc, "npo_exec_name")
	if execName == "" {
		execName = strings.TrimSpace(v.who(v.doc.AuthorUserID))
		if execName == "____________________" {
			execName = ""
		}
	}
	title := strings.TrimSpace(v.doc.Title)
	titleLine := ""
	if title != "" {
		titleLine = `<p><strong>` + html.EscapeString(title) + `</strong></p>`
	}
	return `<p class="hr-right">Форма 34-18</p>
<p class="org">` + e(v.orgName()) + `</p>
<p class="details">` + npoShown(v.orgDetails(), "") + `</p>
<p class="meta"><span>Исх № ` + e(v.reg()) + `</span><span>от ` + npoDate(v) + `</span></p>
<div class="right">
<div>` + npoShown(pictureText(v.doc, "npo_addr_pos"), "______________________________") + `</div>
<div>` + npoShown(pictureText(v.doc, "npo_addr_org"), "______________________________") + `</div>
<div>` + npoShown(pictureText(v.doc, "npo_addr_name"), "______________________________") + `</div>
</div>
` + titleLine + `
<div class="body">` + npoShown(v.doc.Body, "") + `</div>
<div class="sign"><div>` + npoShown(pos, "Должность") + ` ` + e(v.orgName()) + `</div><div>__________ ` + npoShown(name, "") + `</div></div>
<div class="sign"><div>` + npoShown(pos2, "Должность") + `</div><div>__________ ` + npoShown(name2, "") + `</div></div>
<p>М.П.</p>
<p>Исполнитель: ` + npoShown(execPos, "____________________") + `</p>
<p>` + npoShown(execName, "____________________") + `</p>
<p>Тел.: ` + npoShown(pictureText(v.doc, "npo_exec_phone"), "____________________") + `</p>`
}

func npoOrderBody(v printView, kind, verb, formCode string) string {
	place := pictureText(v.doc, "npo_place")
	if place == "" {
		place = npoPlaceDefault
	}
	pos := pictureText(v.doc, "npo_sign_pos")
	name := pictureText(v.doc, "npo_sign_name")
	if pos == "" {
		pos = "Директор"
	}
	formLine := ""
	if formCode != "" {
		formLine = `<p class="hr-right">` + html.EscapeString(formCode) + `</p>`
	}
	responsible := pictureText(v.doc, "npo_responsible")
	responsibleLine := ""
	if responsible != "" || formCode != "" {
		responsibleLine = `<p>Ответственный: ` + npoShown(responsible, "____________________") + `</p>`
	}
	agreed := pictureText(v.doc, "npo_agreed")
	agreedLine := ""
	if formCode == "" {
		agreedLine = `<p>Согласовано ` + npoShown(agreed, "____________________") + `</p>`
	}
	effective := pictureText(v.doc, "npo_effective")
	effectiveLine := ""
	if formCode == "" {
		if effective == "" {
			effective = "Настоящий приказ вступает в силу со дня подписания и подлежит исполнению в установленном порядке."
		}
		effectiveLine = `<div class="body">` + html.EscapeString(effective) + `</div>`
	}
	return formLine + `<p class="org">` + e(v.orgName()) + `</p>
<h1>` + kind + `</h1>
<p class="meta"><span>` + npoDate(v) + `</span><span>№ ` + e(v.reg()) + `</span></p>
<p class="details">` + html.EscapeString(place) + `</p>
<div class="rule"></div>
<p style="text-align:center"><strong>` + npoQuoted(v.doc.Title) + `</strong></p>
<div class="body">` + npoShown(pictureText(v.doc, "npo_preamble"), "") + `</div>
<p style="text-align:center"><strong>` + verb + `</strong></p>
<div class="body">` + npoShown(v.doc.Body, "") + `</div>
` + responsibleLine + `
<p>Контроль за исполнением возложить на ` + npoShown(pictureText(v.doc, "npo_control"), "____________________") + `.</p>
` + effectiveLine + `
<div class="sign"><div>` + html.EscapeString(pos) + `</div><div>` + npoShown(name, "____________________") + `</div></div>
` + agreedLine
}

func letterBody(v printView, kind string) string {
	return headBlock(v) + `
<p class="right">Кому: ` + e(v.who(v.doc.AddresseeUserID)) + `</p>
<h1>` + e(strings.ToUpper(kind)) + `</h1>
<p><strong>` + e(v.doc.Title) + `</strong></p>
<div class="body">` + e(v.doc.Body) + `</div>
<div class="sign"><div>` + e(v.director()) + `</div><div>Подпись __________</div></div>
<p>Исп. ` + e(v.who(v.doc.AuthorUserID)) + `</p>`
}

func orderBody(v printView, name string) string {
	return headBlock(v) + `
<h1>` + e(strings.ToUpper(name)) + `</h1>
<p><strong>` + e(v.doc.Title) + `</strong></p>
<p>Срок / период: ` + e(v.period()) + `</p>
<p>Работник: ` + e(v.who(v.doc.AddresseeUserID)) + `</p>
<div class="body">` + e(v.doc.Body) + `</div>
<div class="sign"><div>` + e(v.director()) + `</div><div>Подпись __________</div></div>
<p>С документом ознакомлен: ` + e(v.who(v.doc.AddresseeUserID)) + ` __________</p>`
}

func protocolBody(v printView) string {
	extra := renderProtocolDataHTML(v)
	return headBlock(v) + `
<h1>ПРОТОКОЛ</h1>
<p><strong>` + e(v.doc.Title) + `</strong></p>
<p>Председатель / секретарь: ` + e(v.who(v.doc.AuthorUserID)) + `</p>
<div class="body">` + e(v.doc.Body) + `</div>` + extra + `
<div class="sign"><div>Председатель __________</div><div>Секретарь __________</div></div>`
}

func actBody(v printView) string {
	party := strings.TrimSpace(v.doc.CounterpartyName)
	if v.doc.CounterpartyINN != "" {
		if party != "" {
			party += ", ИНН " + v.doc.CounterpartyINN
		} else {
			party = "ИНН " + v.doc.CounterpartyINN
		}
	}
	return headBlock(v) + `
<h1>АКТ</h1>
<p><strong>` + e(v.doc.Title) + `</strong></p>
<p>Контрагент: ` + e(party) + `</p>
<div class="body">` + e(v.doc.Body) + `</div>
<div class="sign"><div>` + e(v.director()) + `</div><div>Подпись __________</div></div>`
}

func personnelBody(v printView, name string) string {
	return headBlock(v) + `
<h1>` + e(strings.ToUpper(name)) + `</h1>
<table>
<tr><th>Работник</th><td>` + e(v.who(v.doc.AddresseeUserID)) + `</td></tr>
<tr><th>Содержание</th><td>` + e(v.doc.Title) + `</td></tr>
<tr><th>Период</th><td>` + e(v.period()) + `</td></tr>
<tr><th>Основание</th><td>` + e(v.doc.Body) + `</td></tr>
</table>
<div class="sign"><div>` + e(v.director()) + `</div><div>Подпись __________</div></div>
<p>С приказом ознакомлен: ` + e(v.who(v.doc.AddresseeUserID)) + ` __________</p>`
}

type applicationSheet struct {
	role, org, directorName, employee, position, department string
	standardLine, periodLine, authorBody, manager           string
}

func (v printView) applicationSheet() applicationSheet {
	standardLine := strings.TrimSpace(v.doc.Title)
	period := v.period()
	periodLine := ""
	if period != "" && period != "____________________" {
		periodLine = "Период: " + period + "."
	}
	authorBody := strings.TrimSpace(v.doc.Body)
	employeeID := v.doc.AddresseeUserID
	if employeeID == "" {
		employeeID = v.doc.AuthorUserID
	}
	name, position, department, managerID := v.whoParts(employeeID)
	managerName, _, _, _ := v.whoParts(managerID)
	role := "Директору"
	directorName := ""
	if v.doc.OrgSnapshot != nil {
		if pos := strings.TrimSpace(v.doc.OrgSnapshot.DirectorPosition); pos != "" && !strings.EqualFold(pos, "директор") {
			role = pos
		}
		directorName = strings.TrimSpace(v.doc.OrgSnapshot.DirectorName)
	}
	if directorName == "" {
		directorName = v.director()
	}
	return applicationSheet{
		role: role, org: v.orgName(), directorName: directorName,
		employee: name, position: position, department: department,
		standardLine: standardLine, periodLine: periodLine, authorBody: authorBody,
		manager: managerName,
	}
}

func applicationBody(v printView) string {
	sheet := v.applicationSheet()
	managerName := sheet.manager
	if strings.TrimSpace(managerName) == "" {
		managerName = "\u00a0"
	}
	line := func(value string) string {
		if strings.TrimSpace(value) == "" {
			value = "\u00a0"
		}
		return `<div class="app-line">` + e(value) + `</div>`
	}
	var bodyParts strings.Builder
	if sheet.standardLine != "" {
		bodyParts.WriteString(`<div class="body">` + e(sheet.standardLine) + `</div>`)
	}
	if sheet.periodLine != "" {
		bodyParts.WriteString(`<div class="body">` + e(sheet.periodLine) + `</div>`)
	}
	if sheet.authorBody != "" {
		bodyParts.WriteString(`<div class="body">` + e(sheet.authorBody) + `</div>`)
	}
	return `<div class="app-to">
<div>` + e(sheet.role) + `</div>
<div>` + e(sheet.org) + `</div>
<div>` + e(sheet.directorName) + `</div>
` + line(sheet.employee) + `
<div class="app-cap">Ф.И.О.</div>
` + line(sheet.department) + `
` + line(sheet.position) + `
<div class="app-cap">Подразделение, должность</div>
</div>
<h1 class="app-title">Заявление</h1>
` + bodyParts.String() + `
<div class="app-signs"><span class="app-ul">Подпись</span><span class="app-ul">Дата</span></div>
<p class="app-row">Замещающий сотрудник: <span class="app-fill">&nbsp;</span></p>
<p class="app-row">Руководитель подразделения: <span class="app-fill">` + e(managerName) + `</span></p>
<p class="app-row">Не возражаю,</p>
<div class="app-signs"><span class="app-ul">Подпись</span><span class="app-ul">Дата</span></div>`
}

func (v printView) whoParts(id string) (name, position, department, managerID string) {
	label := ""
	if strings.TrimSpace(id) != "" {
		label = v.names[id]
	}
	parts := strings.Split(label, "\t")
	if len(parts) > 0 {
		name = strings.TrimSpace(parts[0])
	}
	if len(parts) > 1 {
		position = strings.TrimSpace(parts[1])
	}
	if len(parts) > 2 {
		department = strings.TrimSpace(parts[2])
	}
	if len(parts) > 3 {
		managerID = strings.TrimSpace(parts[3])
	}
	if len(parts) == 1 {
		if i := strings.LastIndex(name, " ("); i > 0 && strings.HasSuffix(name, ")") {
			position = strings.TrimSuffix(name[i+2:], ")")
			name = strings.TrimSpace(name[:i])
		}
	}
	return name, position, department, managerID
}

func contractBody(v printView, name string) string {
	basis := "устава"
	if v.doc.OrgSnapshot != nil && strings.TrimSpace(v.doc.OrgSnapshot.AuthorityBasis) != "" {
		basis = v.doc.OrgSnapshot.AuthorityBasis
	}
	return headBlock(v) + `
<h1>` + e(strings.ToUpper(name)) + `</h1>
<p>` + e(v.orgName()) + ` в лице ` + e(v.director()) + `, действующего на основании ` + e(basis) + `, и работник ` + e(v.who(v.doc.AddresseeUserID)) + `.</p>
<p><strong>` + e(v.doc.Title) + `</strong></p>
<div class="body">` + e(v.doc.Body) + `</div>
<div class="sign"><div>Работодатель __________</div><div>Работник __________</div></div>`
}

func stdrBody(v printView) string {
	return headBlock(v) + `
<h1>СВЕДЕНИЯ О ТРУДОВОЙ ДЕЯТЕЛЬНОСТИ, ПРЕДОСТАВЛЯЕМЫЕ РАБОТНИКУ РАБОТОДАТЕЛЕМ (СТД-Р)</h1>
<table>
<tr><th>Работник</th><td>` + e(v.who(v.doc.AddresseeUserID)) + `</td></tr>
<tr><th>Работодатель</th><td>` + e(v.orgName()) + `</td></tr>
<tr><th>Сведения</th><td>` + e(v.doc.Title) + `</td></tr>
<tr><th>Содержание</th><td>` + e(v.doc.Body) + `</td></tr>
</table>
<div class="sign"><div>` + e(v.director()) + `</div><div>Подпись __________</div></div>`
}

func consentBody(v printView) string {
	return headBlock(v) + `
<h1>СОГЛАСИЕ НА ОБРАБОТКУ ПЕРСОНАЛЬНЫХ ДАННЫХ</h1>
<p>Я, ` + e(v.who(v.doc.AddresseeUserID)) + `, даю ` + e(v.orgName()) + ` согласие на обработку моих персональных данных в целях кадрового учёта.</p>
<div class="body">` + e(v.doc.Body) + `</div>
<div class="sign"><div>Субъект данных __________</div><div>` + e(v.when()) + `</div></div>`
}

func tableDocBody(v printView, name string) string {
	return headBlock(v) + `
<h1>` + e(strings.ToUpper(name)) + `</h1>
<p><strong>` + e(v.doc.Title) + `</strong></p>
<p>Период: ` + e(v.period()) + `</p>
<div class="body">` + e(v.doc.Body) + `</div>
<div class="sign"><div>` + e(v.director()) + `</div><div>Подпись __________</div></div>`
}

func medicalBody(v printView) string {
	return headBlock(v) + `
<h1>НАПРАВЛЕНИЕ НА МЕДИЦИНСКИЙ ОСМОТР</h1>
<table>
<tr><th>Работник</th><td>` + e(v.who(v.doc.AddresseeUserID)) + `</td></tr>
<tr><th>Работодатель</th><td>` + e(v.orgName()) + `</td></tr>
<tr><th>Основание</th><td>` + e(v.doc.Title) + `</td></tr>
<tr><th>Факторы и виды работ</th><td>` + e(v.doc.Body) + `</td></tr>
</table>
<div class="sign"><div>` + e(v.director()) + `</div><div>Подпись __________</div></div>`
}

func accidentBody(v printView) string {
	return headBlock(v) + `
<h1>АКТ О НЕСЧАСТНОМ СЛУЧАЕ НА ПРОИЗВОДСТВЕ (ФОРМА Н-1)</h1>
<table>
<tr><th>Пострадавший</th><td>` + e(v.who(v.doc.AddresseeUserID)) + `</td></tr>
<tr><th>Работодатель</th><td>` + e(v.orgName()) + `</td></tr>
<tr><th>Кратко</th><td>` + e(v.doc.Title) + `</td></tr>
<tr><th>Обстоятельства</th><td>` + e(v.doc.Body) + `</td></tr>
</table>
<div class="sign"><div>Председатель комиссии __________</div><div>Члены комиссии __________</div></div>`
}
