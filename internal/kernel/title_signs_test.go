package kernel

import "testing"

// Every language and every emoji keeps the signs it needs.
func TestATitleKeepsWhatItsLanguageNeeds(t *testing.T) {
	for name, title := range map[string]string{
		"Persian":                         "می\u200cخواهم خانه\u200cها را ببینم",
		"Persian after digits":            "گزارش ۱۰\u200cساله",
		"Persian after a Latin word":      "PDF\u200cها",
		"Persian year":                    "۱۴۰۵ ه\u200d.ش",
		"Arabic with vowel signs":         "تَقْرِير الأُسْبُوع",
		"Urdu":                            "ہفتہ وار رپورٹ",
		"Hindi, joined":                   "क्\u200dष और र\u094d\u200dय",
		"Hindi, not joined":               "सॉफ़्ट\u200cवेयर",
		"Hindi, a vowel sign cut off":     "वाक्\u200c",
		"Marathi":                         "कुऱ्\u200dहाड",
		"Bengali":                         "র\u200d\u09cd\u09afাব",
		"Sinhala":                         "ශ්\u200dරී ලංකා",
		"Malayalam, older last letter":    "അവന്\u200d വന്നു",
		"Kannada":                         "ರಾಜ್\u200cಕುಮಾರ್",
		"Telugu":                          "సాఫ్ట్\u200cవేర్",
		"Khmer, words without a space":    "របាយការណ៍\u200bប្រចាំ\u200bសប្តាហ៍",
		"Thai, words without a space":     "รายงาน\u200bประจำสัปดาห์",
		"Mongolian":                       "ᠮᠣᠩᠭᠣᠯ ᠬᠡᠯᠡ",
		"Mongolian, last vowel":           "ᠡᠷᠳᠡᠨᠢ\u180eᠡ",
		"Hebrew with points":              "דּוּחַ שָׁבוּעִי",
		"Vietnamese, marks by themselves": "Ba\u0301o ca\u0301o tua\u0302\u0300n",
		"Japanese name with its own form": "葛\U000e0100飾区",
		"Japanese, wide space":            "週報\u30003月",
		"French, narrow space":            "Bilan\u202fqualité\u00a0: mars",
		"Korean":                          "주간 보고서",
		"family":                          "👨‍👩‍👧‍👦 Home",
		"a skin tone":                     "👩🏽\u200d💻",
		"heart on fire":                   "❤\ufe0f\u200d🔥",
		"rainbow flag":                    "🏳\ufe0f\u200d🌈",
		"walking to the right":            "🚶🏽\u200d♀\ufe0f\u200d➡\ufe0f",
		"Scotland":                        "🏴\U000e0067\U000e0062\U000e0073\U000e0063\U000e0074\U000e007f Trip",
		"keycap":                          "1\ufe0f\u20e3 First",
		"information":                     "ℹ\ufe0f Help",
		"text style":                      "☎\ufe0e Calls",
		"Arabic number sign":              "\u0600١٢",
	} {
		if got, ok := CatalogTitle(title); !ok || got != title {
			t.Errorf("%s: %q gives %q, %v", name, title, got, ok)
		}
		if got := StoredCatalogTitle(title); got != title {
			t.Errorf("%s: stored %q reads %q", name, title, got)
		}
	}
}

// What nobody sees is refused when a title is saved. One that was saved before
// is read without it, and is none when nothing is left.
func TestATitleHidesNothing(t *testing.T) {
	for title, read := range map[string]string{
		"\u3164": "", "\u2800\u2800": "", "\uffa0": "", "\u115f": "", "\u1160": "", "\U0001d159": "",
		"\u200b": "", "\ufeff": "", "\U000e0041\U000e0042": "", "\u00ad": "", "\u2060": "",
		"Weekly\u200breport": "Weeklyreport", "Weekly\u200c report": "Weekly report", "Week\u200dly": "Weekly",
		"\ufeffWeekly": "Weekly", "Week\u00adly": "Weekly", "Week\u2060ly": "Weekly", "Week\u2063ly": "Weekly",
		"Weekly\U000e0068\U000e0069": "Weekly", "Weekly \u3164 report": "Weekly  report", "Weekly\u2800": "Weekly",
		"Weekly\ufe0f": "Weekly", "W\ufe00eekly": "Weekly", "Weekly\U000e0101": "Weekly", "Week\u034fly": "Weekly",
		"Weekly\u180e": "Weekly", "Weekly\ufff9x\ufffb": "Weeklyx",
		"می\u200c\u200cخواهم": "می\u200cخواهم", "خانه\u200c": "خانه", "\u200cخانه": "خانه", // a joiner between letters, and one
		"របាយ\u200b\u200bការណ៍": "របាយ\u200bការណ៍",
		"👩\u200d":       "👩",
		"👩\u200dAda":    "👩Ada",
		"❤\ufe0f\ufe0f": "❤\ufe0f",
		"🏴\U000e0061\U000e0062\U000e007f Trip":         "🏴 Trip", // tags that are no flag
		"😀\U000e0067\U000e0062\U000e0065\U000e007f ok": "😀 ok",
	} {
		if got, ok := CatalogTitle(title); ok {
			t.Errorf("%q is taken as %q", title, got)
		}
		if got := StoredCatalogTitle(title); got != read {
			t.Errorf("stored %q reads %q, want %q", title, got, read)
		}
	}
	if got := StoredCatalogTitle("left\u202eright"); got != "" {
		t.Errorf("a title that never was one reads %q", got)
	}
}
