package export

import (
	"cmp"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

var (
	errTTFHeaderTruncated     = errors.New("ttf header truncated")
	errTTFDirTruncated        = errors.New("ttf table directory truncated")
	errMissingHeadTable       = errors.New("missing head table")
	errInvalidUnitsPerEm      = errors.New("invalid units per em")
	errMissingHheaTable       = errors.New("missing hhea table")
	errMissingHmtxTable       = errors.New("missing hmtx table")
	errInvalidGlyphMetrics    = errors.New("invalid glyph metrics")
	errMissingCmapTable       = errors.New("missing cmap table")
	errCmapSubtablesTruncated = errors.New("cmap subtables truncated")
	errCmapFormat4NotFound    = errors.New("cmap format 4 not found")
	errCmapSubtableTruncated  = errors.New("cmap subtable truncated")
	errCmapSegmentsTruncated  = errors.New("cmap segments truncated")
)

//go:embed fonts/LiberationSans-Regular.ttf
var embeddedFontRegular []byte

//go:embed fonts/LiberationSans-Bold.ttf
var embeddedFontBold []byte

type ttfFont struct {
	data       []byte
	name       string
	unitsPerEm uint16
	ascent     int16
	descent    int16
	capHeight  int16
	bbox       [4]int16
	numGlyphs  uint16
	widths     []uint16
	cmap       map[rune]uint16
}

type pdfFonts struct {
	regular *ttfFont
	bold    *ttfFont
}

func loadPDFFonts() (*pdfFonts, error) {
	r, err := parseTTF(embeddedFontRegular, "LiberationSans")
	if err != nil {
		return nil, err
	}
	b, err := parseTTF(embeddedFontBold, "LiberationSans-Bold")
	if err != nil {
		return nil, err
	}
	return &pdfFonts{
		regular: r,
		bold:    b,
	}, nil
}

func (f *pdfFonts) get(fontName string) *ttfFont {
	if f == nil {
		return nil
	}
	if fontName == "/F2" && f.bold != nil {
		return f.bold
	}
	return f.regular
}

func (f *pdfFonts) encodeText(s string, fontName ...string) string {
	fn := "/F1"
	if len(fontName) > 0 && fontName[0] != "" {
		fn = fontName[0]
	}
	font := f.get(fn)
	if font != nil {
		return font.encodeHex(s)
	}
	var sb strings.Builder
	sb.WriteByte('(')
	for _, r := range s {
		if r == '(' || r == ')' || r == '\\' {
			sb.WriteByte('\\')
		}
		sb.WriteRune(r)
	}
	sb.WriteByte(')')
	return sb.String()
}

func (f *pdfFonts) textWidth(s string, fontSize float64, fontName ...string) float64 {
	fn := "/F1"
	if len(fontName) > 0 && fontName[0] != "" {
		fn = fontName[0]
	}
	font := f.get(fn)
	if font != nil {
		return font.textWidth(s, fontSize)
	}
	var units float64
	for _, r := range s {
		if r == ' ' {
			units += 0.28
		} else if fn == "/F2" {
			units += 0.60
		} else {
			units += 0.55
		}
	}
	return units * fontSize
}

func readInt16(b []byte) int16 {
	return int16(b[0])<<8 | int16(b[1])
}

func calcGID(code uint16, delta int16) uint16 {
	return uint16(int32(code) + int32(delta))
}

func parseTTF(data []byte, name string) (*ttfFont, error) {
	if len(data) < 12 {
		return nil, errTTFHeaderTruncated
	}
	numTables := binary.BigEndian.Uint16(data[4:6])
	if len(data) < 12+int(numTables)*16 {
		return nil, errTTFDirTruncated
	}

	tables := make(map[string]struct{ offset, length uint32 }, numTables)
	for i := 0; i < int(numTables); i++ {
		entry := data[12+i*16 : 12+(i+1)*16]
		tag := string(entry[0:4])
		offset := binary.BigEndian.Uint32(entry[8:12])
		length := binary.BigEndian.Uint32(entry[12:16])
		tables[tag] = struct{ offset, length uint32 }{offset, length}
	}

	head, ok := tables["head"]
	if !ok || len(data) < int(head.offset)+54 {
		return nil, errMissingHeadTable
	}
	hData := data[head.offset:]
	unitsPerEm := binary.BigEndian.Uint16(hData[18:20])
	if unitsPerEm == 0 {
		return nil, errInvalidUnitsPerEm
	}
	xMin := readInt16(hData[36:38])
	yMin := readInt16(hData[38:40])
	xMax := readInt16(hData[40:42])
	yMax := readInt16(hData[42:44])

	hhea, ok := tables["hhea"]
	if !ok || len(data) < int(hhea.offset)+36 {
		return nil, errMissingHheaTable
	}
	hhData := data[hhea.offset:]
	ascent := readInt16(hhData[4:6])
	descent := readInt16(hhData[6:8])
	numHMetrics := binary.BigEndian.Uint16(hhData[34:36])

	numGlyphs := numHMetrics
	if maxp, okMaxp := tables["maxp"]; okMaxp && len(data) >= int(maxp.offset)+6 {
		ng := binary.BigEndian.Uint16(data[maxp.offset+4 : maxp.offset+6])
		if ng > 0 {
			numGlyphs = ng
		}
	}

	hmtx, okHmtx := tables["hmtx"]
	if !okHmtx || len(data) < int(hmtx.offset)+int(numHMetrics)*4 {
		return nil, errMissingHmtxTable
	}
	if numGlyphs < numHMetrics {
		return nil, errInvalidGlyphMetrics
	}
	hmData := data[hmtx.offset:]
	widths := make([]uint16, numGlyphs)
	lastWidth := uint16(0)
	for i := 0; i < int(numHMetrics); i++ {
		w := binary.BigEndian.Uint16(hmData[i*4 : i*4+2])
		widths[i] = w
		lastWidth = w
	}
	for i := int(numHMetrics); i < int(numGlyphs); i++ {
		widths[i] = lastWidth
	}

	capHeight := ascent
	if os2, okOS2 := tables["OS/2"]; okOS2 && os2.length >= 90 && len(data) >= int(os2.offset)+90 {
		ch := readInt16(data[os2.offset+88 : os2.offset+90])
		if ch > 0 {
			capHeight = ch
		}
	}

	cmapTab, okCmap := tables["cmap"]
	if !okCmap || len(data) < int(cmapTab.offset)+4 {
		return nil, errMissingCmapTable
	}
	cmData := data[cmapTab.offset:]
	numCmapSub := binary.BigEndian.Uint16(cmData[2:4])
	if len(cmData) < 4+int(numCmapSub)*8 {
		return nil, errCmapSubtablesTruncated
	}
	var subtableOffset uint32
	foundFormat4 := false

	for i := 0; i < int(numCmapSub); i++ {
		rec := cmData[4+i*8 : 12+i*8]
		platID := binary.BigEndian.Uint16(rec[0:2])
		encID := binary.BigEndian.Uint16(rec[2:4])
		off := binary.BigEndian.Uint32(rec[4:8])
		if (platID == 0 || (platID == 3 && encID == 1)) && len(cmData) >= int(off)+2 {
			fmtID := binary.BigEndian.Uint16(cmData[off : off+2])
			if fmtID == 4 {
				subtableOffset = off
				foundFormat4 = true
				if platID == 3 && encID == 1 {
					break
				}
			}
		}
	}
	if !foundFormat4 {
		return nil, errCmapFormat4NotFound
	}

	sData := cmData[subtableOffset:]
	if len(sData) < 14 {
		return nil, errCmapSubtableTruncated
	}
	segCountX2 := binary.BigEndian.Uint16(sData[6:8])
	segCount := int(segCountX2 / 2)
	if len(sData) < 16+segCount*8 {
		return nil, errCmapSegmentsTruncated
	}

	endCodes := make([]uint16, segCount)
	for i := 0; i < segCount; i++ {
		endCodes[i] = binary.BigEndian.Uint16(sData[14+i*2 : 16+i*2])
	}
	startOffset := 16 + segCount*2
	startCodes := make([]uint16, segCount)
	for i := 0; i < segCount; i++ {
		startCodes[i] = binary.BigEndian.Uint16(sData[startOffset+i*2 : startOffset+(i+1)*2])
	}
	deltaOffset := startOffset + segCount*2
	idDeltas := make([]int16, segCount)
	for i := 0; i < segCount; i++ {
		idDeltas[i] = readInt16(sData[deltaOffset+i*2 : deltaOffset+(i+1)*2])
	}
	rangeOffset := deltaOffset + segCount*2
	idRangeOffsets := make([]uint16, segCount)
	for i := 0; i < segCount; i++ {
		idRangeOffsets[i] = binary.BigEndian.Uint16(sData[rangeOffset+i*2 : rangeOffset+(i+1)*2])
	}

	runeMap := make(map[rune]uint16)
	for i := 0; i < segCount; i++ {
		start := startCodes[i]
		end := endCodes[i]
		if start == 0xFFFF {
			break
		}
		for c := uint32(start); c <= uint32(end); c++ {
			var gid uint16
			if idRangeOffsets[i] == 0 {
				gid = calcGID(uint16(c), idDeltas[i])
			} else {
				roAddr := rangeOffset + i*2
				glyphAddr := int(roAddr) + int(idRangeOffsets[i]) + (int(c)-int(start))*2
				if glyphAddr+2 <= len(sData) {
					g := binary.BigEndian.Uint16(sData[glyphAddr : glyphAddr+2])
					if g != 0 {
						gid = calcGID(g, idDeltas[i])
					}
				}
			}
			if gid != 0 {
				runeMap[rune(c)] = gid
			}
		}
	}

	return &ttfFont{
		data:       data,
		name:       name,
		unitsPerEm: unitsPerEm,
		ascent:     ascent,
		descent:    descent,
		capHeight:  capHeight,
		bbox:       [4]int16{xMin, yMin, xMax, yMax},
		numGlyphs:  numGlyphs,
		widths:     widths,
		cmap:       runeMap,
	}, nil
}

func (f *ttfFont) charWidth(r rune) float64 {
	gid := f.cmap[r]
	if int(gid) < len(f.widths) {
		return float64(f.widths[gid]) / float64(f.unitsPerEm)
	}
	return 0.55
}

func (f *ttfFont) textWidth(s string, fontSize float64) float64 {
	var total float64
	for _, r := range s {
		total += f.charWidth(r)
	}
	return total * fontSize
}

func (f *ttfFont) encodeHex(s string) string {
	const hexDigits = "0123456789ABCDEF"
	var sb strings.Builder
	sb.Grow(len(s)*4 + 2)
	sb.WriteByte('<')
	var buf [4]byte
	for _, r := range s {
		gid := f.cmap[r]
		buf[0] = hexDigits[(gid>>12)&0xF]
		buf[1] = hexDigits[(gid>>8)&0xF]
		buf[2] = hexDigits[(gid>>4)&0xF]
		buf[3] = hexDigits[gid&0xF]
		sb.Write(buf[:])
	}
	sb.WriteByte('>')
	return sb.String()
}

func (f *ttfFont) buildToUnicodeCMap() string {
	var buf strings.Builder
	buf.WriteString(`/CIDInit /ProcSet findresource begin
12 dict begin
begincmap
/CIDSystemInfo <<
  /Registry (Adobe)
  /Ordering (UCS)
  /Supplement 0
>> def
/CMapName /Custom-ToUnicode def
/CMapType 2 def
1 begincodespacerange
<0000> <FFFF>
endcodespacerange
`)
	type mapping struct {
		gid uint16
		r   rune
	}
	gidToRune := make(map[uint16]rune, len(f.cmap))
	for r, gid := range f.cmap {
		if r <= 0xFFFF {
			if cur, exists := gidToRune[gid]; !exists || r < cur {
				gidToRune[gid] = r
			}
		}
	}
	maps := make([]mapping, 0, len(gidToRune))
	for gid, r := range gidToRune {
		maps = append(maps, mapping{gid, r})
	}
	slices.SortFunc(maps, func(a, b mapping) int {
		return cmp.Compare(a.gid, b.gid)
	})

	chunkSize := 100
	for i := 0; i < len(maps); i += chunkSize {
		end := i + chunkSize
		if end > len(maps) {
			end = len(maps)
		}
		buf.WriteString(fmt.Sprintf("%d beginbfchar\n", end-i))
		for j := i; j < end; j++ {
			buf.WriteString(fmt.Sprintf("<%04X> <%04X>\n", maps[j].gid, maps[j].r))
		}
		buf.WriteString("endbfchar\n")
	}

	buf.WriteString(`endcmap
CMapName currentdict /CMap defineresource pop
end
end
`)
	return buf.String()
}

func (f *ttfFont) buildPDFObjects(builder *pdfDocBuilder) int {
	scale := 1000.0 / float64(f.unitsPerEm)
	fontFileID := builder.addStreamObj(string(f.data), fmt.Sprintf("/Length1 %d", len(f.data)))

	bbox0 := int(float64(f.bbox[0]) * scale)
	bbox1 := int(float64(f.bbox[1]) * scale)
	bbox2 := int(float64(f.bbox[2]) * scale)
	bbox3 := int(float64(f.bbox[3]) * scale)
	ascent := int(float64(f.ascent) * scale)
	descent := int(float64(f.descent) * scale)
	capH := int(float64(f.capHeight) * scale)
	if capH <= 0 {
		capH = ascent
	}
	stemV := 80
	if strings.Contains(f.name, "Bold") {
		stemV = 120
	}

	descObj := fmt.Sprintf(`<< /Type /FontDescriptor /FontName /%s /Flags 32 /FontBBox [%d %d %d %d] /ItalicAngle 0 /Ascent %d /Descent %d /CapHeight %d /StemV %d /FontFile2 %d 0 R >>`,
		f.name, bbox0, bbox1, bbox2, bbox3, ascent, descent, capH, stemV, fontFileID)
	descID := builder.addObj(descObj)

	var wBuf strings.Builder
	wBuf.Grow(len(f.widths) * 5)
	wBuf.WriteString("/W [ 0 [")
	for _, w := range f.widths {
		wBuf.WriteByte(' ')
		wBuf.WriteString(strconv.Itoa(int(float64(w) * scale)))
	}
	wBuf.WriteString(" ] ]")

	cidObj := fmt.Sprintf(`<< /Type /Font /Subtype /CIDFontType2 /BaseFont /%s /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> /FontDescriptor %d 0 R /DW 1000 %s /CIDToGIDMap /Identity >>`,
		f.name, descID, wBuf.String())
	cidID := builder.addObj(cidObj)

	toUnicodeID := builder.addStreamObj(f.buildToUnicodeCMap())

	type0Obj := fmt.Sprintf(`<< /Type /Font /Subtype /Type0 /BaseFont /%s /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>`,
		f.name, cidID, toUnicodeID)
	return builder.addObj(type0Obj)
}
