package main

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/jung-kurt/gofpdf"
	"github.com/xuri/excelize/v2"
)

// Only description rows grow. All dimensions are kept in the template's points.
func reportDescriptionLines(p *gofpdf.Fpdf, t reportTemplate, text string) ([]string, float64) {
	width := 0.0
	for i := 13; i < 30; i++ {
		if len(t.ColumnPoints) == len(t.Columns) {
			width += t.ColumnPoints[i] * 25.4 / 72
		} else {
			width += math.Floor(t.Columns[i]*7+.5) * 25.4 / 96
		}
	}
	size := 11.0
	for _, cell := range t.Cells {
		if cell.Address == "N19" && cell.Style != nil && cell.Style.Font != nil {
			size = cell.Style.Font.Size
		}
	}
	p.SetFont("Arial", "", size)
	return p.SplitText(text, width-2*reportBodyPadding), size * 25.4 / 72 * 1.29
}

func reportMergeSingleDescriptions(t reportTemplate, values map[string]string) reportTemplate {
	replacements := map[string]string{}
	for _, row := range reportSubjectRows {
		if values[fmt.Sprintf("C%d", row)] == "" || strings.TrimSpace(values[fmt.Sprintf("N%d", row+1)]) != "" {
			continue
		}
		address := fmt.Sprintf("N%d", row)
		replacements[fmt.Sprintf("%s:AD%d", address, row)] = fmt.Sprintf("%s:AD%d", address, row+1)
		replacements[fmt.Sprintf("N%d:AD%d", row+1, row+1)] = ""
	}
	if len(replacements) == 0 {
		return t
	}
	merges := make([]string, 0, len(t.Merges))
	for _, merge := range t.Merges {
		if replacement, ok := replacements[merge]; ok {
			merge = replacement
		}
		if merge != "" {
			merges = append(merges, merge)
		}
	}
	t.Merges = merges
	return t
}

func reportGrowDescriptions(p *gofpdf.Fpdf, t reportTemplate, values map[string]string) reportTemplate {
	t.Rows = append([]float64(nil), t.Rows...)
	for _, first := range reportSubjectRows {
		for row := first; row <= first+1; row++ {
			if text := values[fmt.Sprintf("N%d", row)]; strings.TrimSpace(text) != "" {
				lines, height := reportDescriptionLines(p, t, text)
				required := (float64(len(lines))*height + 2*reportBodyPadding) * 72 / 25.4
				available := t.Rows[row-1]
				if row == first && slices.Contains(t.Merges, fmt.Sprintf("N%d:AD%d", first, first+1)) {
					available += t.Rows[first]
				}
				t.Rows[row-1] += math.Max(0, required-available)
			}
		}
	}
	reportGrowExtraRows(p, &t, values)
	if t.styled {
		reportGrowBorderedCells(p, &t, values)
	}
	return t
}

type reportRowBlock struct {
	rows   []int
	values map[string]string
}

// Build a page using source rows, preserving their styles, merged borders and
// resolved values even when a subject continues on another page.
func reportPageFragment(t reportTemplate, rows []int, values map[string]string, heights []float64, continued bool) reportTemplate {
	f := t
	f.Rows, f.Cells, f.Merges, f.Pictures = nil, nil, nil, nil
	f.values = map[string]string{}
	f.continuation = continued
	f.signatureRow = 0
	reportAppendFragment(&f, t, rows, values, heights)
	return f
}

func reportAppendFragment(f *reportTemplate, t reportTemplate, rows []int, values map[string]string, heights []float64) {
	indices := map[int]int{}
	offset := len(f.Rows)
	for i, row := range rows {
		indices[row] = offset + i + 1
		f.Rows = append(f.Rows, heights[row-1])
	}
	if row := indices[t.signatureRow]; row != 0 {
		f.signatureRow = row
	}
	for _, cell := range t.Cells {
		col, row, _ := excelize.CellNameToCoordinates(cell.Address)
		if target, ok := indices[row]; ok {
			original := cell.Address
			cell.Address, _ = excelize.CoordinatesToCellName(col, target)
			f.Cells = append(f.Cells, cell)
			if value, exists := values[original]; exists {
				f.values[cell.Address] = value
			}
		}
	}
	for _, merge := range t.Merges {
		ends := strings.Split(merge, ":")
		c1, r1, _ := excelize.CellNameToCoordinates(ends[0])
		c2, r2, _ := excelize.CellNameToCoordinates(ends[1])
		if indices[r1] != 0 && indices[r2] != 0 {
			a, _ := excelize.CoordinatesToCellName(c1, indices[r1])
			b, _ := excelize.CoordinatesToCellName(c2, indices[r2])
			f.Merges = append(f.Merges, a+":"+b)
		}
	}
	for _, pic := range t.Pictures {
		// Do not reintroduce the workbook's decorative signature image when
		// rows are renumbered on a continuation page.
		if t.Name == "CETAK RAPOR" && pic.Cell == "J69" {
			continue
		}
		col, row, _ := excelize.CellNameToCoordinates(pic.Cell)
		if indices[row] != 0 {
			pic.Cell, _ = excelize.CoordinatesToCellName(col, indices[row])
			f.Pictures = append(f.Pictures, pic)
		}
	}
}

func reportRenderAdaptive(p *gofpdf.Fpdf, t reportTemplate, d ReportDocument, from, to, page int) int {
	t = reportStyledTemplate(t)
	values := reportValues(d, t.Name)
	t = reportMergeSingleDescriptions(t, values)
	if from == 36 {
		t = reportSignatureTemplate(p, t, d)
		t = reportExtraTemplate(p, t, d, values)
	}
	grown := reportGrowDescriptions(p, t, values)
	changed := false
	if from == 36 {
		changed = true // summary includes the semester-specific signature block
	}
	for row := from; row <= to; row++ {
		changed = changed || grown.Rows[row-1] > t.Rows[row-1]+.001
	}
	if !changed {
		reportRenderTemplate(p, t, d, from, to, page)
		return 1
	}
	// The original page breaks remain the defaults. Extra pages are inserted
	// only inside a section whose descriptions actually overflow.
	headerEnd := map[int]int{1: 18, 25: 25, 36: 37}[from]
	header := []int{}
	for r := from; r <= headerEnd; r++ {
		header = append(header, r)
	}
	blocks := reportAdaptiveBlocks(p, t, grown, d, values, headerEnd+1, to, from == 36)
	count := 0
	pageRows := append([]int(nil), header...)
	pageValues := map[string]string{}
	for k, v := range values {
		pageValues[k] = v
	}
	heights := append([]float64(nil), grown.Rows...)
	height := reportRowsHeight(pageRows, heights)
	nextHeader := 25
	flush := func() {
		f := reportPageFragment(t, pageRows, pageValues, heights, from != 1 || count > 0)
		reportRenderTemplate(p, f, d, 1, len(f.Rows), page+count)
		count++
		// Continuations repeat the table column headings, without the letterhead.
		pageRows = nil
		height = 0
		if nextHeader > 0 {
			pageRows = []int{nextHeader}
			height = t.Rows[nextHeader-1] * 25.4 / 72
		}
		heights = append([]float64(nil), t.Rows...)
		pageValues = map[string]string{}
		for k, v := range values {
			pageValues[k] = v
		}
	}
	for _, block := range blocks {
		nextHeader = 0
		if block.rows[0] <= 41 {
			nextHeader = 25
		} else if block.rows[0] > 79 {
			nextHeader = 43
		}
		bt := reportGrowDescriptions(p, t, block.values)
		bh := reportRowsHeight(block.rows, bt.Rows)
		repeated := false
		for _, r := range block.rows {
			repeated = repeated || slices.Contains(pageRows, r)
		}
		if (height+bh > reportBodyHeight || repeated) && len(pageRows) > 0 {
			flush()
		}
		for k, v := range block.values {
			_, r, _ := excelize.CellNameToCoordinates(k)
			if slices.Contains(block.rows, r) {
				pageValues[k] = v
			}
		}
		for _, r := range block.rows {
			pageRows = append(pageRows, r)
			heights[r-1] = bt.Rows[r-1]
		}
		height += bh
	}
	if len(pageRows) > 0 {
		flush()
	}
	return count
}

// The content starts at 16 mm; the footer starts at 285 mm.
const reportBodyHeight = 263.0

func reportRowsHeight(rows []int, heights []float64) float64 {
	total := 0.0
	for _, row := range rows {
		total += heights[row-1]
	}
	return total * 25.4 / 72
}

// Keep the workbook's column widths and merged borders. Long names can
// still enlarge the row pair when they wrap in the subject column.
func reportFitSubjectRows(p *gofpdf.Fpdf, t reportTemplate, row int, values map[string]string) reportTemplate {
	t = reportMergeSingleDescriptions(t, values)
	t.Rows = slices.Clone(t.Rows)
	t.Rows[row-1], t.Rows[row] = 12, 12
	if strings.TrimSpace(values[fmt.Sprintf("N%d", row+1)]) == "" {
		t.Rows[row] = 1
	}
	return reportGrowDescriptions(p, t, values)
}

// Reports use the workbook's cell geometry and render only actual subjects.
// Summary rows flow through the remaining space.
func reportDraftPages(p *gofpdf.Fpdf, t reportTemplate, d ReportDocument, general, empower []ReportSubject) []reportTemplate {
	t = reportStyledTemplate(t)
	values := reportValues(d, t.Name)
	grown := reportGrowDescriptions(p, t, values)
	first := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17}
	page := reportPageFragment(t, first, values, grown.Rows, false)
	height := reportRowsHeight(first, grown.Rows)
	var pages []reportTemplate
	startPage := func(template reportTemplate, values map[string]string, heights []float64, repeatHeader int) {
		pages = append(pages, page)
		var header []int
		if repeatHeader != 0 {
			header = []int{repeatHeader}
		}
		page = reportPageFragment(template, header, values, heights, true)
		height = reportRowsHeight(header, heights)
	}

	appendBlock := func(template reportTemplate, block reportRowBlock, heights []float64, repeatHeader, spacer int) {
		needed := reportRowsHeight(block.rows, heights)
		var before []int
		if spacer != 0 {
			before = []int{spacer}
		}
		gap := reportRowsHeight(before, heights)
		if height+gap+needed > reportBodyHeight && height+needed <= reportBodyHeight {
			gap = 0
		}
		if height+gap+needed > reportBodyHeight {
			startPage(template, block.values, heights, repeatHeader)
		} else if gap > 0 {
			reportAppendFragment(&page, template, before, block.values, heights)
			height += gap
		}
		reportAppendFragment(&page, template, block.rows, block.values, heights)
		height += needed
	}

	for _, group := range []struct {
		subjects []ReportSubject
		label    int
		slot     int
	}{{general, 18, 0}, {empower, 37, 8}} {
		for i, subject := range group.subjects {
			sample := d
			sample.Subjects = make([]ReportSubject, group.slot+1)
			sample.Subjects[group.slot] = subject
			subjectValues := reportValues(sample, t.Name)
			row := reportSubjectRows[group.slot]
			rows := []int{row, row + 1}
			if i == 0 {
				rows = []int{group.label, row, row + 1}
			}
			template := reportFitSubjectRows(p, t, row, subjectValues)
			remaining := reportBodyHeight - height
			fresh := reportBodyHeight - reportRowsHeight([]int{25}, template.Rows)
			needed := reportRowsHeight(rows, template.Rows)
			// Keep short subjects intact. Split when a long subject would
			// leave substantial unused space or cannot fit on a fresh page.
			if needed <= remaining || (remaining < 48 && needed <= fresh) {
				appendBlock(template, reportRowBlock{rows, subjectValues}, template.Rows, 25, 0)
				continue
			}
			for i, fragment := range reportSplitSubject(p, t, row, rows, subjectValues, remaining, fresh) {
				if i > 0 {
					startPage(fragment.template, fragment.block.values, fragment.template.Rows, 25)
				}
				appendBlock(fragment.template, fragment.block, fragment.template.Rows, 25, 0)
			}
		}
	}

	summary := reportSignatureTemplate(p, t, d)
	summary = reportExtraTemplate(p, summary, d, values)
	measured := reportGrowDescriptions(p, summary, values)
	for i, block := range reportAdaptiveBlocks(p, summary, measured, d, values, 43, 70, true) {
		repeatHeader := 0
		if len(block.rows) == 1 && slices.Contains(summary.extraRows, block.rows[0]) {
			repeatHeader = 43
		}
		spacer := 0
		if i == 0 && len(general)+len(empower) > 0 {
			spacer = 42 // The workbook leaves this row blank between tables.
		}
		appendBlock(summary, block, measured.Rows, repeatHeader, spacer)
	}
	return append(pages, page)
}

type reportSubjectFragment struct {
	template reportTemplate
	block    reportRowBlock
}

func reportSplitSubject(p *gofpdf.Fpdf, t reportTemplate, row int, firstRows []int, values map[string]string, remaining, fresh float64) []reportSubjectFragment {
	strengthCell, growthCell := fmt.Sprintf("N%d", row), fmt.Sprintf("N%d", row+1)
	nameCell := fmt.Sprintf("C%d", row)
	var strength, growth []string
	if strings.TrimSpace(values[strengthCell]) != "" {
		strength, _ = reportDescriptionLines(p, t, values[strengthCell])
	}
	if strings.TrimSpace(values[growthCell]) != "" {
		growth, _ = reportDescriptionLines(p, t, values[growthCell])
	}
	if len(strength)+len(growth) == 0 {
		return []reportSubjectFragment{{reportFitSubjectRows(p, t, row, values), reportRowBlock{firstRows, values}}}
	}
	var fragments []reportSubjectFragment
	rows := firstRows
	for len(strength)+len(growth) > 0 {
		measure := func(count int) reportSubjectFragment {
			v := maps.Clone(values)
			a := min(count, len(strength))
			v[strengthCell] = strings.Join(strength[:a], "\n")
			v[growthCell] = strings.Join(growth[:count-a], "\n")
			if a == 0 {
				v[strengthCell], v[growthCell] = v[growthCell], ""
			}
			if len(fragments) > 0 {
				v[nameCell] += " (lanjutan)"
			}
			return reportSubjectFragment{reportFitSubjectRows(p, t, row, v), reportRowBlock{rows, v}}
		}
		fitting := func(space float64) int {
			return sort.Search(len(strength)+len(growth), func(i int) bool {
				fragment := measure(i + 1)
				return reportRowsHeight(rows, fragment.template.Rows) > space
			})
		}
		count := fitting(remaining)
		if count < 2 && remaining < fresh {
			count = fitting(fresh)
		}
		count = max(1, count)
		fragment := measure(count)
		fragments = append(fragments, fragment)
		a := min(count, len(strength))
		strength, growth = strength[a:], growth[count-a:]
		remaining = fresh
		rows = []int{row, row + 1}
	}
	return fragments
}

func reportAdaptiveBlocks(p *gofpdf.Fpdf, t, grown reportTemplate, d ReportDocument, values map[string]string, start, to int, summary bool) []reportRowBlock {
	blocks := []reportRowBlock{}
	for row := start; row <= to; {
		if summary && row == 51 && d.Scope.Semester != "Genap" {
			row = 56
			continue
		}
		if summary && row == 43 {
			if !reportExtrasEnabled(d.Config) {
				row = 46
				continue
			}
			if len(t.extraRows) > 0 {
				for i, r := range t.extraRows {
					rows := []int{r}
					if i == 0 {
						rows = []int{43, r}
					}
					blocks = append(blocks, reportRowBlock{rows, values})
				}
				row = 45
				continue
			}
		}
		end := row
		if summary {
			switch row {
			case 43:
				end = 44
			case 46:
				end = 49
			case 51:
				end = 55
			case 56:
				end = 70
			case 61:
				end = 70
			}
		}
		for {
			previous := end
			for _, merge := range t.Merges {
				ends := strings.Split(merge, ":")
				_, a, _ := excelize.CellNameToCoordinates(ends[0])
				_, b, _ := excelize.CellNameToCoordinates(ends[1])
				if a >= row && a <= end && b <= to && b > end {
					end = b
				}
			}
			if end == previous {
				break
			}
		}
		rows := []int{}
		for r := row; r <= end; r++ {
			rows = append(rows, r)
		}
		// Very tall descriptions use bounded chunks that also fit beneath
		// the first page's letterhead (its available body is about 149 mm).
		// Both halves retain the same subject number, name and score.
		if end == row+1 && row <= 40 && (values[fmt.Sprintf("N%d", row)] != "" || values[fmt.Sprintf("N%d", end)] != "") {
			a, _ := reportDescriptionLines(p, t, values[fmt.Sprintf("N%d", row)])
			b, _ := reportDescriptionLines(p, t, values[fmt.Sprintf("N%d", end)])
			height := grown.Rows[row-1] + grown.Rows[end-1]
			if height*25.4/72 > 140 {
				for start := 0; start < max(len(a), len(b)); start += 12 {
					v := map[string]string{}
					for k, value := range values {
						v[k] = value
					}
					v[fmt.Sprintf("N%d", row)] = strings.Join(a[min(start, len(a)):min(start+12, len(a))], " ")
					v[fmt.Sprintf("N%d", end)] = strings.Join(b[min(start, len(b)):min(start+12, len(b))], " ")
					if start > 0 {
						v[fmt.Sprintf("C%d", row)] += " (lanjutan)"
					}
					blocks = append(blocks, reportRowBlock{rows, v})
				}
				row = end + 1
				continue
			}
		}
		blocks = append(blocks, reportRowBlock{rows, values})
		row = end + 1
	}
	return blocks
}
