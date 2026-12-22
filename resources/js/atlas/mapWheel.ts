import { spring } from './mapLayout';

// One unit of travel is the distance between two adjacent levels.
export function mountWheel(
    scene: HTMLElement,
    move: (inward: boolean, x: number, y: number, trail: number[]) => boolean,
) {
    const surface = scene.parentElement!;
    const reduced = matchMedia('(prefers-reduced-motion: reduce)');
    const trail: number[] = [];
    let outgoing: HTMLElement | null = null;
    let direction = 0;
    let edge = 0;
    let offset = 0;
    let target = 0;
    let frame = 0;
    let lastFrame = 0;
    let idle = 0;
    let bounce: { from: number; since: number } | null = null;
    let peak = 0,
        trough = 0,
        lastInput = 0;
    let x = 0,
        y = 0;

    function clearOutgoing() {
        outgoing?.remove();
        outgoing = null;
    }

    function reset() {
        clearTimeout(idle);
        cancelAnimationFrame(frame);
        idle = frame = lastFrame = offset = target = edge = 0;
        bounce = null;
        peak = trough = lastInput = 0;
        trail.length = 0;
        clearOutgoing();
        scene.style.transform = scene.style.opacity = '';
    }

    function settle() {
        if (!reduced.matches && offset && !bounce) bounce = { from: offset, since: performance.now() };
    }

    function draw(now: number) {
        frame = 0;
        // Resist movement near each resting level, then yield as pressure builds.
        const level = Math.round(target);
        const pressure = target - level;
        const goal = level + pressure * (0.25 + 3 * pressure ** 2);
        const remaining = goal - offset;
        const elapsed = lastFrame ? Math.min(32, now - lastFrame) : 16;
        lastFrame = now;
        const limit = elapsed / 220;
        const change = remaining * (1 - Math.exp(-elapsed / 48));
        let moving;
        if (bounce && !reduced.matches) {
            const progress = (now - bounce.since) / 420;
            offset = bounce.from * (1 - spring(progress, 4));
            moving = progress < 1;
            if (!moving) bounce = null;
        } else {
            offset =
                reduced.matches || Math.abs(remaining) < 0.004
                    ? goal
                    : offset + Math.max(-limit, Math.min(limit, change));
            moving = offset !== goal;
        }
        // Change the live scene at the midpoint. Keep the fractional distance
        // so reversing the wheel also reverses the fade.
        while (Math.abs(offset) > 0.5) {
            const step = Math.sign(offset);
            const reversing = outgoing && step !== direction;
            clearOutgoing();
            const copy =
                reduced.matches || reversing || Math.abs(offset) >= 1 ? null : (scene.cloneNode(true) as HTMLElement);
            if (!move(step > 0, x, y, trail)) {
                edge = idle ? step : 0;
                target = edge * 0.4;
                offset = step * 0.5;
                moving = true;
                break;
            }
            offset -= step;
            target -= step;
            direction = step;
            settle();
            if (copy) {
                copy.className = 'map-outgoing';
                copy.inert = true;
                for (const el of copy.querySelectorAll('[data-lens],[data-branch],[id]')) {
                    el.removeAttribute('id');
                    el.removeAttribute('data-lens');
                    el.removeAttribute('data-branch');
                }
                scene.after(copy);
                outgoing = copy;
            }
        }
        if (offset * direction >= 0) clearOutgoing();
        if (!reduced.matches) {
            const origin = `${x}px ${y}px`;
            scene.style.transformOrigin = origin;
            scene.style.transform = offset ? `scale(${1.55 ** offset})` : '';
            scene.style.opacity = outgoing ? String(1 - 2 * Math.abs(offset)) : '';
            if (outgoing) {
                outgoing.style.transformOrigin = origin;
                outgoing.style.transform = `scale(${1.55 ** (offset + direction)})`;
                outgoing.style.opacity = String(2 * Math.abs(offset));
            }
        }
        if (moving) frame = requestAnimationFrame(draw);
        else lastFrame = 0;
    }

    function wheel(event: WheelEvent) {
        const hit = event.target as Element;
        if (
            (hit !== surface && !scene.contains(hit)) ||
            !Number.isFinite(event.deltaY) ||
            Math.abs(event.deltaY) <= Math.abs(event.deltaX)
        )
            return;
        event.preventDefault();
        const perLevel =
            event.deltaMode === WheelEvent.DOM_DELTA_LINE
                ? 10
                : event.deltaMode === WheelEvent.DOM_DELTA_PAGE
                  ? 1
                  : event.ctrlKey
                    ? 140
                    : 320;
        const input = event.deltaY / perLevel;
        // A trackpad keeps sending wheel events after the fingers lift. Ignore
        // the falling tail until the user pushes again or changes direction.
        const force = Math.abs(input);
        const fresh = event.timeStamp - lastInput > 160 || peak * input <= 0;
        lastInput = event.timeStamp;
        if (fresh || force >= Math.abs(peak) || force > trough * 1.3 + 0.01) {
            peak = input;
            trough = force;
        } else {
            trough = Math.min(trough, force);
            if (force < Math.abs(peak) * 0.9) return;
        }
        if (bounce && outgoing && Math.sign(input) === direction) target = offset;
        bounce = null;
        document.activeViewTransition?.skipTransition();
        if (edge && (edge === Math.sign(event.deltaY) || Math.hypot(event.clientX - x, event.clientY - y) > 8))
            edge = 0;
        x = event.clientX;
        y = event.clientY;
        // Half a level is the threshold. A single spike cannot skip a layer.
        if (!edge) {
            const push = Math.max(-1, Math.min(1, -input));
            target = Math.max(-1, Math.min(1, target + push));
        }
        if (!frame) frame = requestAnimationFrame(draw);
        clearTimeout(idle);
        idle = window.setTimeout(() => {
            idle = 0;
            edge = 0;
            target = Math.abs(target) <= 0.5 ? 0 : Math.round(target);
            if (!target) settle();
            if (!frame) frame = requestAnimationFrame(draw);
        }, 160);
    }

    surface.addEventListener('wheel', wheel, { passive: false });
    window.addEventListener('pointerdown', reset);
    window.addEventListener('keydown', reset);
    window.addEventListener('popstate', reset);
    return {
        reset,
        destroy() {
            reset();
            surface.removeEventListener('wheel', wheel);
            window.removeEventListener('pointerdown', reset);
            window.removeEventListener('keydown', reset);
            window.removeEventListener('popstate', reset);
        },
    };
}
