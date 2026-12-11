package main

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const reportStrengthOpening = "Ananda menunjukkan penguasaan yang baik dalam hal "
const reportGrowthOpening = "Perlu peningkatan dalam hal "

func validReportNarrativeSource(source string) bool {
	return source == "" || source == "default" || source == "manual" || source == "ai"
}

// Some existing CP phrases end in a period, so punctuation alone is ambiguous.
var reportCPSentenceStart = regexp.MustCompile(`(?i)^(ananda|peserta didik|warga belajar|siswa|siswi|murid|ia|dia)\s+`)

type ReportGradeScale struct {
	KKM            int    `json:"kkm"`
	BMin           int    `json:"bMin"`
	AMin           int    `json:"aMin"`
	GrowthCategory string `json:"growthCategory"`
}

var reportDefaultMathScale = ReportGradeScale{KKM: 60, BMin: 68, AMin: 80, GrowthCategory: "C"}
var reportDefaultOtherScale = ReportGradeScale{KKM: 70, BMin: 78, AMin: 90, GrowthCategory: "C"}

func (scale ReportGradeScale) valid() bool {
	return scale.KKM >= 0 && scale.KKM < scale.BMin && scale.BMin < scale.AMin && scale.AMin <= 100 &&
		(scale.GrowthCategory == "A" || scale.GrowthCategory == "B" || scale.GrowthCategory == "C" || scale.GrowthCategory == "belowKKM" && scale.KKM > 0)
}

func (scale ReportGradeScale) includesGrowth(value float64) bool {
	switch {
	case value >= float64(scale.AMin):
		return scale.GrowthCategory == "A"
	case value >= float64(scale.BMin):
		return scale.GrowthCategory == "B"
	case value >= float64(scale.KKM):
		return scale.GrowthCategory == "C"
	default:
		return scale.GrowthCategory == "belowKKM"
	}
}

func (cfg ReportConfig) gradeScale(subject MataPelajaran) ReportGradeScale {
	name := strings.TrimSpace(subject.NamaMapel)
	if strings.EqualFold(name, "Matematika") || strings.EqualFold(name, "MTK") || strings.EqualFold(strings.TrimSpace(subject.KodeMapel), "MTK") {
		if cfg.MathGradeScale != nil {
			return *cfg.MathGradeScale
		}
		return reportDefaultMathScale
	}
	if cfg.OtherGradeScale != nil {
		return *cfg.OtherGradeScale
	}
	return reportDefaultOtherScale
}

type reportNarrativeCP struct {
	Label string  `json:"capaian"`
	Value float64 `json:"nilai"`
	order int
}

func reportCPText(label string) string {
	return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(label), ".!?"))
}

func reportLowercaseCPStart(label string) string {
	text := []rune(label)
	if len(text) > 0 {
		text[0] = unicode.ToLower(text[0])
	}
	return string(text)
}

// Count scored, nonempty CP entries rather than punctuation in their labels.
// Equal scores follow the original CP order. Prefer using different CPs for
// each section, but still show growth if all eligible CPs are among the strengths.
func reportSelectNarrativeCPs(cps []ReportCP, scores []ReportScore, scale ReportGradeScale) ([]reportNarrativeCP, []reportNarrativeCP) {
	values := map[string]*float64{}
	for _, score := range scores {
		values[score.CPID] = score.Value
	}
	ranked := []reportNarrativeCP{}
	for order, cp := range cps {
		label, value := reportCPText(cp.Label), values[cp.ID]
		if value != nil && label != "" {
			ranked = append(ranked, reportNarrativeCP{Label: label, Value: *value, order: order})
		}
	}
	count := 1
	if len(ranked) > 4 {
		count = 2
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].Value > ranked[j].Value })
	if len(ranked) < count {
		count = len(ranked)
	}
	strong := append([]reportNarrativeCP{}, ranked[:count]...)
	growth := []reportNarrativeCP{}
	for _, cp := range ranked[count:] {
		if scale.includesGrowth(cp.Value) {
			growth = append(growth, cp)
		}
	}
	if len(growth) == 0 {
		for _, cp := range strong {
			if scale.includesGrowth(cp.Value) {
				growth = append(growth, cp)
			}
		}
	}
	sort.SliceStable(growth, func(i, j int) bool {
		if growth[i].Value == growth[j].Value {
			return growth[i].order < growth[j].order
		}
		return growth[i].Value < growth[j].Value
	})
	return strong, growth[:min(count, len(growth))]
}

func reportNarrativeSentence(opening string, selected []reportNarrativeCP) string {
	var text strings.Builder
	previousWasPhrase := false
	for _, cp := range selected {
		isSentence := reportCPSentenceStart.MatchString(cp.Label)
		if text.Len() > 0 && (isSentence || !previousWasPhrase) {
			text.WriteString(". ")
		}
		switch {
		case isSentence:
			runes := []rune(cp.Label)
			runes[0] = unicode.ToUpper(runes[0])
			text.WriteString(string(runes))
		case previousWasPhrase:
			text.WriteString(" dan " + reportLowercaseCPStart(cp.Label))
		default:
			text.WriteString(opening + reportLowercaseCPStart(cp.Label))
		}
		previousWasPhrase = !isSentence
	}
	if text.Len() == 0 {
		return ""
	}
	return text.String() + "."
}

func reportAutomaticNarrative(cps []ReportCP, scores []ReportScore, scale ReportGradeScale) (string, string) {
	strong, growth := reportSelectNarrativeCPs(cps, scores, scale)
	return reportNarrativeSentence(reportStrengthOpening, strong), reportNarrativeSentence(reportGrowthOpening, growth)
}
