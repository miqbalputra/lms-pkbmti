type CP = { id: string; label: string }
type Score = { cpId: string; value: number | null }
export type ReportGradeScale = { kkm: number; bMin: number; aMin: number; growthCategory: 'A' | 'B' | 'C' | 'belowKKM' }

export function validReportGradeScale(scale: ReportGradeScale) {
  const { kkm, bMin, aMin, growthCategory } = scale
  return [kkm, bMin, aMin].every(Number.isInteger) && kkm >= 0 && kkm < bMin && bMin < aMin && aMin <= 100 &&
    (growthCategory !== 'belowKKM' || kkm > 0)
}

export const reportStrengthOpening = 'Ananda menunjukkan penguasaan yang baik dalam hal '
export const reportGrowthOpening = 'Perlu peningkatan dalam hal '

// Existing phrases can also end in a period.
const cpSentenceStart = /^(ananda|peserta didik|warga belajar|siswa|siswi|murid|ia|dia)\s+/i

export function lowercaseCPStart(label: string) {
  const [first, ...rest] = Array.from(label)
  return first ? first.toLowerCase() + rest.join('') : ''
}

function cpText(label: string) {
  return label.trim().replace(/[.!?]+$/, '').trim()
}

// Keep this selection in parity with reportSelectNarrativeCPs on the server.
// Only generated text is normalized; saved narratives are handled by the caller.
export function automaticReportNarrative(cps: CP[], scores: Score[], scale: ReportGradeScale) {
  const values = new Map(scores.map(score => [score.cpId, score.value]))
  const ranked = cps.map((cp, order) => ({ label: cpText(cp.label), order, value: values.get(cp.id) }))
    .filter((cp): cp is { label: string; order: number; value: number } => cp.value != null && cp.label !== '')
    .sort((a, b) => b.value - a.value || a.order - b.order)
  const count = ranked.length > 4 ? 2 : 1
  const top = ranked.slice(0, count)
  const eligible = ({ value }: { value: number }) => {
    const category = value >= scale.aMin ? 'A' : value >= scale.bMin ? 'B' : value >= scale.kkm ? 'C' : 'belowKKM'
    return category === scale.growthCategory
  }
  const remaining = ranked.slice(count).filter(eligible)
  const bottom = (remaining.length ? remaining : top.filter(eligible))
    .sort((a, b) => a.value - b.value || a.order - b.order).slice(0, count)
  const sentence = (opening: string, items: typeof ranked) => {
    let text = ''
    let previousWasPhrase = false
    for (const { label } of items) {
      const isSentence = cpSentenceStart.test(label)
      if (text && (isSentence || !previousWasPhrase)) text += '. '
      if (isSentence) {
        text += label.charAt(0).toUpperCase() + label.slice(1)
      } else {
        text += (previousWasPhrase ? ' dan ' : opening) + lowercaseCPStart(label)
      }
      previousWasPhrase = !isSentence
    }
    return text ? text + '.' : ''
  }
  return { strength: sentence(reportStrengthOpening, top), growth: sentence(reportGrowthOpening, bottom) }
}
