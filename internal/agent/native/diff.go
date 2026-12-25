package native

import (
	"strings"
)

// lineDiff adalah satu operasi diff baris.
type lineDiff struct {
	kind byte // ' ' sama, '-' hapus, '+' tambah
	text string
}

// splitLines memecah teks menjadi baris tanpa newline akhir artefak.
func splitLines(s string) []string {
	if s == "" {
		return []string{}
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// makeUnifiedDiff menghasilkan diff bergaya unified sederhana antara oldText
// dan newText untuk ringkasan perubahan file (dibatasi maxChars).
func makeUnifiedDiff(path, oldText, newText string) (text string, added, removed int) {
	if oldText == newText {
		return "", 0, 0
	}
	a := splitLines(oldText)
	b := splitLines(newText)
	ops := diffOps(a, b)
	var sb strings.Builder
	sb.WriteString("--- a/" + path + "\n")
	sb.WriteString("+++ b/" + path + "\n")
	for _, op := range ops {
		switch op.kind {
		case '+':
			added++
			sb.WriteString("+")
		case '-':
			removed++
			sb.WriteString("-")
		default:
			sb.WriteString(" ")
		}
		sb.WriteString(op.text)
		sb.WriteString("\n")
		if sb.Len() > maxDiffChars {
			sb.WriteString("… (diff dipotong)\n")
			break
		}
	}
	return sb.String(), added, removed
}

const maxDiffChars = 12000

// diffOps menghitung operasi diff baris memakai LCS untuk ukuran wajar;
// untuk file besar memakai fallback hapus-semua lalu tambah-semua agar hemat.
func diffOps(a, b []string) []lineDiff {
	// Trim common prefix/suffix agar LCS lebih murah.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	ops := make([]lineDiff, 0, len(a)+len(b))
	for i := 0; i < pre; i++ {
		ops = append(ops, lineDiff{kind: ' ', text: a[i]})
	}
	am := a[pre : len(a)-suf]
	bm := b[pre : len(b)-suf]
	if len(am) == 0 {
		for _, l := range bm {
			ops = append(ops, lineDiff{kind: '+', text: l})
		}
	} else if len(bm) == 0 {
		for _, l := range am {
			ops = append(ops, lineDiff{kind: '-', text: l})
		}
	} else if len(am)*len(bm) > 1_000_000 {
		for _, l := range am {
			ops = append(ops, lineDiff{kind: '-', text: l})
		}
		for _, l := range bm {
			ops = append(ops, lineDiff{kind: '+', text: l})
		}
	} else {
		ops = append(ops, lcsDiff(am, bm)...)
	}
	for i := len(a) - suf; i < len(a); i++ {
		ops = append(ops, lineDiff{kind: ' ', text: a[i]})
	}
	return ops
}

func lcsDiff(a, b []string) []lineDiff {
	n, m := len(a), len(b)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	ops := make([]lineDiff, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case a[i] == b[j]:
			ops = append(ops, lineDiff{kind: ' ', text: a[i]})
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			ops = append(ops, lineDiff{kind: '-', text: a[i]})
			i++
		default:
			ops = append(ops, lineDiff{kind: '+', text: b[j]})
			j++
		}
	}
	for ; i < n; i++ {
		ops = append(ops, lineDiff{kind: '-', text: a[i]})
	}
	for ; j < m; j++ {
		ops = append(ops, lineDiff{kind: '+', text: b[j]})
	}
	return ops
}
