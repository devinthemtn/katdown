// Vim-style navigation.
import {Quit} from '../bindings/katdown/app';
import * as command from './command';
import * as help from './help';
import * as search from './search';
import * as toc from './toc';
import * as update from './update';
import * as viewer from './viewer';

const LINE = 60;
const GG_TIMEOUT = 500;
const SEQUENCE_KEYS = ['g', '[', ']'];
// Fields that take typing; a focused checkbox or button keeps the vim keys.
const TEXT_FIELDS = 'textarea, select, input:not([type=checkbox], [type=radio], [type=button], [type=submit], [type=reset])';

const scrollBy = (dy) => window.scrollBy({top: dy, behavior: 'instant'});
const page = () => window.innerHeight - 2 * LINE;
const half = () => window.innerHeight / 2;

// Ctrl-+/-/0 zoom: scales the theme's --font-size for this session only.
const ZOOM_STEP = 0.1;
const ZOOM_MIN = 0.5;
const ZOOM_MAX = 3;
let zoom = 1;
export const getZoom = () => zoom;
export const setZoom = (z) => {
    zoom = Math.min(ZOOM_MAX, Math.max(ZOOM_MIN, Math.round(z * 10) / 10));
    document.body.style.fontSize = zoom === 1 ? '' : `calc(var(--font-size) * ${zoom})`;
};

export function initKeys({openFile, reload, edit, back, forward}) {
    // Two-key sequences (gg, ]], [[): true on the second press of `key`.
    let pending = '';
    let pendingAt = 0;
    const repeated = (key) => {
        const now = Date.now();
        const hit = pending === key && now - pendingAt < GG_TIMEOUT;
        pending = hit ? '' : key;
        pendingAt = now;
        return hit;
    };

    window.addEventListener('keydown', (e) => {
        // The search and command inputs handle their own keys.
        if (search.isOpen() || command.isOpen()) return;
        if (e.isComposing) return;
        // Nor do form fields in a document shown with -html: typing there
        // mustn't scroll, quit, or go back a file on Backspace.
        const t = e.target;
        if (t instanceof Element && (t.isContentEditable || t.closest(TEXT_FIELDS))) return;

        if (update.isOpen()) {
            update.onKey(e);
            return;
        }
        if (viewer.isOpen()) {
            viewer.onKey(e);
            return;
        }
        // While help is up, only the keys that close it do anything.
        if (help.isOpen()) {
            if (e.key === '?' || e.key === 'Escape' || e.key === 'q') help.close();
            e.preventDefault();
            return;
        }
        if (toc.isOpen()) {
            toc.onKey(e);
            return;
        }

        // Shift is allowed so Ctrl-+ works on layouts where + needs it.
        const ctrl = e.ctrlKey && !e.altKey && !e.metaKey;
        if (ctrl) {
            const actions = {
                d: () => scrollBy(half()),
                u: () => scrollBy(-half()),
                f: () => scrollBy(page()),
                b: () => scrollBy(-page()),
                o: openFile,
                r: reload,
                '=': () => setZoom(zoom + ZOOM_STEP),
                '+': () => setZoom(zoom + ZOOM_STEP),
                '-': () => setZoom(zoom - ZOOM_STEP),
                '0': () => setZoom(1),
            };
            const action = actions[e.key.toLowerCase()];
            if (action) {
                e.preventDefault();
                action();
            }
            return;
        }
        if (e.ctrlKey || e.altKey || e.metaKey) return;

        if (!SEQUENCE_KEYS.includes(e.key)) pending = '';
        switch (e.key) {
            case 'j': scrollBy(LINE); break;
            case 'k': scrollBy(-LINE); break;
            case 'd': scrollBy(half()); break;
            case 'u': scrollBy(-half()); break;
            case ' ':
            case 'f': scrollBy(e.shiftKey ? -page() : page()); break;
            case 'b': scrollBy(-page()); break;
            case 'G': window.scrollTo({top: document.body.scrollHeight, behavior: 'instant'}); break;
            case 'g': if (repeated('g')) window.scrollTo({top: 0, behavior: 'instant'}); break;
            case ']': if (repeated(']')) toc.jump(1); break;
            case '[': if (repeated('[')) toc.jump(-1); break;
            case 'e': edit(); break;
            case 'r': reload(); break;
            case 'H':
            case 'Backspace': back(); break;
            case 'L': forward(); break;
            case 't': toc.open(); break;
            case '/': search.open(); break;
            case '?': help.open(); break;
            case ':': command.open(); break;
            case 'n': search.next(1); break;
            case 'N': search.next(-1); break;
            case 'Escape': search.clear(); break;
            case 'q': Quit(); break;
            default: return;
        }
        e.preventDefault();
    });
}
