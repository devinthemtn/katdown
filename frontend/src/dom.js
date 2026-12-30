// Small helpers for building katdown's own windows.

export function el(tag, className, text) {
    const e = document.createElement(tag);
    if (className) e.className = className;
    if (text) e.textContent = text;
    return e;
}

export function button(text, onClick, className) {
    const b = el('button', className, text);
    b.type = 'button';
    b.addEventListener('click', onClick);
    return b;
}

/** Adds a hidden full-window overlay to the page. */
export function addOverlay(id, label) {
    const overlay = el('div');
    overlay.id = id;
    overlay.hidden = true;
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-label', label);
    document.body.append(overlay);
    return overlay;
}

/** An overlay with a panel in it; pressing the mouse outside the panel calls close. */
export function addDialog(id, label, close) {
    const overlay = addOverlay(id, label);
    const panel = el('div', 'panel');
    overlay.append(panel);
    overlay.addEventListener('mousedown', (e) => e.target === overlay && close());
    return {overlay, panel};
}
