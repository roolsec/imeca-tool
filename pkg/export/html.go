package export

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"imeca/pkg/schema"
)

func init() {
	register(&htmlExporter{})
}

type htmlExporter struct{}

func (h *htmlExporter) Extension() string { return "html" }

func writeHTMLReportHeader(buf *bytes.Buffer, projectHeader string, appName string, reportTitle string) {
	buf.WriteString("<!DOCTYPE html>\n<html lang=\"en\">\n<head>\n<meta charset=\"UTF-8\">\n")
	buf.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1.0\">\n")
	fmt.Fprintf(buf, "<title>%s - %s</title>\n", html.EscapeString(projectHeader), html.EscapeString(reportTitle))
	buf.WriteString("<style>\n")
	buf.WriteString("body { font-family: system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif; font-size: 11pt; color: #111; margin: 30px auto; max-width: 1000px; background-color: #fff; line-height: 1.5; }\n")
	buf.WriteString(".header-bar { display: flex; justify-content: space-between; align-items: center; margin-bottom: 20px; border-bottom: 2px solid #263238; padding-bottom: 10px; }\n")
	buf.WriteString("h2.project-header { font-size: 13pt; font-weight: bold; margin: 0; color: #37474f; text-transform: uppercase; letter-spacing: 0.5px; }\n")
	buf.WriteString("span.app-name { font-size: 10pt; font-weight: bold; color: #78909c; text-transform: uppercase; letter-spacing: 1px; }\n")
	buf.WriteString("h1.report-title { font-size: 15pt; font-weight: bold; margin: 0 0 20px 0; color: #1a237e; border-bottom: 1px solid #e0e0e0; padding-bottom: 8px; }\n")
	buf.WriteString("h3.table-title { font-size: 12pt; font-weight: bold; margin: 16px 0 8px 0; color: #263238; }\n")
	buf.WriteString(".matrix-legend, .experts-list { font-size: 11pt; margin-bottom: 16px; background: #f5f7f8; padding: 12px 18px; border-radius: 6px; border: 1px solid #cfd8dc; line-height: 1.6; }\n")
	buf.WriteString(".matrix-legend-title, .experts-list-title { font-weight: bold; margin-bottom: 8px; color: #37474f; font-size: 11pt; }\n")
	buf.WriteString(".matrix-legend-item, .experts-list-item { margin: 4px 0; color: #212121; font-weight: 500; }\n")
	buf.WriteString("table.criticality-matrix, table.assessment-table { border-collapse: collapse; margin-bottom: 28px; font-size: 10.5pt; text-align: center; border: 1px solid #777; }\n")
	buf.WriteString("table.criticality-matrix { table-layout: fixed; box-shadow: 0 2px 6px rgba(0,0,0,0.1); }\n")
	buf.WriteString("table.assessment-table { width: auto; max-width: 100%; table-layout: auto; }\n")
	buf.WriteString("table.criticality-matrix th, table.assessment-table th { background-color: #e0e0e0; font-weight: bold; color: #000000; border: 1px solid #777; padding: 4px 2px; font-size: 10pt; vertical-align: middle; height: 22px; word-wrap: break-word; white-space: normal; line-height: 1.2; }\n")
	buf.WriteString("table.criticality-matrix th.col-axis-y { font-size: 9.5pt; line-height: 1.2; padding: 4px; background-color: #e0e0e0; color: #000000; text-align: center; vertical-align: middle; word-wrap: break-word; white-space: normal; }\n")
	buf.WriteString("table.criticality-matrix td, table.assessment-table td { border: 1px solid #777; padding: 4px 2px; text-align: center; vertical-align: middle; font-size: 10pt; height: 22px; word-wrap: break-word; white-space: normal; line-height: 1.15; }\n")
	buf.WriteString("table.criticality-matrix td { font-weight: bold; color: #ffffff; }\n")
	buf.WriteString("table.assessment-table td { color: #000000; padding: 6px 10px; }\n")
	buf.WriteString("table.assessment-table th.item-header { text-align: center; vertical-align: middle; min-width: 260px; }\n")
	buf.WriteString("table.assessment-table td.item-name { text-align: left; min-width: 260px; }\n")
	buf.WriteString(".zero-criticality-note { font-size: 10.5pt; font-weight: normal; color: #212121; background: #fff8e1; border-left: 4px solid #ff8f00; margin: -16px 0 28px 0; padding: 8px 12px; border-radius: 4px; box-sizing: border-box; }\n")
	buf.WriteString("h2.section-title { font-size: 13.5pt; font-weight: bold; margin: 36px 0 14px 0; color: #0d47a1; border-bottom: 1px solid #e0e0e0; padding-bottom: 6px; }\n")
	buf.WriteString(".section-notice { font-size: 10.5pt; font-style: italic; color: #546e7a; margin-bottom: 24px; }\n")
	buf.WriteString("@media print { body { margin: 0; max-width: 100%; } @page { size: landscape; margin: 15mm; } h2.section-title { page-break-before: always; } h2.section-title:first-of-type { page-break-before: avoid; } }\n")
	buf.WriteString("</style>\n</head>\n<body>\n")
	buf.WriteString("<div class=\"header-bar\">\n")
	fmt.Fprintf(buf, "  <h2 class=\"project-header\">%s</h2>\n", html.EscapeString(projectHeader))
	fmt.Fprintf(buf, "  <span class=\"app-name\">%s</span>\n", html.EscapeString(appName))
	buf.WriteString("</div>\n")
	fmt.Fprintf(buf, "<h1 class=\"report-title\">%s</h1>\n", html.EscapeString(reportTitle))
}

func computeMatrixLayout(tbl *schema.MatrixExportTable) (colAxisW, dataColW, tableW int) {
	numDataCols := max(1, tbl.TotalCols-1)
	const (
		maxTemplateW = 1000
		baseAxisW    = 120
		baseDataColW = 92
	)

	uncompressedW := baseAxisW + numDataCols*baseDataColW
	if uncompressedW <= maxTemplateW {
		return baseAxisW, baseDataColW, uncompressedW
	}

	maxWordLen := 1
	if len(tbl.Cells) > 0 && len(tbl.Cells[0]) > 0 {
		for _, w := range strings.Fields(tbl.Cells[0][0].Text) {
			rCount := utf8.RuneCountInString(w)
			if rCount > maxWordLen {
				maxWordLen = rCount
			}
		}
	}
	minAxisW := max(60, maxWordLen*7+12)

	maxDigits := 1
	if tbl.TotalRows > 1 && len(tbl.Cells) > 1 {
		for c := 1; c < tbl.TotalCols; c++ {
			if len(tbl.Cells[1]) > c {
				txt := strings.TrimSpace(tbl.Cells[1][c].Text)
				if d := utf8.RuneCountInString(txt); d > maxDigits {
					maxDigits = d
				}
			}
		}
	}
	for r := 2; r < tbl.TotalRows; r++ {
		if len(tbl.Cells) <= r {
			continue
		}
		for c := 1; c < tbl.TotalCols; c++ {
			if len(tbl.Cells[r]) <= c {
				continue
			}
			txt := tbl.Cells[r][c].Text
			if txt == "" || txt == "-" {
				continue
			}
			for _, p := range strings.Split(txt, ",") {
				numStr := strings.TrimSpace(p)
				if d := utf8.RuneCountInString(numStr); d > maxDigits {
					maxDigits = d
				}
			}
		}
	}
	minDataColW := max(24, (maxDigits+1)*8+8)

	ratio := float64(maxTemplateW) / float64(uncompressedW)
	candidateAxisW := int(float64(baseAxisW) * ratio)

	if candidateAxisW >= minAxisW {
		colAxisW = candidateAxisW
		dataColW = (maxTemplateW - colAxisW) / numDataCols
		return colAxisW, dataColW, maxTemplateW
	}

	colAxisW = minAxisW
	candidateDataColW := (maxTemplateW - colAxisW) / numDataCols

	if candidateDataColW >= minDataColW {
		return colAxisW, candidateDataColW, maxTemplateW
	}

	dataColW = minDataColW
	tableW = colAxisW + numDataCols*dataColW
	return colAxisW, dataColW, tableW
}

func isValidHexColor(s string) bool {
	if len(s) != 4 && len(s) != 7 {
		return false
	}
	if s[0] != '#' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func renderHTMLMatrixExportTable(buf *bytes.Buffer, tbl *schema.MatrixExportTable) {
	if len(tbl.Legend) > 0 {
		buf.WriteString("<div class=\"matrix-legend\">\n")
		fmt.Fprintf(buf, "<div class=\"matrix-legend-title\">%s:</div>\n", html.EscapeString(tbl.LegendFormat))
		for _, item := range tbl.Legend {
			fmt.Fprintf(buf, "<div class=\"matrix-legend-item\">%s. %s (%.2f, %.2f)</div>\n",
				html.EscapeString(item.Number),
				html.EscapeString(item.Label),
				item.Probability,
				item.Severity,
			)
		}
		buf.WriteString("</div>\n")
	}

	fmt.Fprintf(buf, "<h3 class=\"table-title\">%s</h3>\n", html.EscapeString(tbl.Title))

	if tbl.TotalRows <= 0 || tbl.TotalCols <= 0 {
		return
	}

	skip := make([][]bool, tbl.TotalRows)
	for r := 0; r < tbl.TotalRows; r++ {
		skip[r] = make([]bool, tbl.TotalCols)
	}
	for _, m := range tbl.MergedRanges {
		startR := max(0, m.StartRow)
		endR := min(tbl.TotalRows-1, m.EndRow)
		startC := max(0, m.StartCol)
		endC := min(tbl.TotalCols-1, m.EndCol)
		for r := startR; r <= endR; r++ {
			for c := startC; c <= endC; c++ {
				if r != m.StartRow || c != m.StartCol {
					skip[r][c] = true
				}
			}
		}
	}

	numDataCols := max(1, tbl.TotalCols-1)
	colAxisW, dataColW, tableW := computeMatrixLayout(tbl)

	if tableW > 1000 {
		fmt.Fprintf(buf, "<div class=\"matrix-scroll-wrap\" style=\"width: %dpx; padding-right: 40px; box-sizing: content-box;\">\n", tableW)
	}

	fmt.Fprintf(buf, "<table class=\"criticality-matrix\" style=\"width: %dpx;\">\n", tableW)
	buf.WriteString("<colgroup>\n")
	fmt.Fprintf(buf, "  <col style=\"width: %dpx;\">\n", colAxisW)
	for c := 0; c < numDataCols; c++ {
		fmt.Fprintf(buf, "  <col style=\"width: %dpx;\">\n", dataColW)
	}
	buf.WriteString("</colgroup>\n<tbody>\n")
	for r := 0; r < tbl.TotalRows; r++ {
		buf.WriteString("<tr>\n")
		for c := 0; c < tbl.TotalCols; c++ {
			if skip[r][c] {
				continue
			}
			var cell schema.MatrixExportCell
			if r < len(tbl.Cells) && c < len(tbl.Cells[r]) {
				cell = tbl.Cells[r][c]
			}

			tag := "td"
			if cell.IsHeader {
				tag = "th"
			}

			buf.WriteString("<")
			buf.WriteString(tag)
			if cell.IsHeader && c == 0 {
				buf.WriteString(" class=\"col-axis-y\"")
			}
			if cell.RowSpan > 1 {
				fmt.Fprintf(buf, " rowspan=\"%d\"", cell.RowSpan)
			}
			if cell.ColSpan > 1 {
				fmt.Fprintf(buf, " colspan=\"%d\"", cell.ColSpan)
			}
			if isValidHexColor(cell.BgColorHex) {
				buf.WriteString(" style=\"background-color: ")
				buf.WriteString(cell.BgColorHex)
				buf.WriteString(";\"")
			}
			buf.WriteString(">")
			buf.WriteString(html.EscapeString(cell.Text))
			buf.WriteString("</")
			buf.WriteString(tag)
			buf.WriteString(">\n")
		}
		buf.WriteString("</tr>\n")
	}
	buf.WriteString("</tbody>\n</table>\n")

	if tbl.ZeroCriticalityNote != "" {
		fmt.Fprintf(buf, "<div class=\"zero-criticality-note\" style=\"max-width: %dpx;\">%s</div>\n",
			tableW,
			html.EscapeString(tbl.ZeroCriticalityNote),
		)
	}

	if tableW > 1000 {
		buf.WriteString("</div>\n")
	}
}

func (h *htmlExporter) Export(ctx context.Context, proj *schema.Project, doc ReportDocument) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	path, err := prepareNamedOutputDir(proj, doc, h.Extension())
	if err != nil {
		return "", err
	}
	if errGen := generateHTMLDocument(ctx, path, doc); errGen != nil {
		return "", errGen
	}
	return path, nil
}

func generateHTMLDocument(ctx context.Context, path string, doc ReportDocument) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var buf bytes.Buffer
	writeHTMLReportHeader(&buf, doc.ProjectHeader, doc.AppName, doc.Title)

	if len(doc.Experts) > 1 {
		buf.WriteString("<div class=\"experts-list\">\n")
		fmt.Fprintf(&buf, "<div class=\"experts-list-title\">%s:</div>\n", html.EscapeString(doc.ExpertsLabel))
		for i, exp := range doc.Experts {
			fmt.Fprintf(&buf, "<div class=\"experts-list-item\">%d. %s (%s: %.1f)</div>\n",
				i+1,
				html.EscapeString(exp.Name),
				html.EscapeString(doc.WeightLabel),
				exp.Weight,
			)
		}
		buf.WriteString("</div>\n")
	}

	nExp := len(doc.Experts)

	if len(doc.Sections) == 0 && doc.NoDataNotice != "" {
		fmt.Fprintf(&buf, "<div class=\"section-notice\">%s</div>\n", html.EscapeString(doc.NoDataNotice))
	}

	for _, sec := range doc.Sections {
		if err := ctx.Err(); err != nil {
			return err
		}
		if doc.IsConsolidated && sec.Title != "" {
			fmt.Fprintf(&buf, "<h2 class=\"section-title\">%s</h2>\n", html.EscapeString(sec.Title))
		}
		if sec.Assessment != nil {
			for _, notice := range sec.Assessment.Notices {
				fmt.Fprintf(&buf, "<div class=\"section-notice\">%s</div>\n", html.EscapeString(notice))
			}
			for i := range sec.Assessment.Tables {
				renderHTMLAssessmentTable(&buf, &sec.Assessment.Tables[i], nExp)
			}
		}
		for i := range sec.Matrices {
			renderHTMLMatrixExportTable(&buf, &sec.Matrices[i])
		}
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	buf.WriteString("</body>\n</html>\n")
	return os.WriteFile(filepath.Clean(path), buf.Bytes(), 0600)
}

func renderHTMLAssessmentTable(buf *bytes.Buffer, tbl *schema.AssessmentTable, nExp int) {
	multiExp := nExp > 1
	fmt.Fprintf(buf, "<h3 class=\"table-title\">%s</h3>\n", html.EscapeString(tbl.Title))
	buf.WriteString("<table class=\"assessment-table\">\n<thead>\n")

	itemHeader := tbl.ItemHeader
	cmHeader := tbl.CountermeasureHeader
	if multiExp {
		buf.WriteString("<tr>\n")
		fmt.Fprintf(buf, "<th rowspan=\"2\" class=\"item-header\">%s</th>\n", html.EscapeString(itemHeader))
		if tbl.WithCM {
			fmt.Fprintf(buf, "<th rowspan=\"2\" class=\"item-header\">%s</th>\n", html.EscapeString(cmHeader))
		}
		fmt.Fprintf(buf, "<th colspan=\"%d\">%s</th>\n", nExp+1, html.EscapeString(tbl.ScoreHeader))
		buf.WriteString("</tr>\n<tr>\n")
		for i := 0; i < nExp; i++ {
			fmt.Fprintf(buf, "<th>%d</th>\n", i+1)
		}
		fmt.Fprintf(buf, "<th>%s</th>\n", html.EscapeString(tbl.AverageHeader))
		buf.WriteString("</tr>\n")
	} else {
		buf.WriteString("<tr>\n")
		fmt.Fprintf(buf, "<th class=\"item-header\">%s</th>\n", html.EscapeString(itemHeader))
		if tbl.WithCM {
			fmt.Fprintf(buf, "<th class=\"item-header\">%s</th>\n", html.EscapeString(cmHeader))
		}
		fmt.Fprintf(buf, "<th>%s</th>\n", html.EscapeString(tbl.ScoreHeader))
		buf.WriteString("</tr>\n")
	}
	buf.WriteString("</thead>\n<tbody>\n")

	for _, r := range tbl.Rows {
		buf.WriteString("<tr>\n")
		fmt.Fprintf(buf, "<td class=\"item-name\">%s</td>\n", html.EscapeString(r.Name))
		if tbl.WithCM {
			cmVal := r.Countermeasure
			if cmVal == "" {
				cmVal = "-"
			}
			fmt.Fprintf(buf, "<td class=\"item-name\">%s</td>\n", html.EscapeString(cmVal))
		}
		if multiExp {
			for i := 0; i < nExp; i++ {
				scoreVal := "-"
				if i < len(r.PerExpert) && r.PerExpert[i].Formatted != "" {
					scoreVal = r.PerExpert[i].Formatted
				}
				fmt.Fprintf(buf, "<td>%s</td>\n", html.EscapeString(scoreVal))
			}
		}
		avgVal := r.Average.Formatted
		if avgVal == "" {
			avgVal = "-"
		}
		fmt.Fprintf(buf, "<td>%s</td>\n", html.EscapeString(avgVal))
		buf.WriteString("</tr>\n")
	}

	buf.WriteString("</tbody>\n</table>\n")
}
