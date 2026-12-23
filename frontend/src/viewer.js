// Full-window viewer for a Mermaid diagram, with zoom and pan. The page shrinks
// wide diagrams to the text column; this shows a copy as large as the window.

const MAX_SCALE = 8;
const MAX_FIT = 3; // small diagrams are enlarged at most this much to fit
const FIT_MARGIN = 56; // px around a fitted diagram, clear of the buttons
const KEEP_VISIBLE = 80; // px of the diagram that panning can't push out of view
const STEP = 1.25;
const PAN = 80;

/*
 * A view is {scale, x, y}: the zoom, and where the diagram's top-left corner is
 * in the stage. `size` is the diagram's natural size and `stage` the window's,
 * both {w, h}.
 */

/** The view that shows the whole diagram, centered. */
export function fitView(size, stage) {
    const room = (n) => Math.max(n - 2 * FIT_MARGIN, n / 2);
    const scale = Math.min(room(stage.w) / size.w, room(stage.h) / size.h, MAX_FIT) || 1;
    return {scale, x: (stage.w - size.w * scale) / 2, y: (stage.h - size.h * scale) / 2};
}

/** Keeps part of the diagram inside the stage. */
export function clampView(view, size, stage) {
    const clamp = (pos, length, room) => {
        const keep = Math.min(KEEP_VISIBLE, length, room);
        return Math.min(room - keep, Math.max(keep - length, pos));
    };
    return {
        scale: view.scale,
        x: clamp(view.x, size.w * view.scale, stage.w),
        y: clamp(view.y, size.h * view.scale, stage.h),
    };
}

/** Zooms by factor, keeping the point (px, py) of the stage where it is. */
export function zoomView(view, factor, px, py, size, stage) {
    const min = fitView(size, stage).scale / 2;
    const scale = Math.min(MAX_SCALE, Math.max(min, view.scale * factor));
    const k = scale / view.scale;
    return clampView({scale, x: px - (px - view.x) * k, y: py - (py - view.y) * k}, size, stage);
}

const content = document.getElementById('content');

const overlay = document.createElement('div');
overlay.id = 'katdown-viewer';
overlay.hidden = true;
overlay.tabIndex = -1;
overlay.setAttribute('role', 'dialog');
overlay.setAttribute('aria-modal', 'true');
overlay.setAttribute('aria-label', 'Diagram');

const stage = document.createElement('div');
stage.className = 'stage';

function button(className, text, label, action) {
    const b = document.createElement('button');
    b.type = 'button';
    b.className = className;
    b.textContent = text;
    b.title = label;
    b.setAttribute('aria-label', label);
    b.addEventListener('click', action);
    return b;
}

const toolbar = document.createElement('div');
toolbar.className = 'toolbar';
const hint = document.createElement('span');
hint.className = 'hint';
hint.textContent = 'Scroll to zoom, drag to move, Esc to go back';
toolbar.append(
    button('zoom-out', '−', 'Zoom out (-)', () => zoomCenter(1 / STEP)),
    button('fit', 'Fit', 'Fit to window (0)', () => fit()),
    button('zoom-in', '+', 'Zoom in (+)', () => zoomCenter(STEP)),
    hint,
);
overlay.append(stage, button('back', '← Back', 'Back to the document (Esc)', () => close()), toolbar);
document.body.append(overlay);

let index = -1; // which of the document's diagrams is shown
let svg = null;
let size = {w: 1, h: 1};
let view = {scale: 1, x: 0, y: 0};
let fitted = true; // still the fitted view, so follow the window's size
let returnFocus = null;

const stageSize = () => ({w: stage.clientWidth, h: stage.clientHeight});
const diagramOf = (pre) => pre?.querySelector(':scope > svg');

function show(v, isFit = false) {
    view = v;
    fitted = isFit;
    // Sized rather than transformed: a scaled layer can come out blurry.
    svg.style.width = `${size.w * v.scale}px`;
    svg.style.height = `${size.h * v.scale}px`;
    svg.style.left = `${v.x}px`;
    svg.style.top = `${v.y}px`;
}
const fit = () => show(fitView(size, stageSize()), true);
const pan = (dx, dy) => show(clampView({...view, x: view.x + dx, y: view.y + dy}, size, stageSize()));
const zoomAt = (factor, x, y) => show(zoomView(view, factor, x, y, size, stageSize()));
function zoomCenter(factor) {
    const s = stageSize();
    zoomAt(factor, s.w / 2, s.h / 2);
}

function setDiagram(source) {
    const box = (source.getAttribute('viewBox') ?? '').trim().split(/[\s,]+/).map(Number);
    svg = source.cloneNode(true);
    if (box.length === 4 && box[2] > 0 && box[3] > 0) {
        size = {w: box[2], h: box[3]};
    } else {
        const r = source.getBoundingClientRect();
        size = {w: r.width || 1, h: r.height || 1};
        svg.setAttribute('viewBox', `0 0 ${size.w} ${size.h}`);
    }
    svg.style.maxWidth = 'none';
    stage.replaceChildren(svg);
}

export const isOpen = () => !overlay.hidden;

/** Shows the diagram drawn in pre (a pre.mermaid of the document). */
export function open(pre) {
    const source = diagramOf(pre);
    if (!source || isOpen()) return;
    index = [...content.querySelectorAll('pre.mermaid')].indexOf(pre);
    returnFocus = document.activeElement;
    overlay.hidden = false;
    setDiagram(source);
    fit();
    content.toggleAttribute('inert', true); // Tab stays in the viewer
    overlay.focus({preventScroll: true});
}

export function close() {
    if (!isOpen()) return;
    overlay.hidden = true;
    stage.replaceChildren();
    svg = null;
    content.toggleAttribute('inert', false);
    if (returnFocus?.isConnected && returnFocus !== document.body) returnFocus.focus({preventScroll: true});
    returnFocus = null;
}

/** After the document's diagrams are redrawn: shows the new version of this one. */
export function refresh(blocks) {
    if (!isOpen()) return;
    const source = diagramOf(blocks[index]);
    if (!source) {
        close();
        return;
    }
    setDiagram(source);
    if (fitted) fit();
    else show(clampView(view, size, stageSize()));
}

const KEYS = {
    '+': () => zoomCenter(STEP),
    '=': () => zoomCenter(STEP),
    '-': () => zoomCenter(1 / STEP),
    '0': fit,
    h: () => pan(PAN, 0),
    j: () => pan(0, -PAN),
    k: () => pan(0, PAN),
    l: () => pan(-PAN, 0),
    ArrowLeft: () => pan(PAN, 0),
    ArrowDown: () => pan(0, -PAN),
    ArrowUp: () => pan(0, PAN),
    ArrowRight: () => pan(-PAN, 0),
    Escape: close,
    q: close,
};

/** Handles every key while the viewer is open. */
export function onKey(e) {
    if (e.altKey || e.metaKey || e.key === 'Tab') return;
    // Let a focused button be pressed.
    if ((e.key === 'Enter' || e.key === ' ') && e.target instanceof Element && e.target.closest('button')) return;
    e.preventDefault();
    if (e.ctrlKey && !'+=-0'.includes(e.key)) return;
    KEYS[e.key]?.();
}

// Not passive, so the page behind doesn't scroll.
overlay.addEventListener('wheel', (e) => {
    e.preventDefault();
    const unit = e.deltaMode === 1 ? 33 : e.deltaMode === 2 ? 400 : 1; // lines, pages, px
    const dy = Math.max(-300, Math.min(300, e.deltaY * unit));
    const r = stage.getBoundingClientRect();
    zoomAt(Math.exp(-dy * 0.002), e.clientX - r.left, e.clientY - r.top);
}, {passive: false});

let drag = null;
stage.addEventListener('pointerdown', (e) => {
    if (e.button !== 0) return;
    drag = {id: e.pointerId, x: e.clientX, y: e.clientY};
    stage.setPointerCapture?.(e.pointerId);
    stage.classList.add('dragging');
});
stage.addEventListener('pointermove', (e) => {
    if (drag?.id !== e.pointerId || !svg) return;
    pan(e.clientX - drag.x, e.clientY - drag.y);
    drag.x = e.clientX;
    drag.y = e.clientY;
});
for (const type of ['pointerup', 'pointercancel', 'lostpointercapture']) {
    stage.addEventListener(type, () => {
        drag = null;
        stage.classList.remove('dragging');
    });
}

// Links in a diagram would navigate the window away from katdown.
for (const type of ['click', 'auxclick', 'dragstart']) {
    stage.addEventListener(type, (e) => e.preventDefault());
}

window.addEventListener('resize', () => {
    if (!isOpen()) return;
    if (fitted) fit();
    else show(clampView(view, size, stageSize()));
});
