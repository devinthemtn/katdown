// The `?` key overlay listing katdown's keys, one card per group.

import {Version} from '../bindings/katdown/app';
import {addDialog, button, el} from './dom';
import * as update from './update';

const KEYS = [
    ['Scrolling', [
        [['j', 'k'], 'down / up'],
        [['d', 'u'], 'half page down / up'],
        [['Space', 'f'], 'page down'],
        [['b'], 'page up'],
        [['gg', 'G'], 'top / bottom'],
        [['Ctrl-d', 'Ctrl-u'], 'same as d / u'],
        [['Ctrl-f', 'Ctrl-b'], 'same as f / b'],
    ]],
    ['Headings', [
        [['t'], 'table of contents'],
        [[']]', '[['], 'next / previous heading'],
    ]],
    ['Search', [
        [['/'], 'search (Enter runs, Esc cancels)'],
        [['n', 'N'], 'next / previous match'],
        [['Esc'], 'clear search'],
    ]],
    ['Files', [
        [['H', 'Backspace'], 'back to the previous file'],
        [['L'], 'forward again'],
        [['Ctrl-o'], 'open another file'],
        [['e'], 'edit in your editor'],
        [['r', 'Ctrl-r'], 'reload'],
    ]],
    ['View', [
        [['Ctrl-+', 'Ctrl--'], 'bigger / smaller text'],
        [['Ctrl-0'], 'reset text size'],
    ]],
    ['Diagrams', [
        [['Double-click'], 'enlarge a diagram'],
        [['+', '-', '0'], 'zoom in / out / fit'],
        [['h', 'j', 'k', 'l'], 'move around'],
        [['Esc'], 'back to the document'],
    ]],
    ['App', [
        [[':'], 'command window (Tab completes)'],
        [['?'], 'toggle this help'],
        [['q'], 'quit'],
    ]],
];

const {overlay, panel} = addDialog('katdown-help', 'Keyboard shortcuts', () => close());
const header = el('div', 'header');
const version = el('span', 'version');
const versionText = el('span');
Version().then((v) => { versionText.textContent = `katdown ${v}`; }).catch(() => {});
version.append(versionText, button('Check for updates', () => {
    close();
    update.open();
}));
header.append(el('h2', '', 'Keys'), version);
panel.append(header);

const groups = el('div', 'groups');
for (const [name, rows] of KEYS) {
    const section = el('section', 'group');
    section.append(el('h3', '', name));
    const table = el('table');
    for (const [keys, desc] of rows) {
        const tr = table.insertRow();
        const k = tr.insertCell();
        keys.forEach((key, i) => {
            if (i) k.append(' ');
            k.append(el('kbd', '', key));
        });
        tr.insertCell().textContent = desc;
    }
    section.append(table);
    groups.append(section);
}
panel.append(groups, el('p', 'hint', 'Press ? or Esc to close'));

export const isOpen = () => !overlay.hidden;
export const open = () => { overlay.hidden = false; };
export const close = () => { overlay.hidden = true; };
