package export

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"imeca/pkg/schema"
)

const (
	// Assessment table layout constants
	targetPageWidth = 70 // Target page width budget for A4 layout (in Excel character units)
	minTextColWidth = 14 // Minimum column width for text fields (intrusion modes, effects, countermeasures)
	colPaddingWidth = 2  // Cell padding width (1 character on each side)
)

func init() {
	register(&xlsxExporter{})
}

type xlsxExporter struct{}

// Extension returns the file extension for Excel workbooks ("xlsx").
func (x *xlsxExporter) Extension() string { return "xlsx" }

func buildMatrixSheetXML(matrices []schema.MatrixExportTable, reportType string, sb *xlsxStyleBuilder, doc ReportDocument) string {
	var sheetData strings.Builder

	maxTotalCols := 2
	totalMerges := 0
	for _, tbl := range matrices {
		if tbl.TotalCols > maxTotalCols {
			maxTotalCols = tbl.TotalCols
		}
		totalMerges += len(tbl.MergedRanges)
	}
	merges := make([]string, 0, totalMerges)

	z := maxTotalCols - 1

	minFirstColWidth := 11
	for _, tbl := range matrices {
		if len(tbl.Cells) > 0 && len(tbl.Cells[0]) > 0 {
			words := strings.Fields(tbl.Cells[0][0].Text)
			for _, w := range words {
				if l := len([]rune(w)) + colPaddingWidth; l > minFirstColWidth {
					minFirstColWidth = l
				}
			}
		}
	}
	if minFirstColWidth > 14 {
		minFirstColWidth = 14
	}

	maxNumLen := len(strconv.Itoa(z))
	for _, tbl := range matrices {
		for _, item := range tbl.Legend {
			if l := len(item.Number); l > maxNumLen {
				maxNumLen = l
			}
		}
	}
	minGridColWidth := max(3, maxNumLen+colPaddingWidth)
	if minGridColWidth > 14 {
		minGridColWidth = 14
	}

	const defaultColWidth = 14
	var firstColWidth, gridColWidth int

	if (z+1)*defaultColWidth <= targetPageWidth {
		firstColWidth = defaultColWidth
		gridColWidth = defaultColWidth
	} else if w := targetPageWidth / (z + 1); w >= minFirstColWidth {
		firstColWidth = w
		gridColWidth = w
	} else {
		firstColWidth = minFirstColWidth
		avail := (targetPageWidth - firstColWidth) / z
		if avail >= minGridColWidth {
			gridColWidth = avail
		} else {
			gridColWidth = minGridColWidth
		}
	}

	matrixTotalWidth := firstColWidth + z*gridColWidth
	spacerWidth := 0
	headerEndCol := maxTotalCols

	if matrixTotalWidth < targetPageWidth {
		spacerWidth = targetPageWidth - matrixTotalWidth
		headerEndCol = maxTotalCols + 1
	} else if matrixTotalWidth > targetPageWidth {
		accum := firstColWidth
		headerEndCol = 2
		for c := 2; c <= maxTotalCols; c++ {
			accum += gridColWidth
			if accum <= targetPageWidth || c == 2 {
				headerEndCol = c
			} else {
				if accum-targetPageWidth < targetPageWidth-(accum-gridColWidth) {
					headerEndCol = c
				}
				break
			}
		}
	}

	var colsXML strings.Builder
	colsXML.WriteString("<cols>")
	colsXML.WriteString(fmt.Sprintf(`<col min="1" max="1" width="%d" customWidth="1"/>`, firstColWidth))
	if z > 0 {
		colsXML.WriteString(fmt.Sprintf(`<col min="2" max="%d" width="%d" customWidth="1"/>`, maxTotalCols, gridColWidth))
	}
	if spacerWidth > 0 {
		spacerCol := maxTotalCols + 1
		colsXML.WriteString(fmt.Sprintf(`<col min="%d" max="%d" width="%d" customWidth="1"/>`, spacerCol, spacerCol, spacerWidth))
	}
	colsXML.WriteString("</cols>")
	sheetData.WriteString(colsXML.String())
	sheetData.WriteString(`<sheetData>`)

	lastColLetter := colIndexToLetter(headerEndCol - 1)

	projLine := doc.ProjectHeader
	appName := doc.AppName

	var r1Str strings.Builder
	r1Str.WriteString(`<row r="1">`)
	r1Str.WriteString(fmt.Sprintf(`<c r="A1" s="7" t="inlineStr"><is><t>%s</t></is></c>`, escapeXML(projLine)))
	for i := 1; i < headerEndCol-1; i++ {
		r1Str.WriteString(fmt.Sprintf(`<c r="%s1" s="8"/>`, colIndexToLetter(i)))
	}
	r1Str.WriteString(fmt.Sprintf(`<c r="%s1" s="9" t="inlineStr"><is><t>%s</t></is></c>`, lastColLetter, escapeXML(appName)))
	r1Str.WriteString(`</row>`)
	sheetData.WriteString(r1Str.String())

	rowIdx := 3
	sheetData.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="1" t="inlineStr"><is><t>%s</t></is></c></row>`, rowIdx, rowIdx, escapeXML(reportType)))
	rowIdx += 2

	for _, tbl := range matrices {
		if len(tbl.Legend) > 0 {
			sheetData.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="2" t="inlineStr"><is><t>%s:</t></is></c></row>`, rowIdx, rowIdx, escapeXML(tbl.LegendFormat)))
			rowIdx++
			for _, item := range tbl.Legend {
				itemStr := fmt.Sprintf("%s. %s (%.2f, %.2f)", item.Number, item.Label, item.Probability, item.Severity)
				sheetData.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="3" t="inlineStr"><is><t>%s</t></is></c></row>`, rowIdx, rowIdx, escapeXML(itemStr)))
				rowIdx++
			}
			rowIdx++
		}

		sheetData.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="2" t="inlineStr"><is><t>%s</t></is></c></row>`, rowIdx, rowIdx, escapeXML(tbl.Title)))
		rowIdx++

		if tbl.TotalRows <= 0 || tbl.TotalCols <= 0 {
			continue
		}

		skip := make([][]bool, tbl.TotalRows)
		for r := 0; r < tbl.TotalRows; r++ {
			skip[r] = make([]bool, tbl.TotalCols)
		}
		for _, m := range tbl.MergedRanges {
			if m.StartRow < 0 || m.StartCol < 0 || m.EndRow >= tbl.TotalRows || m.EndCol >= tbl.TotalCols || m.StartRow > m.EndRow || m.StartCol > m.EndCol {
				continue
			}
			for r := m.StartRow; r <= m.EndRow; r++ {
				for c := m.StartCol; c <= m.EndCol; c++ {
					if r != m.StartRow || c != m.StartCol {
						skip[r][c] = true
					}
				}
			}
			startColLet := colIndexToLetter(m.StartCol)
			endColLet := colIndexToLetter(m.EndCol)
			startRowNum := rowIdx + m.StartRow
			endRowNum := rowIdx + m.EndRow
			merges = append(merges, fmt.Sprintf("%s%d:%s%d", startColLet, startRowNum, endColLet, endRowNum))
		}

		gridStartRow := rowIdx
		for r := 0; r < tbl.TotalRows; r++ {
			curRowNum := gridStartRow + r
			var rStr strings.Builder
			rStr.WriteString(fmt.Sprintf(`<row r="%d">`, curRowNum))
			for c := 0; c < tbl.TotalCols; c++ {
				colLetter := colIndexToLetter(c)
				var cell schema.MatrixExportCell
				if r < len(tbl.Cells) && c < len(tbl.Cells[r]) {
					cell = tbl.Cells[r][c]
				}
				sID := sb.getCellStyle(cell.BgColorHex, cell.IsHeader)
				if skip[r][c] {
					rStr.WriteString(fmt.Sprintf(`<c r="%s%d" s="%d"/>`, colLetter, curRowNum, sID))
				} else {
					rStr.WriteString(fmt.Sprintf(`<c r="%s%d" s="%d" t="inlineStr"><is><t>%s</t></is></c>`, colLetter, curRowNum, sID, escapeXML(cell.Text)))
				}
			}
			rStr.WriteString(`</row>`)
			sheetData.WriteString(rStr.String())
			rowIdx++
		}

		if tbl.ZeroCriticalityNote != "" {
			sheetData.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="10" t="inlineStr"><is><t>%s</t></is></c></row>`, rowIdx, rowIdx, escapeXML(tbl.ZeroCriticalityNote)))
			rowIdx++
		}
		rowIdx++
	}

	sheetData.WriteString(`</sheetData>`)

	if len(merges) > 0 {
		sheetData.WriteString(fmt.Sprintf(`<mergeCells count="%d">`, len(merges)))
		for _, m := range merges {
			sheetData.WriteString(fmt.Sprintf(`<mergeCell ref="%s"/>`, m))
		}
		sheetData.WriteString(`</mergeCells>`)
	}

	return sheetData.String()
}

func buildAssessmentSheetXML(proj *schema.Project, viewSet *schema.AssessmentTableViewSet, reportTypeKey string, doc ReportDocument) string {
	var sheetData strings.Builder
	merges := make([]string, 0, len(viewSet.Tables)*3)

	nExp := len(proj.Experts)
	multiExp := nExp > 1

	hasWithCM := false
	maxA := 0
	maxCM := 0
	maxExpLen := len(strconv.Itoa(nExp))

	projLine := doc.ProjectHeader
	appName := doc.AppName
	expertsLabel := doc.ExpertsLabel
	weightLabel := doc.WeightLabel

	maxAvgLen := 0
	for _, tbl := range viewSet.Tables {
		if tbl.WithCM {
			hasWithCM = true
		}
		if l := len([]rune(tbl.ItemHeader)); l > maxA {
			maxA = l
		}
		if l := len([]rune(tbl.CountermeasureHeader)); l > maxCM {
			maxCM = l
		}
		if multiExp {
			if l := len([]rune(tbl.AverageHeader)); l > maxAvgLen {
				maxAvgLen = l
			}
		} else {
			if l := len([]rune(tbl.ScoreHeader)); l > maxAvgLen {
				maxAvgLen = l
			}
		}

		for _, r := range tbl.Rows {
			if l := len([]rune(r.Name)); l > maxA {
				maxA = l
			}
			if l := len([]rune(r.Countermeasure)); l > maxCM {
				maxCM = l
			}
			for i := 0; i < nExp; i++ {
				if i < len(r.PerExpert) {
					if l := len([]rune(r.PerExpert[i].Formatted)); l > maxExpLen {
						maxExpLen = l
					}
				}
			}
			if l := len([]rune(r.Average.Formatted)); l > maxAvgLen {
				maxAvgLen = l
			}
		}
	}

	expColWidth := maxExpLen + colPaddingWidth
	avgColWidth := maxAvgLen + colPaddingWidth

	numericTotal := avgColWidth
	if multiExp {
		numericTotal += nExp * expColWidth
	}

	remainingForText := targetPageWidth - numericTotal
	var colAWidth, colCMWidth int

	if hasWithCM {
		minColW := minTextColWidth
		if remainingForText >= 2*minColW {
			avail := remainingForText - 2*minColW
			desiredA := maxA
			desiredCM := maxCM
			if desiredA < minColW {
				desiredA = minColW
			}
			if desiredCM < minColW {
				desiredCM = minColW
			}
			totalDesired := desiredA + desiredCM
			colAWidth = minColW + int(float64(avail)*float64(desiredA)/float64(totalDesired))
			colCMWidth = remainingForText - colAWidth
		} else {
			colAWidth = remainingForText / 2
			if colAWidth < minColW {
				colAWidth = minColW
			}
			colCMWidth = remainingForText - colAWidth
			if colCMWidth < minColW {
				colCMWidth = minColW
			}
		}
	} else {
		colAWidth = remainingForText
		if colAWidth < minTextColWidth {
			colAWidth = minTextColWidth
		}
	}

	otherCap := 1
	if hasWithCM {
		otherCap++
	}
	if multiExp {
		otherCap += nExp
	}
	otherWidths := make([]int, 0, otherCap)
	if hasWithCM {
		otherWidths = append(otherWidths, colCMWidth)
	}
	if multiExp {
		for i := 0; i < nExp; i++ {
			otherWidths = append(otherWidths, expColWidth)
		}
	}
	otherWidths = append(otherWidths, avgColWidth)

	var colsXML strings.Builder
	colsXML.WriteString("<cols>")
	colsXML.WriteString(fmt.Sprintf(`<col min="1" max="1" width="%d" customWidth="1"/>`, colAWidth))
	for i, w := range otherWidths {
		colNum := i + 2
		colsXML.WriteString(fmt.Sprintf(`<col min="%d" max="%d" width="%d" customWidth="1"/>`, colNum, colNum, w))
	}
	colsXML.WriteString("</cols>")
	sheetData.WriteString(colsXML.String())
	sheetData.WriteString(`<sheetData>`)

	lastColIdx := len(otherWidths)
	lastColLetter := colIndexToLetter(lastColIdx)

	var r1Str strings.Builder
	r1Str.WriteString(`<row r="1">`)
	r1Str.WriteString(fmt.Sprintf(`<c r="A1" s="7" t="inlineStr"><is><t>%s</t></is></c>`, escapeXML(projLine)))

	for i := 1; i < lastColIdx; i++ {
		colLetter := colIndexToLetter(i)
		r1Str.WriteString(fmt.Sprintf(`<c r="%s1" s="8"/>`, colLetter))
	}
	r1Str.WriteString(fmt.Sprintf(`<c r="%s1" s="9" t="inlineStr"><is><t>%s</t></is></c>`, lastColLetter, escapeXML(appName)))
	r1Str.WriteString(`</row>`)
	sheetData.WriteString(r1Str.String())

	rowIdx := 3
	sheetData.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="1" t="inlineStr"><is><t>%s</t></is></c></row>`, rowIdx, rowIdx, escapeXML(reportTypeKey)))
	rowIdx += 2

	if len(proj.Experts) > 1 {
		sheetData.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="2" t="inlineStr"><is><t>%s</t></is></c></row>`, rowIdx, rowIdx, escapeXML(expertsLabel)))
		rowIdx++
		for i, exp := range proj.Experts {
			expLine := fmt.Sprintf("%d. %s (%s: %.1f)", i+1, exp.Name, weightLabel, exp.Weight)
			sheetData.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="3" t="inlineStr"><is><t>%s</t></is></c></row>`, rowIdx, rowIdx, escapeXML(expLine)))
			rowIdx++
		}
		rowIdx++
	}

	for _, tbl := range viewSet.Tables {
		sheetData.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="2" t="inlineStr"><is><t>%s</t></is></c></row>`, rowIdx, rowIdx, escapeXML(tbl.Title)))
		rowIdx++

		itemHeader := tbl.ItemHeader
		cmHeader := tbl.CountermeasureHeader

		if multiExp {
			h1Row := rowIdx
			h2Row := rowIdx + 1

			scoreStartColIdx := 1
			if tbl.WithCM {
				scoreStartColIdx = 2
			}
			tableLastColIdx := scoreStartColIdx + nExp
			tableLastColLetter := colIndexToLetter(tableLastColIdx)
			scoreStartColLetter := colIndexToLetter(scoreStartColIdx)

			var r1Str strings.Builder
			r1Str.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="4" t="inlineStr"><is><t>%s</t></is></c>`, h1Row, h1Row, escapeXML(itemHeader)))
			if tbl.WithCM {
				r1Str.WriteString(fmt.Sprintf(`<c r="B%d" s="4" t="inlineStr"><is><t>%s</t></is></c>`, h1Row, escapeXML(cmHeader)))
			}
			r1Str.WriteString(fmt.Sprintf(`<c r="%s%d" s="4" t="inlineStr"><is><t>%s</t></is></c>`, scoreStartColLetter, h1Row, escapeXML(tbl.ScoreHeader)))
			for i := scoreStartColIdx + 1; i <= tableLastColIdx; i++ {
				colLetter := colIndexToLetter(i)
				r1Str.WriteString(fmt.Sprintf(`<c r="%s%d" s="4"/>`, colLetter, h1Row))
			}
			r1Str.WriteString(`</row>`)
			sheetData.WriteString(r1Str.String())

			var r2Str strings.Builder
			r2Str.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="4"/>`, h2Row, h2Row))
			if tbl.WithCM {
				r2Str.WriteString(fmt.Sprintf(`<c r="B%d" s="4"/>`, h2Row))
			}
			for i := 0; i < nExp; i++ {
				colLetter := colIndexToLetter(scoreStartColIdx + i)
				r2Str.WriteString(fmt.Sprintf(`<c r="%s%d" s="4" t="inlineStr"><is><t>%d</t></is></c>`, colLetter, h2Row, i+1))
			}
			r2Str.WriteString(fmt.Sprintf(`<c r="%s%d" s="4" t="inlineStr"><is><t>%s</t></is></c></row>`, tableLastColLetter, h2Row, escapeXML(tbl.AverageHeader)))
			sheetData.WriteString(r2Str.String())

			merges = append(merges, fmt.Sprintf(`A%d:A%d`, h1Row, h2Row))
			if tbl.WithCM {
				merges = append(merges, fmt.Sprintf(`B%d:B%d`, h1Row, h2Row))
			}
			merges = append(merges, fmt.Sprintf(`%s%d:%s%d`, scoreStartColLetter, h1Row, tableLastColLetter, h1Row))

			rowIdx += 2

			for _, r := range tbl.Rows {
				var rStr strings.Builder
				rStr.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="5" t="inlineStr"><is><t>%s</t></is></c>`, rowIdx, rowIdx, escapeXML(r.Name)))
				if tbl.WithCM {
					cmVal := r.Countermeasure
					if cmVal == "" {
						cmVal = "-"
					}
					rStr.WriteString(fmt.Sprintf(`<c r="B%d" s="5" t="inlineStr"><is><t>%s</t></is></c>`, rowIdx, escapeXML(cmVal)))
				}
				for i := 0; i < nExp; i++ {
					colLetter := colIndexToLetter(scoreStartColIdx + i)
					scoreVal := "-"
					if i < len(r.PerExpert) {
						scoreVal = r.PerExpert[i].Formatted
					}
					rStr.WriteString(fmt.Sprintf(`<c r="%s%d" s="6" t="inlineStr"><is><t>%s</t></is></c>`, colLetter, rowIdx, escapeXML(scoreVal)))
				}
				rStr.WriteString(fmt.Sprintf(`<c r="%s%d" s="6" t="inlineStr"><is><t>%s</t></is></c></row>`, tableLastColLetter, rowIdx, escapeXML(r.Average.Formatted)))
				sheetData.WriteString(rStr.String())
				rowIdx++
			}
		} else {
			if tbl.WithCM {
				sheetData.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="4" t="inlineStr"><is><t>%s</t></is></c><c r="B%d" s="4" t="inlineStr"><is><t>%s</t></is></c><c r="C%d" s="4" t="inlineStr"><is><t>%s</t></is></c></row>`,
					rowIdx, rowIdx, escapeXML(itemHeader), rowIdx, escapeXML(cmHeader), rowIdx, escapeXML(tbl.ScoreHeader)))
				rowIdx++

				for _, r := range tbl.Rows {
					cmVal := r.Countermeasure
					if cmVal == "" {
						cmVal = "-"
					}
					sheetData.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="5" t="inlineStr"><is><t>%s</t></is></c><c r="B%d" s="5" t="inlineStr"><is><t>%s</t></is></c><c r="C%d" s="6" t="inlineStr"><is><t>%s</t></is></c></row>`,
						rowIdx, rowIdx, escapeXML(r.Name), rowIdx, escapeXML(cmVal), rowIdx, escapeXML(r.Average.Formatted)))
					rowIdx++
				}
			} else {
				sheetData.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="4" t="inlineStr"><is><t>%s</t></is></c><c r="B%d" s="4" t="inlineStr"><is><t>%s</t></is></c></row>`,
					rowIdx, rowIdx, escapeXML(itemHeader), rowIdx, escapeXML(tbl.ScoreHeader)))
				rowIdx++

				for _, r := range tbl.Rows {
					sheetData.WriteString(fmt.Sprintf(`<row r="%d"><c r="A%d" s="5" t="inlineStr"><is><t>%s</t></is></c><c r="B%d" s="6" t="inlineStr"><is><t>%s</t></is></c></row>`,
						rowIdx, rowIdx, escapeXML(r.Name), rowIdx, escapeXML(r.Average.Formatted)))
					rowIdx++
				}
			}
		}
		rowIdx++
	}

	sheetData.WriteString(`</sheetData>`)

	if len(merges) > 0 {
		sheetData.WriteString(fmt.Sprintf(`<mergeCells count="%d">`, len(merges)))
		for _, m := range merges {
			sheetData.WriteString(fmt.Sprintf(`<mergeCell ref="%s"/>`, m))
		}
		sheetData.WriteString(`</mergeCells>`)
	}

	return sheetData.String()
}

// Export generates a styled consolidated Excel (.xlsx) workbook for the report document.
func (x *xlsxExporter) Export(ctx context.Context, proj *schema.Project, doc ReportDocument) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	path, err := prepareNamedOutputDir(proj, doc, x.Extension())
	if err != nil {
		return "", err
	}
	if errGen := generateConsolidatedXLSX(ctx, path, proj, doc); errGen != nil {
		return "", errGen
	}
	return path, nil
}

func generateConsolidatedXLSX(ctx context.Context, path string, proj *schema.Project, doc ReportDocument) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	sb := newXLSXStyleBuilder()
	sheets := make([]xlsxSheet, 0, len(doc.Sections))
	usedNames := make(map[string]bool)

	for i, sec := range doc.Sections {
		if err := ctx.Err(); err != nil {
			return err
		}

		var body string
		if sec.Assessment != nil {
			body = buildAssessmentSheetXML(proj, sec.Assessment, sec.Title, doc)
		} else if len(sec.Matrices) > 0 {
			body = buildMatrixSheetXML(sec.Matrices, sec.Title, sb, doc)
		}

		if body != "" {
			rawName := sec.SheetName
			if rawName == "" {
				rawName = sec.Title
			}
			name := sanitizeSheetName(rawName, i, usedNames)
			sheets = append(sheets, xlsxSheet{Name: name, Body: body})
		}
	}

	if len(sheets) == 0 {
		sheets = append(sheets, xlsxSheet{
			Name: "Report",
			Body: `<sheetData><row r="1"><c r="A1" s="1" t="inlineStr"><is><t>` + escapeXML(doc.Title) + `</t></is></c></row></sheetData>`,
		})
	}

	return buildXLSXWorkbookArchive(ctx, path, sheets, sb.buildStylesXML())
}

func sanitizeSheetName(name string, index int, used map[string]bool) string {
	var b strings.Builder
	for _, r := range name {
		switch r {
		case '\\', '/', '?', '*', '[', ']', ':':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	cleaned := strings.Trim(b.String(), " '\t\r\n")
	if cleaned == "" {
		cleaned = fmt.Sprintf("Sheet%d", index+1)
	}
	runes := []rune(cleaned)
	if len(runes) > 31 {
		cleaned = strings.Trim(string(runes[:31]), " '\t\r\n")
		if cleaned == "" {
			cleaned = fmt.Sprintf("Sheet%d", index+1)
		}
	}

	candidate := cleaned
	counter := 2
	for used[strings.ToLower(candidate)] {
		suffix := fmt.Sprintf(" (%d)", counter)
		counter++
		suffixRunes := []rune(suffix)
		maxBase := 31 - len(suffixRunes)
		baseRunes := []rune(cleaned)
		if len(baseRunes) > maxBase {
			candidate = strings.TrimRight(string(baseRunes[:maxBase]), " '\t\r\n") + suffix
		} else {
			candidate = cleaned + suffix
		}
	}
	used[strings.ToLower(candidate)] = true
	return candidate
}

func colIndexToLetter(col int) string {
	if col < 0 {
		return ""
	}
	var buf [8]byte
	pos := len(buf)
	for col >= 0 {
		pos--
		buf[pos] = byte('A' + (col % 26))
		col = col/26 - 1
	}
	return string(buf[pos:])
}

type xlsxSheet struct {
	Name string
	Body string
}

func buildXLSXWorkbookArchive(ctx context.Context, path string, sheets []xlsxSheet, stylesXML string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cleanPath := filepath.Clean(path)
	f, err := os.OpenFile(cleanPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}

	w := zip.NewWriter(f)
	var closed bool
	defer func() {
		if !closed {
			w.Close()
			f.Close()
			os.Remove(cleanPath)
		}
	}()

	var ct strings.Builder
	ct.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	ct.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` + "\n")
	ct.WriteString(`  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` + "\n")
	ct.WriteString(`  <Default Extension="xml" ContentType="application/xml"/>` + "\n")
	ct.WriteString(`  <Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` + "\n")
	ct.WriteString(`  <Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` + "\n")
	for i := range sheets {
		ct.WriteString(fmt.Sprintf(`  <Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`+"\n", i+1))
	}
	ct.WriteString(`</Types>`)

	var wb strings.Builder
	wb.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	wb.WriteString(`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` + "\n")
	wb.WriteString(`  <sheets>` + "\n")
	for i, s := range sheets {
		wb.WriteString(fmt.Sprintf(`    <sheet name="%s" sheetId="%d" r:id="rId%d"/>`+"\n", escapeXML(s.Name), i+1, i+1))
	}
	wb.WriteString(`  </sheets>` + "\n")
	wb.WriteString(`</workbook>`)

	var wbRels strings.Builder
	wbRels.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	wbRels.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + "\n")
	for i := range sheets {
		wbRels.WriteString(fmt.Sprintf(`  <Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`+"\n", i+1, i+1))
	}
	stylesRelID := len(sheets) + 1
	wbRels.WriteString(fmt.Sprintf(`  <Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`+"\n", stylesRelID))
	wbRels.WriteString(`</Relationships>`)

	type zipEntry struct {
		name    string
		content string
	}

	entries := make([]zipEntry, 0, 5+len(sheets))
	entries = append(entries,
		zipEntry{name: "[Content_Types].xml", content: ct.String()},
		zipEntry{name: "_rels/.rels", content: rootRelsXML},
		zipEntry{name: "xl/workbook.xml", content: wb.String()},
		zipEntry{name: "xl/styles.xml", content: stylesXML},
		zipEntry{name: "xl/_rels/workbook.xml.rels", content: wbRels.String()},
	)

	for i, s := range sheets {
		var sheetBuf strings.Builder
		sheetBuf.Grow(len(s.Body) + 150)
		sheetBuf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
		sheetBuf.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
		sheetBuf.WriteString(s.Body)
		sheetBuf.WriteString(`</worksheet>`)
		entries = append(entries, zipEntry{
			name:    fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1),
			content: sheetBuf.String(),
		})
	}

	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		fw, errCreate := w.Create(e.name)
		if errCreate != nil {
			return errCreate
		}
		if _, errWrite := io.WriteString(fw, e.content); errWrite != nil {
			return errWrite
		}
	}

	if err := w.Close(); err != nil {
		f.Close()
		os.Remove(cleanPath)
		return err
	}
	closed = true
	return f.Close()
}

type xlsxStyleBuilder struct {
	fills    []string
	cellXfs  []string
	fillMap  map[string]int
	styleMap map[string]int
}

func newXLSXStyleBuilder() *xlsxStyleBuilder {
	return &xlsxStyleBuilder{
		fills: []string{
			`<fill><patternFill patternType="none"/></fill>`,
			`<fill><patternFill patternType="gray125"/></fill>`,
			`<fill><patternFill patternType="solid"><fgColor rgb="FFE0E0E0"/></patternFill></fill>`,
		},
		cellXfs: []string{
			`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>`,
			`<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/>`,
			`<xf numFmtId="0" fontId="2" fillId="0" borderId="0" xfId="0" applyFont="1"/>`,
			`<xf numFmtId="0" fontId="3" fillId="0" borderId="0" xfId="0" applyFont="1"/>`,
			`<xf numFmtId="0" fontId="2" fillId="2" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center" wrapText="1"/></xf>`,
			`<xf numFmtId="0" fontId="0" fillId="0" borderId="1" xfId="0" applyFont="1" applyBorder="1" applyAlignment="1"><alignment horizontal="left" vertical="top" wrapText="1"/></xf>`,
			`<xf numFmtId="0" fontId="0" fillId="0" borderId="1" xfId="0" applyFont="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="top" wrapText="1"/></xf>`,
			`<xf numFmtId="0" fontId="2" fillId="0" borderId="2" xfId="0" applyFont="1" applyBorder="1" applyAlignment="1"><alignment horizontal="left" vertical="center"/></xf>`,
			`<xf numFmtId="0" fontId="0" fillId="0" borderId="2" xfId="0" applyBorder="1"/>`,
			`<xf numFmtId="0" fontId="3" fillId="0" borderId="2" xfId="0" applyFont="1" applyBorder="1" applyAlignment="1"><alignment horizontal="right" vertical="center"/></xf>`,
			`<xf numFmtId="0" fontId="5" fillId="0" borderId="0" xfId="0" applyFont="1"/>`,
		},
		fillMap:  map[string]int{"FFE0E0E0": 2},
		styleMap: map[string]int{"FFE0E0E0_true": 4},
	}
}

func (sb *xlsxStyleBuilder) getCellStyle(hexColor string, isHeader bool) int {
	hex := strings.TrimPrefix(strings.TrimSpace(hexColor), "#")
	if len(hex) == 6 {
		hex = "FF" + strings.ToUpper(hex)
	} else if len(hex) == 8 {
		hex = strings.ToUpper(hex)
	} else {
		if isHeader {
			return 4
		}
		return 6
	}

	key := fmt.Sprintf("%s_%t", hex, isHeader)
	if sID, ok := sb.styleMap[key]; ok {
		return sID
	}

	fillID, ok := sb.fillMap[hex]
	if !ok {
		fillID = len(sb.fills)
		sb.fills = append(sb.fills, fmt.Sprintf(`<fill><patternFill patternType="solid"><fgColor rgb="%s"/></patternFill></fill>`, hex))
		sb.fillMap[hex] = fillID
	}

	fontID := 4
	if isHeader {
		fontID = 2
	}

	sID := len(sb.cellXfs)
	sb.cellXfs = append(sb.cellXfs, fmt.Sprintf(`<xf numFmtId="0" fontId="%d" fillId="%d" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="center" vertical="center" wrapText="1"/></xf>`, fontID, fillID))
	sb.styleMap[key] = sID
	return sID
}

func (sb *xlsxStyleBuilder) buildStylesXML() string {
	var buf strings.Builder
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	buf.WriteString(`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` + "\n")
	buf.WriteString(`  <fonts count="6">
    <font><sz val="12"/><name val="Calibri"/><color rgb="FF000000"/></font>
    <font><b/><sz val="14"/><name val="Calibri"/><color rgb="FF000000"/></font>
    <font><b/><sz val="12"/><name val="Calibri"/><color rgb="FF000000"/></font>
    <font><sz val="12"/><name val="Calibri"/><color rgb="FF555555"/></font>
    <font><b/><sz val="12"/><name val="Calibri"/><color rgb="FFFFFFFF"/></font>
    <font><b/><sz val="12"/><name val="Calibri"/><color rgb="FF555555"/></font>
  </fonts>` + "\n")

	buf.WriteString(fmt.Sprintf(`  <fills count="%d">`+"\n", len(sb.fills)))
	for _, f := range sb.fills {
		buf.WriteString("    ")
		buf.WriteString(f)
		buf.WriteByte('\n')
	}
	buf.WriteString(`  </fills>` + "\n")

	buf.WriteString(`  <borders count="3">
    <border><left/><right/><top/><bottom/></border>
    <border>
      <left style="thin"><color rgb="FF000000"/></left>
      <right style="thin"><color rgb="FF000000"/></right>
      <top style="thin"><color rgb="FF000000"/></top>
      <bottom style="thin"><color rgb="FF000000"/></bottom>
    </border>
    <border>
      <left/>
      <right/>
      <top/>
      <bottom style="hair"><color rgb="FF000000"/></bottom>
    </border>
  </borders>` + "\n")

	buf.WriteString(`  <cellStyleXfs count="1">
    <xf numFmtId="0" fontId="0" fillId="0" borderId="0"/>
  </cellStyleXfs>` + "\n")

	buf.WriteString(fmt.Sprintf(`  <cellXfs count="%d">`+"\n", len(sb.cellXfs)))
	for _, x := range sb.cellXfs {
		buf.WriteString("    ")
		buf.WriteString(x)
		buf.WriteByte('\n')
	}
	buf.WriteString(`  </cellXfs>` + "\n")
	buf.WriteString(`</styleSheet>`)

	return buf.String()
}

func escapeXML(s string) string {
	var needsEscape bool
	for _, r := range s {
		if (r < 0x20 && r != 0x9 && r != 0xA && r != 0xD) ||
			r == '&' || r == '<' || r == '>' || r == '"' || r == '\'' ||
			(r >= 0xD800 && r <= 0xDFFF) || r == 0xFFFE || r == 0xFFFF {
			needsEscape = true
			break
		}
	}
	if !needsEscape {
		return s
	}

	var b strings.Builder
	b.Grow(len(s) + 16)
	for _, r := range s {
		if (r < 0x20 && r != 0x9 && r != 0xA && r != 0xD) ||
			(r >= 0xD800 && r <= 0xDFFF) || r == 0xFFFE || r == 0xFFFF || r > 0x10FFFF {
			continue
		}
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&apos;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

const rootRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>
</Relationships>`
