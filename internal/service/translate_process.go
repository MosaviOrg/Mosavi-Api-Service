package service

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/req"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/model/res"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/apicontext"
	"github.com/gojp/kana"
	"github.com/ikawaha/kagome-dict/ipa"
	"github.com/ikawaha/kagome/v2/tokenizer"
	"github.com/mozillazg/go-pinyin"
)

type TranslateProcessService struct {
}

func NewTranslateProcessService() *TranslateProcessService {
	return &TranslateProcessService{}
}

func (s *TranslateProcessService) Process(ctx *apicontext.ApiContext, translateProcessParams req.TranslateProcessParams) (error, res.TranslateProcessResponse) {
	ctx.Trace()
	var response res.TranslateProcessResponse
	language := translateProcessParams.Language
	data := translateProcessParams.Characters
	var err error

	// 1. Convert the data by language
	if err, response.Characters = s.toEn(data, language); err != nil {
		return err, response
	}
	return nil, response
}

func (s *TranslateProcessService) toEn(data req.Characters, language string) (error, []map[string]string) {
	var result []map[string]string
	t, err := tokenizer.New(ipa.Dict(), tokenizer.OmitBosEos())
	if err != nil {
		return err, nil
	}

	args := pinyin.NewArgs() // initialize the pinyin conversion configuration
	markCount := 1           // initialize the mark counter

	for _, item := range data {
		for pubkey, word := range item {
			var parsedWord string
			var prevChar string // stores the romanization of the previous character

			// Parse and convert character by character
			for i, r := range word {
				if isSokuon(r) || isYouon(r) || isSmallKana(r) {
					if i == 0 {
						// If the first character appears alone, convert it to the ordinary gojuon romanization
						parsedWord += convertSmallKanaToNormalKana(r)
					} else {
						if isSokuon(r) && len(prevChar) > 0 {
							// Handle the sokuon (geminate consonant) character: convert it into the romanization that doubles the previous letter
							parsedWord += string(prevChar[len(prevChar)-1])
						} else if isYouon(r) {
							// Handle the youon (contracted sound) character: combine it with the previous character
							parsedWord = handleYouon(parsedWord, prevChar, r)
						}
					}
				} else {
					romaji := s.convertRune(r, language, args, t)
					parsedWord += romaji
					prevChar = romaji
				}
			}

			// Check the category of the first letter
			firstRune, _ := utf8.DecodeRuneInString(word)
			if !isRecognizedRune(firstRune) {
				// If the first letter does not belong to any category
				parsedWord = "#" + strconv.Itoa(markCount)
				markCount++
			}

			addItem := map[string]string{pubkey: strings.ToLower(parsedWord)}
			result = append(result, addItem)
		}
	}
	return nil, result
}

// Determine whether the character is a sokuon
func isSokuon(r rune) bool {
	return r == '\u3063' || r == '\u30C3' // hiragana sokuon (U+3063) or katakana sokuon (U+30C3)
}

// Determine whether the character is a youon
func isYouon(r rune) bool {
	return r == '\u3087' || r == '\u3085' || r == '\u3083' || // hiragana youon (U+3087, U+3085, U+3083)
		r == '\u30E7' || r == '\u30E5' || r == '\u30E3' // katakana youon (U+30E7, U+30E5, U+30E3)
}

// Determine whether the character is a small kana (small A, I, U, E, O, TSU, YA, YU, YO)
func isSmallKana(r rune) bool {
	return r == '\u3041' || r == '\u3043' || r == '\u3045' || r == '\u3047' || r == '\u3049' || // small hiragana A, I, U, E, O (U+3041, U+3043, U+3045, U+3047, U+3049)
		r == '\u30A1' || r == '\u30A3' || r == '\u30A5' || r == '\u30A7' || r == '\u30A9' || // small katakana A, I, U, E, O (U+30A1, U+30A3, U+30A5, U+30A7, U+30A9)
		isSokuon(r) || isYouon(r)
}

// Convert small kana to the romanization of the normal gojuon
func convertSmallKanaToNormalKana(r rune) string {
	switch r {
	case '\u3041', '\u30A1': // small A (U+3041, U+30A1)
		return "a"
	case '\u3043', '\u30A3': // small I (U+3043, U+30A3)
		return "i"
	case '\u3045', '\u30A5': // small U (U+3045, U+30A5)
		return "u"
	case '\u3047', '\u30A7': // small E (U+3047, U+30A7)
		return "e"
	case '\u3049', '\u30A9': // small O (U+3049, U+30A9)
		return "o"
	case '\u3083', '\u30E3': // small YA (U+3083, U+30E3)
		return "ya"
	case '\u3085', '\u30E5': // small YU (U+3085, U+30E5)
		return "yu"
	case '\u3087', '\u30E7': // small YO (U+3087, U+30E7)
		return "yo"
	case '\u3063', '\u30C3': // sokuon (U+3063, U+30C3)
		return "tsu" // the sokuon is transcribed as empty; wait to process the following character
	default:
		return string(r)
	}
}

// Handle the youon (contracted sound) character: combine it with the previous character
func handleYouon(parsedWord, prevChar string, r rune) string {
	// Remove the romaji added earlier
	parsedWord = parsedWord[:len(parsedWord)-len(prevChar)]
	switch r {
	case '\u3087', '\u30E7': // small YO (U+3087, U+30E7)
		parsedWord += prevChar + "yo"
	case '\u3085', '\u30E5': // small YU (U+3085, U+30E5)
		parsedWord += prevChar + "yu"
	case '\u3083', '\u30E3': // small YA (U+3083, U+30E3)
		parsedWord += prevChar + "ya"
	}
	return parsedWord
}

// convertRune converts a single rune to a string of the target language
func (s *TranslateProcessService) convertRune(r rune, language string, args pinyin.Args, t *tokenizer.Tokenizer) string {
	switch {
	case isKatakana(string(r)) || isHiragana(string(r)):
		return kana.KanaToRomaji(string(r))
	case isChinese(r):
		if language == "jp" {
			return convertChineseToRomaji(r, t)
		}
		return getPinyinForChinese(string(r), args)
	case isRussian(r):
		if translit, exists := translitMap[r]; exists {
			return translit
		}
	case isFullWidthLetterOrDigit(r):
		return convertFullWidthToHalfWidth(r)
	case isAlphabetic(string(r)):
		return string(r)
	default:
		return string(r) // keep the original character (including spaces, symbols, etc.)
	}
	return ""
}

// Determine whether the character is a full-width letter or digit
func isFullWidthLetterOrDigit(r rune) bool {
	return (r >= '\uFF10' && r <= '\uFF19') || // full-width digits (U+FF10 to U+FF19)
		(r >= '\uFF21' && r <= '\uFF3A') || // full-width uppercase letters (U+FF21 to U+FF3A)
		(r >= '\uFF41' && r <= '\uFF5A') // full-width lowercase letters (U+FF41 to U+FF5A)
}

// Convert full-width characters to half-width characters
func convertFullWidthToHalfWidth(r rune) string {
	if r >= '\uFF10' && r <= '\uFF19' {
		return string(r - '\uFF10' + '0') // full-width digits (U+FF10 to U+FF19) converted to half-width digits 0-9
	} else if r >= '\uFF21' && r <= '\uFF3A' {
		return string(r - '\uFF21' + 'A') // full-width uppercase letters (U+FF21 to U+FF3A) converted to half-width uppercase letters A-Z
	} else if r >= '\uFF41' && r <= '\uFF5A' {
		return string(r - '\uFF41' + 'a') // full-width lowercase letters (U+FF41 to U+FF5A) converted to half-width lowercase letters a-z
	}
	return string(r)
}

// convertChineseToRomaji converts Chinese characters to romaji (for a Japanese environment)
func convertChineseToRomaji(r rune, t *tokenizer.Tokenizer) string {
	tokens := t.Tokenize(string(r))
	var romaji string
	for _, token := range tokens {
		if token.Class == tokenizer.DUMMY {
			continue
		}
		features := token.Features()
		if len(features) > 7 {
			romaji += kana.KanaToRomaji(features[7])
		}
	}
	return romaji
}

// isRecognizedRune determines whether the character belongs to a known category
func isRecognizedRune(r rune) bool {
	return isKatakana(string(r)) || isHiragana(string(r)) || isChinese(r) || isRussian(r) || isAlphabetic(string(r)) || isFullWidthLetterOrDigit(r)
}

// Determine whether the character is Chinese
func isChinese(r rune) bool {
	return unicode.Is(unicode.Han, r)
}

// Get the pinyin of the Chinese character
func getPinyinForChinese(word string, args pinyin.Args) string {
	py := pinyin.Pinyin(word, args)
	pinyinValue := ""
	for _, slice := range py {
		pinyinValue += slice[0]
	}
	return pinyinValue
}

// isKatakana checks if the string is entirely composed of Katakana characters.
func isKatakana(s string) bool {
	for i, w := 0, 0; i < len(s); i += w {
		runeValue, width := utf8.DecodeRuneInString(s[i:])
		w = width
		if runeValue < '\u30A0' || runeValue > '\u30FF' {
			return false
		}
	}
	return true
}

func isAlphabetic(s string) bool {
	for i, w := 0, 0; i < len(s); i += w {
		runeValue, width := utf8.DecodeRuneInString(s[i:])
		w = width
		if !((runeValue >= '\u0041' && runeValue <= '\u005A') || (runeValue >= '\u0061' && runeValue <= '\u007A')) {
			return false
		}
	}
	return true
}

// isHiragana checks if the string is entirely composed of Hiragana characters.
func isHiragana(s string) bool {
	for i, w := 0, 0; i < len(s); i += w {
		runeValue, width := utf8.DecodeRuneInString(s[i:])
		w = width
		if runeValue < '\u3040' || runeValue > '\u309F' {
			return false
		}
	}
	return true
}

// Mapping from Russian letters to Latin letters
var translitMap = map[rune]string{
	'А': "A", 'а': "a", 'Б': "B", 'б': "b", 'В': "V", 'в': "v",
	'Г': "G", 'г': "g", 'Д': "D", 'д': "d", 'Е': "E", 'е': "e",
	'Ё': "E", 'ё': "e", 'Ж': "Zh", 'ж': "zh", 'З': "Z", 'з': "z",
	'И': "I", 'и': "i", 'Й': "Y", 'й': "y", 'К': "K", 'к': "k",
	'Л': "L", 'л': "l", 'М': "M", 'м': "m", 'Н': "N", 'н': "n",
	'О': "O", 'о': "o", 'П': "P", 'п': "p", 'Р': "R", 'р': "r",
	'С': "S", 'с': "s", 'Т': "T", 'т': "t", 'У': "U", 'у': "u",
	'Ф': "F", 'ф': "f", 'Х': "Kh", 'х': "kh", 'Ц': "Ts", 'ц': "ts",
	'Ч': "Ch", 'ч': "ch", 'Ш': "Sh", 'ш': "sh", 'Щ': "Shch", 'щ': "shch",
	'Ъ': "", 'ъ': "", 'Ы': "Y", 'ы': "y", 'Ь': "", 'ь': "",
	'Э': "E", 'э': "e", 'Ю': "Yu", 'ю': "yu", 'Я': "Ya", 'я': "ya",
}

// Determine whether the character is Russian
func isRussian(r rune) bool {
	return (r >= 'А' && r <= 'я') || r == 'Ё' || r == 'ё'
}
