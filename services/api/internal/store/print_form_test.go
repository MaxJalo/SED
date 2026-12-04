package store

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func TestPrintFormCatalogCoversSeededTypes(t *testing.T) {
	codes := []string{
		"входящий", "исходящий", "служебная_записка", "приказ", "распоряжение", "поручение", "протокол", "заявка", "договор",
		"допсоглашение", "лна", "тз", "ткп", "счет", "акт",
		"график_запуска", "распоряжение_о_начале", "приказ_о_начале", "приказ_об_изменении", "акт_проекта", "бддс", "заключение_фс",
		"приказ_прием", "приказ_перевод", "приказ_отпуск", "приказ_командировка", "приказ_увольнение", "приказ_поощрение", "приказ_взыскание",
		"трудовой_договор", "кадровое_допсоглашение", "соглашение_конфиденциальность", "стд_р", "воинский_учет", "расчетный_листок",
		"согласие_пдн", "согласие_распространение_пдн", "лист_ознакомления_лна", "личное_дело",
		"пвтр", "положение_пдн", "положение_оплата", "штатное_расписание", "график_отпусков", "коллективный_договор",
		"табель", "график_сменности", "книга_трудовых_книжек", "журнал_трудовых_договоров",
		"инструкция_от", "соут", "журнал_инструктажей", "медосмотр", "несчастный_случай",
		"заявление_отпуск", "заявление_отгул_выходной", "заявление_отгул_без_сохранения", "заявление_увольнение", "заявление_иное",
		"заявление_расчетный_листок", "заявление_банк",
		"приказ_отгул_выходной", "приказ_отгул_без_сохранения",
	}
	if len(codes) != len(printForms) {
		t.Fatalf("в каталоге %d форм, в списке видов %d", len(printForms), len(codes))
	}
	for _, code := range codes {
		form, ok := printForms[code]
		if !ok {
			t.Fatalf("нет записи каталога для %s", code)
		}
		if form.Status != PrintReady && form.Status != PrintExternal && form.Status != PrintAbsent {
			t.Fatalf("%s: неизвестный статус %s", code, form.Status)
		}
		if form.Status == PrintReady && form.layout == "" {
			t.Fatalf("%s: готовая форма без макета", code)
		}
		if strings.TrimSpace(form.Note) == "" {
			t.Fatalf("%s: нет пояснения", code)
		}
	}
}

func TestRenderPrintFormHTML(t *testing.T) {
	start, end := "2026-12-01", "2026-12-14"
	doc := Document{
		TypeCode:         "приказ_отпуск",
		TypeName:         "Приказ об отпуске",
		Title:            "Ежегодный отпуск",
		Body:             "Заявление работника",
		OrganizationCode: "ORG-01",
		AddresseeUserID:  "emp-1",
		PeriodStart:      &start,
		PeriodEnd:        &end,
		CreatedAt:        time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
		OrgSnapshot: &OrganizationProfile{
			ShortName:        "ООО НПО «Организация»",
			DirectorName:     "Донцова Анна Егоровна",
			DirectorPosition: "Директор",
		},
	}
	html, err := RenderPrintFormHTML(doc, map[string]string{"emp-1": "Абдукаримов Богдан Витальевич (инженер)"})
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	for _, part := range []string{"Т-6", "ООО НПО «Организация»", "Абдукаримов Богдан Витальевич", "01.12.2026", "14.12.2026", "Донцова Анна Егоровна"} {
		if !strings.Contains(text, part) {
			t.Fatalf("в бланке нет %q", part)
		}
	}

	doc.TypeCode = "заявление_отпуск"
	doc.Title = "Заявление на отпуск — Абдукаримов Богдан Витальевич"
	doc.Body = "Прошу предоставить ежегодный отпуск."
	doc.AddresseeUserID = "emp-1"
	html, err = RenderPrintFormHTML(doc, map[string]string{
		"emp-1": "Абдукаримов Богдан Витальевич\tинженер\tУчасток сборки №2\tmgr-1",
		"mgr-1": "Пеньковский Дмитрий Леонидович\tначальник участка\tУчасток сборки №2\t",
	})
	if err != nil {
		t.Fatal(err)
	}
	text = string(html)
	for _, part := range []string{"Заявление", "Ф.И.О.", "Подразделение, должность", "Подпись", "Дата", "Замещающий сотрудник", "Не возражаю", "Пеньковский Дмитрий Леонидович", "Участок сборки №2", doc.Title, "Период: 01.12.2026 — 14.12.2026.", doc.Body} {
		if !strings.Contains(text, part) {
			t.Fatalf("в заявлении нет %q", part)
		}
	}
	idxTitle := strings.Index(text, doc.Title)
	idxPeriod := strings.Index(text, "Период: 01.12.2026 — 14.12.2026.")
	idxBody := strings.Index(text, doc.Body)
	if !(idxTitle < idxPeriod && idxPeriod < idxBody) {
		t.Fatalf("неверный порядок в заявлении: title=%d period=%d body=%d", idxTitle, idxPeriod, idxBody)
	}

	docx, err := RenderPrintFormDocx(doc, map[string]string{
		"emp-1": "Абдукаримов Богдан Витальевич\tинженер\tУчасток сборки №2\tmgr-1",
		"mgr-1": "Пеньковский Дмитрий Леонидович\tначальник участка\tУчасток сборки №2\t",
	})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		t.Fatal(err)
	}
	var xmlBody []byte
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			xmlBody, err = io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	docxStr := string(xmlBody)
	if !strings.Contains(docxStr, "Заявление") || !strings.Contains(docxStr, "w:pgSz") {
		t.Fatal("docx заявления не содержит лист А4 и текст бланка")
	}
	dxTitle := strings.Index(docxStr, doc.Title)
	dxPeriod := strings.Index(docxStr, "Период: 01.12.2026 — 14.12.2026.")
	dxBody := strings.Index(docxStr, doc.Body)
	if !(dxTitle >= 0 && dxTitle < dxPeriod && dxPeriod < dxBody) {
		t.Fatalf("неверный порядок в docx заявления: title=%d period=%d body=%d", dxTitle, dxPeriod, dxBody)
	}

	doc.TypeCode = "расчетный_листок"
	if _, err := RenderPrintFormHTML(doc, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("расчётный листок должен остаться в 1С, получено %v", err)
	}
	doc.TypeCode = "договор"
	if _, err := RenderPrintFormHTML(doc, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("у договора бланка нет, получено %v", err)
	}
}

func TestExactHRFormsHTMLAndDocx(t *testing.T) {
	reg := "166"
	start := "2026-11-24"
	names := map[string]string{
		"emp-1": "Ворончихина Елена Николаевна\tНачальник службы\tСлужба управления персоналом\tdir-1",
	}
	snap := &OrganizationProfile{
		ShortName:        "ООО НПО «Организация»",
		FullName:         "Общество с ограниченной ответственностью научно-производственное объединение «Организация»",
		INN:              "6141021685",
		OGRN:             "1036141003865",
		DirectorPosition: "Директор",
		DirectorName:     "А.Е. Донцова",
		AuthorityBasis:   "Устава",
	}

	cases := []struct {
		typeCode string
		body     string
		mustHave []string
	}{
		{
			typeCode: "приказ_прием",
			body:     `Трудовой договор от "01" марта 2024 г. № 013`,
			mustHave: []string{"Унифицированная форма № Т-1", "0301001", "о приеме работника на работу", "Принять на работу", "Табельный номер", "Ворончихина Елена Николаевна", "Служба управления персоналом", "Начальник службы"},
		},
		{
			typeCode: "приказ_перевод",
			body:     "дополнительное соглашение от 15.09.2025г.",
			mustHave: []string{"о переводе работника на другую работу", "Перевести на другую работу", "Прежнее место работы", "Новое место работы", "Ворончихина Елена Николаевна", "дополнительное соглашение от 15.09.2025г."},
		},
		{
			typeCode: "приказ_увольнение",
			body:     "Пункт 3 Часть 1 Статья 77 Трудового кодекса Российской Федерации",
			mustHave: []string{"Унифицированная форма № Т-8", "0301006", "70670506", "о прекращении (расторжении) трудового договора", "Статья 77", "Мотивированное мнение выборного профсоюзного органа"},
		},
		{
			typeCode: "согласие_пдн",
			mustHave: []string{"НА ПОЛУЧЕНИЕ И ОБРАБОТКУ ПЕРСОНАЛЬНЫХ ДАННЫХ", "1036141003865", "6141021685", "биометрические данные: рост, размер одежды", "kadr@turbo-don.ru", "Ворончихина Елена Николаевна"},
		},
		{
			typeCode: "согласие_распространение_пдн",
			mustHave: []string{"разрешенных субъектом персональных данных для распространения", "ст. 10.1 Федерального закона от 27.07.2006 N 152-ФЗ", "Гранд компании", "Разрешение к распространению (да/нет)", "@_turbodon_", "https://vk.com/club122390902"},
		},
		{
			typeCode: "заявление_расчетный_листок",
			body:     "voronchikhina@turbo-don.ru",
			mustHave: []string{"статьей 136 ТК РФ", "посредством электронной почты", "voronchikhina@turbo-don.ru", "От получения расчетного листка на бумажном носителе отказываюсь"},
		},
		{
			typeCode: "заявление_банк",
			mustHave: []string{"З А Я В Л Е Н И Е", "на банковскую карту по следующим реквизитам", "БИК", "Даю согласие", "латинской транскрипции", "СНИЛС"},
		},
		{
			typeCode: "соглашение_конфиденциальность",
			mustHave: []string{"о неразглашении коммерческой тайны", "Мясниковский район", "3 (трех) лет", "183, 283, 283.1 УК РФ", "Второй экземпляр соглашения получил"},
		},
		{
			typeCode: "воинский_учет",
			mustHave: []string{"Приложение № 22", "Форма № 10", "Лицевая сторона", "I. Общие сведения", "Ворончихина", "Елена", "Николаевна", "Оборотная сторона", "II. Сведения о воинском учете", "IV. Сведения о приеме и увольнении (переводе)"},
		},
		{
			typeCode: "лист_ознакомления_лна",
			mustHave: []string{"ЛИСТ ОЗНАКОМЛЕНИЯ С ЛОКАЛЬНО-НОРМАТИВНЫМИ АКТАМИ", "До подписания трудового договора гражданин", "Правила внутреннего трудового распорядка", "СТО -27-186", "ПЛ–02–078 с 1 января 2025 года"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.typeCode, func(t *testing.T) {
			doc := Document{
				TypeCode:         tc.typeCode,
				Title:            "Тест " + tc.typeCode,
				Body:             tc.body,
				RegNumber:        &reg,
				PeriodStart:      &start,
				AddresseeUserID:  "emp-1",
				AuthorUserID:     "emp-1",
				OrganizationCode: "ORG-01",
				CreatedAt:        time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
				OrgSnapshot:      snap,
			}

			htmlBytes, err := RenderPrintFormHTML(doc, names)
			if err != nil {
				t.Fatalf("RenderPrintFormHTML(%s): %v", tc.typeCode, err)
			}
			htmlStr := string(htmlBytes)
			for _, want := range tc.mustHave {
				if !strings.Contains(htmlStr, want) {
					t.Fatalf("HTML %s missing %q", tc.typeCode, want)
				}
			}

			docxBytes, err := RenderPrintFormDocx(doc, names)
			if err != nil {
				t.Fatalf("RenderPrintFormDocx(%s): %v", tc.typeCode, err)
			}
			zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
			if err != nil {
				t.Fatalf("zip.NewReader(%s): %v", tc.typeCode, err)
			}
			var docXML []byte
			for _, f := range zr.File {
				if f.Name == "word/document.xml" {
					rc, err := f.Open()
					if err != nil {
						t.Fatal(err)
					}
					docXML, err = io.ReadAll(rc)
					rc.Close()
					if err != nil {
						t.Fatal(err)
					}
				}
			}
			if len(docXML) == 0 {
				t.Fatalf("DOCX %s missing word/document.xml", tc.typeCode)
			}
			dec := xml.NewDecoder(bytes.NewReader(docXML))
			for {
				if _, err := dec.Token(); err != nil {
					if errors.Is(err, io.EOF) {
						break
					}
					t.Fatalf("DOCX %s invalid XML: %v", tc.typeCode, err)
				}
			}
			xmlStr := string(docXML)
			for _, want := range tc.mustHave {
				if !strings.Contains(xmlStr, want) {
					t.Fatalf("DOCX %s missing %q", tc.typeCode, want)
				}
			}
		})
	}
}

func TestNPOGeneralBlanks(t *testing.T) {
	letter := PrintFormFor("исходящий")
	if letter.layout != "npo_letter" || !strings.Contains(letter.Source, "Шаблоны общего/") {
		t.Fatalf("письмо: %+v", letter)
	}
	order := PrintFormFor("приказ")
	if order.layout != "npo_order" {
		t.Fatalf("приказ: %+v", order)
	}
	disp := PrintFormFor("распоряжение")
	if disp.layout != "npo_disposition" || !strings.Contains(disp.Name, "34-17") {
		t.Fatalf("распоряжение: %+v", disp)
	}
	doc := Document{
		TypeCode: "исходящий",
		Title:    "Назначение платежа",
		Body:     "Прошу считать верным назначение платежа.",
		ProtocolData: map[string]any{"picture": map[string]any{
			"npo_date":      "2026-12-03",
			"npo_addr_pos":  "Руководителю службы",
			"npo_addr_org":  "Служба учёта",
			"npo_addr_name": "Петровой Анне",
			"npo_sign_pos":  "Директор",
			"npo_sign_name": "Иванов И.И.",
			"npo_exec_name": "Сидорова Мария",
			"npo_exec_phone": "8(863)2037780",
		}},
		OrgSnapshot: &OrganizationProfile{ShortName: "ООО «Организация»"},
	}
	html, err := RenderPrintFormHTML(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	text := string(html)
	for _, part := range []string{"Форма 34-18", "Исх №", "03.12.2026", "Служба учёта", "Петровой Анне", "Иванов И.И.", "Сидорова Мария", "М.П."} {
		if !strings.Contains(text, part) {
			t.Fatalf("в письме нет %q", part)
		}
	}
	doc.TypeCode = "приказ"
	doc.Title = "Об утверждении ответственных лиц"
	doc.Body = "Финансовому директору внести изменения."
	doc.ProtocolData = map[string]any{"picture": map[string]any{
		"npo_preamble": "В целях повышения уровня контроля",
		"npo_control":  "Орлова Т.А.",
		"npo_agreed":   "И.Б. Соколов",
		"npo_sign_pos": "Директор",
		"npo_sign_name": "А.Е. Новикова",
	}}
	html, err = RenderPrintFormHTML(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	text = string(html)
	for _, part := range []string{"ПРИКАЗ", "ПРИКАЗЫВАЮ", "Об утверждении ответственных лиц", "Орлова Т.А.", "Согласовано", "И.Б. Соколов", npoPlaceDefault} {
		if !strings.Contains(text, part) {
			t.Fatalf("в приказе нет %q", part)
		}
	}
	doc.TypeCode = "распоряжение"
	html, err = RenderPrintFormHTML(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	text = string(html)
	for _, part := range []string{"Форма 34-17", "РАСПОРЯЖЕНИЕ", "РАСПОРЯЖАЮСЬ"} {
		if !strings.Contains(text, part) {
			t.Fatalf("в распоряжении нет %q", part)
		}
	}
}
