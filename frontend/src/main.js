import '@fontsource-variable/inter';
import '@fontsource-variable/jetbrains-mono';
import './app.css';

import {EditConfig, EditFile, GetDocument, OpenExternal, OpenFile, OpenPath, ResolvePath, ResolveRelative, SetHome} from '../bindings/katdown/app';
import {Events} from '@wailsio/runtime';
import {redrawDiagrams, renderDiagrams} from './diagrams';
import * as command from './command';
import {getZoom, initKeys, setZoom} from './keys';
import {renderMath} from './math';
import * as search from './search';
import * as toc from './toc';
import * as viewer from './viewer';

const style = document.getElementById('doc-style');
const codeStyle = document.getElementById('code-style');
const content = document.getElementById('content');
const scheme = window.matchMedia('(prefers-color-scheme: dark)');

let currentPath = '';
let lastDoc;

// Files left by following a link or opening another file, for H / L.
const back = [];
const forward = [];
// Where to put the view once pending.path loads: at pending.anchor, or at
// pending.scroll for a history move (which mustn't record itself again).
let pending = null;
// The file an H / L press is on its way to; further presses wait for it.
let moving = '';

// H / L history and the reading position are kept in sessionStorage, so they
// survive the page reloading, as it does when coming back from a webpage the
// window navigated to (see webnav.go).
const HISTORY_KEY = 'katdown-history';
function saveHistory() {
    try {
        sessionStorage.setItem(HISTORY_KEY, JSON.stringify({
            back, forward, current: {path: currentPath, scroll: window.scrollY},
        }));
    } catch { /* storage unavailable */ }
}
try {
    const saved = JSON.parse(sessionStorage.getItem(HISTORY_KEY));
    if (saved) {
        back.push(...(saved.back ?? []));
        forward.push(...(saved.forward ?? []));
        if (saved.current?.path) pending = {...saved.current, history: true};
    }
} catch { /* nothing saved */ }
window.addEventListener('pagehide', saveHistory);

// Settings changed with :set for this session only; they win over config.toml
// and survive reloads.
const overrides = {};
const OPTIONS = {
    theme: ['dark', 'light', 'system'],
    toc: ['overlay', 'sidebar'],
    width: null, // any CSS length
};

const themeSetting = () => overrides.theme ?? lastDoc?.theme;

// Sets data-theme on <html> from the settings (system follows the OS) and
// picks the matching code colors.
function applyTheme(doc) {
    const theme = overrides.theme ?? doc.theme;
    const dark = theme === 'system' ? scheme.matches : theme !== 'light';
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
    codeStyle.textContent = dark ? doc.codeCss.dark : doc.codeCss.light;
}

function errorBanner(text) {
    const p = document.createElement('p');
    p.className = 'katdown-error';
    p.textContent = text;
    return p;
}

function showError(text) {
    content.prepend(errorBanner(text));
    window.scrollTo(0, 0);
}

function scrollToAnchor(id) {
    let decoded = id;
    try {
        decoded = decodeURIComponent(id);
    } catch { /* a stray % (#100%): use it as written */ }
    // Only inside the document: katdown's own elements have ids too. Old
    // READMEs mark places with <a name="…"> instead of an id.
    const target = [...content.querySelectorAll('[id]')].find((el) => el.id === decoded)
        ?? [...content.querySelectorAll('a[name]')].find((el) => el.getAttribute('name') === decoded);
    target?.scrollIntoView();
}

// Each load gets a number; one overtaken by a newer load (saves in quick
// succession, or switching files mid-render) stops, so it can't put back an
// older document or scroll position.
let loadSeq = 0;
// Where the view goes once the running load is done: {path, scroll, anchor,
// fresh}. A load that overtakes another one for the same file takes it over.
let landing = null;

// load, reporting a failure on the page instead of as an unhandled rejection.
function reload() {
    return load().catch((err) => {
        landing = null;
        moving = '';
        showError(`Could not load the document: ${err?.message ?? err}`);
    });
}

async function load() {
    const seq = ++loadSeq;
    const doc = await GetDocument();
    if (seq !== loadSeq) return;
    lastDoc = doc;
    applyTheme(doc);
    toc.setMode(overrides.toc ?? doc.toc);
    style.textContent = doc.css;
    applyWidth();

    // Keep the reading position on live reload, start at the top for a new file.
    const sameFile = doc.path === currentPath;
    const target = pending?.path === doc.path ? pending : null;
    if (target) pending = null;
    if (doc.path === moving || !sameFile) moving = '';
    if (!sameFile && currentPath && !target?.history) {
        back.push({path: currentPath, scroll: window.scrollY});
        forward.length = 0;
    }
    if (!sameFile) viewer.close();
    if (!sameFile) queueMicrotask(saveHistory);
    if (!sameFile || landing?.path !== doc.path) {
        landing = {
            path: doc.path,
            scroll: sameFile ? window.scrollY : target?.scroll ?? 0,
            anchor: target?.anchor,
            fresh: !sameFile,
        };
    }
    const {scroll, anchor, fresh} = landing;
    currentPath = doc.path;

    if (doc.error) {
        content.innerHTML = '';
        content.append(errorBanner(`Could not open ${doc.path}: ${doc.error}`));
    } else {
        content.innerHTML = doc.html;
        localizeMedia(content);
    }
    if (doc.configError) content.prepend(errorBanner(doc.configError));

    await renderDiagrams(content);
    await renderMath(content);
    if (seq !== loadSeq) return; // the newer load finishes the job
    if (doc.scripts && !doc.error) runScripts(content);
    window.scrollTo(0, scroll);
    if (anchor) scrollToAnchor(anchor);
    landing = null;
    search.refresh(!fresh);
    toc.refresh();
}

// Scripts put in with innerHTML never run, so with -scripts each one is
// replaced by a fresh copy, which the webview runs. They run in document order
// (src= ones too), and again on every reload of the document.
function runScripts(root) {
    for (const old of root.querySelectorAll('script')) {
        const s = document.createElement('script');
        for (const {name, value} of old.attributes) s.setAttribute(name, value);
        if (s.src) s.async = false;
        s.textContent = old.textContent;
        old.replaceWith(s);
    }
}

// The page lives at /, so a src such as ../assets/pic.png would resolve
// against that instead of the document's folder. Hand local srcs to the Go
// side as they were written; it resolves them against the document's folder.
// Web URLs, data: and blob: are left alone; file:// and Windows paths are local.
function localizeMedia(root) {
    for (const el of root.querySelectorAll('img[src], video[src], audio[src], source[src], video[poster]')) {
        for (const attr of ['src', 'poster']) {
            const src = el.getAttribute(attr);
            if (src && isLocalSrc(src)) el.setAttribute(attr, mediaURL(src));
        }
    }
    for (const el of root.querySelectorAll('img[srcset], source[srcset]')) {
        el.setAttribute('srcset', localizeSrcset(el.getAttribute('srcset')));
    }
}

const mediaURL = (src) => `/_katdown/media?src=${encodeURIComponent(src)}`;

// Does the same for each URL in a srcset ("a.png 1x, b.png 2x"). As in the HTML
// spec, a URL runs to the next space and may contain commas, but not end in one.
function localizeSrcset(srcset) {
    const out = [];
    let rest = srcset.replace(/^[\s,]+/, '');
    while (rest) {
        let [url] = rest.match(/^\S+/);
        let descriptor = '';
        rest = rest.slice(url.length);
        if (url.endsWith(',')) {
            url = url.replace(/,+$/, '');
        } else {
            [descriptor] = rest.match(/^[^,]*/);
            rest = rest.slice(descriptor.length);
        }
        out.push(`${isLocalSrc(url) ? mediaURL(url) : url} ${descriptor.trim()}`.trim());
        rest = rest.replace(/^[\s,]+/, '');
    }
    return out.join(', ');
}

function isLocalSrc(src) {
    if (src.startsWith('//') || src.startsWith('#')) return false;
    if (/^file:/i.test(src) || /^[a-z]:[\\/]/i.test(src)) return true;
    return !/^[a-z][a-z0-9+.-]*:/i.test(src);
}

function applyWidth() {
    const root = document.documentElement.style;
    if (overrides.width) root.setProperty('--content-width', overrides.width);
    else root.removeProperty('--content-width');
}

// :set name=value. Returns an error message, or '' on success.
function setOption(name, value) {
    if (!(name in OPTIONS)) return `Unknown option: ${name}`;
    const allowed = OPTIONS[name];
    if (allowed && !allowed.includes(value)) return `${name} must be one of: ${allowed.join(', ')}`;
    if (!allowed && !CSS.supports('width', value)) return `Not a CSS width: ${value}`;
    overrides[name] = value;
    if (name === 'theme' && lastDoc) {
        applyTheme(lastDoc);
        redrawDiagrams();
    } else if (name === 'toc') {
        const wasOpen = toc.isVisible();
        toc.setMode(value);
        if (wasOpen || value === 'sidebar') toc.show();
    } else if (name === 'width') {
        applyWidth();
    }
    return '';
}

// Opens file (absolute, or relative to the current file) the same
// way following a link does, so H comes back here. file is a plain path, not a
// URL: # and % in it are part of the name.
async function openPath(file) {
    const path = await ResolvePath(file);
    if (path === currentPath) return;
    pending = {path};
    try {
        await OpenPath(path);
    } catch (err) {
        pending = null;
        throw err;
    }
}

// H / L: reopen the file before or after this one, where it was left. Ignored
// while the last move is still loading, as currentPath is out of date until then.
function move(from, to) {
    if (moving) return;
    const entry = from.pop();
    if (!entry) return;
    to.push({path: currentPath, scroll: window.scrollY});
    pending = {...entry, history: true};
    moving = entry.path;
    OpenPath(entry.path).catch((err) => {
        to.pop();
        pending = null;
        moving = '';
        showError(`Could not open ${entry.path}: ${err}`);
    });
}

// Links: external ones go to the system browser, #anchors scroll in place,
// relative .md files open in katdown. Nothing navigates the webview away.
function followLink(e) {
    const a = e.target.closest('a');
    // Links in Mermaid diagrams are SVG ones, with an xlink:href.
    const href = a?.getAttribute('href') ?? a?.getAttribute('xlink:href');
    if (href == null) return;
    e.preventDefault();

    if (href.startsWith('#')) {
        scrollToAnchor(href.slice(1));
    } else if (/^(https?|mailto):/i.test(href)) {
        OpenExternal(href).catch((err) => showError(`Could not open ${href}: ${err?.message ?? err}`));
    } else if (!/^[a-z][a-z0-9+.-]*:/i.test(href) && /\.(md|markdown|mdown|mkd|svx)(#.*)?$/i.test(href)) {
        const anchor = href.includes('#') ? href.slice(href.indexOf('#') + 1) : '';
        ResolveRelative(href).then((path) => {
            if (path === currentPath) return scrollToAnchor(anchor);
            pending = {path, anchor};
            return OpenPath(path);
        }).catch((err) => {
            pending = null;
            console.warn('katdown:', err);
        });
    }
}
content.addEventListener('click', followLink);
// A middle click fires auxclick instead, and would navigate the window too.
content.addEventListener('auxclick', (e) => e.button === 1 && followLink(e));

initKeys({
    openFile: () => OpenFile(),
    reload,
    edit: () => EditFile().catch((err) => showError(`Could not start editor: ${err}`)),
    back: () => move(back, forward),
    forward: () => move(forward, back),
});

command.initCommands({
    openFile: () => OpenFile(),
    openPath,
    reload,
    edit: () => EditFile(),
    editConfig: (which) => EditConfig(which),
    back: () => move(back, forward),
    forward: () => move(forward, back),
    setOption,
    options: () => Object.fromEntries(Object.keys(OPTIONS).map((k) => [k, {
        values: OPTIONS[k],
        current: k === 'theme' ? themeSetting()
            : k === 'toc' ? overrides.toc ?? lastDoc?.toc
                : overrides.width ?? getComputedStyle(document.documentElement).getPropertyValue('--content-width').trim(),
    }])),
    getZoom,
    setZoom,
});

// With theme = "system", follow the OS as it switches.
scheme.addEventListener('change', () => {
    if (themeSetting() !== 'system') return;
    applyTheme(lastDoc);
    redrawDiagrams();
});

Events.On('doc:changed', () => reload());
SetHome(location.origin + '/').catch(() => {});
reload();
