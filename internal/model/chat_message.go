/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package model

import (
	"html"
	"net/url"
	"strings"
	"unicode"
)

// ChatLink is a link in a chat message: to the UI's object page, the Git
// host's pull request or issue.
type ChatLink struct {
	Text string
	URL  string
}

// ChatPost is a message thopus-chat posts (docs/plans/done/chat-matrix.md,
// "Formatting"): a bold title, a status line, the words of whoever wrote
// them (an issue's question, a review's verdict), links, and lines to copy
// such as kubectl commands. Text and HTML render it for Matrix's body and
// formatted_body; every field is shown as it is, never read as markup.
type ChatPost struct {
	Title  string
	Status string
	// Body are paragraphs, their line breaks kept.
	Body  []string
	Links []ChatLink
	// Code are lines to copy, shown as one code block.
	Code []string
}

// Text is the post as plain text, Matrix's body.
func (p ChatPost) Text() string {
	var blocks []string
	if head := nonEmpty(p.Title, p.Status); len(head) > 0 {
		blocks = append(blocks, strings.Join(head, "\n"))
	}
	blocks = append(blocks, nonEmpty(p.Body...)...)
	var links []string
	for _, l := range p.Links {
		if u, ok := chatLinkURL(l.URL); ok {
			links = append(links, chatLinkText(l)+": "+u)
		}
	}
	if len(links) > 0 {
		blocks = append(blocks, strings.Join(links, "\n"))
	}
	if code := nonEmpty(p.Code...); len(code) > 0 {
		blocks = append(blocks, strings.Join(code, "\n"))
	}
	return strings.Join(blocks, "\n\n")
}

// HTML is the post in Matrix's HTML subset (org.matrix.custom.html), every
// field escaped, a link only when its address is http or https.
func (p ChatPost) HTML() string {
	var b strings.Builder
	switch title, status := strings.TrimSpace(p.Title), strings.TrimSpace(p.Status); {
	case title != "" && status != "":
		b.WriteString("<p><b>" + chatEscape(title) + "</b><br>" + chatEscape(status) + "</p>")
	case title != "":
		b.WriteString("<p><b>" + chatEscape(title) + "</b></p>")
	case status != "":
		b.WriteString("<p>" + chatEscape(status) + "</p>")
	}
	for _, para := range nonEmpty(p.Body...) {
		b.WriteString("<p>" + chatEscape(para) + "</p>")
	}
	var links []string
	for _, l := range p.Links {
		if u, ok := chatLinkURL(l.URL); ok {
			links = append(links, `<a href="`+html.EscapeString(u)+`">`+chatEscape(chatLinkText(l))+"</a>")
		}
	}
	if len(links) > 0 {
		b.WriteString("<p>" + strings.Join(links, " · ") + "</p>")
	}
	if code := nonEmpty(p.Code...); len(code) > 0 {
		b.WriteString("<pre><code>" + html.EscapeString(strings.Join(code, "\n")) + "</code></pre>")
	}
	return b.String()
}

// Mrkdwn is the post in Slack's mrkdwn (docs/plans/done/requests-and-chat.md,
// decision 6): the title bold, paragraphs apart, links as <address|words>
// and the code in a block. The three characters mrkdwn reads as control,
// &, < and >, are escaped in every field, so a field is shown as written
// and never read as a link or a mention; a link only when its address is
// http or https. *, _, ~ and a backtick are not escaped: mrkdwn has no
// escape for them, and what people wrote with them (a review's `code`, an
// issue's *emphasis*) reads as they meant it. Only the bold title, which a
// * would end, takes care of it (#234). A marker left open, though, would
// run into the blocks after it, so each block is balanced on its own
// (mrkdwnBalance, #261): what was written in pairs stays, and the last of
// an odd number becomes a look-alike that mrkdwn does not read. A ``` in a
// code line, which would end the code block, always does. The adapter
// sends it as it is and parses no HTML.
func (p ChatPost) Mrkdwn() string {
	var blocks []string
	switch title, status := strings.TrimSpace(p.Title), strings.TrimSpace(p.Status); {
	case title != "" && status != "":
		blocks = append(blocks, mrkdwnBold(title)+"\n"+mrkdwnBalance(mrkdwnEscape(status)))
	case title != "":
		blocks = append(blocks, mrkdwnBold(title))
	case status != "":
		blocks = append(blocks, mrkdwnBalance(mrkdwnEscape(status)))
	}
	for _, para := range nonEmpty(p.Body...) {
		blocks = append(blocks, mrkdwnBalance(mrkdwnEscape(para)))
	}
	var links []string
	for _, l := range p.Links {
		if u, ok := chatLinkURL(l.URL); ok {
			// A | ends the address in <address|words>; it is the same
			// address percent-encoded.
			address := mrkdwnEscape(strings.ReplaceAll(u, "|", "%7C"))
			links = append(links, "<"+address+"|"+mrkdwnEscape(strings.Join(strings.Fields(chatLinkText(l)), " "))+">")
		}
	}
	if len(links) > 0 {
		blocks = append(blocks, strings.Join(links, " · "))
	}
	if code := nonEmpty(p.Code...); len(code) > 0 {
		// A fence in a line would end the block early.
		lines := strings.ReplaceAll(mrkdwnEscape(strings.Join(code, "\n")), mrkdwnFence, mrkdwnFenceLookalike)
		blocks = append(blocks, "```\n"+lines+"\n```")
	}
	return strings.Join(blocks, "\n\n")
}

// mrkdwnEscaper escapes the three characters mrkdwn reads as control, &
// first so that an entity written in the text stays as written.
var mrkdwnEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// mrkdwnEscape escapes text for mrkdwn.
func mrkdwnEscape(text string) string { return mrkdwnEscaper.Replace(text) }

// mrkdwnBold is text bold: one line, since mrkdwn's bold ends at a line
// break. A * in it would end the bold early, and mrkdwn has no escape for
// one, so it is written as U+2217, the asterisk operator, which looks the
// same (#234).
func mrkdwnBold(text string) string {
	line := strings.ReplaceAll(strings.Join(strings.Fields(text), " "), "*", "\u2217")
	return "*" + mrkdwnBalance(mrkdwnEscape(line)) + "*"
}

// mrkdwnFence opens and closes a code block in mrkdwn; mrkdwnFenceLookalike
// is three U+02CB, which look like backticks and are not read as one.
const (
	mrkdwnFence          = "```"
	mrkdwnFenceLookalike = "\u02cb\u02cb\u02cb"
)

// mrkdwnLookalikes are the characters mrkdwn reads as formatting, each
// with a look-alike it does not: the asterisk operator, the modifier
// letter low macron, the tilde operator and the modifier letter grave
// accent.
var mrkdwnLookalikes = map[rune]rune{'*': '\u2217', '_': '\u02cd', '~': '\u223c', '`': '\u02cb'}

// mrkdwnBalance keeps a block's formatting inside it (#261). An odd number
// of ``` makes the last one a look-alike; outside the code blocks that are
// left, so does the last of an odd number of each of *, _, ~ and a
// backtick. A marker inside a word (snake_case) is no formatting in mrkdwn
// and is neither counted nor changed. What was written in pairs is kept.
func mrkdwnBalance(block string) string {
	if n := strings.Count(block, mrkdwnFence); n%2 == 1 {
		i := strings.LastIndex(block, mrkdwnFence)
		block = block[:i] + mrkdwnFenceLookalike + block[i+len(mrkdwnFence):]
	}
	parts := strings.Split(block, mrkdwnFence)
	for i := 0; i < len(parts); i += 2 { // the even parts are outside code blocks
		parts[i] = mrkdwnBalanceMarkers(parts[i])
	}
	return strings.Join(parts, mrkdwnFence)
}

// mrkdwnBalanceMarkers makes the last of an odd number of each marker in
// text a look-alike, counting only the markers not inside a word.
func mrkdwnBalanceMarkers(text string) string {
	runes := []rune(text)
	last := map[rune]int{}
	count := map[rune]int{}
	for i, r := range runes {
		if _, ok := mrkdwnLookalikes[r]; !ok || mrkdwnInWord(runes, i) {
			continue
		}
		count[r]++
		last[r] = i
	}
	for r, n := range count {
		if n%2 == 1 {
			runes[last[r]] = mrkdwnLookalikes[r]
		}
	}
	return string(runes)
}

// mrkdwnInWord is whether runes[i] has a letter or digit on both sides.
func mrkdwnInWord(runes []rune, i int) bool {
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	return i > 0 && i < len(runes)-1 && word(runes[i-1]) && word(runes[i+1])
}

// chatEscape escapes text for HTML and keeps its line breaks.
func chatEscape(text string) string {
	return strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
}

// chatLinkURL is raw when it is an absolute http or https address with a
// host and nothing a client could read otherwise; a javascript: or data:
// link, or one with spaces or control characters, is dropped.
func chatLinkURL(raw string) (string, bool) {
	if raw == "" || strings.ContainsFunc(raw, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", false
	}
	return raw, true
}

// chatLinkText is the link's words, or its address when it has none.
func chatLinkText(l ChatLink) string {
	if t := strings.TrimSpace(l.Text); t != "" {
		return t
	}
	return l.URL
}

// nonEmpty returns the strings that aren't blank, trimmed.
func nonEmpty(items ...string) []string {
	var out []string
	for _, s := range items {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
