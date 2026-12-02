package export

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"imeca/pkg/schema"
)

func init() {
	register(&pdfExporter{})
}

// Page geometry (A4 portrait dimensions in points: 1 pt = 1/72 in).
const (
	pageWidth    = 595.0 // Standard A4 width (595 pt ≈ 210 mm)
	pageHeight   = 842.0 // Standard A4 height (842 pt ≈ 297 mm)
	marginLeft   = 30.0  // Left page margin
	marginRight  = 30.0  // Right page margin
	marginTop    = 30.0  // Top page margin
	marginBottom = 30.0  // Bottom page margin
)

// Pagination and page-break policies for layout blocks.
const (
	pdfAllowSplitIntroBlock = true // Allow breaking a table or matrix away from its preceding intro or legend block
	pdfAllowSplitTable      = true // Allow splitting assessment table rows across page boundaries
	pdfTableMinInitialRows  = 2    // Minimum required data rows on the first page before breaking
)

// Spacing between tables and sections.
const (
	pdfSectionTitleHeight      = 22.0 // Vertical offset for section header (8 pt lead-in + 14 pt trailing spacing)
	pdfSectionTitleMarginAfter = 14.0 // Spacing after section divider rule before content
	pdfTableMarginBottom       = 28.0 // Trailing margin after a table, matrix, or note before the next element
	pdfMatrixNoteMarginBefore  = 5.0  // Vertical gap between the matrix grid and the zero-criticality notice
)

// Table header and title spacing.
const (
	pdfTableTitleMarginAfter   = 8.0  // Offset from table/matrix title to its top border
	pdfMatrixTitleMarginBefore = 10.0 // Lead-in spacing before matrix title from the preceding block
)

// Typography metrics and font sizes (in points: 1 pt = 1/72 in).
const (
	pdfFontSizeReportTitle      = 15.0 // Main report title
	pdfFontSizeSectionTitle     = 13.5 // Section title header
	pdfFontSizeTableTitle       = 12.0 // Table and matrix titles
	pdfFontSizeTableHeader      = 11.0 // Table column headers and matrix axis labels
	pdfFontSizeTableCell        = 11.0 // Assessment table body cells and general text
	pdfFontSizeMatrixDataCell   = 10.0 // Matrix data cell values
	pdfFontSizeCalloutHeader    = 11.0 // Legend and experts block titles
	pdfFontSizeCalloutText      = 10.5 // Legend items, expert rows, and callout notices
	pdfFontSizeMeta             = 10.0 // Application metadata in report header
	pdfFontLineHeightMultiplier = 1.15 // Standard line pitch factor for multi-line wrapped text
)

// Assessment table row and cell layout metrics.
const (
	pdfAssessmentHeaderRowHeight = 20.0 // Header row height in assessment tables
	pdfAssessmentBaseRowHeight   = 20.0 // Base data row height
	pdfAssessmentLineStep        = 13.0 // Line pitch for multi-line wrapped cell text
)

// Criticality matrix cell and layout dimensions.
const (
	pdfMatrixLegendItemHeight   = 15.0 // Height of an individual legend item row
	pdfMatrixLegendHeaderHeight = 28.0 // Base height of legend container (title + padding)
	pdfMatrixLegendMarginBottom = 18.0 // Margin below legend block before matrix grid
	pdfMatrixBaseCellHeight     = 22.0 // Base matrix cell row height
	pdfMatrixMinCellHeight      = 16.0 // Minimum cell height under adaptive compression
	pdfMatrixMaxCellWidth       = 80.0 // Maximum column width for matrix data cells
	pdfMatrixTightCellWidth     = 50.0 // Column width threshold that triggers label column compression
	pdfMatrixNoteHeight         = 26.0 // Height of the zero-criticality notice callout
)

// Experts container layout metrics.
const (
	pdfExpertItemHeight   = 18.0
	pdfExpertHeaderHeight = 30.0
	pdfExpertMarginBottom = 32.0
)

type pdfExporter struct {
	fontOnce sync.Once
	fonts    *pdfFonts
	fontErr  error
}

func (p *pdfExporter) Extension() string { return "pdf" }

func (p *pdfExporter) ensureFonts() (*pdfFonts, error) {
	p.fontOnce.Do(func() {
		p.fonts, p.fontErr = loadPDFFonts()
	})
	return p.fonts, p.fontErr
}

func (p *pdfExporter) Export(ctx context.Context, proj *schema.Project, doc ReportDocument) (string, error) {
	if errCtx := ctx.Err(); errCtx != nil {
		return "", errCtx
	}
	path, err := prepareNamedOutputDir(proj, doc, p.Extension())
	if err != nil {
		return "", err
	}
	fonts, err := p.ensureFonts()
	if err != nil {
		return "", err
	}
	if errGen := generatePDFDocument(ctx, path, doc, fonts); errGen != nil {
		return "", errGen
	}
	return path, nil
}

type pdfDocBuilder struct {
	buf     bytes.Buffer
	offsets []int
}

func (p *pdfDocBuilder) writeHeader() {
	p.buf.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
}

func (p *pdfDocBuilder) addObj(content string) int {
	id := len(p.offsets) + 1
	p.offsets = append(p.offsets, p.buf.Len())
	p.buf.WriteString(fmt.Sprintf("%d 0 obj\n%s\nendobj\n", id, content))
	return id
}

func (p *pdfDocBuilder) addStreamObj(streamContent string, extra ...string) int {
	id := len(p.offsets) + 1
	p.offsets = append(p.offsets, p.buf.Len())
	extraStr := ""
	if len(extra) > 0 && extra[0] != "" {
		extraStr = " " + extra[0]
	}
	p.buf.WriteString(fmt.Sprintf("%d 0 obj\n<< /Length %d%s >>\nstream\n", id, len(streamContent), extraStr))
	p.buf.WriteString(streamContent)
	p.buf.WriteString("\nendstream\nendobj\n")
	return id
}

func (p *pdfDocBuilder) finish(catalogID int) []byte {
	xrefOffset := p.buf.Len()
	p.buf.WriteString(fmt.Sprintf("xref\n0 %d\r\n", len(p.offsets)+1))
	p.buf.WriteString("0000000000 65535 f\r\n")
	for _, off := range p.offsets {
		p.buf.WriteString(fmt.Sprintf("%010d 00000 n\r\n", off))
	}
	p.buf.WriteString(fmt.Sprintf("trailer\r\n<< /Size %d /Root %d 0 R >>\r\nstartxref\r\n%d\r\n%%%%EOF\r\n", len(p.offsets)+1, catalogID, xrefOffset))
	return p.buf.Bytes()
}

func encodePDFText(fonts *pdfFonts, s string, fontName ...string) string {
	return fonts.encodeText(s, fontName...)
}

func textWidth(fonts *pdfFonts, s string, fontSize float64, fontName ...string) float64 {
	return fonts.textWidth(s, fontSize, fontName...)
}

func parseHexColor(hex string) (float64, float64, float64) {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) == 6 {
		var r, g, b uint8
		if _, err := fmt.Sscanf(hex, "%02x%02x%02x", &r, &g, &b); err == nil {
			return float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0
		}
	}
	return 0.878, 0.878, 0.878
}

func writePDFReportHeader(cs *bytes.Buffer, fonts *pdfFonts, projectHeader string, appName string, reportTitle string, pageWidth, marginLeft, marginRight float64, y *float64) {
	maxWidth := pageWidth - marginLeft - marginRight
	projLine := strings.ToUpper(projectHeader)
	cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0.22 0.28 0.31 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableHeader, marginLeft, *y, encodePDFText(fonts, projLine, "/F2")))

	appNameUpper := strings.ToUpper(appName)
	fontSize := pdfFontSizeMeta
	appW := textWidth(fonts, appNameUpper, fontSize, "/F2")
	appX := (pageWidth - marginRight) - appW
	cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0.47 0.56 0.61 rg %.1f %.1f Td %s Tj ET\n", fontSize, appX, *y, encodePDFText(fonts, appNameUpper, "/F2")))

	*y -= 10.0
	cs.WriteString("0.15 0.20 0.22 RG 1.0 w\n")
	cs.WriteString(fmt.Sprintf("%.1f %.1f m %.1f %.1f l S\n", marginLeft, *y, pageWidth-marginRight, *y))

	*y -= 28.0
	titleLines := splitCellTextToLines(fonts, reportTitle, pdfFontSizeReportTitle, maxWidth, true, "/F2")
	for i, line := range titleLines {
		if i > 0 {
			*y -= 18.0
		}
		cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0.10 0.14 0.49 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeReportTitle, marginLeft, *y, encodePDFText(fonts, line, "/F2")))
	}

	*y -= 10.0
	cs.WriteString("0.88 0.88 0.88 RG 0.75 w\n")
	cs.WriteString(fmt.Sprintf("%.1f %.1f m %.1f %.1f l S\n", marginLeft, *y, pageWidth-marginRight, *y))
	*y -= 14.0
}

func tokenizeCellText(text string, isHeader bool) []string {
	tokens := make([]string, 0, 8)
	var cur strings.Builder

	for _, r := range text {
		isDelim := r == ' ' || r == ','
		if isHeader && (r == '-' || r == '/') {
			isDelim = true
		}

		if isDelim {
			if r != ' ' {
				cur.WriteRune(r)
			}
			if cur.Len() > 0 {
				tokens = append(tokens, cur.String())
				cur.Reset()
			}
		} else {
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

func splitCellTextToLines(fonts *pdfFonts, text string, fontSize float64, maxWidth float64, isHeader bool, fontName ...string) []string {
	if text == "" {
		return nil
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if maxWidth <= 0 {
		return []string{text}
	}

	fn := "/F1"
	if len(fontName) > 0 && fontName[0] != "" {
		fn = fontName[0]
	} else if isHeader {
		fn = "/F2"
	}

	totalW := textWidth(fonts, text, fontSize, fn)
	if totalW <= maxWidth && !strings.Contains(text, "\n") {
		return []string{text}
	}

	if strings.Contains(text, "\n") {
		parts := strings.Split(text, "\n")
		lines := make([]string, 0, len(parts))
		for _, p := range parts {
			lines = append(lines, splitCellTextToLines(fonts, p, fontSize, maxWidth, isHeader, fn)...)
		}
		return lines
	}

	tokens := tokenizeCellText(text, isHeader)
	if len(tokens) == 0 {
		return []string{text}
	}

	lines := make([]string, 0, len(tokens))
	var curLine strings.Builder
	curW := 0.0
	spaceW := textWidth(fonts, " ", fontSize, fn)
	prevEndsNoSpace := false

	for _, tok := range tokens {
		tokW := textWidth(fonts, tok, fontSize, fn)
		if curLine.Len() == 0 {
			curLine.WriteString(tok)
			curW = tokW
			prevEndsNoSpace = strings.HasSuffix(tok, "-") || strings.HasSuffix(tok, "/")
			continue
		}

		sep := " "
		sepW := spaceW
		if prevEndsNoSpace {
			sep = ""
			sepW = 0.0
		}

		if curW+sepW+tokW <= maxWidth {
			if sep != "" {
				curLine.WriteString(sep)
			}
			curLine.WriteString(tok)
			curW += sepW + tokW
		} else {
			lines = append(lines, curLine.String())
			curLine.Reset()
			curLine.WriteString(tok)
			curW = tokW
		}
		prevEndsNoSpace = strings.HasSuffix(tok, "-") || strings.HasSuffix(tok, "/")
	}

	if curLine.Len() > 0 {
		lines = append(lines, curLine.String())
	}

	return lines
}

func renderPDFCellText(cs *bytes.Buffer, fonts *pdfFonts, text string, fontName string, fontSize float64, rT, gT, bT float64, curX, drawY, cellSpanW, cellSpanH float64, isHeader bool, singleRowH ...float64) {
	if text == "" {
		return
	}

	lines := splitCellTextToLines(fonts, text, fontSize, cellSpanW-6.0, isHeader, fontName)
	if len(lines) == 0 {
		return
	}

	lineHeight := fontSize * pdfFontLineHeightMultiplier
	midY := drawY + cellSpanH/2.0
	firstLineY := midY + (float64(len(lines)-1)*lineHeight)/2.0 - (fontSize * 0.35)

	if len(singleRowH) > 0 && singleRowH[0] > 0 {
		topRowMidY := (drawY + cellSpanH) - singleRowH[0]/2.0
		firstLineY = topRowMidY - (fontSize * 0.35)
	}

	if len(lines) > 1 {
		maxAllowedFirstLineY := (drawY + cellSpanH) - (fontSize * 0.75) - 2.5
		minAllowedFirstLineY := drawY + (fontSize * 0.30) + 3.0 + float64(len(lines)-1)*lineHeight
		if firstLineY < minAllowedFirstLineY {
			firstLineY = minAllowedFirstLineY
		}
		if firstLineY > maxAllowedFirstLineY {
			firstLineY = maxAllowedFirstLineY
		}
	}

	for i, line := range lines {
		trimmedLine := strings.TrimSpace(line)
		lineX := curX + (cellSpanW-textWidth(fonts, trimmedLine, fontSize, fontName))/2.0
		lineY := firstLineY - float64(i)*lineHeight
		cs.WriteString(fmt.Sprintf("BT %s %.1f Tf %.3f %.3f %.3f rg %.1f %.1f Td %s Tj ET\n", fontName, fontSize, rT, gT, bT, lineX, lineY, encodePDFText(fonts, trimmedLine, fontName)))
	}
}

func renderPDFLegendBox(cs *bytes.Buffer, fonts *pdfFonts, headerText string, items []schema.MatrixLegendItem, margin, boxWidth float64, y *float64) {
	boxHeight := float64(len(items))*pdfMatrixLegendItemHeight + pdfMatrixLegendHeaderHeight
	boxY := *y - boxHeight

	cs.WriteString("0.961 0.969 0.973 rg\n")
	cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re f\n", margin, boxY, boxWidth, boxHeight))
	cs.WriteString("0.812 0.847 0.863 RG 0.75 w\n")
	cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", margin, boxY, boxWidth, boxHeight))

	textY := *y - 16.0
	cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0.22 0.28 0.31 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeCalloutHeader, margin+12.0, textY, encodePDFText(fonts, headerText, "/F2")))
	textY -= 16.0
	for _, item := range items {
		itemStr := fmt.Sprintf("%s. %s (%.2f, %.2f)", item.Number, item.Label, item.Probability, item.Severity)
		cs.WriteString(fmt.Sprintf("BT /F1 %.1f Tf 0.13 0.13 0.13 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeCalloutText, margin+12.0, textY, encodePDFText(fonts, itemStr, "/F1")))
		textY -= 15.0
	}
	*y = boxY - pdfMatrixLegendMarginBottom
}

func estimateMatrixGridHeight(fonts *pdfFonts, tbl *schema.MatrixExportTable) float64 {
	if tbl == nil {
		return 0
	}
	_, _, _, h := calculateMatrixDimensions(fonts, tbl, pageWidth-marginLeft-marginRight)
	return h
}

func calculateMatrixDimensions(fonts *pdfFonts, tbl *schema.MatrixExportTable, boxWidth float64) (colAxisW, cellW float64, rowHeights []float64, gridTotalH float64) {
	if tbl == nil || tbl.TotalRows <= 0 {
		return 0, 0, nil, 0
	}
	probHeader := ""
	if len(tbl.Cells) > 0 && len(tbl.Cells[0]) > 0 {
		probHeader = tbl.Cells[0][0].Text
	}

	words := strings.Fields(probHeader)
	maxWordW := 0.0
	for _, w := range words {
		if tw := textWidth(fonts, w, pdfFontSizeTableHeader, "/F2"); tw > maxWordW {
			maxWordW = tw
		}
	}
	minAxisW := max(maxWordW+8.0, 50.0)

	twoLineW := minAxisW
	if len(words) >= 2 {
		bestTwoLineW := 1e9
		for split := 1; split < len(words); split++ {
			line1 := strings.Join(words[:split], " ")
			line2 := strings.Join(words[split:], " ")
			w1 := textWidth(fonts, line1, pdfFontSizeTableHeader, "/F2")
			w2 := textWidth(fonts, line2, pdfFontSizeTableHeader, "/F2")
			bestTwoLineW = min(bestTwoLineW, max(w1, w2))
		}
		if bestTwoLineW < 1e8 {
			twoLineW = bestTwoLineW + 12.0
		}
	} else if len(words) == 1 {
		twoLineW = textWidth(fonts, words[0], pdfFontSizeTableHeader, "/F2") + 12.0
	}
	twoLineW = max(twoLineW, minAxisW)

	numDataCols := tbl.TotalCols - 1
	if numDataCols <= 0 {
		colAxisW = twoLineW
		cellW = 58.0
	} else {
		remW := boxWidth - twoLineW
		cW := remW / float64(numDataCols)
		if cW >= pdfMatrixTightCellWidth {
			colAxisW = twoLineW
			cellW = min(cW, pdfMatrixMaxCellWidth)
		} else {
			neededExtra := (pdfMatrixTightCellWidth - cW) * float64(numDataCols)
			canReduce := twoLineW - minAxisW
			if canReduce > 0 {
				reduction := min(neededExtra, canReduce)
				colAxisW = twoLineW - reduction
			} else {
				colAxisW = minAxisW
			}
			remW = boxWidth - colAxisW
			cellW = remW / float64(numDataCols)
		}
	}

	lineHeight := pdfFontSizeTableHeader * pdfFontLineHeightMultiplier

	neededSevH := pdfMatrixBaseCellHeight
	minSevH := pdfMatrixMinCellHeight
	if len(tbl.Cells) > 0 && len(tbl.Cells[0]) > 1 && tbl.Cells[0][1].Text != "" && numDataCols > 0 {
		sevWidth := float64(numDataCols) * cellW
		sevLines := splitCellTextToLines(fonts, tbl.Cells[0][1].Text, pdfFontSizeTableHeader, sevWidth-6.0, true, "/F2")
		if len(sevLines) > 1 {
			neededSevH = float64(len(sevLines))*lineHeight + 6.0
			minSevH = float64(len(sevLines))*lineHeight + 4.0
		}
	}

	baseHdrRowH := max(pdfMatrixBaseCellHeight, neededSevH)
	minHdrRowH := max(pdfMatrixMinCellHeight, minSevH)

	headerLines := splitCellTextToLines(fonts, probHeader, pdfFontSizeTableHeader, colAxisW-6.0, true, "/F2")
	if len(headerLines) > 1 {
		neededBelowMid := float64(len(headerLines)-1)*lineHeight + (pdfFontSizeTableHeader * 0.65) + 4.0
		minBelowMid := float64(len(headerLines)-1)*lineHeight + (pdfFontSizeTableHeader * 0.65) + 2.5
		if neededH := neededBelowMid / 1.5; neededH > baseHdrRowH {
			baseHdrRowH = neededH
		}
		if minHReq := minBelowMid / 1.5; minHReq > minHdrRowH {
			minHdrRowH = minHReq
		}
	}
	if minHdrRowH > baseHdrRowH {
		baseHdrRowH = minHdrRowH
	}

	baseDataRowH := pdfMatrixBaseCellHeight
	minDataRowH := pdfMatrixMinCellHeight

	numDataRows := max(0, tbl.TotalRows-2)
	baseHeaderH := 0.0
	minHeaderH := 0.0
	if tbl.TotalRows >= 1 {
		baseHeaderH += baseHdrRowH
		minHeaderH += minHdrRowH
	}
	if tbl.TotalRows >= 2 {
		baseHeaderH += baseHdrRowH
		minHeaderH += minHdrRowH
	}

	baseDataH := float64(numDataRows) * baseDataRowH
	minDataH := float64(numDataRows) * minDataRowH

	baseGridH := baseHeaderH + baseDataH
	overheadH := (pdfMatrixTitleMarginBefore + pdfTableTitleMarginAfter) + pdfTableMarginBottom
	if tbl.ZeroCriticalityNote != "" {
		overheadH += pdfMatrixNoteMarginBefore + pdfMatrixNoteHeight
	}

	baseTotalH := overheadH + baseGridH
	usablePageH := pageHeight - marginTop - marginBottom

	rowHeights = make([]float64, tbl.TotalRows)

	if baseTotalH > usablePageH && tbl.TotalRows > 0 {
		availForGrid := usablePageH - overheadH
		excess := baseGridH - availForGrid

		maxHdrComp := max(0.0, baseHeaderH-minHeaderH)
		maxDataComp := max(0.0, baseDataH-minDataH)
		totalComp := maxHdrComp + maxDataComp

		hdrCompRatio := 0.0
		dataCompRatio := 0.0
		if totalComp > 0 {
			compRatio := min(1.0, excess/totalComp)
			hdrCompRatio = compRatio
			dataCompRatio = compRatio
		}

		hdrRowH := baseHdrRowH
		if baseHdrRowH > minHdrRowH {
			hdrRowH = baseHdrRowH - hdrCompRatio*(baseHdrRowH-minHdrRowH)
		}
		dataH := baseDataRowH
		if numDataRows > 0 && baseDataRowH > minDataRowH {
			dataH = baseDataRowH - dataCompRatio*(baseDataRowH-minDataRowH)
		}

		if tbl.TotalRows >= 1 {
			rowHeights[0] = hdrRowH
		}
		if tbl.TotalRows >= 2 {
			rowHeights[1] = hdrRowH
		}
		for r := 2; r < tbl.TotalRows; r++ {
			rowHeights[r] = dataH
		}
		gridH := 0.0
		for _, rh := range rowHeights {
			gridH += rh
		}
		gridTotalH = overheadH + gridH
	} else {
		if tbl.TotalRows >= 1 {
			rowHeights[0] = baseHdrRowH
		}
		if tbl.TotalRows >= 2 {
			rowHeights[1] = baseHdrRowH
		}
		for r := 2; r < tbl.TotalRows; r++ {
			rowHeights[r] = baseDataRowH
		}
		gridTotalH = baseTotalH
	}

	return colAxisW, cellW, rowHeights, gridTotalH
}

func renderPDFMatrixGrid(cs *bytes.Buffer, fonts *pdfFonts, tbl *schema.MatrixExportTable, margin, colAxisW, cellW float64, rowHeights []float64, y *float64) {
	if tbl == nil || tbl.TotalRows <= 0 || tbl.TotalCols <= 0 || len(tbl.Cells) < tbl.TotalRows {
		return
	}
	for r := 0; r < tbl.TotalRows; r++ {
		if len(tbl.Cells[r]) < tbl.TotalCols {
			return
		}
	}

	*y -= pdfMatrixTitleMarginBefore
	cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0.15 0.20 0.22 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableTitle, margin, *y, encodePDFText(fonts, tbl.Title, "/F2")))
	*y -= pdfTableTitleMarginAfter

	matrixTotalW := colAxisW
	if tbl.TotalCols > 1 {
		matrixTotalW += float64(tbl.TotalCols-1) * cellW
	}

	skip := make([][]bool, tbl.TotalRows)
	for r := 0; r < tbl.TotalRows; r++ {
		skip[r] = make([]bool, tbl.TotalCols)
	}
	for _, m := range tbl.MergedRanges {
		if m.StartRow < 0 || m.EndRow >= tbl.TotalRows || m.StartCol < 0 || m.EndCol >= tbl.TotalCols || m.StartRow > m.EndRow || m.StartCol > m.EndCol {
			continue
		}
		for r := m.StartRow; r <= m.EndRow; r++ {
			for c := m.StartCol; c <= m.EndCol; c++ {
				if r != m.StartRow || c != m.StartCol {
					skip[r][c] = true
				}
			}
		}
	}
	for r := 0; r < tbl.TotalRows; r++ {
		for c := 0; c < tbl.TotalCols; c++ {
			cell := tbl.Cells[r][c]
			if cell.RowSpan > 1 || cell.ColSpan > 1 {
				for dr := 0; dr < cell.RowSpan; dr++ {
					for dc := 0; dc < cell.ColSpan; dc++ {
						if (dr != 0 || dc != 0) && r+dr < tbl.TotalRows && c+dc < tbl.TotalCols {
							skip[r+dr][c+dc] = true
						}
					}
				}
			}
		}
	}

	gridTopY := *y
	rowTopY := make([]float64, tbl.TotalRows)
	rowBottomY := make([]float64, tbl.TotalRows)
	curRowTop := gridTopY
	for r := 0; r < tbl.TotalRows; r++ {
		rh := pdfMatrixBaseCellHeight
		if r < len(rowHeights) && rowHeights[r] > 0 {
			rh = rowHeights[r]
		}
		rowTopY[r] = curRowTop
		curRowTop -= rh
		rowBottomY[r] = curRowTop
	}
	gridBottomY := curRowTop

	for r := 0; r < tbl.TotalRows; r++ {
		curX := margin
		for c := 0; c < tbl.TotalCols; c++ {
			thisColW := cellW
			if c == 0 {
				thisColW = colAxisW
			}
			if skip[r][c] {
				curX += thisColW
				continue
			}
			cell := tbl.Cells[r][c]
			cellSpanW := 0.0
			for i := 0; i < cell.ColSpan; i++ {
				w := cellW
				if c+i == 0 {
					w = colAxisW
				}
				cellSpanW += w
			}
			endRow := r + cell.RowSpan - 1
			if endRow >= tbl.TotalRows {
				endRow = tbl.TotalRows - 1
			}
			cellSpanH := rowTopY[r] - rowBottomY[endRow]
			drawY := rowBottomY[endRow]

			rG, gG, bG := parseHexColor(cell.BgColorHex)
			cs.WriteString(fmt.Sprintf("%.3f %.3f %.3f rg\n", rG, gG, bG))
			cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re f\n", curX, drawY, cellSpanW, cellSpanH))
			cs.WriteString("0.467 0.467 0.467 RG 0.5 w\n")
			cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", curX, drawY, cellSpanW, cellSpanH))

			if cell.Text != "" {
				isHeader := cell.IsHeader
				fontName := "/F1"
				fontSize := pdfFontSizeMatrixDataCell
				rT, gT, bT := 0.0, 0.0, 0.0
				if isHeader {
					fontName = "/F2"
					fontSize = pdfFontSizeTableHeader
				} else {
					fontName = "/F2"
					rT, gT, bT = 1.0, 1.0, 1.0
				}
				if isHeader && cell.RowSpan > 1 {
					singleH := rowTopY[r] - rowBottomY[r]
					renderPDFCellText(cs, fonts, cell.Text, fontName, fontSize, rT, gT, bT, curX, drawY, cellSpanW, cellSpanH, isHeader, singleH)
				} else {
					renderPDFCellText(cs, fonts, cell.Text, fontName, fontSize, rT, gT, bT, curX, drawY, cellSpanW, cellSpanH, isHeader)
				}
			}
			curX += thisColW
		}
	}

	if tbl.ZeroCriticalityNote != "" {
		noteH := pdfMatrixNoteHeight
		noteY := gridBottomY - pdfMatrixNoteMarginBefore - noteH
		cs.WriteString("1.000 0.973 0.882 rg\n")
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re f\n", margin, noteY, matrixTotalW, noteH))
		cs.WriteString("1.000 0.561 0.000 rg\n")
		cs.WriteString(fmt.Sprintf("%.1f %.1f 4.0 %.1f re f\n", margin, noteY, noteH))
		cs.WriteString(fmt.Sprintf("BT /F1 %.1f Tf 0.13 0.13 0.13 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeCalloutText, margin+12.0, noteY+8.0, encodePDFText(fonts, tbl.ZeroCriticalityNote, "/F1")))
		*y = noteY - pdfTableMarginBottom
	} else {
		*y = gridBottomY - pdfTableMarginBottom
	}
}

func renderPDFMatrixExportTable(r *pdfDocumentRenderer, tbl *schema.MatrixExportTable) {
	if tbl == nil {
		return
	}
	usableH := r.pageHeight - r.marginTop - r.marginBottom
	matH := estimateMatrixTableHeight(r.fonts, tbl)
	boxWidth := r.pageWidth - r.marginLeft - r.marginRight

	if !pdfAllowSplitIntroBlock && matH <= usableH {
		if r.currentY-matH < r.marginBottom && r.currentY < r.pageHeight-r.marginTop-1.0 {
			r.newPage()
		}
	} else if len(tbl.Legend) > 0 {
		minLegendH := pdfMatrixLegendHeaderHeight + 2*pdfMatrixLegendItemHeight + pdfMatrixLegendMarginBottom
		if r.currentY-minLegendH < r.marginBottom && r.currentY < r.pageHeight-r.marginTop-1.0 {
			r.newPage()
		}
	} else if len(tbl.Legend) == 0 {
		if r.currentY-matH < r.marginBottom && r.currentY < r.pageHeight-r.marginTop-1.0 {
			r.newPage()
		}
	}

	if len(tbl.Legend) > 0 {
		legendItems := tbl.Legend
		isFirstBatch := true
		for len(legendItems) > 0 {
			headerH := pdfMatrixLegendHeaderHeight
			usableSpace := r.currentY - r.marginBottom - headerH - pdfMatrixLegendMarginBottom
			maxItems := int(usableSpace / pdfMatrixLegendItemHeight)
			if maxItems < 2 && r.currentY < r.pageHeight-r.marginTop-60.0 {
				r.newPage()
				continue
			}
			maxItems = max(1, min(maxItems, len(legendItems)))
			batch := legendItems[:maxItems]
			legendItems = legendItems[maxItems:]

			headerText := tbl.LegendFormat + ":"
			if !isFirstBatch {
				headerText = tbl.LegendFormat + "..."
			}
			renderPDFLegendBox(r.curCS(), r.fonts, headerText, batch, r.marginLeft, boxWidth, &r.currentY)
			isFirstBatch = false
		}
	}

	colAxisW, cellW, rowHeights, gridTotalH := calculateMatrixDimensions(r.fonts, tbl, boxWidth)

	if r.currentY-gridTotalH < r.marginBottom && r.currentY < r.pageHeight-r.marginTop-1.0 {
		r.newPage()
	}

	renderPDFMatrixGrid(r.curCS(), r.fonts, tbl, r.marginLeft, colAxisW, cellW, rowHeights, &r.currentY)
}

func writeMultiPagePDF(ctx context.Context, path string, pageStreams []string, fonts *pdfFonts) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	builder := &pdfDocBuilder{}
	builder.writeHeader()

	f1 := fonts.get("/F1")
	f2 := fonts.get("/F2")
	var f1ID, f2ID int
	if f1 != nil && f2 != nil {
		f1ID = f1.buildPDFObjects(builder)
		f2ID = f2.buildPDFObjects(builder)
	} else {
		f1ID = builder.addObj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
		f2ID = builder.addObj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	}

	numPages := len(pageStreams)
	if numPages == 0 {
		numPages = 1
		pageStreams = []string{""}
	}

	streamIDs := make([]int, numPages)
	for i := 0; i < numPages; i++ {
		streamIDs[i] = builder.addStreamObj(pageStreams[i])
	}

	pagesID := len(builder.offsets) + numPages + 1
	pageIDs := make([]int, numPages)
	for i := 0; i < numPages; i++ {
		pageObj := fmt.Sprintf("<< /Type /Page /Parent %d 0 R /Resources << /Font << /F1 %d 0 R /F2 %d 0 R >> >> /MediaBox [0 0 %.0f %.0f] /Contents %d 0 R >>", pagesID, f1ID, f2ID, pageWidth, pageHeight, streamIDs[i])
		pageIDs[i] = builder.addObj(pageObj)
	}

	var kids strings.Builder
	for _, pid := range pageIDs {
		kids.WriteString(fmt.Sprintf("%d 0 R ", pid))
	}

	pagesObj := fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.TrimSpace(kids.String()), numPages)
	builder.addObj(pagesObj)

	catID := builder.addObj(fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pagesID))

	data := builder.finish(catID)
	return os.WriteFile(filepath.Clean(path), data, 0600)
}

type pdfDocumentRenderer struct {
	fonts        *pdfFonts
	pages        []bytes.Buffer
	pageWidth    float64
	pageHeight   float64
	marginLeft   float64
	marginRight  float64
	marginTop    float64
	marginBottom float64
	currentY     float64
}

func newPDFDocumentRenderer(fonts *pdfFonts) *pdfDocumentRenderer {
	r := &pdfDocumentRenderer{
		fonts:        fonts,
		pageWidth:    pageWidth,
		pageHeight:   pageHeight,
		marginLeft:   marginLeft,
		marginRight:  marginRight,
		marginTop:    marginTop,
		marginBottom: marginBottom,
		currentY:     pageHeight - marginTop,
	}
	r.pages = append(r.pages, bytes.Buffer{})
	return r
}

func (r *pdfDocumentRenderer) newPage() {
	r.pages = append(r.pages, bytes.Buffer{})
	r.currentY = r.pageHeight - r.marginTop
}

func (r *pdfDocumentRenderer) curCS() *bytes.Buffer {
	return &r.pages[len(r.pages)-1]
}

func (r *pdfDocumentRenderer) toPageStreams() []string {
	streams := make([]string, len(r.pages))
	for i := range r.pages {
		streams[i] = r.pages[i].String()
	}
	return streams
}

func renderPDFSectionTitle(cs *bytes.Buffer, fonts *pdfFonts, title string, marginLeft, marginRight, pageWidth float64, y *float64) {
	maxWidth := pageWidth - marginLeft - marginRight
	lines := splitCellTextToLines(fonts, title, pdfFontSizeSectionTitle, maxWidth, true, "/F2")
	for i, line := range lines {
		if i > 0 {
			*y -= 16.0
		}
		cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0.051 0.278 0.631 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeSectionTitle, marginLeft, *y, encodePDFText(fonts, line, "/F2")))
	}
	*y -= 8.0
	cs.WriteString("0.878 0.878 0.878 RG 0.75 w\n")
	cs.WriteString(fmt.Sprintf("%.1f %.1f m %.1f %.1f l S\n", marginLeft, *y, pageWidth-marginRight, *y))
	*y -= pdfSectionTitleMarginAfter
}

func estimateAssessmentTableHeight(fonts *pdfFonts, tbl *schema.AssessmentTable, nExp int, availableWidth float64) float64 {
	if tbl == nil {
		return 0
	}
	multiExp := nExp > 1
	headerH := pdfAssessmentHeaderRowHeight
	if multiExp {
		headerH = pdfAssessmentHeaderRowHeight * 2
	}
	colAWidth, colCMWidth, _, _, _ := calculateAssessmentTableLayout(fonts, tbl, nExp, availableWidth)
	totalRowsH := 0.0
	for i := range tbl.Rows {
		_, _, rowH := assessmentTableRowLines(fonts, &tbl.Rows[i], tbl.WithCM, colAWidth, colCMWidth)
		totalRowsH += rowH
	}
	titleH := pdfTableTitleMarginAfter
	return titleH + headerH + totalRowsH + pdfTableMarginBottom
}

func estimateAssessmentTableMinInitialHeight(fonts *pdfFonts, tbl *schema.AssessmentTable, nExp int, availableWidth float64) float64 {
	if tbl == nil {
		return 0
	}
	multiExp := nExp > 1
	headerH := pdfAssessmentHeaderRowHeight
	if multiExp {
		headerH = pdfAssessmentHeaderRowHeight * 2
	}
	colAWidth, colCMWidth, _, _, _ := calculateAssessmentTableLayout(fonts, tbl, nExp, availableWidth)
	minRows := max(1, min(pdfTableMinInitialRows, len(tbl.Rows)))
	initialRowsH := 0.0
	for i := 0; i < minRows; i++ {
		_, _, rowH := assessmentTableRowLines(fonts, &tbl.Rows[i], tbl.WithCM, colAWidth, colCMWidth)
		initialRowsH += rowH
	}
	titleH := pdfTableTitleMarginAfter
	return titleH + headerH + initialRowsH
}

func estimateMatrixTableHeight(fonts *pdfFonts, tbl *schema.MatrixExportTable) float64 {
	if tbl == nil {
		return 0
	}
	h := estimateMatrixGridHeight(fonts, tbl)
	if len(tbl.Legend) > 0 {
		h += float64(len(tbl.Legend))*pdfMatrixLegendItemHeight + pdfMatrixLegendHeaderHeight + pdfMatrixLegendMarginBottom
	}
	return h
}

func calculateAssessmentTableLayout(fonts *pdfFonts, tbl *schema.AssessmentTable, nExp int, availableWidth float64) (colAWidth, colCMWidth, colExpWidth, colAvgWidth, scoreW float64) {
	if tbl == nil {
		return 0, 0, 0, 0, 0
	}
	multiExp := nExp > 1
	hPadding := 6.0

	if multiExp {
		maxAvgW := textWidth(fonts, tbl.AverageHeader, pdfFontSizeTableHeader, "/F2")
		for i := range tbl.Rows {
			row := &tbl.Rows[i]
			if w := textWidth(fonts, row.Average.Formatted, pdfFontSizeTableCell); w > maxAvgW {
				maxAvgW = w
			}
		}
		colAvgWidth = maxAvgW + 2.0*hPadding

		maxExpW := 0.0
		for i := 0; i < nExp; i++ {
			if w := textWidth(fonts, fmt.Sprintf("%d", i+1), pdfFontSizeTableHeader, "/F2"); w > maxExpW {
				maxExpW = w
			}
		}
		for i := range tbl.Rows {
			row := &tbl.Rows[i]
			for expIdx := 0; expIdx < nExp; expIdx++ {
				val := "-"
				if expIdx < len(row.PerExpert) {
					val = row.PerExpert[expIdx].Formatted
				}
				if w := textWidth(fonts, val, pdfFontSizeTableCell); w > maxExpW {
					maxExpW = w
				}
			}
		}
		colExpWidth = maxExpW + 2.0*hPadding

		scoreTotalW := float64(nExp)*colExpWidth + colAvgWidth
		maxScoreAllowed := availableWidth * 0.55
		if scoreTotalW > maxScoreAllowed && nExp > 0 {
			excess := scoreTotalW - maxScoreAllowed
			reductionPerExp := excess / float64(nExp)
			colExpWidth = max(0, colExpWidth-reductionPerExp)
			scoreTotalW = float64(nExp)*colExpWidth + colAvgWidth
		}

		textRemainingW := max(0, availableWidth-scoreTotalW)

		if tbl.WithCM {
			colAWidth = textRemainingW * 0.52
			colCMWidth = textRemainingW * 0.48
		} else {
			colAWidth = textRemainingW
			colCMWidth = 0.0
		}
		scoreW = colAvgWidth
	} else {
		maxScW := textWidth(fonts, tbl.ScoreHeader, pdfFontSizeTableHeader, "/F2")
		for i := range tbl.Rows {
			row := &tbl.Rows[i]
			if w := textWidth(fonts, row.Average.Formatted, pdfFontSizeTableCell); w > maxScW {
				maxScW = w
			}
		}
		scoreW = maxScW + 2.0*hPadding
		colAvgWidth = scoreW
		colExpWidth = scoreW

		textRemainingW := max(0, availableWidth-scoreW)

		if tbl.WithCM {
			colAWidth = textRemainingW * 0.52
			colCMWidth = textRemainingW * 0.48
		} else {
			colAWidth = textRemainingW
			colCMWidth = 0.0
		}
	}

	return colAWidth, colCMWidth, colExpWidth, colAvgWidth, scoreW
}

func drawAssessmentTableHeader(cs *bytes.Buffer, fonts *pdfFonts, tbl *schema.AssessmentTable, multiExp bool, nExp int, margin, colAWidth, colCMWidth, colExpWidth, colAvgWidth, totalLeftW, scoreW, rowHeight float64, y *float64) {
	if tbl == nil || y == nil {
		return
	}
	if multiExp {
		h1Y := *y - rowHeight
		h2Y := *y - rowHeight*2

		cs.WriteString("0.878 0.878 0.878 rg\n")
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re f\n", margin, h2Y, colAWidth, rowHeight*2))
		if tbl.WithCM {
			cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re f\n", margin+colAWidth, h2Y, colCMWidth, rowHeight*2))
		}
		scoreWidthTotal := float64(nExp)*colExpWidth + colAvgWidth
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re f\n", margin+totalLeftW, h1Y, scoreWidthTotal, rowHeight))
		for i := 0; i < nExp; i++ {
			cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re f\n", margin+totalLeftW+float64(i)*colExpWidth, h2Y, colExpWidth, rowHeight))
		}
		avgX := margin + totalLeftW + float64(nExp)*colExpWidth
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re f\n", avgX, h2Y, colAvgWidth, rowHeight))

		cs.WriteString("0 0 0 RG 0.5 w\n")
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", margin, h2Y, colAWidth, rowHeight*2))
		if tbl.WithCM {
			cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", margin+colAWidth, h2Y, colCMWidth, rowHeight*2))
		}
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", margin+totalLeftW, h1Y, scoreWidthTotal, rowHeight))
		for i := 0; i < nExp; i++ {
			cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", margin+totalLeftW+float64(i)*colExpWidth, h2Y, colExpWidth, rowHeight))
		}
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", avgX, h2Y, colAvgWidth, rowHeight))

		itemHeader := tbl.ItemHeader
		hdrX := margin + (colAWidth-textWidth(fonts, itemHeader, pdfFontSizeTableHeader, "/F2"))/2.0
		if hdrX < margin+4 {
			hdrX = margin + 4
		}
		cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0 0 0 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableHeader, hdrX, h1Y+5, encodePDFText(fonts, itemHeader, "/F2")))

		if tbl.WithCM {
			cmHeader := tbl.CountermeasureHeader
			cmHdrX := margin + colAWidth + (colCMWidth-textWidth(fonts, cmHeader, pdfFontSizeTableHeader, "/F2"))/2.0
			if cmHdrX < margin+colAWidth+4 {
				cmHdrX = margin + colAWidth + 4
			}
			cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0 0 0 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableHeader, cmHdrX, h1Y+5, encodePDFText(fonts, cmHeader, "/F2")))
		}

		scoreHeader := tbl.ScoreHeader
		scoreX := margin + totalLeftW + (scoreWidthTotal-textWidth(fonts, scoreHeader, pdfFontSizeTableHeader, "/F2"))/2.0
		cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0 0 0 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableHeader, scoreX, h1Y+5, encodePDFText(fonts, scoreHeader, "/F2")))

		for i := 0; i < nExp; i++ {
			expNumStr := fmt.Sprintf("%d", i+1)
			expNumX := margin + totalLeftW + float64(i)*colExpWidth + (colExpWidth-textWidth(fonts, expNumStr, pdfFontSizeTableHeader, "/F2"))/2.0
			cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0 0 0 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableHeader, expNumX, h2Y+5, encodePDFText(fonts, expNumStr, "/F2")))
		}

		avgHeader := tbl.AverageHeader
		avgTextX := avgX + (colAvgWidth-textWidth(fonts, avgHeader, pdfFontSizeTableHeader, "/F2"))/2.0
		cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0 0 0 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableHeader, avgTextX, h2Y+5, encodePDFText(fonts, avgHeader, "/F2")))

		*y = h2Y
	} else {
		h1Y := *y - rowHeight
		cs.WriteString("0.878 0.878 0.878 rg\n")
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re f\n", margin, h1Y, colAWidth, rowHeight))
		if tbl.WithCM {
			cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re f\n", margin+colAWidth, h1Y, colCMWidth, rowHeight))
		}
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re f\n", margin+totalLeftW, h1Y, scoreW, rowHeight))

		cs.WriteString("0 0 0 RG 0.5 w\n")
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", margin, h1Y, colAWidth, rowHeight))
		if tbl.WithCM {
			cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", margin+colAWidth, h1Y, colCMWidth, rowHeight))
		}
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", margin+totalLeftW, h1Y, scoreW, rowHeight))

		itemHdr := tbl.ItemHeader
		itemX := margin + (colAWidth-textWidth(fonts, itemHdr, pdfFontSizeTableHeader, "/F2"))/2.0
		cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0 0 0 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableHeader, itemX, h1Y+5, encodePDFText(fonts, itemHdr, "/F2")))

		if tbl.WithCM {
			cmHeader := tbl.CountermeasureHeader
			cmHdrX := margin + colAWidth + (colCMWidth-textWidth(fonts, cmHeader, pdfFontSizeTableHeader, "/F2"))/2.0
			cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0 0 0 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableHeader, cmHdrX, h1Y+5, encodePDFText(fonts, cmHeader, "/F2")))
		}

		scoreHdr := tbl.ScoreHeader
		scoreX := margin + totalLeftW + (scoreW-textWidth(fonts, scoreHdr, pdfFontSizeTableHeader, "/F2"))/2.0
		cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0 0 0 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableHeader, scoreX, h1Y+5, encodePDFText(fonts, scoreHdr, "/F2")))

		*y = h1Y
	}
}

func assessmentTableRowLines(fonts *pdfFonts, r *schema.AssessmentTableRow, withCM bool, colAWidth, colCMWidth float64) ([]string, []string, float64) {
	maxNameW := colAWidth - 16.0
	if maxNameW < 20.0 {
		maxNameW = colAWidth
	}
	nameLines := splitCellTextToLines(fonts, r.Name, pdfFontSizeTableCell, maxNameW, false)

	var cmLines []string
	if withCM {
		cmVal := r.Countermeasure
		if cmVal == "" {
			cmVal = "-"
		}
		maxCMW := colCMWidth - 16.0
		if maxCMW < 20.0 {
			maxCMW = colCMWidth
		}
		cmLines = splitCellTextToLines(fonts, cmVal, pdfFontSizeTableCell, maxCMW, false)
	}

	linesCount := len(nameLines)
	if withCM {
		linesCount = max(linesCount, len(cmLines))
	}
	linesCount = max(1, linesCount)
	rowH := float64(linesCount-1)*pdfAssessmentLineStep + pdfAssessmentBaseRowHeight
	return nameLines, cmLines, rowH
}

func drawAssessmentTableRow(cs *bytes.Buffer, fonts *pdfFonts, r *schema.AssessmentTableRow, nameLines, cmLines []string, withCM bool, multiExp bool, nExp int, margin, colAWidth, colCMWidth, colExpWidth, colAvgWidth, totalLeftW, scoreW, rowHeight, y float64) {
	cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", margin, y, colAWidth, rowHeight))
	firstLineY := y + rowHeight - 15.0
	for i, line := range nameLines {
		lineY := firstLineY - float64(i)*pdfAssessmentLineStep
		cs.WriteString(fmt.Sprintf("BT /F1 %.1f Tf 0 0 0 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableCell, margin+8, lineY, encodePDFText(fonts, strings.TrimSpace(line), "/F1")))
	}

	if withCM {
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", margin+colAWidth, y, colCMWidth, rowHeight))
		for i, line := range cmLines {
			lineY := firstLineY - float64(i)*pdfAssessmentLineStep
			cs.WriteString(fmt.Sprintf("BT /F1 %.1f Tf 0 0 0 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableCell, margin+colAWidth+8, lineY, encodePDFText(fonts, strings.TrimSpace(line), "/F1")))
		}
	}

	scoreY := y + (rowHeight-10.0)/2.0
	if multiExp {
		for i := 0; i < nExp; i++ {
			scoreVal := "-"
			if i < len(r.PerExpert) {
				scoreVal = r.PerExpert[i].Formatted
			}
			cellX := margin + totalLeftW + float64(i)*colExpWidth
			scoreX := cellX + (colExpWidth-textWidth(fonts, scoreVal, pdfFontSizeTableCell))/2.0
			cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", cellX, y, colExpWidth, rowHeight))
			cs.WriteString(fmt.Sprintf("BT /F1 %.1f Tf 0 0 0 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableCell, scoreX, scoreY, encodePDFText(fonts, scoreVal, "/F1")))
		}
		avgCellX := margin + totalLeftW + float64(nExp)*colExpWidth
		avgValX := avgCellX + (colAvgWidth-textWidth(fonts, r.Average.Formatted, pdfFontSizeTableCell))/2.0
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", avgCellX, y, colAvgWidth, rowHeight))
		cs.WriteString(fmt.Sprintf("BT /F1 %.1f Tf 0 0 0 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableCell, avgValX, scoreY, encodePDFText(fonts, r.Average.Formatted, "/F1")))
	} else {
		avgValX := margin + totalLeftW + (scoreW-textWidth(fonts, r.Average.Formatted, pdfFontSizeTableCell))/2.0
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", margin+totalLeftW, y, scoreW, rowHeight))
		cs.WriteString(fmt.Sprintf("BT /F1 %.1f Tf 0 0 0 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableCell, avgValX, scoreY, encodePDFText(fonts, r.Average.Formatted, "/F1")))
	}
}

func renderPDFAssessmentTablePaginated(r *pdfDocumentRenderer, tbl *schema.AssessmentTable, nExp int) {
	if tbl == nil {
		return
	}
	multiExp := nExp > 1
	rowHeight := pdfAssessmentBaseRowHeight

	availableWidth := r.pageWidth - r.marginLeft - r.marginRight
	colAWidth, colCMWidth, colExpWidth, colAvgWidth, scoreW := calculateAssessmentTableLayout(r.fonts, tbl, nExp, availableWidth)
	totalLeftW := colAWidth + colCMWidth

	minInitialH := estimateAssessmentTableMinInitialHeight(r.fonts, tbl, nExp, availableWidth)
	tblH := estimateAssessmentTableHeight(r.fonts, tbl, nExp, availableWidth)
	usableH := r.pageHeight - r.marginTop - r.marginBottom
	if !pdfAllowSplitTable && tblH <= usableH {
		if r.currentY-tblH < r.marginBottom && r.currentY < r.pageHeight-r.marginTop-1.0 {
			r.newPage()
		}
	} else if r.currentY-minInitialH < r.marginBottom && r.currentY < r.pageHeight-r.marginTop-1.0 {
		r.newPage()
	}

	cs := r.curCS()
	cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0.15 0.20 0.22 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableTitle, r.marginLeft, r.currentY, encodePDFText(r.fonts, tbl.Title, "/F2")))
	r.currentY -= pdfTableTitleMarginAfter

	drawAssessmentTableHeader(cs, r.fonts, tbl, multiExp, nExp, r.marginLeft, colAWidth, colCMWidth, colExpWidth, colAvgWidth, totalLeftW, scoreW, rowHeight, &r.currentY)

	for i := range tbl.Rows {
		row := &tbl.Rows[i]
		nameLines, cmLines, rowH := assessmentTableRowLines(r.fonts, row, tbl.WithCM, colAWidth, colCMWidth)
		if r.currentY-rowH < r.marginBottom {
			r.newPage()
			cs = r.curCS()
			cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0.35 0.40 0.42 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableHeader, r.marginLeft, r.currentY, encodePDFText(r.fonts, tbl.Title+"...", "/F2")))
			r.currentY -= pdfTableTitleMarginAfter
			drawAssessmentTableHeader(cs, r.fonts, tbl, multiExp, nExp, r.marginLeft, colAWidth, colCMWidth, colExpWidth, colAvgWidth, totalLeftW, scoreW, rowHeight, &r.currentY)
		}

		cs = r.curCS()
		rowY := r.currentY - rowH
		drawAssessmentTableRow(cs, r.fonts, row, nameLines, cmLines, tbl.WithCM, multiExp, nExp, r.marginLeft, colAWidth, colCMWidth, colExpWidth, colAvgWidth, totalLeftW, scoreW, rowH, rowY)
		r.currentY = rowY
	}

	r.currentY -= pdfTableMarginBottom
}

func renderPDFExpertsBlock(r *pdfDocumentRenderer, fonts *pdfFonts, experts []schema.Expert, expertsLabel, weightLabel string) {
	if len(experts) <= 1 {
		r.currentY -= 14.0
		return
	}

	boxWidth := r.pageWidth - r.marginLeft - r.marginRight
	items := experts
	startIdx := 0
	isFirstBatch := true

	for len(items) > 0 {
		usableSpace := r.currentY - r.marginBottom - pdfExpertHeaderHeight - pdfExpertMarginBottom
		maxItems := int(usableSpace / pdfExpertItemHeight)
		if maxItems < 2 && r.currentY < r.pageHeight-r.marginTop-60.0 {
			r.newPage()
			continue
		}
		maxItems = max(1, min(maxItems, len(items)))
		batch := items[:maxItems]
		items = items[maxItems:]

		boxHeight := float64(len(batch))*pdfExpertItemHeight + pdfExpertHeaderHeight
		boxY := r.currentY - boxHeight

		cs := r.curCS()
		cs.WriteString("0.961 0.969 0.973 rg\n")
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re f\n", r.marginLeft, boxY, boxWidth, boxHeight))
		cs.WriteString("0.812 0.847 0.863 RG 0.75 w\n")
		cs.WriteString(fmt.Sprintf("%.1f %.1f %.1f %.1f re s\n", r.marginLeft, boxY, boxWidth, boxHeight))

		headerText := expertsLabel + ":"
		if !isFirstBatch {
			headerText = expertsLabel + "..."
		}

		textY := r.currentY - 18.0
		cs.WriteString(fmt.Sprintf("BT /F2 %.1f Tf 0.22 0.28 0.31 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeCalloutHeader, r.marginLeft+14.0, textY, encodePDFText(fonts, headerText, "/F2")))
		textY -= 18.0

		for i, exp := range batch {
			expLine := fmt.Sprintf("%d. %s (%s: %.1f)", startIdx+i+1, exp.Name, weightLabel, exp.Weight)
			cs.WriteString(fmt.Sprintf("BT /F1 %.1f Tf 0.13 0.13 0.13 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeCalloutText, r.marginLeft+14.0, textY, encodePDFText(fonts, expLine, "/F1")))
			textY -= 18.0
		}

		r.currentY = boxY - pdfExpertMarginBottom
		startIdx += len(batch)
		isFirstBatch = false
	}
}

func generatePDFDocument(ctx context.Context, path string, doc ReportDocument, fonts *pdfFonts) error {
	if errCtx := ctx.Err(); errCtx != nil {
		return errCtx
	}

	r := newPDFDocumentRenderer(fonts)

	writePDFReportHeader(r.curCS(), fonts, doc.ProjectHeader, doc.AppName, doc.Title, r.pageWidth, r.marginLeft, r.marginRight, &r.currentY)

	renderPDFExpertsBlock(r, fonts, doc.Experts, doc.ExpertsLabel, doc.WeightLabel)

	nExp := len(doc.Experts)

	usableH := r.pageHeight - r.marginTop - r.marginBottom
	availableWidth := r.pageWidth - r.marginLeft - r.marginRight

	if len(doc.Sections) == 0 && doc.NoDataNotice != "" {
		noticeLines := splitCellTextToLines(fonts, doc.NoDataNotice, pdfFontSizeTableCell, availableWidth, false, "/F1")
		for _, line := range noticeLines {
			if r.currentY-18.0 < r.marginBottom {
				r.newPage()
			}
			r.currentY -= 18.0
			cs := r.curCS()
			cs.WriteString(fmt.Sprintf("BT /F1 %.1f Tf 0.33 0.43 0.48 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableCell, r.marginLeft, r.currentY, encodePDFText(fonts, line, "/F1")))
		}
		r.currentY -= 22.0
	}

	for _, sec := range doc.Sections {
		if errCtx := ctx.Err(); errCtx != nil {
			return errCtx
		}

		if doc.IsConsolidated && sec.Title != "" {
			needed := pdfSectionTitleHeight
			if sec.Assessment != nil {
				noticesH := 0.0
				for _, notice := range sec.Assessment.Notices {
					lines := splitCellTextToLines(fonts, notice, pdfFontSizeTableCell, availableWidth, false, "/F1")
					noticesH += float64(len(lines)) * 18.0
				}
				if len(sec.Assessment.Tables) > 0 {
					firstTbl := &sec.Assessment.Tables[0]
					tblH := estimateAssessmentTableHeight(fonts, firstTbl, nExp, availableWidth)
					minInitialH := estimateAssessmentTableMinInitialHeight(fonts, firstTbl, nExp, availableWidth)
					if pdfAllowSplitTable {
						needed = pdfSectionTitleHeight + noticesH + minInitialH
					} else if tblH <= usableH {
						needed = pdfSectionTitleHeight + noticesH + tblH
					} else {
						needed = pdfSectionTitleHeight + noticesH + minInitialH
					}
				} else {
					needed = pdfSectionTitleHeight + noticesH
				}
			} else if len(sec.Matrices) > 0 {
				firstMat := &sec.Matrices[0]
				matH := estimateMatrixTableHeight(fonts, firstMat)
				if pdfAllowSplitIntroBlock && len(firstMat.Legend) > 0 {
					minLegendH := pdfMatrixLegendHeaderHeight + 2*pdfMatrixLegendItemHeight + pdfMatrixLegendMarginBottom
					needed = pdfSectionTitleHeight + minLegendH
				} else {
					needed = pdfSectionTitleHeight + matH
				}
			}

			if r.currentY-needed < r.marginBottom && r.currentY < r.pageHeight-r.marginTop-1.0 {
				r.newPage()
			}
			renderPDFSectionTitle(r.curCS(), fonts, sec.Title, r.marginLeft, r.marginRight, r.pageWidth, &r.currentY)
		}

		if sec.Assessment != nil {
			for _, notice := range sec.Assessment.Notices {
				noticeLines := splitCellTextToLines(fonts, notice, pdfFontSizeTableCell, availableWidth, false, "/F1")
				for _, line := range noticeLines {
					if r.currentY-18.0 < r.marginBottom {
						r.newPage()
					}
					cs := r.curCS()
					r.currentY -= 18.0
					cs.WriteString(fmt.Sprintf("BT /F1 %.1f Tf 0.33 0.43 0.48 rg %.1f %.1f Td %s Tj ET\n", pdfFontSizeTableCell, r.marginLeft, r.currentY, encodePDFText(fonts, line, "/F1")))
				}
			}
			for i := range sec.Assessment.Tables {
				renderPDFAssessmentTablePaginated(r, &sec.Assessment.Tables[i], nExp)
			}
		}

		for i := range sec.Matrices {
			renderPDFMatrixExportTable(r, &sec.Matrices[i])
		}
	}

	if errCtx := ctx.Err(); errCtx != nil {
		return errCtx
	}

	return writeMultiPagePDF(ctx, path, r.toPageStreams(), fonts)
}
