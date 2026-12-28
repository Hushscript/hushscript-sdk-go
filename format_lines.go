package hushscript

import (
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

// Line breaking for captions, including scripts written without spaces between words (spec 6.2,
// "Caption lines"). The reference is the app's captionLines.ts: a fixed rule table instead of ICU, so
// every client renders the same bytes. Change every copy together.

// Each pair is an inclusive range of code points.
var (
	hanRanges      = [][2]rune{{0x3005, 0x3007}, {0x3400, 0x4dbf}, {0x4e00, 0x9fff}, {0xf900, 0xfaff}, {0x20000, 0x3ffff}}
	hiraganaRanges = [][2]rune{{0x3041, 0x309f}}
	katakanaRanges = [][2]rune{{0x30a0, 0x30ff}, {0x31f0, 0x31ff}, {0xff66, 0xff9f}}
	cjkMarkRanges  = [][2]rune{{0x3000, 0x3004}, {0x3008, 0x303f}, {0xff01, 0xff65}}
	// wideRanges are drawn two columns wide: Han, kana, CJK punctuation, fullwidth forms and Hangul.
	wideRanges = [][2]rune{
		{0x1100, 0x11ff},
		{0x3000, 0x30ff},
		{0x3130, 0x318f},
		{0x31f0, 0x31ff},
		{0x3400, 0x4dbf},
		{0x4e00, 0x9fff},
		{0xac00, 0xd7a3},
		{0xf900, 0xfaff},
		{0xff01, 0xff60},
		{0x20000, 0x3ffff},
	}
	// zeroWidthRanges are vowels, tone marks and joiners drawn above, below or inside their base.
	zeroWidthRanges = [][2]rune{
		{0x300, 0x36f},
		{0xe31, 0xe31},
		{0xe34, 0xe3a},
		{0xe47, 0xe4e},
		{0xeb1, 0xeb1},
		{0xeb4, 0xebc},
		{0xec8, 0xece},
		{0xf71, 0xf7e},
		{0xf80, 0xf84},
		{0xf90, 0xfbc},
		{0x102d, 0x1030},
		{0x1032, 0x1037},
		{0x1039, 0x103a},
		{0x103d, 0x103e},
		{0x17b4, 0x17b5},
		{0x17b7, 0x17bd},
		{0x17c6, 0x17c6},
		{0x17c9, 0x17d3},
		{0x17dd, 0x17dd},
		{0x200b, 0x200d},
		{0x3099, 0x309a},
		{0xfe00, 0xfe0f},
		{0xe0100, 0xe01ef},
	}
	digitRanges    = [][2]rune{{0xe50, 0xe59}, {0xed0, 0xed9}, {0xf20, 0xf29}, {0x1040, 0x1049}, {0x17e0, 0x17e9}}
	attachedRanges = [][2]rune{{0x300, 0x36f}, {0x200b, 0x200b}, {0x200d, 0x200d}, {0x3099, 0x309a}, {0xfe00, 0xfe0f}, {0xe0100, 0xe01ef}}
)

const (
	noLineStart = "、。，．,.！？!?：；:;」』）】〕〉》”’)]}…‥・ー〜～々ゝゞヽヾぁぃぅぇぉっゃゅょゎァィゥェォッャュョヮヵヶ％%‰℃゛゜ｰﾞﾟｧｨｩｪｫｬｭｮｯ၊။།༎\"'"
	noLineEnd   = "「『（【〔〈《“‘([{¥￥$\"'"
	clauseEnd   = "、。，．！？；：,.!?;:…」』）】〕〉》၊။།༎"
	zhBefore    = "和與与及或但而在從从對对把被將将讓让為为因如若並并也都就才是有會会可不"
	zhAfter     = "的了"
)

// Connecting words a line should start with (Before) or end with (After), and words to keep whole (Keep), some of
// which hold a connecting one. The Lao, Khmer and Burmese lists are the words that improved breaks most against ICU
// word boundaries on public text.
const (
	thBefore = "ที่ และ หรือ แต่ เพื่อ เพราะ ซึ่ง โดย จาก กับ ของ ใน เมื่อ ให้ ได้ ไม่ จะ ว่า เป็น คือ แล้ว ก็ จึง ถ้า หาก ด้วย สำหรับ ระหว่าง ตาม ถึง ต้อง สามารถ กำลัง ยัง เรา คุณ เขา ผม ฉัน นี้ นั้น ทุก"
	thAfter  = "ครับ ค่ะ คะ นะ แล้ว"
	thKeep   = "ระหว่าง เท่านั้น ดังนั้น ทั้งนั้น ที่สุด ที่อยู่ อย่างไร อะไร เมื่อไร ทำให้ กำหนด กำกับ สำรอง สำเร็จ สำคัญ จำกัด จำนวน จำเป็น ต้องการ ตำแหน่ง ดำเนิน คำสั่ง ว่าง ในขณะ ตัวอย่าง ความ การ"
	loBefore = "ຂອງ ບໍ່ ແລະ ຜູ້ ປີ ໄດ້ ຖືກ ລາວ ໂດຍ ໄທ ນ້ຳ ຢູ່ ເຮົາ ວັນທີ ປະກວດ ທ່ານ ແມ່ນ ອັນ ໃຊ້ ເພື່ອ ພາສາ ທັງ ອີກ ເວລາ ພຣະ ປະເທດ ແລ້ວ ຊາວ ມະຫາ ດ້ານ ເມື່ອ ຈັດ ຕອນ ຕິດ ແຫ່ງ ຜ່ານ ທີ່ມີ ຕຳແໜ່ງ ໄດ້ຮັບ ຕ່າງໆ"
	loAfter  = "ໃນ ຂອງ ແລະ ເປັນ ລາວ ໃຫ້ ປະເທດ ແມ່ນ ເມືອງ ມັນ ເຊິ່ງ ກັບ ພະເຈົ້າ ຕາມ ຖືກ ທ່ານ ໄປ ເມື່ອ ໄດ້ຮັບ ຄອງ ໃຊ້ ງານ ນ້ຳ ເຮົາ ເພື່ອ ສາມາດ ໜຶ່ງ ນັ້ນ ທີ່ມີ ຢູ່ໃນ ແຂວງ ເຂດ ຂ້າພະເຈົ້າ ຮຽນ ແບບ ຈັງຫວັດ ຈາກ ນີ້ ປະກວດ ເວລາ ສຽງ ເວົ້າ ເຮັດໃຫ້ ສົມເດັດ ອານາຈັກ ທີ່ສຸດ ສອງ ລະດັບ ຂ້ອຍ ຈຶ່ງ ໂລກ ໄທ ແລ້ວ ພວກເຂົາ"
	loKeep   = "ຂອງ ການ ເມືອງ ປະເທດ ຈາກ ທາງ ໂດຍ ລາວ ຄອງ ບໍ່ໄດ້ ດ້ວຍ ພວກ ຕາເວັນອອກ ແມ່ນ ຫວຽດນາມ ສ່ວນ ປະກວດ ຕັ້ງ ນັ້ນ ຕ້ອງ ນະຄອນ ການປົກຄອງ ຫຼາຍ ລະຫວ່າງ ແຂວງ ຫຼວງ ຖືກ ຂຶ້ນ ສາມາດ ເຂດ ຕາມ ປະກອບ ສອງ ຢ່າງ ພວກເຂົາ ສະແດງ ທີ່ສຸດ ເຊິ່ງ ນະຄອນຫຼວງ ເສດຖະກິດ ກ່ອນ ຈັງຫວັດ ເພື່ອ ໜຶ່ງ ກອງ ການສຶກສາ ທ່ານ ຂ້າພະເຈົ້າ ຈຳນວນ ມະຫາວິທະຍາໄລ ສ້າງ ທາງການ ທີ່ຢູ່ ເຖິງ ເມື່ອ ຕ່າງປະເທດ ລວມ ຕອນ ເປັນການ ສຶກສາ ນ້ອຍ ໂຮງຮຽນ ບາງ ເດືອນ ໂລກ ພະເຈົ້າ ງານ ເຖິງແມ່ນວ່າ ແລ້ວ ສາທາລະນະລັດ ຊາດ ຂ້ອຍ ນອກຈາກນີ້ ປະກອບດ້ວຍ ບາງກອກ ເປັນຕົ້ນ ລັດຖະບານ ແບບ ຊີວິດ ການເມືອງ ເຄື່ອງ ປັດຈຸບັນ ທ່ອງທ່ຽວ ມະຫາ ວັນທີ ໃນຂະນະທີ່ ເກີດ ທາງທິດ ຮຽນ ປະຫວັດສາດ ສິ່ງ ເນື່ອງຈາກ ຮອບ ປະຊາຊົນ ແຫ່ງ ໃຫຍ່ ປະມານ ທິດຕາເວັນອອກ ນາງ ຕ້ອງການ ຍີ່ປຸ່ນ ພາສາ ຂະຫຍາຍ ມີການ ດັ່ງກ່າວ ພັດທະນາ ຕົ້ນ ທີ່ມີ ພາກ ອານາຈັກ ພື້ນທີ່ ເຊັ່ນ ພຣະ ສຸດທ້າຍ ນີ້ແມ່ນ ຜະລິດ ຕິດ ປະຊາທິປະໄຕ ເລື່ອງ ເຂົ້າຮ່ວມ ສູງສຸດ ເຢຍລະມັນ ຊາວ ອີກ ສົງຄາມ ອອກຈາກ ໃຫ້ເປັນ ໄດ້ຮັບ ເວລາ ອັງກິດ ກະຊວງ ຫຼັງຈາກ ທຸກ ຄິດ ຮອງ ບໍລິເວນ ອື່ນ ບ່ອນ ກອງທັບ ທຳອິດ ສູງ ບ້ານ ຕັ້ງແຕ່ ກ່ຽວກັບ ຄັ້ງ ຄວາມຄິດ ຫຼັງຈາກນັ້ນ"
	kmBefore = "បាន របស់ នៃ ដែល អ្នក យើង ត្រូវ ប្រទេស គឺ មិន ធ្វើ អាច កម្ពុជា ពួកគេ វៀតណាម និយាយ សម្រាប់ ដែរ ជាមួយ គាត់ ដ៏ ចង់ ឱ្យ គឺជា និង ថៃ តំបន់ ទាំងអស់ ដើម្បី គិត ថ្ងៃទី នូវ ផ្សេង ទទួល មនុស្ស សរសេរ កំពុង ភាសា ម្ចាស់ បង្ហាញ ជនជាតិ ប្តូរ ឡាវ ខ្លាំង គួរ ផ្តល់ ក្លាយជា អំពី ខាងត្បូង"
	kmAfter  = "បាន ដែល និង ខ្ញុំ យើង នេះ ហើយ នៃ របស់ ប្រទេស នៅក្នុង នឹង គាត់ អាច គេ គឺជា ត្រូវ នោះ ពួកគេ អោយ បង្កើត សម្រាប់ ប៉ុន្តែ នៅពេល ដ៏ និយាយ ទីក្រុង ដើម្បី ដល់ វៀតណាម ឱ្យ ទៀត ផ្នែក ព្រះអង្គ នូវ ប្រសិនបើ តំបន់ នាង ឲ្យ បំផុត គ្រប់គ្រង ចាប់ផ្តើម ប្រជាជន ក្លាយជា បន្ទាប់ពី ផ្តល់ សិក្សា ខេត្ត ផង រដ្ឋាភិបាល ដឹង"
	kmKeep   = "បាន របស់ ការ ដែល មាន និង ក្នុង ប្រទេស ហើយ មួយ អ្នក ត្រូវ យើង នៅក្នុង នឹង ដោយ វៀតណាម ពួកគេ កម្ពុជា មិន ជាមួយ ចំនួន អាច របស់ខ្ញុំ និយាយ ភាព សម្រាប់ ទទួល ទាំងអស់ បង្កើត លោក គាត់ ជនជាតិ នៅពេល មនុស្ស រដ្ឋាភិបាល បន្ទាប់មក គឺជា ឡើង សរសេរ ប្រជាជន តំបន់ ប្រសិនបើ ទៀត មិនបាន ដល់ បន្ទាប់ពី ត្រូវការ ជាមួយនឹង ចាប់ផ្តើម ភាគ ទីក្រុង គ្រប់គ្រង ក៏បាន ពិភពលោក ទំនាក់ទំនង កន្លែង បំផុត លេខ ត្រូវតែ ខាងជើង មួយចំនួន ខាងត្បូង ជាច្រើន ព្រះអង្គ ដើម្បី រហូតដល់ យ៉ាង តាម កម្មវិធី ដូចជា ត្រឹមត្រូវ កំពុង ដំបូង ខ្លួន ផ្សេងទៀត អោយ សហរដ្ឋអាមេរិក បង្ហាញ បូក ដំណើរការ បានទេ មានការ ប៉ុន្តែ ដែលគេ រយៈពេល ដោយសារ ប្រហែល ក្រុម នយោបាយ ការគ្រប់គ្រង ជាង កងទ័ព ភាគច្រើន វិទ្យាល័យ អាមេរិក បច្ចុប្បន្ន ដូចនេះ អន្តរជាតិ ក្នុងចំណោម ធ្វើការ ក្លាយជា បារាំង ដូច្នេះ កណ្តាល ដែរ ចង់ មានន័យថា ចូលរួម ប្រហែលជា ដឹង ខ្លួនឯង ភូមិ ក៏អាច ឃើញ ខ្មែរ គិត មុន សតវត្ស ជីវិត ចិន គ្រាន់តែ អារម្មណ៍ ឥឡូវ ផ្សេង មើល មិនមែន សំខាន់ បន្ត នាង អញ្ចឹង រឿង ខេត្ត សំរាប់ ដដែល ខាងកើត ទាំងនេះ បញ្ចូល ខ្មែរក្រហម ការសិក្សា ក្រោយមក ផ្លូវការ ជនជាតិភាគតិច ក្នុងរយៈពេល អង់គ្លេស"
	myBefore = "တယ် ကို တဲ့ ပါ တာ တို့ တွေ မယ် ဟာ ခဲ့ လို့ ပြီး ပဲ ရဲ့ ဘူး နိုင် ဖို့ တစ် နဲ့ ဒါ ထဲ ပေါ့ လိုက် သွား လည်း ကတော့ သူ အတွက် ရအောင် နေရာ"
	myAfter  = "ပါ တွေ တာ ခဲ့ ရှိ ဆို ကို ကျွန်တော် တို့ မှာ လို့ လာ ပြီး တဲ့ ပြော သွား နဲ့ တယ် မှု ထား ကျွန်မ ခု ထဲ ချင် အဲဒီ နိုင် တော့ ခင်ဗျား များ ခြင်း မယ် မဟုတ် သူ့ ဖို့ လောက် နေရာ ရဲ့ ပဲ ခေါ် ဘက် မြင် ပေး လဲဆို ဘူး အရာ ရှင် ဘယ်လို"
	myKeep   = "ကျွန်တော် လိုက်ပါ ကျွန်မ ဒါနဲ့ တစ်ခုခု ဒါပေမဲ့ မဟုတ် ခင်ဗျား အဲဒီ အတွက် ပထမ နောက်ပြီး နိုင်ငံ နေရာ ကတော့ အကြောင်း အလုပ် အခု ရအောင် အရာ အချိန် နံပါတ် ဘယ်လို ကျေးဇူးတင် ပါသည် ကြည့်ပါ စရာ တကယ် တကယ်လို့ ပါဝင် ပေးလိုက် အနေ အခြေခံ အမျိုးသမီး ဘာသာစကား အခါ အားလုံး အစား အခြေအနေ အမျိုး သူမ ဆရာ စကားလုံး"
)

// What a listed word says about a break.
const (
	markPrefer = 1 << iota // a connecting word starts or ends here
	markKeep               // inside a word to keep whole
	markEdge               // next to a word to keep whole
)

type listedWord struct {
	text               []rune
	start, inside, end uint8
}

// listedWords are the lists above by first character. The scripts do not overlap, so the languages share it.
var listedWords = sync.OnceValue(func() map[rune][]listedWord {
	words := map[rune][]listedWord{}
	add := func(start, inside, end uint8, lists ...string) {
		for word := range strings.SplitSeq(strings.Join(lists, " "), " ") {
			text := []rune(word)
			words[text[0]] = append(words[text[0]], listedWord{text, start, inside, end})
		}
	}
	add(markPrefer, 0, 0, thBefore, loBefore, kmBefore, myBefore)
	add(0, 0, markPrefer, thAfter, loAfter, kmAfter, myAfter)
	add(markEdge, markKeep, markEdge, thKeep, loKeep, kmKeep, myKeep)
	return words
})

// wordMarks says for the break before each character what the listed words say about it.
func wordMarks(cp []rune) []uint8 {
	marks := make([]uint8, len(cp)+1)
	words := listedWords()
	for at, c := range cp {
		for _, word := range words[c] {
			end := at + len(word.text)
			if end > len(cp) || !slices.Equal(cp[at:end], word.text) {
				continue
			}
			marks[at] |= word.start
			for i := at + 1; i < end; i++ {
				marks[i] |= word.inside
			}
			marks[end] |= word.end
		}
	}
	return marks
}

// wordGrade corrects a syllable's grade by the words around it: never inside a kept word, best next to a
// connecting one, good at the edge of a kept one.
func wordGrade(grade int, marks uint8) int {
	switch {
	case grade == 0 || grade >= 4:
		return grade
	case marks&markKeep != 0:
		return 0
	case marks&markPrefer != 0:
		return 4
	case marks&markEdge != 0:
		return max(grade, 3)
	}
	return grade
}

// spaceGrade is the grade of a break at a space; the grades inside a word run from 0, never, to 5.
const spaceGrade = 6

func inRanges(c rune, ranges [][2]rune) bool {
	return slices.ContainsFunc(ranges, func(r [2]rune) bool { return c >= r[0] && c <= r[1] })
}

// runeAt is cp[i], or 0 outside cp.
func runeAt(cp []rune, i int) rune {
	if i < 0 || i >= len(cp) {
		return 0
	}
	return cp[i]
}

type unspacedScript int

const (
	spaced unspacedScript = iota
	thai
	lao
	khmer
	burmese
	tibetan
)

func unspacedBlock(c rune) unspacedScript {
	switch {
	case c >= 0xe00 && c <= 0xe7f:
		return thai
	case c >= 0xe80 && c <= 0xeff:
		return lao
	case c >= 0x1780 && c <= 0x17ff:
		return khmer
	case c >= 0x1000 && c <= 0x109f:
		return burmese
	case c >= 0xf00 && c <= 0xfff:
		return tibetan
	}
	return spaced
}

// thaiLaoGrade serves both: Lao is encoded 0x80 above Thai in the same order.
func thaiLaoGrade(cp []rune, i int, isLao bool) int {
	var shift rune
	if isLao {
		shift = 0x80
	}
	at := func(k int) rune { return runeAt(cp, k) - shift }
	a, b, next := at(i-1), at(i), at(i+1)
	if (b >= 0xe2f && b <= 0xe3a) || (b >= 0xe45 && b <= 0xe4e) || (isLao && b >= 0xe3b && b <= 0xe3d) {
		return 0
	}
	if (a >= 0xe40 && a <= 0xe44) || a == 0xe31 || a == 0xe47 || (isLao && a == 0xe3b) {
		return 0
	}
	if next == 0xe4c || (at(i+2) == 0xe4c && next >= 0xe34 && next <= 0xe39) {
		return 0
	}
	if a == 0xe46 {
		return 4
	}
	if b >= 0xe40 && b <= 0xe44 {
		if a == 0xe30 {
			return 2
		}
		return 3
	}
	if a == 0xe4c {
		return 3
	}
	return 1
}

func khmerGrade(a, b rune) int {
	if a == 0x17d2 || (b >= 0x17b4 && b <= 0x17d5) || b == 0x17d7 || b == 0x17dd {
		return 0
	}
	if a == 0x17d4 || a == 0x17d5 || a == 0x17d7 {
		return 5
	}
	return 1
}

// burmeseMarks are the vowel signs, medials and tone marks of Burmese, Shan, Mon and Karen.
var burmeseMarks = [][2]rune{{0x102b, 0x103e}, {0x1056, 0x1059}, {0x105e, 0x1060}, {0x1062, 0x1064}, {0x1067, 0x106d}, {0x1071, 0x1074}, {0x1082, 0x108d}, {0x108f, 0x108f}, {0x109a, 0x109d}}

func burmeseGrade(cp []rune, i int) int {
	b, next := runeAt(cp, i), runeAt(cp, i+1)
	if runeAt(cp, i-1) == 0x1039 || inRanges(b, burmeseMarks) {
		return 0
	}
	if next == 0x103a || next == 0x1039 || (next == 0x1037 && runeAt(cp, i+2) == 0x103a) {
		return 0
	}
	return 2
}

type cjkKind int

const (
	notCJK cjkKind = iota
	han
	hiragana
	katakana
)

func cjkKindOf(c rune) cjkKind {
	switch {
	case inRanges(c, hanRanges):
		return han
	case inRanges(c, hiraganaRanges):
		return hiragana
	case inRanges(c, katakanaRanges):
		return katakana
	}
	return notCJK
}

func cjkGrade(a, b rune) int {
	before, after := cjkKindOf(a), cjkKindOf(b)
	switch {
	case before == notCJK && after == notCJK:
		if strings.ContainsRune(clauseEnd, a) && inRanges(a, cjkMarkRanges) {
			return 5
		}
		return 0
	case strings.ContainsRune(clauseEnd, a):
		return 5
	case before == notCJK || after == notCJK:
		if (a >= 0x30 && a <= 0x39) || (a >= 0xff10 && a <= 0xff19) {
			return 1
		}
		return 3
	case before == hiragana:
		if after == hiragana {
			return 2
		}
		return 4
	case before == katakana && after == katakana:
		return 1
	case after == hiragana:
		return 2
	case before == han && after == han && (strings.ContainsRune(zhAfter, a) || strings.ContainsRune(zhBefore, b)):
		return 4
	}
	return 3
}

// breakGrade says how good a line break between cp[i-1] and cp[i] is, neither being a space: 0 never,
// 5 best.
func breakGrade(cp []rune, i int, marks []uint8) int {
	a, b := runeAt(cp, i-1), runeAt(cp, i)
	if inRanges(b, attachedRanges) || a == 0x200d {
		return 0
	}
	if a == 0x200b {
		return 5
	}
	if strings.ContainsRune(noLineStart, b) || strings.ContainsRune(noLineEnd, a) || (inRanges(a, digitRanges) && inRanges(b, digitRanges)) {
		return 0
	}
	before, after := unspacedBlock(a), unspacedBlock(b)
	switch {
	case before == spaced && after == spaced:
		return cjkGrade(a, b)
	case strings.ContainsRune(clauseEnd, a):
		return 5
	case before != after:
		return 3
	case before == thai || before == lao:
		return wordGrade(thaiLaoGrade(cp, i, before == lao), marks[i])
	case before == khmer:
		return wordGrade(khmerGrade(a, b), marks[i])
	case before == burmese:
		return wordGrade(burmeseGrade(cp, i), marks[i])
	case a == 0xf0b && (b < 0xf0b || b > 0xf14):
		return 3
	}
	return 0
}

// captionText is the code points of a text without its spaces, each with the grade of the break before
// it, and what the script that decides line length says about a line.
type captionText struct {
	cp     []rune
	grades []int
	// lineChars is the script's characters per line (Netflix timed text guides: Chinese and Korean 16,
	// Thai 35, English 42); lineWidth is the same in columns.
	lineChars int
	lineWidth int
	width     func(rune) int
}

func utf16Units(c rune) int {
	if c > 0xffff {
		return 2
	}
	return 1
}

// newCaptionText picks the script a third or more of the characters belong to. A half-width character
// next to full-width ones counts as half, and stacked vowels and tone marks do not count.
func newCaptionText(words []string) captionText {
	var t captionText
	for _, word := range words {
		points := []rune(word)
		marks := wordMarks(points)
		for i := range points {
			grade := spaceGrade
			if i > 0 {
				grade = breakGrade(points, i, marks)
			}
			t.grades = append(t.grades, grade)
		}
		t.cp = append(t.cp, points...)
	}
	wide, stacked := 0, 0
	for _, c := range t.cp {
		if inRanges(c, wideRanges) {
			wide++
		}
		if unspacedBlock(c) != spaced {
			stacked++
		}
	}
	switch {
	case len(t.cp) > 0 && wide*3 >= len(t.cp):
		t.lineChars, t.lineWidth = 16, 32
		t.width = func(c rune) int {
			switch {
			case inRanges(c, zeroWidthRanges):
				return 0
			case inRanges(c, wideRanges):
				return 2
			}
			return 1
		}
	case len(t.cp) > 0 && stacked*3 >= len(t.cp):
		t.lineChars, t.lineWidth = 35, 35
		t.width = func(c rune) int {
			if inRanges(c, zeroWidthRanges) {
				return 0
			}
			return 1
		}
	default:
		t.lineChars, t.lineWidth = 42, 42
		t.width = utf16Units
	}
	return t
}

func (t *captionText) render(from, to int) string {
	var out strings.Builder
	for i := from; i < to; i++ {
		if i > from && t.grades[i] == spaceGrade {
			out.WriteByte(' ')
		}
		out.WriteRune(t.cp[i])
	}
	return out.String()
}

// lineEnd is the end of the line starting at from: the best break in its second half (of maxChars
// when that is the shorter limit), else the last one that fits, else the end of the unbreakable word.
func (t *captionText) lineEnd(from, maxChars int) int {
	width, chars, last, best, bestGrade := 0, 0, 0, 0, 0
	for i := from; i <= len(t.cp); i++ {
		grade := spaceGrade + 1
		if i < len(t.cp) {
			grade = t.grades[i]
		}
		if i > from && grade > 0 {
			if width > t.lineWidth || chars > maxChars {
				switch {
				case best > 0:
					return best
				case last > 0:
					return last
				}
				return i
			}
			last = i
			if (width*2 >= t.lineWidth || chars*2 >= maxChars) && grade >= bestGrade {
				best, bestGrade = i, grade
			}
		}
		if i == len(t.cp) {
			break
		}
		c := t.cp[i]
		space := 0
		if i > from && grade == spaceGrade {
			space = 1
		}
		width += space + t.width(c)
		chars += space + utf16Units(c)
	}
	return len(t.cp)
}

func isCJK(c rune) bool { return cjkKindOf(c) != notCJK || inRanges(c, cjkMarkRanges) }

// joinUtterances joins two utterances of one speaker with a space, except between Chinese or Japanese
// characters.
func joinUtterances(first, second string) string {
	a, _ := utf8.DecodeLastRuneInString(first)
	b, _ := utf8.DecodeRuneInString(second)
	if isCJK(a) && isCJK(b) {
		return first + second
	}
	return first + " " + second
}
