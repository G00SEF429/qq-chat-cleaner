package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

var header = regexp.MustCompile(`^([^:：]{1,40})[:：] *((?:[0-9]{2,4}[-/])?[0-9]{1,2}[-/][0-9]{1,2} +[0-9]{1,2}:[0-9]{2}(?::[0-9]{2})?)$`)
var breaks = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\v", "\n", "\f", "\n",
	"\x1c", "\n", "\x1d", "\n", "\x1e", "\n", "\u0085", "\n", "\u2028", "\n", "\u2029", "\n")
var imageTag = regexp.MustCompile(`(?i)<img(?:[ \t\r\n\f]+(?:[^"'<>]|"[^"<]*"|'[^'<]*')*)?/?>`)

type message struct {
	speaker string
	parts   []string
}

func cleanSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

// Work on the pasted text only. No HTML is rendered and no URL or path is opened.
func cleanChatText(text string, merge, drop, removeImages bool) (result string, messages, removed int) {
	if removeImages {
		text = imageTag.ReplaceAllStringFunc(text, func(string) string {
			removed++
			return ""
		})
	}
	notes, parsed := parseChat(text)
	return formatChat(notes, parsed, merge, drop), len(parsed), removed
}

func parseChat(text string) ([]string, []message) {
	var notes []string
	var messages []message
	var current message
	flush := func() {
		if current.speaker != "" && len(current.parts) != 0 {
			messages = append(messages, current)
		}
		current = message{}
	}
	for _, line := range strings.Split(breaks.Replace(strings.TrimPrefix(text, "\ufeff")), "\n") {
		clean := cleanSpace(line)
		if match := header.FindStringSubmatch(clean); match != nil && strings.TrimSpace(match[1]) != "" {
			flush()
			// Keep the nickname's original internal spacing, as the original parser did.
			if i := strings.IndexAny(line, ":："); i >= 0 {
				current.speaker = strings.TrimSpace(line[:i])
			}
		} else if clean != "" {
			if current.speaker == "" {
				notes = append(notes, clean)
			} else {
				current.parts = append(current.parts, clean)
			}
		}
	}
	flush()
	return notes, messages
}

func formatChat(notes []string, messages []message, merge, drop bool) string {
	var lines []string
	if !drop {
		for _, note := range notes {
			lines = append(lines, "备注: "+note)
		}
	}
	for i := 0; i < len(messages); {
		speaker := messages[i].speaker
		parts := append([]string(nil), messages[i].parts...)
		i++
		for merge && i < len(messages) && messages[i].speaker == speaker {
			parts = append(parts, messages[i].parts...)
			i++
		}
		lines = append(lines, speaker+": "+strings.Join(parts, "；"))
	}
	return strings.Join(lines, "\n")
}

func decodeChat(data []byte, gb18030 func([]byte) (string, error)) (string, error) {
	if len(data) >= 2 && ((data[0] == 0xff && data[1] == 0xfe) || (data[0] == 0xfe && data[1] == 0xff)) {
		var order binary.ByteOrder = binary.LittleEndian
		if data[0] == 0xfe {
			order = binary.BigEndian
		}
		if len(data)%2 != 0 {
			return "", errors.New("UTF-16 文件不完整")
		}
		u := make([]uint16, (len(data)-2)/2)
		for i := range u {
			u[i] = order.Uint16(data[2+2*i:])
		}
		for i := 0; i < len(u); i++ {
			switch {
			case u[i] >= 0xd800 && u[i] <= 0xdbff:
				if i+1 == len(u) || u[i+1] < 0xdc00 || u[i+1] > 0xdfff {
					return "", errors.New("UTF-16 文件包含无效字符")
				}
				i++
			case u[i] >= 0xdc00 && u[i] <= 0xdfff:
				return "", errors.New("UTF-16 文件包含无效字符")
			}
		}
		return validateText(string(utf16.Decode(u)))
	}
	raw := string(data)
	if strings.HasPrefix(raw, "\ufeff") {
		raw = strings.TrimPrefix(raw, "\ufeff")
		if !utf8.ValidString(raw) {
			return "", errors.New("文件带 UTF-8 BOM，但包含无效字符")
		}
		return validateText(raw)
	}
	if utf8.ValidString(raw) {
		return validateText(raw)
	}
	if gb18030 == nil {
		return "", errors.New("不是有效的 UTF-8 文本")
	}
	text, err := gb18030(data)
	if err != nil {
		return "", fmt.Errorf("不支持的文本编码（请另存为 UTF-8）：%w", err)
	}
	return validateText(text)
}

func validateText(text string) (string, error) {
	if strings.ContainsRune(text, 0) {
		return "", errors.New("文件含有空字符，请另存为纯文本")
	}
	return text, nil
}
