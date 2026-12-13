package model

import (
	"regexp"
	"strconv"
	"strings"
)

// 运行时取词，与 Web 版 src/model/locale.ts 逐条同构：
// 变体表由 tools/gen.mjs 生成，这里只写查表的规则。
//
// 回退顺序是"本语言 → 中文 → 键名"：界面宁可露出键名也不该显示空白，
// 而复数文案是"变体 → 本语言基键 → 中文基键 → 键名"。

const LocaleZH = "zh-CN"

// LocaleKey 是语言偏好的落盘键，与混音会话分开存，避免 .cfg 接力被界面语言污染。
const LocaleKey = "freq-mixer/locale"

var current = LocaleZH

func Locale() string { return current }

// SetLocale 未知语言回到中文默认，与 setLocale() 同口径。
func SetLocale(code string) string {
	for _, c := range Locales {
		if c == code {
			current = code
			return current
		}
	}
	current = LocaleZH
	return current
}

// ResolveLocale 把任意 BCP-47 串折成受支持的语言。
// zh*/ja* 按前缀认（历史上就这么定的），其余按基础子标签精确匹配——
// 否则 hr 会被当成 he、nl 会被当成 es。
func ResolveLocale(raw string) string {
	tag := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.HasPrefix(tag, "ja"):
		return "ja"
	case strings.HasPrefix(tag, "zh"):
		return LocaleZH
	}
	base := tag
	if i := strings.IndexAny(base, "-_"); i >= 0 {
		base = base[:i]
	}
	switch base {
	case "ar", "he", "fa", "ur", "es", "fr", "de", "pt", "ru":
		return base
	}
	return "en"
}

// withExtra 返回补了一个键的副本：params 常是调用方持有的 map，不该顺手改回去。
func withExtra(params map[string]string, key, value string) map[string]string {
	out := make(map[string]string, len(params)+1)
	for k, v := range params {
		out[k] = v
	}
	out[key] = value
	return out
}

func lookup(code, key string) string {
	return localeStrings[code][key]
}

// LocaleNamesList 按 Locales 的顺序取语言自称名，给下拉用。
// 表是 map，界面要有稳定次序，所以顺序只能由 Locales 定；缺名时退回代码本身。
func LocaleNamesList() []string {
	out := make([]string, 0, len(Locales))
	for _, c := range Locales {
		if n := LocaleNames[c]; n != "" {
			out = append(out, n)
			continue
		}
		out = append(out, c)
	}
	return out
}

var placeholder = regexp.MustCompile(`\{(\w+)\}`)

// fill 只替换 params 里给得出名的占位符，漏参原样留着好暴露。
//
// n 与 count 互为别名：同一句话在十二种语言里写法不统一（法语、德语用 {count}，
// 俄语、瑞典语那套用 {n}），调用方只该给一个数，不该关心译文挑了哪个名字。
// 不做这层归一，界面上就会露出没填的 "{count}"。
func fill(raw string, params map[string]string) string {
	if len(params) == 0 {
		return raw
	}
	if v, ok := params["n"]; ok {
		if _, has := params["count"]; !has {
			params = withExtra(params, "count", v)
		}
	} else if v, ok := params["count"]; ok {
		params = withExtra(params, "n", v)
	}
	return placeholder.ReplaceAllStringFunc(raw, func(m string) string {
		name := m[1 : len(m)-1]
		if v, ok := params[name]; ok {
			return v
		}
		return m
	})
}

func T(key string, params map[string]string) string {
	raw := lookup(current, key)
	if raw == "" {
		raw = lookup(LocaleZH, key)
	}
	if raw == "" {
		raw = key
	}
	return fill(raw, params)
}

// TAt 取指定语言的原文（不做替换），供跨语言对照与"中文不漂移"断言用。
func TAt(code, key string) string { return lookup(code, key) }

// PluralCategory 是 CLDR 的六档。中日只用 other，所以这两档的词表里没有变体键。
func PluralCategory(code string, n int) string {
	value := n
	if value < 0 {
		value = -value
	}
	mod10 := value % 10
	mod100 := value % 100
	switch code {
	case "ru":
		if mod10 == 1 && mod100 != 11 {
			return "one"
		}
		if mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14) {
			return "few"
		}
		return "many"
	case "ar":
		switch {
		case value == 0:
			return "zero"
		case value == 1:
			return "one"
		case value == 2:
			return "two"
		case mod100 >= 3 && mod100 <= 10:
			return "few"
		case mod100 >= 11 && mod100 <= 99:
			return "many"
		}
		return "other"
	case "he":
		if value == 1 {
			return "one"
		}
		if value == 2 {
			return "two"
		}
		return "other"
	case "fr", "pt", "fa":
		if value == 0 || value == 1 {
			return "one"
		}
		return "other"
	case LocaleZH, "ja":
		return "other"
	default:
		if value == 1 {
			return "one"
		}
		return "other"
	}
}

func pluralKey(key, category string) string { return key + "#" + category }

// TPlural 按数量选档；count 只选档不进句子，要数字的语言在变体文本里自己写 {n}。
func TPlural(key string, count int, params map[string]string) string {
	cat := PluralCategory(current, count)
	raw := lookup(current, pluralKey(key, cat))
	if raw == "" {
		raw = lookup(current, key)
	}
	if raw == "" {
		raw = lookup(LocaleZH, key)
	}
	if raw == "" {
		raw = key
	}
	return fill(raw, params)
}

// PluralTextAt 取指定语言、指定档位的原文，供变体覆盖断言与三版对拍用。
func PluralTextAt(code, key, category string) string {
	return lookup(code, pluralKey(key, category))
}

// N 是给 params 用的整数快捷构造。
func N(v int) string { return strconv.Itoa(v) }
