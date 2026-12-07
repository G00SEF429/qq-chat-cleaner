package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user    = syscall.NewLazyDLL("user32.dll")
	kernel  = syscall.NewLazyDLL("kernel32.dll")
	gdi     = syscall.NewLazyDLL("gdi32.dll")
	dialogs = syscall.NewLazyDLL("comdlg32.dll")

	create          = user.NewProc("CreateWindowExW")
	register        = user.NewProc("RegisterClassExW")
	defWindow       = user.NewProc("DefWindowProcW")
	destroy         = user.NewProc("DestroyWindow")
	show            = user.NewProc("ShowWindow")
	update          = user.NewProc("UpdateWindow")
	move            = user.NewProc("MoveWindow")
	focus           = user.NewProc("SetFocus")
	clientRect      = user.NewProc("GetClientRect")
	postQuit        = user.NewProc("PostQuitMessage")
	getMsg          = user.NewProc("GetMessageW")
	translate       = user.NewProc("TranslateMessage")
	dispatch        = user.NewProc("DispatchMessageW")
	dialogMsg       = user.NewProc("IsDialogMessageW")
	loadCursor      = user.NewProc("LoadCursorW")
	loadIcon        = user.NewProc("LoadIconW")
	mbox            = user.NewProc("MessageBoxW")
	send            = user.NewProc("SendMessageW")
	enable          = user.NewProc("EnableWindow")
	clipboardFormat = user.NewProc("IsClipboardFormatAvailable")
	setText         = user.NewProc("SetWindowTextW")
	getText         = user.NewProc("GetWindowTextW")
	getLength       = user.NewProc("GetWindowTextLengthW")
	getModule       = kernel.NewProc("GetModuleHandleW")
	multiByte       = kernel.NewProc("MultiByteToWideChar")
	moveMemory      = kernel.NewProc("RtlMoveMemory")
	getStock        = gdi.NewProc("GetStockObject")
	getOpen         = dialogs.NewProc("GetOpenFileNameW")
	getSave         = dialogs.NewProc("GetSaveFileNameW")
	dialogError     = dialogs.NewProc("CommDlgExtendedError")

	ui app
)

const (
	wmCreate     = 1
	wmDestroy    = 2
	wmSize       = 5
	wmGetMinMax  = 0x24
	wmSetFont    = 0x30
	wmCommand    = 0x111
	wmCopy       = 0x301
	wmPaste      = 0x302
	enChange     = 0x300
	emSetSel     = 0xb1
	emReplaceSel = 0xc2
	emSetLimit   = 0xc5
	bmGetCheck   = 0xf0
	bmSetCheck   = 0xf1

	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsTabStop          = 0x00010000
	wsVScroll          = 0x00200000
	wsOverlappedWindow = 0x00cf0000
	wsClipChildren     = 0x02000000
	wsExControlParent  = 0x00010000
	wsExClientEdge     = 0x00000200

	idOpen    = 101
	idPaste   = 102
	idPreview = 103
	idCopy    = 104
	idSave    = 105
	idMerge   = 106
	idDrop    = 107
	idImages  = 109
	idSource  = 108

	maxText = 8 * 1024 * 1024
)

type point struct{ X, Y int32 }
type rect struct{ Left, Top, Right, Bottom int32 }
type minMax struct{ Reserved, MaxSize, MaxPosition, MinTrackSize, MaxTrackSize point }
type winMessage struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
	Private        uint32
}
type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WinExtra               int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, ClassName                *uint16
	IconSmall                          uintptr
}
type openFileName struct {
	Size                         uint32
	Owner, Instance              uintptr
	Filter, CustomFilter         *uint16
	MaxCustomFilter, FilterIndex uint32
	File                         *uint16
	MaxFile                      uint32
	FileTitle                    *uint16
	MaxFileTitle                 uint32
	InitialDir, Title            *uint16
	Flags                        uint32
	FileOffset, FileExtension    uint16
	DefaultExt                   *uint16
	CustomData, Hook             uintptr
	TemplateName                 *uint16
	ReservedPtr                  uintptr
	Reserved, FlagsEx            uint32
}
type app struct {
	hwnd, instance, font                                                  uintptr
	title, note, leftCaption, rightCaption, status                        uintptr
	open, paste, preview, copy, save, merge, drop, images, source, output uintptr
	original                                                              string
	result                                                                string
	valid                                                                 bool
}

func wide(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		panic(err)
	}
	return p
}

func (a *app) child(kind, label string, id, style, ex uintptr) uintptr {
	h, _, _ := create.Call(ex, uintptr(unsafe.Pointer(wide(kind))),
		uintptr(unsafe.Pointer(wide(label))), wsChild|wsVisible|style,
		0, 0, 0, 0, a.hwnd, id, a.instance, 0)
	if h != 0 {
		send.Call(h, wmSetFont, a.font, 1)
	}
	return h
}
func set(h uintptr, s string) {
	setText.Call(h, uintptr(unsafe.Pointer(wide(s))))
}
func read(h uintptr) string {
	n, _, _ := getLength.Call(h)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, int(n)+1)
	copied, _, _ := getText.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:int(copied)])
}
func (a *app) controls() bool {
	a.title = a.child("STATIC", "QQ 聊天记录整理器", 0, 0, 0)
	a.note = a.child("STATIC", "粘贴或打开 QQ 纯文本。所有整理均在本机完成。", 0, 0, 0)
	a.open = a.child("BUTTON", "打开 TXT…", idOpen, wsTabStop, 0)
	a.paste = a.child("BUTTON", "粘贴", idPaste, wsTabStop, 0)
	a.preview = a.child("BUTTON", "整理预览", idPreview, wsTabStop, 0)
	a.copy = a.child("BUTTON", "复制结果", idCopy, wsTabStop, 0)
	a.save = a.child("BUTTON", "保存结果…", idSave, wsTabStop, 0)
	a.merge = a.child("BUTTON", "合并相邻同一发言人", idMerge, wsTabStop|3, 0)
	a.drop = a.child("BUTTON", "去掉开头备注", idDrop, wsTabStop|3, 0)
	a.images = a.child("BUTTON", "去除图片标签", idImages, wsTabStop|3, 0)
	a.leftCaption = a.child("STATIC", "原始聊天记录", 0, 0, 0)
	a.rightCaption = a.child("STATIC", "整理结果", 0, 0, 0)
	const editStyle = wsTabStop | wsVScroll | 0x4 | 0x40 | 0x100 // multiline, autoscroll, retain selection
	a.source = a.child("EDIT", "", idSource, editStyle, wsExClientEdge)
	a.output = a.child("EDIT", "", 0, editStyle|0x800, wsExClientEdge) // readonly
	a.status = a.child("STATIC", "就绪", 0, 0, 0)
	for _, h := range []uintptr{a.title, a.note, a.open, a.paste, a.preview, a.copy, a.save,
		a.merge, a.drop, a.images, a.leftCaption, a.rightCaption, a.source, a.output, a.status} {
		if h == 0 {
			return false
		}
	}
	send.Call(a.source, emSetLimit, maxText, 0)
	send.Call(a.output, emSetLimit, maxText, 0)
	send.Call(a.merge, bmSetCheck, 1, 0)
	send.Call(a.images, bmSetCheck, 1, 0)
	a.ready(false)
	return true
}

func place(h uintptr, x, y, w, ht int32) {
	if h != 0 && w > 0 && ht > 0 {
		move.Call(h, uintptr(x), uintptr(y), uintptr(w), uintptr(ht), 1)
	}
}
func (a *app) layout() {
	if a.source == 0 {
		return
	}
	var r rect
	clientRect.Call(a.hwnd, uintptr(unsafe.Pointer(&r)))
	w, h := r.Right, r.Bottom
	const edge int32 = 16
	gap := int32(12)
	column := (w - 2*edge - gap) / 2
	x2 := edge + column + gap
	for _, p := range []struct {
		hw         uintptr
		x, y, w, h int32
	}{
		{a.title, edge, edge, w - 32, 20}, {a.note, edge, 41, w - 32, 22},
		{a.open, edge, 72, 108, 31}, {a.paste, edge + 115, 72, 80, 31}, {a.preview, edge + 202, 72, 106, 31},
		{a.copy, w - edge - 203, 72, 94, 31}, {a.save, w - edge - 103, 72, 103, 31},
		{a.merge, edge, 113, 170, 24}, {a.drop, edge + 185, 113, 150, 24}, {a.images, edge + 350, 113, 150, 24},
		{a.leftCaption, edge, 145, column, 20}, {a.rightCaption, x2, 145, column, 20},
		{a.source, edge, 170, column, h - 212}, {a.output, x2, 170, w - edge - x2, h - 212},
		{a.status, edge, h - 32, w - 2*edge, 24},
	} {
		place(p.hw, p.x, p.y, p.w, p.h)
	}
}

func (a *app) ready(ok bool) {
	a.valid = ok
	state := uintptr(0)
	if ok {
		state = 1
	}
	enable.Call(a.copy, state)
	enable.Call(a.save, state)
}
func (a *app) invalidate() {
	if a.valid {
		a.ready(false)
		a.result = ""
		set(a.status, "原文或选项已更改，请重新整理预览。")
	}
}
func (a *app) action(which uintptr) {
	switch which {
	case idOpen:
		a.openFile()
	case idPaste:
		ok, _, _ := clipboardFormat.Call(13) // CF_UNICODETEXT
		if ok == 0 {
			set(a.status, "剪贴板里没有文本。")
			return
		}
		focus.Call(a.source)
		send.Call(a.source, wmPaste, 0, 0)
	case idPreview:
		text := read(a.source)
		merge, _, _ := send.Call(a.merge, bmGetCheck, 0, 0)
		drop, _, _ := send.Call(a.drop, bmGetCheck, 0, 0)
		images, _, _ := send.Call(a.images, bmGetCheck, 0, 0)
		result, messages, removed := cleanChatText(text, merge == 1, drop == 1, images == 1)
		a.result = result
		removedNote := ""
		if removed > 0 {
			removedNote = fmt.Sprintf("移除 %d 个图片标签。", removed)
		}
		set(a.output, strings.ReplaceAll(a.result, "\n", "\r\n"))
		a.ready(a.result != "")
		switch {
		case strings.TrimSpace(text) == "":
			set(a.status, "请先粘贴或打开聊天记录。")
		case removed > 0 && result == "":
			set(a.status, removedNote+"没有剩余文本可保存。")
		case messages == 0:
			set(a.status, removedNote+"未识别出 QQ 消息。请检查是否有独立的「昵称: 月-日 时:分:秒」行。")
		default:
			set(a.status, fmt.Sprintf("识别 %d 条消息，整理后 %d 行。%s", messages, strings.Count(a.result, "\n")+1, removedNote))
		}
	case idMerge, idDrop, idImages:
		a.invalidate()
	case idCopy:
		if a.valid {
			send.Call(a.output, emSetSel, 0, ^uintptr(0))
			send.Call(a.output, wmCopy, 0, 0)
			send.Call(a.output, emSetSel, 0, 0)
			set(a.status, "已复制整理结果。")
		}
	case idSave:
		if a.valid {
			a.saveFile()
		}
	}
}
func (a *app) errorBox(message string) {
	mbox.Call(a.hwnd, uintptr(unsafe.Pointer(wide(message))), uintptr(unsafe.Pointer(wide("QQ 聊天记录整理器"))), 0x10)
}

func gbDecode(data []byte) (string, error) {
	if len(data) == 0 {
		return "", nil
	}
	n, _, err := multiByte.Call(54936, 8, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0, 0)
	if n == 0 {
		return "", err
	}
	out := make([]uint16, n)
	n, _, err = multiByte.Call(54936, 8, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)),
		uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)))
	if n == 0 {
		return "", err
	}
	return syscall.UTF16ToString(out[:n]), nil
}
func embeddedNull16(s string) []uint16 {
	out := make([]uint16, 0, len(s))
	for _, part := range strings.Split(s, "\x00") {
		u, _ := syscall.UTF16FromString(part)
		out = append(out, u...)
	}
	return out
}
func (a *app) fileDialog(save bool, initial string) (string, error) {
	buf := make([]uint16, 32768)
	if initial != "" {
		p, _ := syscall.UTF16FromString(initial)
		copy(buf, p)
	}
	filter := embeddedNull16("文本文件 (*.txt)\x00*.txt\x00所有文件 (*.*)\x00*.*\x00")
	opt := openFileName{
		Owner: a.hwnd, Filter: &filter[0], FilterIndex: 1, File: &buf[0], MaxFile: uint32(len(buf)),
		Flags: 0x00080000 | 0x00000800 | 0x00000008 | 0x00000004, DefaultExt: wide("txt"),
	}
	opt.Size = uint32(unsafe.Sizeof(opt))
	proc := getOpen
	if save {
		opt.Title = wide("保存整理结果")
		opt.Flags |= 0x2
		proc = getSave
	} else {
		opt.Title = wide("打开 QQ 聊天记录")
		opt.Flags |= 0x1000
	}
	ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&opt)))
	if ok == 0 {
		code, _, _ := dialogError.Call()
		if code != 0 {
			return "", fmt.Errorf("文件对话框错误（%#x）", code)
		}
		return "", nil
	}
	return syscall.UTF16ToString(buf), nil
}

func readFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxText+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxText {
		return "", errors.New("文件超过 8 MiB，请分段处理。")
	}
	text, err := decodeChat(data, gbDecode)
	if err != nil {
		return "", err
	}
	return strings.ReplaceAll(breaks.Replace(text), "\n", "\r\n"), nil
}
func (a *app) openFile() {
	path, err := a.fileDialog(false, "")
	if err != nil {
		a.errorBox(err.Error())
		return
	}
	if path == "" {
		return
	}
	data, err := readFile(path)
	if err != nil {
		a.errorBox("无法读取文件：\r\n" + err.Error())
		return
	}
	a.invalidate()
	set(a.source, data)
	a.original = path
	set(a.status, "已打开 "+filepath.Base(path)+"。点击「整理预览」。")
}
func samePath(a, b string) bool {
	aa, e1 := filepath.Abs(a)
	bb, e2 := filepath.Abs(b)
	if e1 == nil && e2 == nil && strings.EqualFold(aa, bb) {
		return true
	}
	sa, e1 := os.Stat(a)
	sb, e2 := os.Stat(b)
	return e1 == nil && e2 == nil && os.SameFile(sa, sb)
}
func (a *app) saveFile() {
	name := "聊天记录-整理后.txt"
	if a.original != "" {
		base := filepath.Base(a.original)
		name = strings.TrimSuffix(base, filepath.Ext(base)) + "-整理后.txt"
	}
	path, err := a.fileDialog(true, name)
	if err != nil {
		a.errorBox(err.Error())
		return
	}
	if path == "" {
		return
	}
	if a.original != "" && samePath(path, a.original) {
		a.errorBox("不会覆盖原始聊天记录。请选择其他文件名。")
		return
	}
	data := strings.ReplaceAll(a.result+"\n", "\n", "\r\n")
	if err := os.WriteFile(path, []byte(data), 0666); err != nil {
		a.errorBox("无法保存文件：\r\n" + err.Error())
		return
	}
	set(a.status, "已保存："+filepath.Base(path))
}

func windowProc(hwnd uintptr, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case wmCreate:
		ui.hwnd = hwnd
		if !ui.controls() {
			return ^uintptr(0)
		}
		ui.layout()
		focus.Call(ui.source)
		return 0
	case wmSize:
		ui.layout()
		return 0
	case wmGetMinMax:
		// MINMAXINFO begins with three POINTs, then MIN track size at offset 24.
		// Only use the callback's live system-owned pointer.
		size := point{735, 460}
		moveMemory.Call(l+unsafe.Offsetof(minMax{}.MinTrackSize),
			uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(size))
		return 0
	case wmCommand:
		id, code := w&0xffff, (w>>16)&0xffff
		if id == idSource && code == enChange {
			ui.invalidate()
			return 0
		}
		if ((id >= idOpen && id <= idDrop) || id == idImages) && code == 0 {
			ui.action(id)
			return 0
		}
	case wmDestroy:
		postQuit.Call(0)
		return 0
	}
	out, _, _ := defWindow.Call(hwnd, uintptr(msg), w, l)
	return out
}

func main() {
	runtime.LockOSThread()
	ui.instance, _, _ = getModule.Call(0)
	ui.font, _, _ = getStock.Call(17)
	class := wide("QQChatCleanerNative")
	cursor, _, _ := loadCursor.Call(0, 32512)
	icon, _, _ := loadIcon.Call(0, 32512)
	wc := windowClass{Proc: syscall.NewCallback(windowProc), Instance: ui.instance,
		Icon: icon, IconSmall: icon, Cursor: cursor, Background: 16, ClassName: class}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if id, _, _ := register.Call(uintptr(unsafe.Pointer(&wc))); id == 0 {
		if len(os.Args) == 2 && os.Args[1] == "--smoke-test" {
			os.Exit(2)
		}
		ui.errorBox("无法注册窗口。")
		return
	}
	const useDefault = 0x80000000
	hwnd, _, _ := create.Call(wsExControlParent, uintptr(unsafe.Pointer(class)),
		uintptr(unsafe.Pointer(wide("QQ 聊天记录整理器"))), wsOverlappedWindow|wsClipChildren,
		useDefault, useDefault, 1060, 650, 0, 0, ui.instance, 0)
	if hwnd == 0 {
		if len(os.Args) == 2 && os.Args[1] == "--smoke-test" {
			os.Exit(2)
		}
		ui.errorBox("无法打开程序窗口。")
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--smoke-test" {
		set(ui.source, "甲: 1-2 03:04:05\r\n第一<img src=\"file:///C:/Example/test.jpg\" />条\r\n甲: 1-2 03:04:06\r\n第二条")
		ui.action(idPreview)
		testText, testErr := gbDecode([]byte{0xba, 0xc3})
		ok := ui.valid && read(ui.output) == "甲: 第一条；第二条" && testText == "好" && testErr == nil
		send.Call(ui.images, bmSetCheck, 0, 0)
		ui.action(idImages)
		ok = ok && !ui.valid
		ui.action(idPreview)
		ok = ok && ui.valid && strings.Contains(read(ui.output), "<img src=")
		send.Call(ui.source, emSetSel, 0, ^uintptr(0))
		send.Call(ui.source, emReplaceSel, 0, uintptr(unsafe.Pointer(wide("已更改"))))
		ok = ok && !ui.valid
		destroy.Call(hwnd)
		if !ok {
			os.Exit(1)
		}
		return
	}
	show.Call(hwnd, 5)
	update.Call(hwnd)
	focus.Call(ui.source)
	var m winMessage
	for {
		result, _, _ := getMsg.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(result) <= 0 {
			break
		}
		handled, _, _ := dialogMsg.Call(hwnd, uintptr(unsafe.Pointer(&m)))
		if handled == 0 {
			translate.Call(uintptr(unsafe.Pointer(&m)))
			dispatch.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
	runtime.KeepAlive(&m)
}
