package ui

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/rivo/tview"
)

// applySort orders only the loaded page of a manual query.
func (a *App) applySort() {
	if a.results == nil || a.sortColumn < 0 || a.sortColumn >= a.results.GetColumnCount() {
		return
	}
	a.sortMode = "page"
	n := a.results.GetRowCount() - 1 // skip the header
	if n <= 1 {
		a.setSortHeaderIndicator()
		return
	}

	// Build one key per row, then move only indices during the stable sort.
	keys := make([]resultSortKey, n)
	order := make([]int, n)
	for r := range order {
		keys[r] = newResultSortKey(a.results.GetCell(r+1, a.sortColumn))
		order[r] = r
	}
	slices.SortStableFunc(order, func(i, j int) int {
		if !a.sortAsc {
			i, j = j, i
		}
		return keys[i].compare(keys[j])
	})

	// Reuse one column of scratch space, even for a wide result.
	width := a.results.GetColumnCount()
	column := make([]*tview.TableCell, n)
	for c := range width {
		for r, source := range order {
			column[r] = a.results.GetCell(source+1, c)
		}
		for r, cell := range column {
			a.results.SetCell(r+1, c, cell)
		}
	}
	for r := range order {
		if !a.resultRowIsSelected(r + 1) {
			for c := range width {
				cell := a.results.GetCell(r+1, c)
				a.restoreProfilerCellStyle(cell, r+1)
			}
		}
	}
	a.setSortHeaderIndicator()
}

// A fixed order across kinds avoids cycles such as 2 < 10 < "1x" < 2.
const (
	resultSortNull uint8 = iota
	resultSortNegative
	resultSortZero
	resultSortPositive
	resultSortText
)

type resultSortKey struct {
	kind      uint8
	magnitude int32
	value     string // significant digits or lowercased text
}

func newResultSortKey(cell *tview.TableCell) resultSortKey {
	ref := resultCellIdentity(cell)
	if ref.kind == signatureNull || ref.kind == signatureMissing {
		return resultSortKey{kind: resultSortNull}
	}
	if key, ok := decimalSortKey(strings.TrimSpace(ref.value)); ok {
		return key
	}
	return resultSortKey{kind: resultSortText, value: strings.ToLower(ref.value)}
}

// Compare decimal numbers by position of the decimal point and significant
// digits. For example, 1200 and 1.20e3 both become (4, "12"). This keeps IDs
// beyond float64 precision exact without expanding powers of ten.
func decimalSortKey(s string) (resultSortKey, bool) {
	kind := resultSortPositive
	if strings.HasPrefix(s, "-") {
		kind = resultSortNegative
		s = s[1:]
	} else {
		s = strings.TrimPrefix(s, "+")
	}

	point, end := -1, 0
	for ; end < len(s); end++ {
		if s[end] == '.' && point < 0 {
			point = end
		} else if s[end] < '0' || s[end] > '9' {
			break
		}
	}
	digits := s[:end]
	if digits == "" || digits == "." {
		return resultSortKey{}, false
	}
	var exponent int64
	if end < len(s) {
		if s[end] != 'e' && s[end] != 'E' {
			return resultSortKey{}, false
		}
		var err error
		exponent, err = strconv.ParseInt(s[end+1:], 10, 32)
		if err != nil {
			return resultSortKey{}, false
		}
	}
	if point >= 0 {
		exponent -= int64(end - point - 1)
		digits = digits[:point] + digits[point+1:]
	}
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		return resultSortKey{kind: resultSortZero}, true
	}
	// Check the normalized exponent before narrowing it for the per-row key.
	magnitude := exponent + int64(len(digits))
	if magnitude < math.MinInt32 || magnitude > math.MaxInt32 {
		return resultSortKey{}, false
	}
	return resultSortKey{
		kind:      kind,
		magnitude: int32(magnitude),
		value:     strings.TrimRight(digits, "0"),
	}, true
}

func (k resultSortKey) compare(other resultSortKey) int {
	if k.kind != other.kind {
		return cmp.Compare(k.kind, other.kind)
	}
	order := cmp.Compare(k.magnitude, other.magnitude)
	if order == 0 {
		order = strings.Compare(k.value, other.value)
	}
	if k.kind == resultSortNegative {
		return -order
	}
	return order
}
