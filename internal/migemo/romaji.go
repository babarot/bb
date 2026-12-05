package migemo

import "strings"

// romaji is how romaji is read as hiragana, both Hepburn and kunrei
// spellings, with l and x for the small kana.
var romaji = func() map[string]string {
	t := map[string]string{
		"a": "あ", "i": "い", "u": "う", "e": "え", "o": "お",
		"shi": "し", "chi": "ち", "tsu": "つ", "fu": "ふ", "ji": "じ",
		"sha": "しゃ", "shu": "しゅ", "she": "しぇ", "sho": "しょ",
		"cha": "ちゃ", "chu": "ちゅ", "che": "ちぇ", "cho": "ちょ",
		"ja": "じゃ", "ju": "じゅ", "je": "じぇ", "jo": "じょ",
		"jya": "じゃ", "jyu": "じゅ", "jye": "じぇ", "jyo": "じょ",
		"fa": "ふぁ", "fi": "ふぃ", "fe": "ふぇ", "fo": "ふぉ",
		"fya": "ふゃ", "fyu": "ふゅ", "fyo": "ふょ",
		"tha": "てゃ", "thi": "てぃ", "thu": "てゅ", "the": "てぇ", "tho": "てょ",
		"dha": "でゃ", "dhi": "でぃ", "dhu": "でゅ", "dhe": "でぇ", "dho": "でょ",
		"wa": "わ", "wi": "うぃ", "we": "うぇ", "wo": "を",
		"ya": "や", "yu": "ゆ", "ye": "いぇ", "yo": "よ",
		"nn": "ん", "n'": "ん", "-": "ー",
		"va": "ゔぁ", "vi": "ゔぃ", "vu": "ゔ", "ve": "ゔぇ", "vo": "ゔぉ",
		"la": "ぁ", "li": "ぃ", "lu": "ぅ", "le": "ぇ", "lo": "ぉ",
		"lya": "ゃ", "lyu": "ゅ", "lyo": "ょ", "ltu": "っ", "ltsu": "っ", "lwa": "ゎ",
	}
	// The rows that take a vowel, and their y forms.
	rows := map[string]string{
		"k": "かきくけこ", "s": "さしすせそ", "t": "たちつてと", "n": "なにぬねの",
		"h": "はひふへほ", "m": "まみむめも", "r": "らりるれろ", "g": "がぎぐげご",
		"z": "ざじずぜぞ", "d": "だぢづでど", "b": "ばびぶべぼ", "p": "ぱぴぷぺぽ",
	}
	vowels := "aiueo"
	for c, kana := range rows {
		ks := []rune(kana)
		for i, v := range vowels {
			if _, ok := t[c+string(v)]; !ok {
				t[c+string(v)] = string(ks[i])
			}
		}
		// kya, kyu, kye, kyo: the i column with a small ya row.
		for v, small := range map[string]string{"a": "ゃ", "u": "ゅ", "e": "ぇ", "o": "ょ"} {
			t[c+"y"+v] = string(ks[1]) + small
		}
	}
	for _, s := range []string{"sy", "ty", "cy", "zy"} {
		base := map[string]string{"sy": "し", "ty": "ち", "cy": "ち", "zy": "じ"}[s]
		for v, small := range map[string]string{"a": "ゃ", "u": "ゅ", "e": "ぇ", "o": "ょ"} {
			t[s+v] = base + small
		}
	}
	// x spells what l spells.
	for k, v := range t {
		if strings.HasPrefix(k, "l") {
			t["x"+k[1:]] = v
		}
	}
	return t
}()

// longestRomaji is the length of the longest romaji spelling.
const longestRomaji = 4

// toHiragana reads s, in lower case, as romaji. It gives the hiragana
// it spells and what is left at its end that may be the start of a kana
// (a lone consonant, "ky"); a letter or sign that spells nothing is kept
// as it is.
func toHiragana(s string) (kana, rest string) {
	var b strings.Builder
	for i := 0; i < len(s); {
		matched := false
		for n := min(longestRomaji, len(s)-i); n > 0; n-- {
			if k, ok := romaji[s[i:i+n]]; ok {
				b.WriteString(k)
				i += n
				matched = true
				break
			}
		}
		if matched {
			continue
		}
		c := s[i]
		switch {
		// A doubled consonant is a small tsu: "kk" in "kitte".
		case i+1 < len(s) && s[i+1] == c && isConsonant(c) && c != 'n':
			b.WriteString("っ")
			i++
		// An n before what is not a vowel or y is ん: "kanji".
		case c == 'n' && i+1 < len(s) && !strings.ContainsRune("aiueoy'n", rune(s[i+1])):
			b.WriteString("ん")
			i++
		case startsRomaji(s[i:]):
			return b.String(), s[i:]
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), ""
}

func isConsonant(c byte) bool {
	return c >= 'a' && c <= 'z' && !strings.ContainsRune("aiueo", rune(c))
}

// startsRomaji says s is the start of a romaji spelling.
func startsRomaji(s string) bool {
	for k := range romaji {
		if len(k) > len(s) && strings.HasPrefix(k, s) {
			return true
		}
	}
	return false
}

// completions are the kana that romaji starting with rest spells, and
// a small tsu for a lone consonant, which may be doubled next.
func completions(rest string) []string {
	if rest == "" {
		return []string{""}
	}
	seen := map[string]bool{}
	var out []string
	for k, v := range romaji {
		if strings.HasPrefix(k, rest) && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	if len(rest) == 1 && isConsonant(rest[0]) && rest != "n" && !seen["っ"] {
		out = append(out, "っ")
	}
	if rest == "n" && !seen["ん"] {
		out = append(out, "ん")
	}
	return out
}

// toKatakana is s with its hiragana as katakana.
func toKatakana(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'ぁ' && r <= 'ゖ' {
			return r + ('ァ' - 'ぁ')
		}
		return r
	}, s)
}
