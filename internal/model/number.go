package model

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// 数字写法：数值与单位名（Hz / kHz / dB / ms / RT60）十二档同一口径，
// 跟着语言变的只有分隔符。写进 JSON、会话、机器输入的串一律留点号。

// NBSP 是千分位用的不换行空格：普通空格会被排版折行。
const NBSP = " "

// decimalComma / groupSpace 由生成器从 Web 版同两张表落过来，这里只留查询。
var decimalComma = map[string]bool{}
var groupSpace = map[string]bool{}

func init() {
	for _, c := range DecimalCommaCodes {
		decimalComma[c] = true
	}
	for _, c := range GroupSpaceCodes {
		groupSpace[c] = true
	}
}

// subtag 把 `es-419` / `PT_BR` 归到基础子标签：分隔符规则只认语言，不认地区。
func subtag(code string) string {
	t := strings.ToLower(strings.TrimSpace(code))
	t = strings.ReplaceAll(t, "_", "-")
	if i := strings.Index(t, "-"); i >= 0 {
		t = t[:i]
	}
	return t
}

func DecimalSeparator(code string) string {
	if decimalComma[subtag(code)] {
		return ","
	}
	return "."
}

func GroupSeparator(code string) string {
	tag := subtag(code)
	if !decimalComma[tag] {
		return ","
	}
	if groupSpace[tag] {
		return NBSP
	}
	return "."
}

// Num 定点小数：先按机器的点号算数字串，再只换那一个小数点。
func Num(value float64, digits int, code string) string {
	fixed := strconv.FormatFloat(value, 'f', digits, 64)
	sep := DecimalSeparator(code)
	if sep == "." {
		return fixed
	}
	return strings.Replace(fixed, ".", sep, 1)
}

// Signed 是声像这类有正负的读数：`+` 跟着数字走，不受语言影响。
func Signed(value float64, digits int, code string) string {
	out := Num(value, digits, code)
	if value >= 0 {
		return "+" + out
	}
	return out
}

// Grouped 千分位分组：2 000 000 / 2.000.000 / 2,000,000 同一条式子。
func Grouped(n float64, code string) string {
	digits := strconv.FormatInt(int64(math.Trunc(math.Abs(n))), 10)
	sep := GroupSeparator(code)
	var b strings.Builder
	sinceRight := 0
	for i := len(digits) - 1; i >= 0; i-- {
		if sinceRight > 0 && sinceRight%3 == 0 {
			b.WriteString(sep)
		}
		b.WriteByte(digits[i])
		sinceRight++
	}
	out := b.String()
	if n < 0 {
		return "-" + out
	}
	return out
}

var commaDecimal = regexp.MustCompile(`^[+-]?\d+,\d+$`)

// ParseNumber 把数值 token 折成浮点。逗号只有一种含义：小数点。
// 所以带千分位的写法一律不认——`1.234,56` 判非法，`1,234` 是 1.234 而不是 1234，
// 猜千分位会静默把频率差出一千倍。
func ParseNumber(token string) (float64, bool) {
	t := strings.TrimSpace(token)
	if t == "" {
		return 0, false
	}
	if commaDecimal.MatchString(t) {
		t = strings.Replace(t, ",", ".", 1)
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}
