package core

import "github.com/dgavrilov/intact"

// Each table starts at 0x80. Zero marks an undefined byte. Bytes past
// the table map to their own code points (Latin-1 and Windows-1252).
var codePages = map[intact.Encoding]codePage{
	intact.Windows1251: []rune("ЂЃ‚ѓ„…†‡€‰Љ‹ЊЌЋЏ" +
		"ђ‘’“”•–—\x00™љ›њќћџ" +
		"\u00a0ЎўЈ¤Ґ¦§Ё©Є«¬\u00ad®Ї" +
		"°±Ііґµ¶·ё№є»јЅѕї" +
		"АБВГДЕЖЗИЙКЛМНОП" +
		"РСТУФХЦЧШЩЪЫЬЭЮЯ" +
		"абвгдежзийклмноп" +
		"рстуфхцчшщъыьэюя"),
	intact.Windows1252: []rune("€\x00‚ƒ„…†‡ˆ‰Š‹Œ\x00Ž\x00" +
		"\x00‘’“”•–—˜™š›œ\x00žŸ"),
	intact.Latin1: {},
	intact.CP866: []rune("АБВГДЕЖЗИЙКЛМНОП" +
		"РСТУФХЦЧШЩЪЫЬЭЮЯ" +
		"абвгдежзийклмноп" +
		"░▒▓│┤╡╢╖╕╣║╗╝╜╛┐" +
		"└┴┬├─┼╞╟╚╔╩╦╠═╬╧" +
		"╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀" +
		"рстуфхцчшщъыьэюя" +
		"ЁёЄєЇїЎў°∙·√№¤■\u00a0"),
	intact.KOI8R: []rune("─│┌┐└┘├┤┬┴┼▀▄█▌▐" +
		"░▒▓⌠■∙√≈≤≥\u00a0⌡°²·÷" +
		"═║╒ё╓╔╕╖╗╘╙╚╛╜╝╞" +
		"╟╠╡Ё╢╣╤╥╦╧╨╩╪╫╬©" +
		"юабцдефгхийклмно" +
		"пярстужвьызшэщчъ" +
		"ЮАБЦДЕФГХИЙКЛМНО" +
		"ПЯРСТУЖВЬЫЗШЭЩЧЪ"),
}
