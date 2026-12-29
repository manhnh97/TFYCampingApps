package tfpublic

import (
	"bytes"
	"errors"
	"html"
	"strings"

	"github.com/antchfx/htmlquery"
)

var fullPhrases = map[string]struct{}{
	"this beta is full.": {},
	"this beta isn't accepting any new testers right now.":                 {},
	"this beta is currently full.":                                         {},
	"this beta program is full.":                                           {},
	"此 beta 版本的测试员已满。":                                                     {},
	"此 beta 版本目前不接受新的测试员。":                                                 {},
	"此测试版已满员。":                                                             {},
	"此测试版暂不接受新测试员。":                                                        {},
	"此内测版已满员。":                                                             {},
	"此内测版暂不接受新测试员。":                                                        {},
	"此 beta 版本的測試員已滿。":                                                     {},
	"此 beta 版本目前不接受新的測試員。":                                                 {},
	"此測試版已滿員。":                                                             {},
	"此測試版暫不接受新測試員。":                                                        {},
	"此內測版已滿員。":                                                             {},
	"此內測版暫不接受新測試員。":                                                        {},
	"このベータ版は満員です。":                                                         {},
	"このベータ版は現在新しいテスターを受け付けていません。":                                          {},
	"このテスト版は満員です。":                                                         {},
	"このテスト版は現在新しいテスターを受け付けていません。":                                          {},
	"이 베타 버전이 가득 찼습니다.":                                                    {},
	"이 베타 버전은 현재 새로운 테스터를 받지 않습니다.":                                        {},
	"이 테스트 버전이 가득 찼습니다.":                                                   {},
	"이 테스트 버전은 현재 새로운 테스터를 받지 않습니다.":                                       {},
	"ce programme bêta est complet.":                                       {},
	"ce programme bêta n'accepte pas de nouveaux testeurs pour le moment.": {},
	"cette version bêta est complète.":                                     {},
	"cette version bêta n'accepte pas de nouveaux testeurs actuellement.":  {},
	"este programa beta está completo.":                                    {},
	"este programa beta no está aceptando nuevos testers en este momento.": {},
	"esta versión beta está completa.":                                     {},
	"esta versión beta no está aceptando nuevos testers actualmente.":      {},
	"diese beta-version ist voll.":                                         {},
	"diese beta-version nimmt derzeit keine neuen tester auf.":             {},
	"dieses beta-programm ist voll.":                                       {},
	"dieses beta-programm nimmt derzeit keine neuen tester auf.":           {},
	"questa versione beta è completa.":                                     {},
	"questa versione beta non sta accettando nuovi tester al momento.":     {},
	"questo programma beta è completo.":                                    {},
	"questo programma beta non sta accettando nuovi tester al momento.":    {},
}

var openPhrases = map[string]struct{}{
	"this beta is accepting new testers.":                                                             {},
	"this beta is accepting new testers right now.":                                                   {},
	"to join the demo beta, open the link on your iphone, ipad, or mac after you install testflight.": {},
}

// Page is a confirmed public join-page reading. Status is "open" or "full".
type Page struct {
	Title  string
	Status string
}

// Parse reads a public TestFlight join page. Unrecognized text is an error,
// not a status, so a changed page cannot be stored as full or open.
func Parse(page []byte) (Page, error) {
	doc, err := htmlquery.Parse(bytes.NewReader(page))
	if err != nil {
		return Page{}, err
	}
	statusNode := htmlquery.FindOne(doc, `//*[@class="beta-status"]/span`)
	if statusNode == nil {
		return Page{}, errors.New("missing beta status")
	}
	text := normalize(htmlquery.InnerText(statusNode))
	status := ""
	if _, ok := fullPhrases[text]; ok {
		status = "full"
	}
	if _, ok := openPhrases[text]; ok {
		status = "open"
	}
	if status == "" {
		return Page{}, errors.New("unrecognized beta status")
	}
	title := ""
	if titleNode := htmlquery.FindOne(doc, "/html/head/title"); titleNode != nil {
		title = strings.TrimSpace(html.UnescapeString(htmlquery.InnerText(titleNode)))
		title = strings.TrimSuffix(title, " - TestFlight - Apple")
		title = strings.TrimSpace(title)
	}
	return Page{Title: title, Status: status}, nil
}

func normalize(raw string) string {
	text := html.UnescapeString(raw)
	text = strings.ReplaceAll(text, "’", "'")
	text = strings.Join(strings.Fields(text), " ")
	return strings.ToLower(text)
}
