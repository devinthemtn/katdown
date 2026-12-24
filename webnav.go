package main

import (
	"encoding/json"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The window can still end up on a real webpage: a link dragged onto it, a
// link in an -html iframe or form, a document script. That page has none of
// katdown's keys, so after every page load the script below is run in it. On
// any page but katdown's own, including a local file served from katdown's
// address, it adds two small buttons, back to the document
// and back one step, and binds Backspace / H to back and Esc to the document.
// Wails keeps ExecJS working on such pages once its runtime has loaded once.

// SetHome records the page's own address (its origin plus "/"), so the buttons
// know where katdown is and stay off its own page. The frontend calls it on
// startup.
func (a *App) SetHome(u string) {
	a.mu.Lock()
	a.home = u
	a.mu.Unlock()
}

// watchNavigation runs webNavScript after every page load in the window.
func (a *App) watchNavigation() {
	inject := func(*application.WindowEvent) {
		a.mu.Lock()
		home := a.home
		a.mu.Unlock()
		if home != "" {
			a.window.ExecJS(webNavScript(home))
		}
	}
	// Only the current platform's event ever fires.
	a.window.OnWindowEvent(events.Linux.WindowLoadFinished, inject)
	a.window.OnWindowEvent(events.Windows.WebViewNavigationCompleted, inject)
	a.window.OnWindowEvent(events.Mac.WebViewDidFinishNavigation, inject)
}

// webNavScript is the script run after each page load; home is katdown's own
// address.
func webNavScript(home string) string {
	h, _ := json.Marshal(home)
	return strings.Replace(webNavJS, "HOME", string(h), 1)
}

const webNavJS = `(() => {
const home = HOME;
const own = new URL(home);
if ((location.origin === own.origin && location.pathname === own.pathname) || window.__katdownNav) return;
window.__katdownNav = true;
const toDoc = () => { location.href = home; };
const back = () => history.back();
const host = document.createElement('div');
host.style.cssText = 'position:fixed;top:10px;right:10px;z-index:2147483647;';
const root = host.attachShadow({mode: 'closed'});
const style = document.createElement('style');
style.textContent =
	'div{display:flex;gap:2px;padding:3px;border-radius:9px;background:rgba(20,25,34,.88);' +
	'box-shadow:0 4px 14px rgba(0,0,0,.35);font:13px/1 system-ui,sans-serif}' +
	'button{all:unset;cursor:pointer;color:#eef2f7;padding:6px 10px;border-radius:6px}' +
	'button:hover{background:rgba(122,162,247,.3)}';
const bar = document.createElement('div');
const button = (text, title, run) => {
	const b = document.createElement('button');
	b.textContent = text;
	b.title = title;
	b.addEventListener('click', run);
	bar.append(b);
};
button('\u2190 Back', 'Back one page (Backspace)', back);
button('\u21a9 Document', 'Back to the document (Esc)', toDoc);
root.append(style, bar);
document.documentElement.append(host);
window.addEventListener('keydown', (e) => {
	if (e.defaultPrevented || e.ctrlKey || e.altKey || e.metaKey) return;
	const t = e.target;
	if (t && (t.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(t.tagName))) return;
	if (e.key === 'Backspace' || e.key === 'H') { e.preventDefault(); back(); }
	else if (e.key === 'Escape') { e.preventDefault(); toDoc(); }
});
})();`
