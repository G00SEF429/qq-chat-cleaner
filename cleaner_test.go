package main

import (
	"encoding/binary"
	"errors"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
)

const fixture = "\ufeff示例备注\r\n甲: 11-23 18:01:55\n第一行\n第二行  有空格\n\n甲: 2024-11-23 18:02\n下一条\n乙：2024/11/23 18:03:02\n回复: 这不是时间\n甲: 11-23 18:04:00\n再次发言"

func TestParserAndMerge(t *testing.T) {
	notes, messages := parseChat(fixture)
	if len(messages) != 4 || !reflect.DeepEqual(notes, []string{"示例备注"}) {
		t.Fatalf("unexpected parse: %#v %#v", notes, messages)
	}
	want := "备注: 示例备注\n甲: 第一行；第二行 有空格；下一条\n乙: 回复: 这不是时间\n甲: 再次发言"
	if got := formatChat(notes, messages, true, false); got != want {
		t.Fatalf("unexpected result: %q", got)
	}
	want = "甲: 第一行；第二行 有空格\n甲: 下一条\n乙: 回复: 这不是时间\n甲: 再次发言"
	if got := formatChat(notes, messages, false, true); got != want {
		t.Fatalf("unexpected result: %q", got)
	}
}

func TestEmptyAndUnknownFormat(t *testing.T) {
	for _, input := range []string{"", "\ufeff\r\n \t", "甲: 2-3 4:05\n"} {
		notes, messages := parseChat(input)
		if got := formatChat(notes, messages, true, false); got != "" {
			t.Fatalf("expected no output, got %q", got)
		}
	}
	notes, messages := parseChat("未识别格式\r第二条")
	if got := formatChat(notes, messages, false, false); got != "备注: 未识别格式\n备注: 第二条" {
		t.Fatalf("unexpected notes: %q", got)
	}
}

func TestDecode(t *testing.T) {
	const want = "测试😀"
	for _, data := range [][]byte{[]byte(want), []byte("\ufeff" + want)} {
		if got, err := decodeChat(data, nil); err != nil || got != want {
			t.Fatalf("UTF-8: %q %v", got, err)
		}
	}
	for _, c := range []struct {
		bom    []byte
		endian binary.ByteOrder
	}{{[]byte{0xff, 0xfe}, binary.LittleEndian}, {[]byte{0xfe, 0xff}, binary.BigEndian}} {
		data := append([]byte(nil), c.bom...)
		for _, unit := range utf16.Encode([]rune(want)) {
			var encoded [2]byte
			c.endian.PutUint16(encoded[:], unit)
			data = append(data, encoded[:]...)
		}
		if got, err := decodeChat(data, nil); err != nil || got != want {
			t.Fatalf("UTF-16: %q %v", got, err)
		}
	}
	fallback := func([]byte) (string, error) { return want, nil }
	if got, err := decodeChat([]byte{0xba, 0xc3}, fallback); err != nil || got != want {
		t.Fatalf("fallback: %q %v", got, err)
	}
	for _, data := range [][]byte{{0}, {0xff, 0xfe, 0x00, 0xd8}, {0xff, 0xfe, 0x00}, {0xef, 0xbb, 0xbf, 0xff}, {0xff}} {
		if _, err := decodeChat(data, func([]byte) (string, error) { return "", errors.New("invalid") }); err == nil {
			t.Fatalf("expected error for %x", data)
		}
	}
}

func TestRemoveImageTags(t *testing.T) {
	windowsPath := `<img src="file://D:\Program Files\Example\emoji\picture.jpg" />`
	doubleAttribute := `<IMG alt="a > b" src='file:///C:/Example/test.png'>`
	multiline := "<img\n src='file:///C:/Example/other.png'\n/>"
	input := "甲: 11-23 18:01:55\n前" + windowsPath + "后\n" + doubleAttribute +
		"\n乙: 11-23 18:02:00\n左" + multiline + "右\n甲: 11-23 18:03:00\n" + windowsPath
	got, messages, removed := cleanChatText(input, true, false, true)
	if got != "甲: 前后\n乙: 左右" || messages != 2 || removed != 4 {
		t.Fatalf("unexpected result: %q, messages=%d, removed=%d", got, messages, removed)
	}
	got, messages, removed = cleanChatText(input, true, false, false)
	if !strings.Contains(got, windowsPath) || !strings.Contains(got, doubleAttribute) || messages != 3 || removed != 0 {
		t.Fatalf("keeping tags failed: %q, messages=%d, removed=%d", got, messages, removed)
	}
}

func TestImageTagsDoNotRemoveOtherMarkupOrBrokenTags(t *testing.T) {
	input := `甲: 11-23 18:01:55
<b>加粗</b> <image x="y"> <img src="未结束 <img src="file:///C:/Example/else.png" />尾巴
&lt;img src="escaped"&gt;`
	want := `甲: <b>加粗</b> <image x="y"> <img src="未结束 尾巴；&lt;img src="escaped"&gt;`
	got, _, removed := cleanChatText(input, true, false, true)
	if got != want || removed != 1 {
		t.Fatalf("unexpected result %q, removed=%d", got, removed)
	}
	got, _, removed = cleanChatText("甲: 11-23 18:01:55\n<img/>", true, false, true)
	if got != "" || removed != 1 {
		t.Fatalf("image-only record: %q, removed=%d", got, removed)
	}
}
