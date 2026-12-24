// The `:update` window: looks for a newer release, shows its notes and, if the
// user wants it, installs it. See update.go.

import {CancelUpdate, CheckUpdate, InstallUpdate, OpenExternal} from '../bindings/katdown/app';
import {Events} from '@wailsio/runtime';

const overlay = document.createElement('div');
overlay.id = 'katdown-update';
overlay.hidden = true;
overlay.tabIndex = -1;
overlay.setAttribute('role', 'dialog');
overlay.setAttribute('aria-label', 'Update');

const panel = document.createElement('div');
panel.className = 'panel';
const title = document.createElement('h2');
const text = document.createElement('p');
text.className = 'text';
const notes = document.createElement('div');
notes.className = 'notes';
const bar = document.createElement('progress');
const buttons = document.createElement('div');
buttons.className = 'buttons';
panel.append(title, text, notes, bar, buttons);
overlay.append(panel);
document.body.append(overlay);

// checking, idle (nothing running), downloading, or restarting.
let state = 'idle';
let seq = 0; // drops the answer to a check whose window was closed

const message = (err) => String(err?.message ?? err).replace(/^updater: /, '');
const megabytes = (n) => (n / 1e6).toFixed(1);

// Shows one step; actions are [label, function] pairs, the main one first.
function show(heading, body, actions = [], {notesHTML = '', progress = false} = {}) {
    title.textContent = heading;
    text.textContent = body;
    text.hidden = !body;
    notes.innerHTML = notesHTML;
    notes.hidden = !notesHTML;
    bar.hidden = !progress;
    bar.removeAttribute('value');
    buttons.replaceChildren(...actions.map(([label, run]) => {
        const b = document.createElement('button');
        b.type = 'button';
        b.textContent = label;
        b.addEventListener('click', run);
        return b;
    }));
    (buttons.firstChild ?? overlay).focus({preventScroll: true});
}

export const isOpen = () => !overlay.hidden;

/** Shows the window and looks for an update. */
export async function open() {
    if (isOpen()) return;
    overlay.hidden = false;
    const n = ++seq;
    state = 'checking';
    show('Checking for updates…', '', [['Cancel', close]]);
    let info;
    let error;
    try {
        info = await CheckUpdate();
    } catch (err) {
        error = err;
    }
    if (n !== seq) return;
    state = 'idle';
    if (error) show('Update', message(error), [['Close', close]]);
    else if (!info.latest) show('Up to date', `katdown ${info.current} is the latest version.`, [['Close', close]]);
    else offer(info);
}

function offer(info) {
    const page = ['Release page', () => browse(info.url)];
    const actions = info.blocked
        ? [page, ['Close', close]]
        : [['Update and restart', () => install(info)], page, ['Not now', close]];
    const blocked = info.blocked ? ` It can't be installed from here: ${info.blocked}.` : '';
    show(`katdown ${info.latest} is available`, `You have ${info.current}.${blocked}`, actions, {notesHTML: info.notes});
}

async function install(info) {
    state = 'downloading';
    show(`Downloading katdown ${info.latest}…`, 'Starting…', [['Cancel', () => CancelUpdate()]], {progress: true});
    try {
        await InstallUpdate();
        state = 'restarting';
        show('Restarting…', '', []);
    } catch (err) {
        state = 'idle';
        show('Not updated', `${message(err)}. You still have ${info.current}.`,
            [['Try again', () => install(info)], ['Release page', () => browse(info.url)], ['Close', close]]);
    }
}

Events.On('wails:updater:download-progress', ({data}) => {
    if (state !== 'downloading' || !data) return;
    if (data.total > 0) {
        bar.max = data.total;
        bar.value = data.written;
        text.textContent = `${megabytes(data.written)} of ${megabytes(data.total)} MB`;
    } else {
        text.textContent = `${megabytes(data.written)} MB`;
    }
});

const browse = (url) => OpenExternal(url).catch((err) => { text.hidden = false; text.textContent = message(err); });

/** Closes the window; a running download has to be cancelled first. */
export function close() {
    if (state === 'downloading' || state === 'restarting') return;
    seq++;
    state = 'idle';
    overlay.hidden = true;
    overlay.contains(document.activeElement) && document.activeElement.blur();
}

/** Handles every key while the window is open. */
export function onKey(e) {
    if (e.key === 'Tab') return;
    if ((e.key === 'Enter' || e.key === ' ') && e.target instanceof Element && e.target.closest('button')) return;
    if (['ArrowDown', 'ArrowUp', 'PageDown', 'PageUp'].includes(e.key)) e.preventDefault();
    else if (e.ctrlKey || e.altKey || e.metaKey) return e.preventDefault();
    switch (e.key) {
        case 'j':
        case 'ArrowDown': notes.scrollBy({top: 40}); break;
        case 'k':
        case 'ArrowUp': notes.scrollBy({top: -40}); break;
        case 'PageDown': notes.scrollBy({top: notes.clientHeight}); break;
        case 'PageUp': notes.scrollBy({top: -notes.clientHeight}); break;
        case 'q':
        case 'Escape': close(); break;
    }
    e.preventDefault();
}

overlay.addEventListener('mousedown', (e) => e.target === overlay && close());
// Links in the notes go to the browser; followed here they'd replace the page.
for (const type of ['click', 'auxclick']) {
    notes.addEventListener(type, (e) => {
        const a = e.target.closest('a');
        if (!a) return;
        e.preventDefault();
        if (/^https?:/i.test(a.getAttribute('href') ?? '')) browse(a.getAttribute('href'));
    });
}
