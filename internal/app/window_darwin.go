package app

import (
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// The window is macOS's own web view. This calls AppKit and WebKit without a C
// compiler, so Tinkpad can still be built for every system on any other.

// A Mac only lets the first thread talk to it as an app
func init() { runtime.LockOSThread() }

type (
	id    = objc.ID
	block = objc.Block
	point struct{ X, Y float64 }
	size  struct{ W, H float64 }
	rect  struct {
		Origin point
		Size   size
	}
)

var selectors sync.Map

func sel(name string) objc.SEL {
	if s, ok := selectors.Load(name); ok {
		return s.(objc.SEL)
	}
	s := objc.RegisterName(name)
	selectors.Store(name, s)
	return s
}

func class(name string) id                 { return id(objc.GetClass(name)) }
func send(to id, name string, a ...any) id { return to.Send(sel(name), a...) }
func yes(to id, name string, a ...any) bool {
	return objc.Send[bool](to, sel(name), a...)
}
func object(name string) id { return send(send(class(name), "alloc"), "init") }
func text(s string) id      { return send(class("NSString"), "stringWithUTF8String:", s) }

func fromText(s id) string {
	if s == 0 {
		return ""
	}
	return objc.Send[string](s, sel("UTF8String"))
}

// call runs a block that WebKit gave us. purego only runs its own. In a block,
// the function comes after its class and flags, which are 16 bytes.
func call(b block, args ...uintptr) {
	fn := (*(**[3]uintptr)(unsafe.Pointer(&b)))[2]
	purego.SyscallN(fn, append([]uintptr{uintptr(b)}, args...)...)
}

// What AppKit and WebKit call these
const (
	cancel, allow         = 0, 1
	okButton, firstButton = 1, 1000

	command, option, shift, control = 1 << 20, 1 << 19, 1 << 17, 1 << 18
)

const waitingPage = `<!doctype html><meta name="color-scheme" content="light dark"><style>
html{height:100%;display:grid;place-items:center;font:15px -apple-system;color:GrayText}</style><p>Starting Tinkpad…</p>`

type mac struct {
	Host
	app, delegate, window, view id

	loaded            bool // the page is Tinkpad's, and not the one to wait with
	leaving, stopping bool
	limit             *time.Timer // ends the app when the page doesn't

	mu   sync.Mutex
	jobs []func()
}

// Run shows the window. It only returns if there is a mistake, because the app
// ends with its window. Tinkpad itself goes on in the background.
func Run(h Host) error {
	refresh()
	for _, name := range []string{"Cocoa", "WebKit"} {
		if _, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return err
		}
	}
	send(class("NSAutoreleasePool"), "new")
	m := &mac{Host: h, app: send(class("NSApplication"), "sharedApplication")}
	send(m.app, "setActivationPolicy:", 0) // a normal app, with a place in the Dock
	if err := m.newDelegate(); err != nil {
		return err
	}
	send(m.app, "setDelegate:", m.delegate)
	m.menu()
	m.open()
	send(m.app, "activateIgnoringOtherApps:", true)
	m.start(true)
	send(m.app, "run")
	return nil
}

// later runs f on the first thread
func (m *mac) later(f func()) {
	m.mu.Lock()
	m.jobs = append(m.jobs, f)
	m.mu.Unlock()
	send(m.delegate, "performSelectorOnMainThread:withObject:waitUntilDone:", sel("tinkpadJobs:"), id(0), false)
}

func (m *mac) work() {
	m.mu.Lock()
	jobs := m.jobs
	m.jobs = nil
	m.mu.Unlock()
	for _, f := range jobs {
		f()
	}
}

// start shows Tinkpad, and starts it when needed
func (m *mac) start(first bool) {
	go func() {
		link, err := m.Link(first)
		m.later(func() {
			if err == nil {
				m.loaded = true
				send(m.view, "loadRequest:", send(class("NSURLRequest"), "requestWithURL:", send(class("NSURL"), "URLWithString:", text(link))))
				return
			}
			if m.ask("Tinkpad can’t start", err.Error(), "Try Again", "Quit") {
				m.start(first)
			} else {
				m.quit()
			}
		})
	}()
}

func (m *mac) open() {
	config := object("WKWebViewConfiguration")
	send(send(config, "userContentController"), "addScriptMessageHandlerWithReply:contentWorld:name:",
		m.delegate, send(class("WKContentWorld"), "pageWorld"), text("tinkpad"))
	frame := rect{Size: size{1280, 800}}
	const titled, closable, small, resizable = 1, 2, 4, 8
	m.window = send(send(class("NSWindow"), "alloc"), "initWithContentRect:styleMask:backing:defer:", frame, titled|closable|small|resizable, 2, false)
	send(m.window, "setReleasedWhenClosed:", false)
	send(m.window, "setTitle:", text(Name))
	send(m.window, "setContentMinSize:", size{480, 360})
	send(m.window, "setTabbingMode:", 2) // no tabs of macOS: the pads have their own
	send(m.window, "setDelegate:", m.delegate)
	m.view = send(send(class("WKWebView"), "alloc"), "initWithFrame:configuration:", frame, config)
	send(m.view, "setUIDelegate:", m.delegate)
	send(m.view, "setNavigationDelegate:", m.delegate)
	send(m.view, "addObserver:forKeyPath:options:context:", m.delegate, text("title"), 1, uintptr(0))
	send(m.window, "setContentView:", m.view)
	send(m.window, "center")
	send(m.window, "setFrameAutosaveName:", text("main")) // it comes back where it was
	send(m.view, "loadHTMLString:baseURL:", text(waitingPage), id(0))
	send(m.window, "makeKeyAndOrderFront:", id(0))
}

type item struct {
	title, action, key string
	with               int // modifier keys, besides Command
}

func (m *mac) menu() {
	bar := object("NSMenu")
	add := func(title string, items ...item) id {
		menu := send(send(class("NSMenu"), "alloc"), "initWithTitle:", text(title))
		for _, i := range items {
			if i.title == "" {
				send(menu, "addItem:", send(class("NSMenuItem"), "separatorItem"))
				continue
			}
			x := send(menu, "addItemWithTitle:action:keyEquivalent:", text(i.title), sel(i.action), text(i.key))
			if i.with != 0 {
				send(x, "setKeyEquivalentModifierMask:", command|i.with)
			}
		}
		top := object("NSMenuItem")
		send(top, "setSubmenu:", menu)
		send(bar, "addItem:", top)
		return menu
	}
	line := item{}
	add(Name, item{"About Tinkpad", "orderFrontStandardAboutPanel:", "", 0}, line,
		item{"Hide Tinkpad", "hide:", "h", 0}, item{"Hide Others", "hideOtherApplications:", "h", option}, line,
		item{"Stop Tinkpad and Quit", "tinkpadStop:", "q", option}, item{"Quit Tinkpad", "tinkpadQuit:", "q", 0})
	add("File", item{"New Pad", "tinkpadNew:", "t", 0}, item{"Reopen Closed Pad", "tinkpadReopen:", "t", shift}, line,
		item{"Close Pad", "tinkpadClose:", "w", 0}, item{"Close Window", "performClose:", "w", shift})
	add("Edit", item{"Undo", "undo:", "z", 0}, item{"Redo", "redo:", "z", shift}, line,
		item{"Cut", "cut:", "x", 0}, item{"Copy", "copy:", "c", 0}, item{"Paste", "paste:", "v", 0}, item{"Select All", "selectAll:", "a", 0})
	add("View", item{"Actual Size", "tinkpadActual:", "0", 0}, item{"Zoom In", "tinkpadLarger:", "+", 0}, item{"Zoom Out", "tinkpadSmaller:", "-", 0}, line,
		item{"Reload", "tinkpadReload:", "r", 0}, line, item{"Enter Full Screen", "toggleFullScreen:", "f", control})
	windows := add("Window", item{"Minimize", "performMiniaturize:", "m", 0}, item{"Zoom", "performZoom:", "", 0})
	send(m.app, "setMainMenu:", bar)
	send(m.app, "setWindowsMenu:", windows)
}

// ask shows a message, and tells whether the person chose the first button
func (m *mac) ask(title, message, button, other string) bool {
	alert := object("NSAlert")
	send(alert, "setMessageText:", text(title))
	send(alert, "setInformativeText:", text(message))
	send(alert, "addButtonWithTitle:", text(button))
	if other != "" {
		send(alert, "addButtonWithTitle:", text(other))
	}
	return objc.Send[int](alert, sel("runModal")) == firstButton
}

// tell passes something on to the page
func (m *mac) tell(what string) {
	send(m.view, "evaluateJavaScript:completionHandler:", text("dispatchEvent(new CustomEvent('tinkpad', { detail: '"+what+"' }))"), uintptr(0))
}

// What macOS wants to hear when the app is told to end
const (
	now   = 1
	later = 2
)

// leave has the page save what was typed just now before the app ends, whether
// that was asked for in the menu, in the Dock or by logging out. A page that
// doesn't answer isn't waited for.
func (m *mac) leave() int {
	switch {
	case m.leaving:
	case m.loaded:
		m.leaving = true
		m.tell("leave")
		m.limit = time.AfterFunc(time.Second, func() { m.later(m.left) })
	case m.stopping:
		m.leaving = true
		m.later(m.left)
	default:
		return now
	}
	return later
}

// left goes on after leave
func (m *mac) left() {
	if !m.leaving {
		return
	}
	if m.limit != nil {
		m.limit.Stop()
	}
	end := func(ok bool) { send(m.app, "replyToApplicationShouldTerminate:", ok) }
	if !m.stopping {
		end(true)
		return
	}
	m.stopping = false
	go func() {
		err := m.Stop()
		m.later(func() {
			if err != nil {
				m.leaving = false
				m.ask("Tinkpad didn’t stop", err.Error(), "OK", "")
			}
			end(err == nil)
		})
	}()
}

func (m *mac) quit() { send(m.app, "terminate:", id(0)) }

func (m *mac) stop() {
	go func() {
		n := m.Running()
		m.later(func() {
			if n > 0 && !m.ask("Stop Tinkpad?", "Code that is still running stops too. Your pads are kept.", "Stop It", "Cancel") {
				return
			}
			m.stopping = true
			m.quit()
		})
	}()
}

func (m *mac) zoom(by float64) {
	to := 1.0
	if by != 0 {
		to = min(3, max(.5, objc.Send[float64](m.view, sel("pageZoom"))*by))
	}
	send(m.view, "setPageZoom:", to)
}

// asked answers the page. The answer may come later, on any thread.
func (m *mac) asked(what string, answer func(string, error)) {
	switch what {
	case "start":
		go func() { answer(m.Link(false)) }()
	case "folder":
		panel := send(class("NSOpenPanel"), "openPanel")
		send(panel, "setCanChooseDirectories:", true)
		send(panel, "setCanChooseFiles:", false)
		send(panel, "setMessage:", text("Choose the folder of a project"))
		send(panel, "setPrompt:", text("Choose"))
		path := ""
		if objc.Send[int](panel, sel("runModal")) == okButton {
			path = fromText(send(send(panel, "URL"), "path"))
		}
		answer(path, nil)
	case "wait": // it has to start Tinkpad to save something
		if m.limit != nil {
			m.limit.Reset(20 * time.Second)
		}
		answer("", nil)
	case "left":
		answer("", nil)
		m.left()
	default:
		answer("", nil)
	}
}

// leads tells whether an address leaves the app, and so belongs in the
// person's browser. The pads are always on this computer.
func leads(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return true
	}
	switch strings.ToLower(u.Scheme) {
	case "about", "blob", "data", "":
		return false
	case "http":
		return u.Hostname() != "localhost"
	}
	return true
}

func elsewhere(address id) {
	switch u, _ := url.Parse(fromText(send(address, "absoluteString"))); {
	case u == nil:
	case u.Scheme == "http", u.Scheme == "https", u.Scheme == "mailto": // and nothing that could open a file or a program
		send(send(class("NSWorkspace"), "sharedWorkspace"), "openURL:", address)
	}
}

func (m *mac) newDelegate() error {
	do := func(name string, f func()) objc.MethodDef {
		return objc.MethodDef{Cmd: sel(name), Fn: func(id, objc.SEL, id) { f() }}
	}
	c, err := objc.RegisterClass("TinkpadDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		do("tinkpadJobs:", m.work),
		do("tinkpadNew:", func() { m.tell("new") }),
		do("tinkpadClose:", func() { m.tell("close") }),
		do("tinkpadReopen:", func() { m.tell("reopen") }),
		do("tinkpadReload:", func() { send(m.view, "reload") }),
		do("tinkpadActual:", func() { m.zoom(0) }),
		do("tinkpadLarger:", func() { m.zoom(1.1) }),
		do("tinkpadSmaller:", func() { m.zoom(1 / 1.1) }),
		do("tinkpadQuit:", m.quit),
		do("tinkpadStop:", m.stop),

		{Cmd: sel("windowShouldClose:"), Fn: func(id, objc.SEL, id) bool { m.quit(); return false }},
		{Cmd: sel("applicationShouldTerminate:"), Fn: func(id, objc.SEL, id) int { return m.leave() }},
		{Cmd: sel("applicationSupportsSecureRestorableState:"), Fn: func(id, objc.SEL, id) bool { return true }},

		{Cmd: sel("observeValueForKeyPath:ofObject:change:context:"), Fn: func(_ id, _ objc.SEL, _, view, _ id, _ uintptr) {
			if title := send(view, "title"); fromText(title) != "" {
				send(m.window, "setTitle:", title)
			}
		}},
		{Cmd: sel("webViewWebContentProcessDidTerminate:"), Fn: func(_ id, _ objc.SEL, view id) { m.start(false) }},

		// Links lead to the person's own browser
		{Cmd: sel("webView:createWebViewWithConfiguration:forNavigationAction:windowFeatures:"), Fn: func(_ id, _ objc.SEL, _, _, action, _ id) id {
			elsewhere(send(send(action, "request"), "URL"))
			return 0
		}},
		{Cmd: sel("webView:decidePolicyForNavigationAction:decisionHandler:"), Fn: func(_ id, _ objc.SEL, _, action id, decide block) {
			to := send(send(action, "request"), "URL")
			if send(action, "targetFrame") != 0 && leads(fromText(send(to, "absoluteString"))) {
				elsewhere(to)
				call(decide, cancel)
				return
			}
			call(decide, allow)
		}},

		// What the page asks of the app
		{Cmd: sel("userContentController:didReceiveScriptMessage:replyHandler:"), Fn: func(_ id, _ objc.SEL, _, message id, reply block) {
			reply = reply.Copy()
			m.asked(fromText(send(message, "body")), func(answer string, err error) {
				m.later(func() {
					if err != nil {
						call(reply, 0, uintptr(text(err.Error())))
					} else {
						call(reply, uintptr(text(answer)), 0)
					}
					reply.Release()
				})
			})
		}},
	})
	if err != nil {
		return err
	}
	m.delegate = send(send(id(c), "alloc"), "init")
	return nil
}
