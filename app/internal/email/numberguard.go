package email

import (
	"strings"

	"tomoru/internal/numberguard"
)

// inventedNumbers returns the numbers in res that no allowed source
// contains. Allowed: the points, the signature, the glossary target
// terms (what may appear in the English), and the context note. The
// original email is deliberately excluded: copying a number out of it
// to answer the points' question is the same fabrication.
func inventedNumbers(res Result, r Request) []numberguard.Found {
	allowed := []string{r.Points, r.Signature, r.Context}
	for _, t := range r.Terms {
		allowed = append(allowed, t.Tgt)
	}
	return numberguard.Invented(res.Text(), allowed...)
}

// Correction prompts for the single retry. The forbidden numbers are
// named explicitly, in both prompt languages the composer already
// uses, and the question-stays-a-question rule is restated.
func correctionSystem(bad []numberguard.Found) string {
	return "\n\nCorrection: your previous draft contained numbers that are not in the user's points: " +
		strings.Join(numberguard.Surfaces(bad), ", ") +
		". Rewrite the email without those numbers, and without any other number that is not in the points, the signature, the glossary or the context. " +
		"If the points ask how long, how much or when, ask the recipient; do not state a duration, price or date."
}

func correctionUser(bad []numberguard.Found) string {
	return "\n\n【更正】上一稿出现了要点里没有的数字：" +
		strings.Join(numberguard.Surfaces(bad), "、") +
		"。请重写：不得出现这些数字，也不得出现任何要点里没有的数字；要点里的问题保留为向收件人提问，不要回答，不要写出具体的时长、价格或日期。"
}
