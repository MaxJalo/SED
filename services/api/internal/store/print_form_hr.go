package store

import (
	"fmt"
	"html"
	"strings"
	"time"
)

func isExactHRFormLayout(layout string) bool {
	switch layout {
	case "t1", "t5", "t8", "consent_pdn", "consent_spread",
		"app_payslip", "app_bank", "nda", "military_f10", "lna_sheet":
		return true
	default:
		return false
	}
}

var ruMonthsGenitive = [...]string{
	"", "января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря",
}

func ruQuotedDateStr(isoOrDate string) string {
	isoOrDate = strings.TrimSpace(isoOrDate)
	if isoOrDate == "" {
		return ""
	}
	if t, err := time.Parse("2006-01-02", isoOrDate); err == nil {
		return fmt.Sprintf(`"%02d" %s %d г.`, t.Day(), ruMonthsGenitive[t.Month()], t.Year())
	}
	if t, err := time.Parse("02.01.2006", isoOrDate); err == nil {
		return fmt.Sprintf(`"%02d" %s %d г.`, t.Day(), ruMonthsGenitive[t.Month()], t.Year())
	}
	return isoOrDate
}

type hrFormView struct {
	orgShort        string
	orgFull         string
	orgINN          string
	orgKPP          string
	orgOGRN         string
	orgAddress      string
	orgBank         string
	orgRS           string
	orgKS           string
	orgBIK          string
	orgOKPO         string
	directorPos     string
	directorToPos   string
	directorName    string
	authorityBasis  string
	regNum          string
	docDate         string
	docDateQuoted   string
	periodStart     string
	periodStartQuot string
	periodEnd       string
	empName         string
	empLast         string
	empFirst        string
	empMiddle       string
	empPos          string
	empDept         string
	bodyText        string
}

func newHRFormView(v printView) hrFormView {
	const (
		defShort = `ООО НПО «Организация»`
		defFull  = `Общество с ограниченной ответственностью научно-производственное объединение «Организация»`
		defOGRN  = "1036141003865"
		defINN   = "6141021685"
		defAddr  = "346815, Ростовская область, Мясниковский м.р-н, с.п. Краснокрымское, автодорога Ростов-на-Дону - Новошахтинск тер, 1-й км, зд. 6/8"
	)

	h := hrFormView{
		orgShort:      defShort,
		orgFull:       defFull,
		orgINN:        defINN,
		orgOGRN:       defOGRN,
		orgAddress:    defAddr,
		orgOKPO:       "70670506",
		directorPos:   "Директор",
		directorToPos: "Директору",
		docDate:       v.when(),
		bodyText:      strings.TrimSpace(v.doc.Body),
	}

	if v.doc.OrgSnapshot != nil {
		p := v.doc.OrgSnapshot
		if s := strings.TrimSpace(p.ShortName); s != "" {
			h.orgShort = s
		} else if f := strings.TrimSpace(p.FullName); f != "" {
			h.orgShort = f
		}
		if f := strings.TrimSpace(p.FullName); f != "" {
			h.orgFull = f
		} else if s := strings.TrimSpace(p.ShortName); s != "" {
			h.orgFull = s
		}
		if s := strings.TrimSpace(p.INN); s != "" {
			h.orgINN = s
		}
		if s := strings.TrimSpace(p.KPP); s != "" {
			h.orgKPP = s
		}
		if s := strings.TrimSpace(p.OGRN); s != "" {
			h.orgOGRN = s
		}
		if s := strings.TrimSpace(p.LegalAddress); s != "" {
			h.orgAddress = s
		}
		h.orgBank = strings.TrimSpace(p.BankName)
		h.orgRS = strings.TrimSpace(p.SettlementAccount)
		h.orgKS = strings.TrimSpace(p.CorrAccount)
		h.orgBIK = strings.TrimSpace(p.BIK)
		if pos := strings.TrimSpace(p.DirectorPosition); pos != "" {
			h.directorPos = pos
			if !strings.EqualFold(pos, "директор") {
				h.directorToPos = pos
			}
		}
		if dn := strings.TrimSpace(p.DirectorName); dn != "" {
			h.directorName = dn
		} else if du := strings.TrimSpace(p.DirectorUserID); du != "" {
			dn2, _, _, _ := v.whoParts(du)
			h.directorName = dn2
		}
		h.authorityBasis = strings.TrimSpace(p.AuthorityBasis)
		if !strings.Contains(strings.ToLower(h.orgShort+h.orgFull), "турбулент") && h.orgINN != defINN {
			h.orgOKPO = ""
		}
	} else if code := strings.TrimSpace(v.doc.OrganizationCode); code != "" &&
		!strings.Contains(strings.ToLower(code), "турбулент") && !strings.EqualFold(code, "org-01") {
		h.orgShort = code
		h.orgFull = code
		h.orgOKPO = ""
	}

	if v.doc.RegNumber != nil && strings.TrimSpace(*v.doc.RegNumber) != "" {
		h.regNum = strings.TrimSpace(*v.doc.RegNumber)
	}
	h.docDateQuoted = ruQuotedDateStr(h.docDate)
	if v.doc.PeriodStart != nil && strings.TrimSpace(*v.doc.PeriodStart) != "" {
		h.periodStart = ruDate(*v.doc.PeriodStart)
		h.periodStartQuot = ruQuotedDateStr(*v.doc.PeriodStart)
	}
	if v.doc.PeriodEnd != nil && strings.TrimSpace(*v.doc.PeriodEnd) != "" {
		h.periodEnd = ruDate(*v.doc.PeriodEnd)
	}

	empID := strings.TrimSpace(v.doc.AddresseeUserID)
	if empID == "" && IsHRRequestType(v.doc.TypeCode) {
		empID = strings.TrimSpace(v.doc.AuthorUserID)
	}
	if empID != "" {
		name, pos, dept, _ := v.whoParts(empID)
		if name == "" {
			name = strings.TrimSpace(v.names[empID])
		}
		h.empName = name
		h.empPos = pos
		h.empDept = dept
		parts := strings.Fields(name)
		if len(parts) > 0 {
			h.empLast = parts[0]
		}
		if len(parts) > 1 {
			h.empFirst = parts[1]
		}
		if len(parts) > 2 {
			h.empMiddle = strings.Join(parts[2:], " ")
		}
	}
	return h
}

var consentPDNItems = []string{
	"фамилия, имя, отчество;",
	"год, месяц, дата и место рождения;",
	"свидетельство о гражданстве (при необходимости);",
	"реквизиты документа, удостоверяющего личность;",
	"идентификационный номер налогоплательщика, дата постановки его на учет, реквизиты свидетельства постановки на учет в налоговом органе;",
	"номер свидетельства обязательного пенсионного страхования, дата регистрации в системе обязательного пенсионного страхования;",
	"номер полиса обязательного медицинского страхования;",
	"адрес фактического места проживания и регистрации по месту жительства и (или) по месту пребывания;",
	"почтовый и электронный адреса;",
	"номера телефонов;",
	"сведения об образовании, профессии, специальности и квалификации, реквизиты документов об образовании;",
	"сведения о семейном положении и составе семьи;",
	"сведения об имущественном положении, доходах, задолженности;",
	"сведения о занимаемых ранее должностях и стаже работы, воинской обязанности, воинском учете;",
	"биометрические данные: рост, размер одежды, обуви, рукавиц, головы, цветное цифровое фотографическое изображение лица;",
	"данные, подтверждающие право на льготы (инвалиды, участник боевых действий, мать-одиночка, почетный донор, многодетные родители, родители, имеющие ребенка-инвалида, ветераны ВОВ, участники ликвидации аварии в Чернобыле и др.);",
}

var consentDurationItems = []string{
	"периода трудовых отношений,",
	"архивного срока хранения документов, в которых содержатся мои персональные данные;",
	"25 лет – в информационных системах после даты прекращения действия договора.",
}

var consentSpreadGoals = []string{
	"Размещение контактных данных на сайте www.turbo-don.ru",
	"Размещение контактных данных в электронном справочнике оператора",
	"Размещения контактных данных на карточке рабочего места, расположенной на рабочих местах по системе 5С",
	"Размещение данных в списке именинников текущего месяца на информационном стенде и выдачи (оформления) поздравительных сертификатов",
	"Размещение на доске почета «Гранд компании»",
	"Размещение контактных данных на визитных карточках",
	"Размещение контактных данных в подписи в электронной переписке",
}

type spreadRow struct {
	category string
	item     string
}

var consentSpreadRows = []spreadRow{
	{"Общие", "фамилия"},
	{"", "имя"},
	{"", "отчество"},
	{"", "месяц рождения"},
	{"", "дата рождения"},
	{"", "номер мобильного телефона"},
	{"", "номер рабочего телефона"},
	{"", "адрес электронной почты"},
	{"", "наименование должности"},
	{"Специальные", "нет"},
	{"Биометрические", "цветное цифровое фотографическое изображение лица"},
}

var consentSpreadResources = [][2]string{
	{"www.turbo-don.ru", "Размещение ФИО, должности, номера рабочего телефона и адреса электронной почты"},
	{"@_turbodon_", "Размещение ФИО, должности, цветного цифрового фотографического изображения в новостной ленте"},
	{"https://vk.com/club122390902", "Размещение ФИО, должности, цветного цифрового фотографического изображения в новостной ленте"},
}

var bankConsentPDNItems = []string{
	"Ф. И. О. (полностью) на русском и в латинской транскрипции;",
	"Номер расчетного счета;",
	"Размер перечисляемой суммы;",
	"пол;",
	"дата рождения, место рождения;",
	"гражданство;",
	"ИНН;",
	"СНИЛС.",
}

var ndaClause5Bullets = []string{
	"Доведение до сведения неуполномоченных лиц в устной, письменной, электронной или иной форме сведений, отнесенных к коммерческой и иной тайне. Указанный факт может наступить в результате умысла Работника или его неосторожности, включая халатное отношение к своим обязанностям. Эти действия могут быть связаны с нарушением требований действующего законодательства, настоящего дополнительного соглашения, локальных и распорядительных актов Работодателя, иных обязательных для исполнения правил, направленных на предупреждение случаев разглашения коммерческой тайны.",
	"Использование сведений, составляющих коммерческую и иную тайну в процессе выполнения работы для другого предприятия, учреждения и организации, по заданию физического лица или в ходе осуществления предпринимательской деятельности без образования юридического лица.",
	"Использование сведений, составляющих коммерческую и иную тайну в научной и педагогической деятельности.",
	"Использование сведений, составляющих коммерческую и иную тайну в ходе публичных выступлений, интервью и т.п.",
	"Иные действия Работника, в результате которых сведения, составляющие коммерческую тайну, стали известны неуполномоченным лицам.",
}

type ndaSection struct {
	before5 bool
	text    string
}

var ndaParagraphsBeforeBullets = []string{
	"1. Предметом настоящего дополнительного соглашения является принятие Работником на себя обязательств по сохранению коммерческой и иной охраняемой Работодателем конфиденциальной информации, в отношении объекта производства и интеллектуальной собственности в течение периода времени, определяемого условиями договора, ставших известными ему в связи с исполнением трудовых обязанностей и/или гражданско-правовых обязательств у Работодателя, а также вопрос об ответственности Работника за нарушение им обязательства по сохранению коммерческой тайны и конфиденциальной информации.",
	"2. Работник обязуется хранить в тайне сведения, составляющие коммерческую тайну и иную охраняемую конфиденциальную информацию Работодателя, как в период своей работы у Работодателя по трудовому договору (договору подряда, договору поручения и т.п.), так и в течение 3 (трех) лет после увольнения с работы (прекращения договорных отношений с Работодателем).",
	"2.1. После прекращения трудовых отношений Работник вправе самостоятельно определять место своей дальнейшей работы и род деятельности. При этом в течение 3 (трех) лет с даты прекращения трудовых отношений Работник обязуется соблюдать режим конфиденциальности в отношении сведений, ставших известными в связи с работой у Работодателя, и не использовать такие сведения полностью или частично в личных интересах, а также в интересах третьих лиц, в том числе организаций, осуществляющих деятельность, аналогичную или смежную с деятельностью Работодателя. Настоящее условие не является ограничением права Работника на трудоустройство, выбор работодателя, рода деятельности или профессии, а направлено исключительно на защиту конфиденциальной информации и законных интересов Работодателя.",
	"3. Любая информация, полученная Работником от Работодателя, либо в ходе выполнения своих обязанностей на территории Работодателя, относится к охраняемой Работодателем (законом) тайне и является конфиденциальной информацией. Данная информация не подлежит разглашению третьим лицам.",
	"В случаях, когда перечень сведений, составляющих тайну, содержится в законодательстве РФ, с изменениями указанного перечня, которые будут внесены в законодательство впоследствии в установленном порядке, Работник знакомится самостоятельно путем изучения официальных публикаций.",
	"4. Для исключения фактов разглашения сведений, составляющих коммерческую и иную тайну, Работник обязан строго соблюдать порядок работы с информацией, содержащей тайну.",
	"5. Разглашением коммерческой тайны и иной конфиденциальной информации следует считать следующие действия Работника, совершенные им в случаях, когда законодательство, локальные нормативные акты Работодателя прямо не обязывали его их совершить либо при отсутствии письменного согласия на это Работодателя, либо при отсутствии обстоятельств, которые бы уполномочивали его к этому.",
}

var ndaParagraphsAfterBullets = []string{
	"6. Не считаются разглашением коммерческой и иной тайны действия Работника, указанные в п.5 настоящего договора, совершенные им в порядке и в случаях, которые предусмотрены законодательством, во исполнение распорядительных и локальных актов Работодателя, договоров Работодателя с его контрагентами. Не считаются разглашением коммерческой и иной тайны Работодателя действия Работника, перечисленные в п. 5 договора, совершенные им при наличии письменного разрешения или указания Работодателя.",
	"7. Работник обязан немедленно сообщать в письменной форме Работодателю обо всех попытках неуполномоченных лиц получить доступ к информации, содержащей коммерческую и иную тайну, которые ему станут известны.",
	"8. При увольнении (прекращении договорных отношений с Работодателем) Работник обязан передать все носители содержащие тайну (рукописи, черновики, магнитные ленты, диски, дискеты, распечатки на принтерах и т.п.) своему непосредственному руководителю.",
	"При отсутствии указанного подразделения и должностного лица Работодателя на момент увольнения Работника (прекращения договорных отношений) по причине произведенной реорганизации, изменения штатного расписания и т.п. все носители тайны передаются в службу управления персоналом Работодателя.",
	"9. Работник обязан сообщать обо всех фактах утраты, хищения, недостачи носителей коммерческой и иной тайны, а также удостоверений, пропусков, ключей от помещений, хранилищ, сейфов (металлических шкафов), личных печатей и о других фактах, которые могут привести к разглашению тайны, а также о причинах и условиях возможной утечки информации, содержащей коммерческую и иную тайну - в службу безопасности Работодателя.",
	"10. Настоящее соглашение вступает в силу с момента подписания и действует в течение всего времени работы Работника у Работодателя (по трудовому договору, договору подряда, договору поручения и т.п.), а также в течение трех лет после увольнения от Работодателя (прекращения иных договорных отношений).",
	"11. Ответственность Работника, работающего по трудовому договору, в период его работы у Работодателя определяется трудовым законодательством. Настоящий договор является неотъемлемой частью трудового договора Работодателя с Работником.",
	"Каждый случай невыполнения Работником законодательства, локальных распорядительных актов Работодателя, настоящего дополнительного соглашения, касающихся порядка работы с информацией, содержащей сведения, отнесенные к коммерческой и иной тайне, является нарушением трудовых обязанностей Работника, положений законов РФ, независимо от того, привели указанные нарушения к разглашению тайны или нет.",
	"Каждый факт разглашения Работником тайны в случаях, когда законодательство РФ, локальные, распорядительные акты Работодателя, настоящее дополнительное соглашение или указания Работодателя его к этому не обязывали (или не разрешали), также является нарушением трудовых обязанностей Работника.",
	"За совершение названных выше нарушений трудовых обязанностей Работник может быть привлечен к дисциплинарной и/или материальной ответственности в порядке, установленном законодательством Российской Федерации, а так же к уголовной ответственности в соответствии со ст.ст. 183, 283, 283.1 УК РФ",
	"В случае обнаружения в действиях Работника признаков состава преступления Работодатель инициирует процедуру Уголовного преследования и направляет соответствующее сообщение в правоохранительные органы.",
	"12. Ответственность Работника, работающего у Работодателя по договору подряда (трудовому соглашению), договору поручения и т.п., определяется гражданским законодательством. За невыполнение обязательств по настоящему договору, требований законодательства, нормативных актов Работодателя, регулирующих порядок работы со сведениями, составляющими коммерческую и иную тайну, если эти действия не привели к разглашению тайны, Работодатель имеет право на одностороннее досрочное расторжение договора с Работником. Расторжение соответствующего договора с Работником осуществляется путем направления Работодателем письменного уведомления о расторжении договора по домашнему адресу Работника или сообщается ему под расписку. Договор считается расторгнутым с момента получения Работником указанного уведомления.",
	"13. Ответственность Работника, прекратившего с Работодателем трудовые и иные договорные отношения, определяется гражданским законодательством, а в необходимых случаях уголовным законодательством.",
	"14. Настоящее дополнительное соглашение составлено в двух экземплярах - по одному для каждой стороны. Каждый экземпляр имеет равную правовую силу и не подлежит разглашению третьим лицам.",
}

var militarySection2Items = []string{
	"1. Категория запаса",
	"2. Воинское звание",
	"3. Состав (профиль)",
	"4. Полное кодовое обозначение ВУС",
	"5. Категория годности к военной службе",
	"6. Наименование военного комиссариата по месту воинского учета",
	"7. Состоит на воинском учете: 1) общем (номер команды, партии); 2) специальном (номер удостоверения об отсрочке или именного списка о зачислении на спецучет)",
	"8. Документ воинского учета (наименование, серия и номер документа, кем и когда выдан)",
}

var lnaSheetDocumentTitles = []string{
	"Правила внутреннего трудового распорядка",
	"Положение об оплате труда работникам",
	"Положение об отпусках работников",
	"Положение о порядке обработки и защите персональных данных",
	"Положение о порядке возмещения материального ущерба, причиненного работником",
	"Должностная инструкция",
	"Положение о материальном стимулировании",
	"Положение о взаимодействии внутри организации",
	"Положение о дистанционной работе",
	"Положение о разъездном характере работы",
	"Стандарт организации по защите информации, содержащую коммерческую тайну СТО -27-186",
	"ПОЛОЖЕНИЕ о порядке предоставления финансовой поддержки сотрудникам компании в связи с переездом для последующего трудоустройства ПЛ–02–078 с 1 января 2025 года",
}

func he(val string) string {
	if strings.TrimSpace(val) == "" {
		return "&nbsp;"
	}
	return html.EscapeString(val)
}

func hrLineHTML(val, caption string, left bool) string {
	cls := "hr-line"
	if left {
		cls = "hr-line-left"
	}
	out := `<div class="` + cls + `">` + he(val) + `</div>`
	if caption != "" {
		out += `<div class="hr-cap">` + html.EscapeString(caption) + `</div>`
	}
	return out
}

func hrInlHTML(val string, minMM int) string {
	return fmt.Sprintf(`<span class="hr-inl" style="min-width:%dmm">%s</span>`, minMM, he(val))
}

func renderExactHRBody(layout string, v printView) string {
	h := newHRFormView(v)
	switch layout {
	case "t1":
		return renderT1HTML(h)
	case "t5":
		return renderT5HTML(h)
	case "t8":
		return renderT8HTML(h)
	case "consent_pdn":
		return renderConsentPDNHTML(h)
	case "consent_spread":
		return renderConsentSpreadHTML(h)
	case "app_payslip":
		return renderAppPayslipHTML(h)
	case "app_bank":
		return renderAppBankHTML(h)
	case "nda":
		return renderNDAHTML(h)
	case "military_f10":
		return renderMilitaryF10HTML(h)
	case "lna_sheet":
		return renderLNASheetHTML(h)
	default:
		return ""
	}
}

func renderGoskomstatHeadHTML(formCode, okud, okpo, orgName string) string {
	return `<div class="hr-stamp">Унифицированная форма № ` + html.EscapeString(formCode) + `<br>Утверждена Постановлением Госкомстата<br>России от 05.01.2004 № 1</div>` +
		`<table class="hr-nobdr" style="width:100%"><tr>` +
		`<td style="width:72%; padding-right:8pt;">` + hrLineHTML(orgName, "наименование организации", false) + `</td>` +
		`<td style="width:28%;"><table class="hr-tbl" style="margin:0">` +
		`<tr><td class="hr-right" style="border:none"></td><th class="hr-center" style="width:26mm">Код</th></tr>` +
		`<tr><td class="hr-right" style="border:none">Форма по ОКУД</td><td class="hr-center hr-bold">` + he(okud) + `</td></tr>` +
		`<tr><td class="hr-right" style="border:none">по ОКПО</td><td class="hr-center">` + he(okpo) + `</td></tr>` +
		`</table></td></tr></table>`
}

func renderOrderTitleAndNumHTML(subtitle, regNum, docDate string) string {
	return `<table class="hr-nobdr" style="width:100%; margin:8pt 0 6pt;"><tr>` +
		`<td style="width:58%" class="hr-center"><div class="hr-bold" style="font-size:13pt">ПРИКАЗ</div><div>(распоряжение)</div><div class="hr-bold">` + html.EscapeString(subtitle) + `</div></td>` +
		`<td style="width:42%; vertical-align:middle"><table class="hr-tbl" style="margin:0">` +
		`<tr><th class="hr-center">Номер документа</th><th class="hr-center">Дата составления</th></tr>` +
		`<tr><td class="hr-center hr-bold">` + he(regNum) + `</td><td class="hr-center">` + he(docDate) + `</td></tr>` +
		`</table></td></tr></table>`
}

func renderOrderEmployeeRowHTML(empName string) string {
	return `<table class="hr-nobdr" style="width:100%; margin-top:6pt"><tr>` +
		`<td style="width:74%; padding-right:8pt">` + hrLineHTML(empName, "фамилия, имя, отчество", false) + `</td>` +
		`<td style="width:26%; vertical-align:top"><table class="hr-tbl" style="margin:0"><tr><th class="hr-center">Табельный номер</th></tr><tr><td class="hr-center">&nbsp;</td></tr></table></td>` +
		`</tr></table>`
}

func renderOrderSignAndAckHTML(directorPos, directorName string) string {
	return `<table class="hr-nobdr" style="width:100%; margin-top:14pt"><tr>` +
		`<td style="width:28%; vertical-align:bottom" class="hr-bold">Руководитель организации</td>` +
		`<td style="width:24%; padding:0 4pt">` + hrLineHTML(directorPos, "должность", false) + `</td>` +
		`<td style="width:20%; padding:0 4pt">` + hrLineHTML("", "личная подпись", false) + `</td>` +
		`<td style="width:28%; padding-left:4pt">` + hrLineHTML(directorName, "расшифровка подписи", false) + `</td>` +
		`</tr></table>` +
		`<table class="hr-nobdr" style="width:100%; margin-top:10pt"><tr>` +
		`<td style="width:45%; vertical-align:bottom">С приказом (распоряжением)<br>работник ознакомлен</td>` +
		`<td style="width:25%; padding:0 6pt">` + hrLineHTML("", "личная подпись", false) + `</td>` +
		`<td style="width:30%; vertical-align:bottom; text-align:right">"____" ______________ 20___ г.</td>` +
		`</tr></table>`
}

func renderT1HTML(h hrFormView) string {
	fromDate := h.periodStart
	if fromDate == "" {
		fromDate = h.docDate
	}
	basis := `Трудовой договор от "____" ______________ 20___ г. № ________`
	if h.bodyText != "" {
		basis = html.EscapeString(h.bodyText)
	}
	return `<div class="hr-doc">` +
		renderGoskomstatHeadHTML("Т-1", "0301001", "", h.orgShort) +
		renderOrderTitleAndNumHTML("о приеме работника на работу", h.regNum, h.docDate) +
		`<table class="hr-nobdr" style="width:100%; margin:6pt 0"><tr>` +
		`<td style="width:65%; vertical-align:middle" class="hr-bold">Принять на работу</td>` +
		`<td style="width:35%"><table class="hr-tbl" style="margin:0">` +
		`<tr><td style="width:12mm" class="hr-center">с</td><td class="hr-center">` + he(fromDate) + `</td></tr>` +
		`<tr><td class="hr-center">по</td><td class="hr-center">` + he(h.periodEnd) + `</td></tr>` +
		`</table></td></tr></table>` +
		renderOrderEmployeeRowHTML(h.empName) +
		`<table class="hr-nobdr" style="width:100%"><tr><td style="width:6mm; vertical-align:top">в</td><td>` + hrLineHTML(h.empDept, "структурное подразделение", false) + `</td></tr></table>` +
		hrLineHTML(h.empPos, "должность (специальность, профессия), разряд, класс (категория) квалификации", false) +
		hrLineHTML("", "условия приема на работу, характер работы", false) +
		`<p style="margin:6pt 0 2pt">с тарифной ставкой (окладом) ` + hrInlHTML("", 35) + ` руб. ` + hrInlHTML("", 12) + ` коп.</p>` +
		`<div class="hr-cap" style="margin-top:0">цифрами</div>` +
		`<p style="margin:4pt 0">надбавкой ` + hrInlHTML("", 45) + ` руб. ` + hrInlHTML("", 12) + ` коп.</p>` +
		`<p style="margin:6pt 0">с испытанием на срок ` + hrInlHTML("", 28) + ` месяца (ев)</p>` +
		`<p style="margin:8pt 0 4pt"><strong>Основание:</strong><br>` + basis + `</p>` +
		renderOrderSignAndAckHTML(h.directorPos, h.directorName) +
		`</div>`
}

func renderT5HTML(h hrFormView) string {
	return `<div class="hr-doc">` +
		hrLineHTML(h.orgShort, "наименование организации", false) +
		renderOrderTitleAndNumHTML("о переводе работника на другую работу", h.regNum, h.docDate) +
		`<table class="hr-nobdr" style="width:100%; margin:6pt 0"><tr>` +
		`<td style="width:65%; vertical-align:middle" class="hr-bold">Перевести на другую работу</td>` +
		`<td style="width:35%"><table class="hr-tbl" style="margin:0">` +
		`<tr><td style="width:12mm" class="hr-center">с</td><td class="hr-center">` + he(h.periodStart) + `</td></tr>` +
		`<tr><td class="hr-center">по</td><td class="hr-center">` + he(h.periodEnd) + `</td></tr>` +
		`</table></td></tr></table>` +
		renderOrderEmployeeRowHTML(h.empName) +
		hrLineHTML("", "вид перевода (постоянно, временно)", false) +
		`<p style="margin:6pt 0 2pt" class="hr-bold">Прежнее место работы</p>` +
		hrLineHTML("", "структурное подразделение", false) +
		hrLineHTML("", "должность (специальность, профессия), разряд, класс (категория) квалификации", false) +
		hrLineHTML("", "причина перевода", false) +
		`<p style="margin:6pt 0 2pt" class="hr-bold">Новое место работы</p>` +
		hrLineHTML(h.empDept, "структурное подразделение", false) +
		hrLineHTML(h.empPos, "должность (специальность, профессия), разряд, класс (категория) квалификации", false) +
		`<p style="margin:6pt 0 2pt">тарифная ставка (оклад) ` + hrInlHTML("", 35) + ` руб. ` + hrInlHTML("", 12) + ` коп.</p>` +
		`<div class="hr-cap" style="margin-top:0">цифрами</div>` +
		`<p style="margin:4pt 0">надбавка ` + hrInlHTML("", 65) + `</p>` +
		`<p style="margin:8pt 0 2pt"><strong>Основание:</strong><br>Изменение к трудовому договору от "____" ______________ 20___ г. № ________</p>` +
		`<table class="hr-nobdr" style="width:100%"><tr><td style="width:36mm; vertical-align:top">другой документ:</td><td>` + hrLineHTML(h.bodyText, "заявление, медицинское заключение и т.д.", true) + `</td></tr></table>` +
		renderOrderSignAndAckHTML(h.directorPos, h.directorName) +
		`</div>`
}

func renderT8HTML(h hrFormView) string {
	dismissDate := `"____" ______________ 20___ г.`
	if h.periodStartQuot != "" {
		dismissDate = html.EscapeString(h.periodStartQuot)
	}
	return `<div class="hr-doc">` +
		renderGoskomstatHeadHTML("Т-8", "0301006", h.orgOKPO, h.orgShort) +
		renderOrderTitleAndNumHTML("о прекращении (расторжении) трудового договора с работником (увольнении)", h.regNum, h.docDate) +
		`<p style="margin:8pt 0 2pt">Прекратить действие трудового договора от "____" ______________ 20___ г. № ________,<br>уволить ` + dismissDate + `</p>` +
		`<div class="hr-cap" style="text-align:left">(ненужное зачеркнуть)</div>` +
		renderOrderEmployeeRowHTML(h.empName) +
		hrLineHTML(h.empDept, "структурное подразделение", false) +
		hrLineHTML(h.empPos, "должность (специальность, профессия), разряд, класс (категория) квалификации", false) +
		hrLineHTML(h.bodyText, "основание прекращения (расторжения) трудового договора (увольнения), статья ТК РФ", false) +
		`<table class="hr-nobdr" style="width:100%"><tr><td style="width:62mm; vertical-align:top">Основание (документ, номер, дата):</td><td>` + hrLineHTML("", "заявление работника, служебная записка, медицинское заключение и т.д.", true) + `</td></tr></table>` +
		renderOrderSignAndAckHTML(h.directorPos, h.directorName) +
		`<p style="margin-top:12pt; font-size:9.5pt">Мотивированное мнение выборного профсоюзного органа в письменной форме<br>(от "____" _______________ 20____ года № __________) рассмотрено</p>` +
		`</div>`
}

func renderConsentPDNHTML(h hrFormView) string {
	var b strings.Builder
	b.WriteString(`<div class="hr-doc-sm">`)
	b.WriteString(`<p class="hr-center hr-bold" style="font-size:12pt; margin:0 0 10pt">СОГЛАСИЕ<br>НА ПОЛУЧЕНИЕ И ОБРАБОТКУ ПЕРСОНАЛЬНЫХ ДАННЫХ</p>`)
	b.WriteString(`<p style="margin:4pt 0">Я, ` + hrInlHTML(h.empName, 115) + `, (фамилия, имя, отчество)<br>`)
	b.WriteString(`паспорт серии ` + hrInlHTML("", 20) + ` № ` + hrInlHTML("", 32) + `, выдан ` + hrInlHTML("", 75) + `<br>`)
	b.WriteString(hrLineHTML("", "(дата, кем выдан)", true) + `</p>`)
	b.WriteString(`<p class="hr-just" style="margin:6pt 0">(далее Субъект), разрешаю уполномоченным должностным лицам ` + html.EscapeString(h.orgShort) +
		`, ОГРН ` + html.EscapeString(h.orgOGRN) + `, ИНН ` + html.EscapeString(h.orgINN) +
		`, адрес (место нахождения): ` + html.EscapeString(h.orgAddress) +
		` (далее Оператор), в связи с заключением трудового договора, обрабатывать и передавать, в целях обеспечения соблюдения в отношении меня законодательства Российской Федерации в сфере трудовых и непосредственно связанных с ними отношений (налоговый, статистический учет, страховое, пенсионное и медицинское обеспечение, миграционный и воинский учет, исполнительное производство по судебным решениям, предоставление льгот и гарантий, обеспечение безопасных условий труда), а также разрешаю обрабатывать, в том числе: принимать, а также хранить, систематизировать, уточнять (обновлять, изменять), комбинировать, блокировать, распространять, уничтожать следующие мои персональные данные в целях соблюдения всех необходимых процедур/этапов/действий в процессе трудовых отношений:</p>`)
	b.WriteString(`<ol style="margin:4pt 0 6pt 18pt; padding:0">`)
	for _, it := range consentPDNItems {
		b.WriteString(`<li style="margin:1pt 0" class="hr-just">` + html.EscapeString(it) + `</li>`)
	}
	b.WriteString(`</ol>`)
	b.WriteString(renderConsentTailHTML(h.empName, "202__"))
	b.WriteString(`</div>`)
	return b.String()
}

func renderConsentTailHTML(empName, yearMask string) string {
	var b strings.Builder
	b.WriteString(`<p style="margin:6pt 0 2pt">Даю согласие на обработку указанных персональных данных, как на материальных носителях (документах), так и в информационных системах Оператора в течение:</p>`)
	b.WriteString(`<ol style="margin:2pt 0 6pt 18pt; padding:0">`)
	for _, it := range consentDurationItems {
		b.WriteString(`<li>` + html.EscapeString(it) + `</li>`)
	}
	b.WriteString(`</ol>`)
	b.WriteString(`<p class="hr-just" style="margin:6pt 0">Настоящее согласие в любой его части может быть отозвано путем направления письменного заявления на адрес: 344068, г.Ростов-на-Дону, а/я 797 ООО НПО «Организация». Для оперативного исключения последующей обработки персональных данных данный отзыв также необходимо направить по электронной почте: kadr@turbo-don.ru</p>`)
	b.WriteString(`<p class="hr-just" style="margin:6pt 0">Обязуюсь сообщать в трехдневный срок об изменении местожительства, контактных телефонов, паспортных, документных и иных персональных данных. Об ответственности за достоверность представленных персональных сведений предупрежден(а).</p>`)
	b.WriteString(`<table class="hr-nobdr" style="width:100%; margin-top:14pt"><tr>` +
		`<td style="width:38%; padding-right:8pt">` + hrLineHTML(empName, "(Ф.И.О. субъекта)", false) + `</td>` +
		`<td style="width:32%; padding:0 8pt">` + hrLineHTML("", "(подпись субъекта)", false) + `</td>` +
		`<td style="width:30%; vertical-align:top; text-align:right">«_______»_________________ ` + html.EscapeString(yearMask) + ` г.</td>` +
		`</tr></table>`)
	return b.String()
}

func renderConsentSpreadHTML(h hrFormView) string {
	addr := "Москва г, вн.тер.г. Мещанский, Щепкина ул, дом 47, строение 1, офис V, ком. 11."
	if v := strings.TrimSpace(h.orgAddress); v != "" && !strings.HasPrefix(v, "346815,") {
		addr = v
	}
	var b strings.Builder
	b.WriteString(`<div class="hr-doc-sm" style="font-size:9.5pt">`)
	b.WriteString(`<div style="margin-left:38%">` +
		hrLineHTML(h.orgFull, "(полное и сокращенное (при наличии) наименование оператора)", false) +
		`<div>адрес: ` + html.EscapeString(addr) + `<br>ОГРН ` + html.EscapeString(h.orgOGRN) + `, ИНН ` + html.EscapeString(h.orgINN) + `</div>` +
		`<div style="margin-top:4pt">от ` + hrInlHTML(h.empName, 65) + `<div class="hr-cap">(Ф.И.О. субъекта персональных данных)</div></div>` +
		`<div>Контактные данные:<br>телефон: ` + hrInlHTML("", 55) + `,<br>адрес электронной почты: ` + hrInlHTML("", 42) + `<br>или<br>почтовый адрес: ` + hrInlHTML("", 62) + `</div>` +
		`</div>`)
	b.WriteString(`<p class="hr-center hr-bold" style="font-size:11.5pt; margin:10pt 0 6pt">Согласие<br>на обработку персональных данных,<br>разрешенных субъектом персональных данных для распространения</p>`)
	b.WriteString(`<p class="hr-just" style="margin:4pt 0">Я ` + hrInlHTML(h.empName, 85) + ` (Ф.И.О полностью), являясь субъектом персональных данных, руководствуясь ст. 10.1 Федерального закона от 27.07.2006 N 152-ФЗ "О персональных данных", заявляю о согласии на распространение (действия, направленные на раскрытие персональных данных неопределенному кругу лиц) оператором - ` + hrInlHTML(h.orgShort, 80) + ` (наименование) с целью:</p>`)
	b.WriteString(`<ol style="margin:4pt 0 6pt 18pt; padding:0">`)
	for _, g := range consentSpreadGoals {
		b.WriteString(`<li>` + html.EscapeString(g) + `</li>`)
	}
	b.WriteString(`</ol>`)
	b.WriteString(`<p style="margin:4pt 0">Следующих моих персональных данных, с учетом указанных ниже запретов и условий распространения:</p>`)
	b.WriteString(`<table class="hr-tbl" style="font-size:8.5pt"><thead><tr>` +
		`<th>Категория персональных данных</th>` +
		`<th>Перечень персональных данных</th>` +
		`<th>Разрешение к распространению (да/нет)</th>` +
		`<th>Данные могут передаваться только по внутренней сети оператора, обеспечивающей доступ к информации лишь для строго определенных сотрудников</th>` +
		`<th>Данные могут передаваться с использованием информационно-телекоммуникационных сетей</th>` +
		`<th>Запрет на передачу полученных персональных данных</th>` +
		`<th>Другие условия и запреты</th>` +
		`</tr></thead><tbody>`)
	for i, r := range consentSpreadRows {
		b.WriteString(`<tr>`)
		if i == 0 {
			b.WriteString(`<td rowspan="9">Общие</td>`)
		} else if r.category != "" {
			b.WriteString(`<td>` + html.EscapeString(r.category) + `</td>`)
		}
		b.WriteString(`<td>` + html.EscapeString(r.item) + `</td><td>&nbsp;</td><td>&nbsp;</td><td>&nbsp;</td><td>&nbsp;</td><td>&nbsp;</td></tr>`)
	}
	b.WriteString(`</tbody></table>`)
	b.WriteString(`<p style="margin:6pt 0 4pt">Сведения об информационных ресурсах оператора, посредством которых будет осуществляться предоставление доступа неограниченному кругу лиц и иные действия с персональными данными субъекта персональных данных:</p>`)
	b.WriteString(`<table class="hr-tbl" style="font-size:9pt"><thead><tr>` +
		`<th style="width:45%">Информационный ресурс (адрес, состоящий из наименования протокола (http или https), сервера (www), домена, имени каталога на сервере и имя файла веб-страницы)</th>` +
		`<th>Действия с персональными данными</th>` +
		`</tr></thead><tbody>`)
	for _, res := range consentSpreadResources {
		b.WriteString(`<tr><td>` + html.EscapeString(res[0]) + `</td><td>` + html.EscapeString(res[1]) + `</td></tr>`)
	}
	b.WriteString(`</tbody></table>`)
	b.WriteString(renderConsentTailHTML(h.empName, "20___"))
	b.WriteString(`</div>`)
	return b.String()
}

func renderAppPayslipHTML(h hrFormView) string {
	dirLine := h.directorName
	if dirLine == "" {
		dirLine = "А.Е. Донцовой"
	}
	deptPos := strings.TrimSpace(strings.Trim(h.empDept+", "+h.empPos, ", "))
	return `<div class="hr-doc" style="font-size:13pt; line-height:1.3">` +
		`<table class="hr-nobdr" style="width:100%"><tr><td style="width:48%">&nbsp;</td><td style="width:52%">` +
		`<div>` + html.EscapeString(h.directorToPos) + `<br>` + html.EscapeString(h.orgShort) + `<br>` + html.EscapeString(dirLine) + `</div>` +
		`<div style="margin-top:8pt">` + hrLineHTML(h.empName, "Ф.И.О.", false) + `</div>` +
		`<div style="margin-top:6pt">` + hrLineHTML(deptPos, "Подразделение, должность", false) + `</div>` +
		`</td></tr></table>` +
		`<p class="hr-center hr-bold" style="margin:26pt 0 16pt; font-size:14pt">Заявление</p>` +
		`<p class="hr-just" style="text-indent:1.25cm; margin:6pt 0">В соответствии со статьей 136 ТК РФ прошу направлять расчетные листки о моей заработной плате посредством электронной почты на электронный адрес ` + hrInlHTML(h.bodyText, 55) + `</p>` +
		`<p style="margin:6pt 0">От получения расчетного листка на бумажном носителе отказываюсь.</p>` +
		`<p style="margin:6pt 0">В случае изменения адреса электронной почты обязуюсь сообщить работодателю новый адрес.</p>` +
		`<p style="margin:6pt 0">Даю свое согласие на обработку моих персональных данных.</p>` +
		`<table class="hr-nobdr" style="width:100%; margin-top:32pt"><tr>` +
		`<td style="width:55%">«____» _________________ 202__ г.</td>` +
		`<td style="width:45%">` + hrLineHTML("", "Подпись", false) + `</td>` +
		`</tr></table></div>`
}

func renderBankApplicantHeaderHTML(h hrFormView) string {
	dirLine := h.directorName
	if dirLine == "" {
		dirLine = "А.Е. Донцовой"
	}
	return `<table class="hr-nobdr" style="width:100%"><tr><td style="width:42%">&nbsp;</td><td style="width:58%">` +
		`<div>` + html.EscapeString(h.directorToPos) + `<br>` + html.EscapeString(h.orgShort) + `<br>` + html.EscapeString(dirLine) + `</div>` +
		`<div style="margin-top:6pt">от ` + hrInlHTML(h.empName, 72) + `<div class="hr-cap">(фамилия, имя, отчество)</div></div>` +
		`<div>зарегистрированного по адресу: ` + hrInlHTML("", 45) + `</div>` +
		hrLineHTML("", "(адрес регистрации указывается с почтовым индексом)", true) +
		hrLineHTML("", "", true) +
		`<div>паспорт серия, номер ` + hrInlHTML("", 50) + `</div>` +
		`<div>выдан ` + hrInlHTML("", 72) + `</div>` +
		hrLineHTML("", "(дата выдачи и наименование органа, выдавшего документ)", true) +
		`</td></tr></table>`
}

func renderAppBankHTML(h hrFormView) string {
	extraRequisites := ""
	if h.bodyText != "" {
		extraRequisites = `<p style="margin:4pt 0"><em>Указанные реквизиты:</em> ` + html.EscapeString(h.bodyText) + `</p>`
	}
	var bullets strings.Builder
	for _, it := range bankConsentPDNItems {
		bullets.WriteString(`<li>` + html.EscapeString(it) + `</li>`)
	}
	return `<div class="hr-doc" style="font-size:11pt">` +
		renderBankApplicantHeaderHTML(h) +
		`<p class="hr-center hr-bold" style="margin:14pt 0 10pt; letter-spacing:0.18em">З А Я В Л Е Н И Е</p>` +
		`<p class="hr-just" style="text-indent:1.25cm; margin:6pt 0">На основании статьи 136 ТК РФ прошу Вас производить перечисление моей заработной платы ` + hrInlHTML("", 70) + ` на банковскую карту по следующим реквизитам:</p>` +
		extraRequisites +
		`<p style="margin:4pt 0">Банк ` + hrInlHTML("", 85) + `<br>р/с, ` + hrInlHTML("", 85) + `<br>к/с ` + hrInlHTML("", 85) + `<br>БИК ` + hrInlHTML("", 85) + `</p>` +
		`<table class="hr-nobdr" style="width:100%; margin-top:16pt"><tr>` +
		`<td style="width:55%">"___"________________ 202___ г.</td>` +
		`<td style="width:45%">` + hrLineHTML("", "(подпись)", false) + `</td>` +
		`</tr></table>` +
		`<div class="hr-break">` +
		renderBankApplicantHeaderHTML(h) +
		`<p class="hr-center hr-bold" style="margin:12pt 0 8pt">Даю согласие</p>` +
		`<p class="hr-just" style="margin:6pt 0">` + html.EscapeString(h.orgShort) + `, ОГРН ` + html.EscapeString(h.orgOGRN) + `, ИНН ` + html.EscapeString(h.orgINN) +
		`, адрес (место нахождения): Ростовская область, Мясниковский район, 1-ый км трассы Ростов-Новошахтинск, здание 6/8 (далее Оператор), для перечисления заработной платы ` + hrInlHTML("", 48) +
		` на мой расчетный счет, и на предоставление и обработку в ` + hrInlHTML("", 85) + ` следующих моих персональных данных:</p>` +
		`<ul style="margin:4pt 0 8pt 18pt; padding:0">` + bullets.String() + `</ul>` +
		`<p style="margin:6pt 0">Настоящее согласие действительно в течение периода трудовых отношений.</p>` +
		`<table class="hr-nobdr" style="width:100%; margin-top:16pt"><tr>` +
		`<td style="width:55%">"___"________________ 202___ г.</td>` +
		`<td style="width:45%">` + hrLineHTML("", "(подпись)", false) + `</td>` +
		`</tr></table></div></div>`
}

func renderNDAHTML(h hrFormView) string {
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
	b.WriteString(`<div class="hr-doc-sm">`)
	b.WriteString(`<p class="hr-center hr-bold" style="font-size:12pt; margin:0 0 8pt">СОГЛАШЕНИЕ<br>о неразглашении коммерческой тайны<br>(иной тайны и конфиденциальной информации)</p>`)
	b.WriteString(`<table class="hr-nobdr" style="width:100%; margin-bottom:8pt"><tr>` +
		`<td>Мясниковский район,<br>Ростовская область</td>` +
		`<td class="hr-right" style="vertical-align:bottom">` + html.EscapeString(h.docDate) + ` г.</td>` +
		`</tr></table>`)
	b.WriteString(`<p class="hr-just" style="text-indent:1cm; margin:4pt 0">` + html.EscapeString(h.orgFull) + ` (` + html.EscapeString(h.orgShort) + `), именуемое в дальнейшем «Работодатель», в лице ` + html.EscapeString(dirFull) + `, действующей(его) на основании ` + html.EscapeString(basis) + `, с одной стороны, и ` + html.EscapeString(empLine) + `, именуемый "Работник", с другой стороны, заключили настоящее соглашение о нижеследующем:</p>`)
	for _, p := range ndaParagraphsBeforeBullets {
		b.WriteString(`<p class="hr-just" style="text-indent:1cm; margin:3pt 0">` + html.EscapeString(p) + `</p>`)
	}
	b.WriteString(`<ul style="margin:3pt 0 4pt 18pt; padding:0">`)
	for _, it := range ndaClause5Bullets {
		b.WriteString(`<li class="hr-just" style="margin:2pt 0">` + html.EscapeString(it) + `</li>`)
	}
	b.WriteString(`</ul>`)
	for _, p := range ndaParagraphsAfterBullets {
		b.WriteString(`<p class="hr-just" style="text-indent:1cm; margin:3pt 0">` + html.EscapeString(p) + `</p>`)
	}
	dirSignName := h.directorName
	if dirSignName == "" {
		dirSignName = "А.Е. Донцова"
	}
	b.WriteString(`<table class="hr-tbl" style="margin-top:10pt; font-size:9.5pt"><tr>` +
		`<td style="width:50%; vertical-align:top">` +
		`<strong>Работодатель:</strong> ` + html.EscapeString(h.orgShort) + `<br>` +
		`Адрес: ` + html.EscapeString(h.orgAddress) + `<br>` +
		`ИНН: ` + html.EscapeString(h.orgINN) + `, КПП: ` + html.EscapeString(h.orgKPP) + `<br>` +
		`Р/с ` + html.EscapeString(h.orgRS) + `<br>` +
		`в ` + html.EscapeString(h.orgBank) + `<br>` +
		`К/с ` + html.EscapeString(h.orgKS) + `<br>` +
		`БИК ` + html.EscapeString(h.orgBIK) + `<br><br>` +
		`__________________ (` + html.EscapeString(dirSignName) + `)<br><span style="font-size:8pt">подпись</span>` +
		`</td>` +
		`<td style="width:50%; vertical-align:top">` +
		`<strong>Работник:</strong> ` + he(h.empName) + `<br>` +
		`Паспорт: серия ________ № ____________,<br>выдан ____________________________________<br>__________________________________________<br>` +
		`Адрес регистрации: ________________________<br>__________________________________________<br><br>` +
		`__________________ (` + hrInlHTML(h.empName, 32) + `)<br><span style="font-size:8pt">подпись &nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp; ФИО</span>` +
		`</td></tr></table>`)
	b.WriteString(`<p style="margin-top:10pt">Второй экземпляр соглашения получил (а) ______________________ «___» ___________ 20__ г.</p>`)
	b.WriteString(`</div>`)
	return b.String()
}

func renderMilitaryF10HTML(h hrFormView) string {
	var b strings.Builder
	b.WriteString(`<div class="hr-doc-sm" style="font-size:9.5pt">`)
	b.WriteString(`<div class="hr-stamp">Приложение № 22<br>к Инструкции (пп. 31 – 34)</div>`)
	b.WriteString(`<table class="hr-nobdr" style="width:100%"><tr><td>Формат 210 × 297 мм</td><td class="hr-right hr-bold">Форма № 10</td></tr></table>`)
	b.WriteString(`<p class="hr-center" style="margin:2pt 0">Лицевая сторона</p>`)
	b.WriteString(`<p class="hr-center hr-bold" style="font-size:11pt; margin:4pt 0 2pt">КАРТОЧКА<br>гражданина, подлежащего воинскому учету в</p>`)
	b.WriteString(hrLineHTML(strings.ToUpper(h.orgFull), "(наименование организации)", false))
	b.WriteString(`<table class="hr-tbl" style="font-size:8.5pt"><tr><td style="width:36%">Сверка с документами воинского учета</td><td>&nbsp;<div class="hr-cap">(дата, подпись, инициал имени, фамилия лица, проводившего сверку)</div></td></tr>` +
		`<tr><td>Сверка с военным комиссариатом</td><td>&nbsp;<div class="hr-cap">(дата, подпись, инициал имени, фамилия лица, проводившего сверку, или номер исходящего письма со списком для сверки)</div></td></tr></table>`)
	b.WriteString(`<p class="hr-center hr-bold" style="margin:6pt 0 4pt">I. Общие сведения</p>`)
	b.WriteString(`<table class="hr-tbl" style="font-size:9pt">`)
	b.WriteString(`<tr><td style="width:32%">1. Фамилия</td><td>` + he(h.empLast) + `</td><td style="width:18%">Имя</td><td>` + he(h.empFirst) + `</td></tr>`)
	b.WriteString(`<tr><td>Отчество (при наличии)</td><td colspan="3">` + he(h.empMiddle) + `</td></tr>`)
	b.WriteString(`<tr><td>2. Дата рождения</td><td>&nbsp;</td><td>3. Место рождения</td><td>&nbsp;</td></tr>`)
	b.WriteString(`<tr><td>4. Образование</td><td colspan="3">` + hrLineHTML("", "(уровень образования)", false) +
		hrLineHTML("", "(наименование образовательной организации)", false) +
		`<table class="hr-nobdr" style="width:100%"><tr><td style="width:50%">` + hrLineHTML("", "(квалификация)", false) + `</td><td>` + hrLineHTML("", "(специальность, направление подготовки)", false) + `</td></tr>` +
		`<tr><td>` + hrLineHTML("", "(серия и номер диплома, свидетельства)", false) + `</td><td>` + hrLineHTML("", "(год окончания)", false) + `</td></tr></table></td></tr>`)
	b.WriteString(`<tr><td>5. Профессия</td><td colspan="3">основная ` + hrInlHTML("", 45) + ` дополнительная ` + hrInlHTML("", 45) + `</td></tr>`)
	b.WriteString(`<tr><td>6. Семейное положение</td><td colspan="3">` + hrLineHTML("", "(холост, женат, разведен)", false) + `</td></tr>`)
	b.WriteString(`<tr><td>7. Состав семьи</td><td colspan="3"><table class="hr-tbl" style="margin:0; font-size:8.5pt"><tr><th style="width:30%">(степень родства)</th><th>(фамилия, имя, отчество (при наличии), год рождения)</th></tr>` +
		`<tr><td>&nbsp;</td><td>&nbsp;</td></tr><tr><td>&nbsp;</td><td>&nbsp;</td></tr><tr><td>&nbsp;</td><td>&nbsp;</td></tr><tr><td>&nbsp;</td><td>&nbsp;</td></tr></table></td></tr>`)
	b.WriteString(`<tr><td>8. Знание иностранных языков</td><td colspan="3">` + hrInlHTML("", 45) + ` (наименование) ` + hrInlHTML("", 35) + ` (степень знания)</td></tr>`)
	b.WriteString(`<tr><td>9. Паспорт</td><td colspan="3">серия ` + hrInlHTML("", 20) + ` номер ` + hrInlHTML("", 28) + ` дата выдачи ` + hrInlHTML("", 30) + hrLineHTML("", "(кем выдан)", true) + `</td></tr>`)
	b.WriteString(`<tr><td>10. Водительское удостоверение</td><td colspan="3">серия ` + hrInlHTML("", 18) + ` номер ` + hrInlHTML("", 24) + ` категории ТС ` + hrInlHTML("", 20) + ` дата выдачи ` + hrInlHTML("", 24) + `</td></tr>`)
	b.WriteString(`<tr><td>11. Адрес места жительства (места пребывания)</td><td colspan="3">` +
		hrLineHTML("", "(в соответствии с регистрацией, дата регистрации)", true) +
		hrLineHTML("", "(фактический, дата начала проживания)", true) + `</td></tr>`)
	b.WriteString(`<tr><td>12. Номера телефонов</td><td colspan="3">рабочий ` + hrInlHTML("", 40) + ` сотовый ` + hrInlHTML("", 45) + `</td></tr>`)
	b.WriteString(`</table>`)

	b.WriteString(`<div class="hr-break">`)
	b.WriteString(`<p class="hr-center" style="margin:2pt 0">Оборотная сторона</p>`)
	b.WriteString(`<p class="hr-center hr-bold" style="margin:4pt 0">II. Сведения о воинском учете</p>`)
	b.WriteString(`<table class="hr-tbl" style="font-size:9pt">`)
	for _, item := range militarySection2Items {
		b.WriteString(`<tr><td style="width:52%">` + html.EscapeString(item) + `</td><td>&nbsp;</td></tr>`)
	}
	b.WriteString(`</table>`)
	b.WriteString(`<p class="hr-center hr-bold" style="margin:6pt 0 2pt">III. Дополнительные сведения</p>`)
	b.WriteString(hrLineHTML(h.bodyText, "", true) + hrLineHTML("", "", true) + hrLineHTML("", "", true))
	b.WriteString(`<p class="hr-center hr-bold" style="margin:6pt 0 2pt">IV. Сведения о приеме и увольнении (переводе)</p>`)
	b.WriteString(`<table class="hr-tbl" style="font-size:8.5pt"><thead><tr>` +
		`<th>Дата и номер приказа (распоряжения)</th>` +
		`<th>Наименование должности, на которую принят (переведен) или с которой уволен</th>` +
		`<th>В какой военный комиссариат направлены сведения</th>` +
		`<th>Дата и исходящий номер сведений гражданина</th></tr>` +
		`<tr class="hr-center"><td>1</td><td>2</td><td>3</td><td>4</td></tr></thead><tbody>`)
	b.WriteString(`<tr><td>&nbsp;</td><td>` + he(h.empPos) + `</td><td>&nbsp;</td><td>&nbsp;</td></tr>`)
	for i := 0; i < 4; i++ {
		b.WriteString(`<tr><td>&nbsp;</td><td>&nbsp;</td><td>&nbsp;</td><td>&nbsp;</td></tr>`)
	}
	b.WriteString(`</tbody></table>`)
	b.WriteString(`<table class="hr-nobdr" style="width:100%; margin-top:8pt"><tr>` +
		`<td style="width:36%">Работник, осуществляющий воинский учет</td>` +
		`<td style="width:22%">` + hrLineHTML("", "(должность)", false) + `</td>` +
		`<td style="width:18%">` + hrLineHTML("", "(подпись)", false) + `</td>` +
		`<td style="width:24%">` + hrLineHTML("", "(расшифровка подписи)", false) + `</td></tr>` +
		`<tr><td>Гражданин, подлежащий воинскому учету</td><td>&nbsp;</td>` +
		`<td>` + hrLineHTML("", "(подпись)", false) + `</td>` +
		`<td>` + hrLineHTML(h.empName, "(расшифровка подписи)", false) + `</td></tr></table>`)
	b.WriteString(`<p style="margin:4pt 0">` + html.EscapeString(h.docDateQuoted) + `</p>`)
	b.WriteString(`<table class="hr-nobdr" style="width:100%; margin-top:6pt"><tr>` +
		`<td style="width:28%">Отметка о снятии с воинского учета</td>` +
		`<td style="width:20%">` + hrLineHTML("", "(дата)", false) + `</td>` +
		`<td style="width:24%">` + hrLineHTML("", "(причина)", false) + `</td>` +
		`<td style="width:28%">` + hrLineHTML("", "(подпись работника, осуществляющего воинский учет)", false) + `</td></tr></table>`)
	b.WriteString(`</div></div>`)
	return b.String()
}

func renderLNASheetHTML(h hrFormView) string {
	var b strings.Builder
	b.WriteString(`<div class="hr-doc">`)
	b.WriteString(`<p class="hr-center hr-bold" style="font-size:12pt; margin:0 0 4pt">ЛИСТ ОЗНАКОМЛЕНИЯ С ЛОКАЛЬНО-НОРМАТИВНЫМИ АКТАМИ<br>(` + html.EscapeString(h.orgShort) + `)</p>`)
	b.WriteString(`<p style="margin:8pt 0 6pt">До подписания трудового договора гражданин ` + hrInlHTML(h.empName, 85) + `<br>ознакомился со следующими документами:</p>`)
	b.WriteString(`<table class="hr-tbl"><thead><tr>` +
		`<th style="width:62%" class="hr-center">Наименование локального нормативного акта</th>` +
		`<th style="width:19%" class="hr-center">Дата ознакомления</th>` +
		`<th style="width:19%" class="hr-center">Подпись</th>` +
		`</tr></thead><tbody>`)
	for _, title := range lnaSheetDocumentTitles {
		b.WriteString(`<tr><td>` + html.EscapeString(title) + `</td><td>&nbsp;</td><td>&nbsp;</td></tr>`)
	}
	b.WriteString(`</tbody></table></div>`)
	return b.String()
}
