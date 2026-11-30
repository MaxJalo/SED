package store

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"strings"
)

func (s *Store) BuildPrintFormDocx(ctx context.Context, actor Actor, docID string, names map[string]string) ([]byte, string, error) {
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
	data, err := RenderPrintFormDocx(doc, names)
	if err != nil {
		return nil, "", err
	}
	return data, "print-form.docx", nil
}

func RenderPrintFormDocx(doc Document, names map[string]string) ([]byte, error) {
	form := PrintFormFor(doc.TypeCode)
	if form.Status != PrintReady {
		return nil, fmt.Errorf("%w: %s", ErrInvalid, form.Note)
	}
	view := printView{doc: doc, names: names}
	var body string
	switch {
	case isExactHRFormLayout(form.layout):
		body = renderExactHRDocx(form.layout, view)
	case form.layout == "application":
		body = applicationDocx(view.applicationSheet())
	default:
		body = genericPrintDocx(form, view)
	}
	return packDocx(body), nil
}

func applicationDocx(sheet applicationSheet) string {
	right := docxP("", 0, 0, docxRun(sheet.role, 28, false)) +
		docxP("", 0, 0, docxRun(sheet.org, 28, false)) +
		docxP("", 0, 80, docxRun(sheet.directorName, 28, false)) +
		docxLine(sheet.employee) +
		docxP("center", 0, 120, docxRun("Ф.И.О.", 18, false)) +
		docxLine(sheet.department) +
		docxLine(sheet.position) +
		docxP("center", 0, 200, docxRun("Подразделение, должность", 18, false))
	table := `<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/></w:tblPr><w:tblGrid><w:gridCol w:w="4500"/><w:gridCol w:w="4500"/></w:tblGrid><w:tr>` +
		`<w:tc><w:tcPr><w:tcW w:w="2500" w:type="pct"/></w:tcPr><w:p/></w:tc>` +
		`<w:tc><w:tcPr><w:tcW w:w="2500" w:type="pct"/></w:tcPr>` + right + `</w:tc>` +
		`</w:tr></w:tbl>`
	var bodyParts strings.Builder
	if sheet.standardLine != "" {
		bodyParts.WriteString(docxBody(sheet.standardLine))
	}
	if sheet.periodLine != "" {
		bodyParts.WriteString(docxBody(sheet.periodLine))
	}
	if sheet.authorBody != "" {
		bodyParts.WriteString(docxBody(sheet.authorBody))
	}
	return table +
		docxP("center", 400, 280, docxRun("Заявление", 28, false)) +
		bodyParts.String() +
		docxSignPair(500) +
		docxP("", 360, 0, docxRun("Замещающий сотрудник: ", 28, false)+docxRun(" ", 28, true)) +
		docxP("", 360, 0, docxRun("Руководитель подразделения: ", 28, false)+docxRun(blank(sheet.manager), 28, true)) +
		docxP("", 200, 0, docxRun("Не возражаю,", 28, false)) +
		docxSignPair(280)
}

func genericPrintDocx(form PrintForm, v printView) string {
	reg := v.reg()
	when := v.when()
	parts := []string{
		docxP("center", 0, 40, docxRun(v.orgName(), 28, false)),
		docxP("center", 200, 200, docxRun(form.Name, 32, false)),
		docxP("", 0, 120, docxRun("№ "+reg+"    "+when, 28, false)),
	}
	if title := strings.TrimSpace(v.doc.Title); title != "" {
		parts = append(parts, docxP("center", 0, 160, docxRun(title, 28, false)))
	}
	if person := v.who(v.doc.AddresseeUserID); person != "____________________" {
		parts = append(parts, docxP("", 0, 80, docxRun(person, 28, false)))
	}
	if period := v.period(); period != "" && period != "____________________" {
		parts = append(parts, docxP("", 0, 80, docxRun("Период: "+period, 28, false)))
	}
	parts = append(parts, docxBody(v.doc.Body))
	parts = append(parts, docxP("", 400, 0, docxRun(v.director(), 28, false)))
	parts = append(parts, docxSignPair(200))
	return strings.Join(parts, "")
}

func docxBody(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		text = " "
	}
	return `<w:p><w:pPr><w:spacing w:before="0" w:after="0"/><w:ind w:firstLine="709"/><w:jc w:val="both"/></w:pPr>` + docxRun(text, 28, false) + `</w:p>`
}

func docxSignPair(before int) string {
	return docxP("", before, 0, docxRun("Подпись", 28, true)+" "+docxRun("    ", 28, false)+" "+docxRun("Дата", 28, true))
}

func docxLine(text string) string {
	if strings.TrimSpace(text) == "" {
		text = " "
	}
	return `<w:p><w:pPr><w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="000000"/></w:pBdr><w:spacing w:before="60" w:after="0"/></w:pPr>` + docxRun(text, 28, false) + `</w:p>`
}

func docxP(align string, before, after int, runs string) string {
	jc := ""
	if align != "" {
		jc = `<w:jc w:val="` + align + `"/>`
	}
	return fmt.Sprintf(`<w:p><w:pPr><w:spacing w:before="%d" w:after="%d"/>%s</w:pPr>%s</w:p>`, before, after, jc, runs)
}

func docxRun(text string, halfPoints int, underline bool) string {
	u := ""
	if underline {
		u = `<w:u w:val="single"/>`
	}
	return fmt.Sprintf(`<w:r><w:rPr><w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman" w:cs="Times New Roman"/>%s<w:sz w:val="%d"/><w:szCs w:val="%d"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r>`, u, halfPoints, halfPoints, docxEsc(text))
}

func docxEsc(value string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(value))
	return buf.String()
}

func blank(value string) string {
	if strings.TrimSpace(value) == "" {
		return " "
	}
	return value
}

func packDocx(body string) []byte {
	document := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>` + body + `<w:sectPr>
    <w:pgSz w:w="11906" w:h="16838"/>
    <w:pgMar w:top="1134" w:right="850" w:bottom="1134" w:left="1701" w:header="0" w:footer="0" w:gutter="0"/>
  </w:sectPr></w:body>
</w:document>`
	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`,
		"word/document.xml": document,
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			return nil
		}
		if _, err := w.Write([]byte(content)); err != nil {
			return nil
		}
	}
	if err := zw.Close(); err != nil {
		return nil
	}
	return buf.Bytes()
}
