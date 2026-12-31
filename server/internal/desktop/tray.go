package desktop

import (
	"errors"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32  = windows.NewLazySystemDLL("user32.dll")
	shell32 = windows.NewLazySystemDLL("shell32.dll")

	registerClass   = user32.NewProc("RegisterClassExW")
	createWindow    = user32.NewProc("CreateWindowExW")
	defWindowProc   = user32.NewProc("DefWindowProcW")
	destroyWindow   = user32.NewProc("DestroyWindow")
	getMessage      = user32.NewProc("GetMessageW")
	dispatchMessage = user32.NewProc("DispatchMessageW")
	postMessage     = user32.NewProc("PostMessageW")
	postQuit        = user32.NewProc("PostQuitMessage")
	registerMessage = user32.NewProc("RegisterWindowMessageW")
	createIcon      = user32.NewProc("CreateIconFromResourceEx")
	createMenu      = user32.NewProc("CreatePopupMenu")
	appendMenu      = user32.NewProc("AppendMenuW")
	defaultItem     = user32.NewProc("SetMenuDefaultItem")
	trackMenu       = user32.NewProc("TrackPopupMenu")
	destroyMenu     = user32.NewProc("DestroyMenu")
	getCursor       = user32.NewProc("GetCursorPos")
	setForeground   = user32.NewProc("SetForegroundWindow")
	notifyIcon      = shell32.NewProc("Shell_NotifyIconW")
)

const (
	wmDestroy     = 0x0002
	wmClose       = 0x0010
	wmLeftUp      = 0x0202
	wmRightUp     = 0x0205
	wmIcon        = 0x8001 // simgeye tıklandı
	wmRefresh     = 0x8002 // durum değişti
	wmNote        = 0x8003 // bildirim var
	nimAdd        = 0
	nimModify     = 1
	nimDelete     = 2
	nifMessage    = 0x01
	nifIcon       = 0x02
	nifTip        = 0x04
	nifInfo       = 0x10
	mfGrayed      = 0x01
	mfChecked     = 0x08
	mfSeparator   = 0x800
	tpmReturn     = 0x0100
	tpmRightAlign = 0x0008
)

type notifyData struct {
	size               uint32
	hwnd               windows.HWND
	id, flags, message uint32
	icon               windows.Handle
	tip                [128]uint16
	state, stateMask   uint32
	info               [256]uint16
	version            uint32
	infoTitle          [64]uint16
	infoFlags          uint32
	guid               windows.GUID
	balloonIcon        windows.Handle
}

type windowClass struct {
	size, style                        uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background windows.Handle
	menu, name                         *uint16
	smallIcon                          windows.Handle
}

type point struct{ x, y int32 }

type message struct {
	hwnd           windows.HWND
	id             uint32
	wparam, lparam uintptr
	time           uint32
	at             point
}

// Item menüdeki bir satırdır; Do boşsa tıklanmaz, Text boşsa çizgidir.
type Item struct {
	Text    string
	Checked bool
	Do      func()
}

// Tray bildirim alanındaki simgedir. Tip ve Menu her gösterimde yeniden sorulur.
type Tray struct {
	Tip  func() string
	Menu func() []Item
	Open func() // sol tık

	hwnd    windows.HWND
	icon    windows.Handle
	created uint32 // Gezgin yeniden açıldığında gelen ileti
	notes   chan string
}

func post(h windows.HWND, id uint32) { _, _, _ = postMessage.Call(uintptr(h), uintptr(id), 0, 0) }

// Refresh, Note ve Close her iş parçacığından çağrılabilir.
func (t *Tray) Refresh() { post(t.hwnd, wmRefresh) }

func (t *Tray) Close() { post(t.hwnd, wmClose) }

func (t *Tray) Note(text string) {
	select {
	case t.notes <- text:
		post(t.hwnd, wmNote)
	default:
	}
}

// Run simgeyi gösterir ve Close çağrılana kadar döner. ready, pencere hazır olunca çağrılır.
func (t *Tray) Run(ready func()) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	t.notes = make(chan string, 4)
	class, _ := windows.UTF16PtrFromString("local-ai-hub-tray")
	broadcast, _ := windows.UTF16PtrFromString("TaskbarCreated")
	id, _, _ := registerMessage.Call(uintptr(unsafe.Pointer(broadcast)))
	t.created = uint32(id)
	icon, _, err := createIcon.Call(uintptr(unsafe.Pointer(&Icon[0])), uintptr(len(Icon)), 1, 0x00030000, 32, 32, 0)
	if icon == 0 {
		return err
	}
	t.icon = windows.Handle(icon)
	wc := windowClass{proc: windows.NewCallback(t.handle), name: class}
	wc.size = uint32(unsafe.Sizeof(wc))
	if ok, _, err := registerClass.Call(uintptr(unsafe.Pointer(&wc))); ok == 0 {
		return err
	}
	// Gizli ama üst düzey pencere: Gezgin'in yeniden açılış iletisi yalnızca bunlara gelir.
	h, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		return err
	}
	t.hwnd = windows.HWND(h)
	t.show(nimAdd, "") // girişte görev çubuğu henüz yoksa created iletisi yeniden ekler
	ready()
	var m message
	for {
		got, _, err := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		switch int32(got) {
		case -1:
			return errors.Join(errors.New("tepsi iletileri okunamadı"), err)
		case 0:
			return nil
		}
		_, _, _ = dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func put(dst []uint16, s string) {
	u := windows.StringToUTF16(s)
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1:len(dst)-1], 0)
	}
	copy(dst, u)
}

func (t *Tray) show(action uintptr, note string) {
	d := notifyData{hwnd: t.hwnd, id: 1, flags: nifMessage | nifIcon | nifTip, message: wmIcon, icon: t.icon}
	d.size = uint32(unsafe.Sizeof(d))
	put(d.tip[:], t.Tip())
	if note != "" {
		d.flags |= nifInfo
		put(d.info[:], note)
		put(d.infoTitle[:], title)
	}
	_, _, _ = notifyIcon.Call(action, uintptr(unsafe.Pointer(&d)))
}

func (t *Tray) handle(hwnd windows.HWND, id uint32, wparam, lparam uintptr) uintptr {
	switch {
	case id == wmIcon && uint32(lparam) == wmLeftUp:
		t.Open()
	case id == wmIcon && uint32(lparam) == wmRightUp:
		t.popup()
	case id == wmRefresh:
		t.show(nimModify, "")
	case id == wmNote:
		select {
		case text := <-t.notes:
			t.show(nimModify, text)
		default:
		}
	case id == t.created && id != 0:
		t.show(nimAdd, "")
	case id == wmClose:
		_, _, _ = destroyWindow.Call(uintptr(hwnd))
	case id == wmDestroy:
		t.show(nimDelete, "")
		_, _, _ = postQuit.Call(0)
	default:
		r, _, _ := defWindowProc.Call(uintptr(hwnd), uintptr(id), wparam, lparam)
		return r
	}
	return 0
}

func (t *Tray) popup() {
	menu, _, _ := createMenu.Call()
	if menu == 0 {
		return
	}
	defer func() { _, _, _ = destroyMenu.Call(menu) }()
	items := t.Menu()
	for i, x := range items {
		text, err := windows.UTF16PtrFromString(x.Text)
		if err != nil {
			continue
		}
		var flags uintptr
		switch {
		case x.Text == "":
			flags = mfSeparator
		case x.Do == nil:
			flags = mfGrayed
		}
		if x.Checked {
			flags |= mfChecked
		}
		_, _, _ = appendMenu.Call(menu, flags, uintptr(i+1), uintptr(unsafe.Pointer(text)))
	}
	_, _, _ = defaultItem.Call(menu, 0, 1)
	var p point
	_, _, _ = getCursor.Call(uintptr(unsafe.Pointer(&p)))
	_, _, _ = setForeground.Call(uintptr(t.hwnd)) // yoksa menü dışarı tıklanınca kapanmaz
	picked, _, _ := trackMenu.Call(menu, tpmReturn|tpmRightAlign, uintptr(p.x), uintptr(p.y), 0, uintptr(t.hwnd), 0)
	if n := int(picked) - 1; n >= 0 && n < len(items) && items[n].Do != nil {
		go items[n].Do()
	}
}

// Message bir kutu gösterir; ask doluysa Evet/Hayır sorar.
func Message(text string, ask bool) bool {
	body, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return false
	}
	caption, _ := windows.UTF16PtrFromString(title)
	kind := uint32(windows.MB_ICONINFORMATION | windows.MB_SETFOREGROUND)
	if ask {
		kind = windows.MB_YESNO | windows.MB_ICONQUESTION | windows.MB_SETFOREGROUND
	}
	got, _ := windows.MessageBox(0, body, caption, kind)
	return got == 6 // Evet
}

// Launch bir adresi ya da programı kullanıcının oturumunda açar; verb "runas" ise Windows yönetici izni sorar.
func Launch(verb, file, args string) error {
	f, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	a, err := windows.UTF16PtrFromString(args)
	if err != nil {
		return err
	}
	v, _ := windows.UTF16PtrFromString(verb)
	return windows.ShellExecute(0, v, f, a, nil, windows.SW_SHOWNORMAL)
}
