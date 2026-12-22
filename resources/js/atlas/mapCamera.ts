import { PerspectiveCamera, Vector3 } from 'three';
import { spring, type Place } from './mapLayout';

type Point = Place & {
    id: number | null;
};
type Frame = {
    points: Point[];
    cx: number;
    cy: number;
    w: number;
    depth: number;
    reveal: number[] | null;
};

// Keep text in the DOM. It stays sharp, selectable by keyboard and at a readable size.
export function mountMap(surface: HTMLElement) {
    const camera = new PerspectiveCamera(45, 1, 1, 6000);
    const motion = matchMedia('(prefers-reduced-motion: reduce)');
    let last: Frame | undefined;
    let raf = 0;
    let yaw = 0,
        pitch = 0,
        targetYaw = 0,
        targetPitch = 0;
    let flight = {
        x: 0,
        y: 0,
        r: 0,
        index: 0,
        since: 0,
        duration: 0,
        dolly: 0,
        lift: 0,
    };
    let screen: { x: number; y: number; r: number }[] = [];
    let press = { since: -Infinity, index: -1 };
    let pull = { pointer: -1, x: 0, y: 0, dx: 0, dy: 0, release: -Infinity };
    let dragged = false;
    function pulse(index: number) {
        if (motion.matches) return;
        press = { since: performance.now(), index };
        schedule();
    }
    function compress(e: PointerEvent) {
        if (!e.isPrimary) {
            release();
            return;
        }
        dragged = false;
        if (motion.matches || e.button !== 0) return;
        const node = (e.target as Element).closest('.lens-label')?.closest('[data-lens]');
        if (!node) return;
        const index = Array.from(surface.querySelectorAll('[data-lens]')).indexOf(node);
        pulse(index);
        pull = {
            pointer: e.pointerId,
            x: e.clientX,
            y: e.clientY,
            dx: 0,
            dy: 0,
            release: Infinity,
        };
        node.querySelector('button')!.setPointerCapture(e.pointerId);
    }
    function release() {
        if (pull.pointer === -1) return;
        pull.pointer = -1;
        pull.release = performance.now();
        schedule();
    }
    function cancelDragClick(e: MouseEvent) {
        if (dragged && e.detail && (e.target as Element).closest('[data-lens]')) {
            e.stopPropagation();
            dragged = false;
        }
    }
    let zoom = 1,
        targetZoom = 1,
        anchorX = 0,
        anchorY = 0;
    let draw: FrameRequestCallback = () => {};
    function schedule() {
        if (!raf) raf = requestAnimationFrame(draw);
    }
    function move(e: PointerEvent) {
        if (e.pointerId === pull.pointer) {
            const dx = e.clientX - pull.x,
                dy = e.clientY - pull.y;
            const length = Math.hypot(dx, dy);
            if (length < 7 && !dragged) return;
            dragged = true;
            const resistance = 1 + length / 64;
            pull.dx = dx / resistance;
            pull.dy = -dy / resistance;
            schedule();
            return;
        }
        if (motion.matches || e.pointerType === 'touch') return;
        const gain = e.buttons ? 0.42 : 0.19;
        targetYaw = (e.clientX / surface.clientWidth - 0.5) * gain;
        targetPitch = (e.clientY / surface.clientHeight - 0.5) * gain;
        schedule();
    }
    function reset() {
        release();
        targetYaw = targetPitch = 0;
        schedule();
    }
    surface.addEventListener('pointermove', move);
    surface.addEventListener('pointerdown', compress);
    surface.addEventListener('pointercancel', reset);
    surface.addEventListener('click', cancelDragClick, true);
    surface.addEventListener('pointerup', reset);
    surface.addEventListener('pointerleave', reset);
    motion.addEventListener('change', reset);

    function show(frame: Frame, scrubbing = false) {
        cancelAnimationFrame(raf);
        raf = 0;
        const { points, cx, cy } = frame;
        const paths = surface.querySelectorAll<SVGPathElement>('.map-scene .print-lines path:first-child');
        const pulses = surface.querySelectorAll<SVGPathElement>('.map-scene .branch-pulse');
        const lengths = points.map(({ x, y }) => Math.hypot(x, y - points[0].y));
        const travelMs = lengths.map((length) => Math.min(520, 200 + length * 0.7));
        const settleMs = 480;
        const pulseDuration = Math.max(...travelMs) + settleMs;
        const labels = surface.querySelectorAll<HTMLElement>('[data-lens]');
        const w = surface.clientWidth,
            h = surface.clientHeight;
        if (!w || !h) return;
        const distance = Math.max(850, w * 0.81);
        camera.fov = (360 / Math.PI) * Math.atan(h / (2 * distance));
        camera.aspect = w / h;
        const previous = last?.points[0];
        const changed = previous && previous.id !== points[0].id;
        const lift = previous && !changed ? points[0].y - previous.y : 0;
        const reframe =
            last &&
            !changed &&
            (lift !== 0 || ((last.cx !== cx || last.cy !== cy) && performance.now() - flight.since >= flight.duration));
        if (scrubbing) {
            flight.duration = flight.dolly = 0;
            zoom = targetZoom = 1;
            press.since = pull.release = -Infinity;
        } else if (changed || reframe || (frame.reveal && frame.reveal !== last?.reveal)) {
            zoom = targetZoom = 1;
            const outward = changed && frame.depth < last!.depth;
            const from = changed && !outward ? last!.points.findIndex((p) => p.id === points[0].id) : -1;
            const to = changed && from < 0 ? points.findIndex((p) => p.id === previous.id) : 0;
            const anchor = (changed || reframe) && to >= 0 ? screen[Math.max(0, from)] : null;
            if (changed) {
                press.since = -Infinity;
                pull.release = -Infinity;
                if (anchor)
                    document.documentElement.style.setProperty('--depart-origin', `${anchor.x}px ${anchor.y}px`);
                document.documentElement.style.setProperty(
                    '--depart-hole',
                    anchor
                        ? `radial-gradient(circle at ${anchor.x}px ${anchor.y}px, transparent ${anchor.r * 1.1}px, black ${anchor.r * 1.55}px)`
                        : 'none',
                );
            } else document.documentElement.style.removeProperty('--depart-hole');
            flight = {
                x: anchor?.x ?? cx,
                y: anchor?.y ?? cy,
                r: anchor?.r ?? 0,
                index: Math.max(0, to),
                since: performance.now(),
                duration: changed ? 490 : reframe ? 420 : 540,
                dolly: reframe ? 0 : outward ? -0.5 : 1,
                lift,
            };
        }
        const { duration, since } = flight;
        last = frame;
        // Invert the resting perspective projection to place each lens in world space.
        const world = points.map(({ x, y, z }) => new Vector3(x * (1 - z / distance), -y * (1 - z / distance), z));
        draw = () => {
            raf = 0;
            const now = performance.now();
            const t = duration && !motion.matches ? Math.min(1, (now - since) / duration) : 1;
            const travel = 1 - spring(t);
            // Let the incoming labels and card follow the zoom as they become visible.
            const fade = flight.dolly ? Math.min(1, t * 2.2) : 1;
            const arrival = 1 / (1 + flight.dolly * travel);
            const pulseSpeed = 2;
            const elapsed = motion.matches || press.index !== 0 ? Infinity : (now - press.since) * pulseSpeed;
            const recoil = motion.matches ? 0 : 1 - spring((now - pull.release) / 570, 6.5);
            yaw += (targetYaw - yaw) * 0.16;
            pitch += (targetPitch - pitch) * 0.16;
            zoom += (targetZoom - zoom) * 0.38;
            const zooming = Math.abs(targetZoom - zoom) > 0.001;
            if (!zooming) zoom = targetZoom;
            const dolly = (distance * (1 + travel * flight.dolly)) / zoom;
            camera.position.set(dolly * Math.sin(yaw), dolly * Math.sin(pitch), dolly * Math.cos(yaw));
            camera.lookAt(0, 0, 0);
            camera.setViewOffset(
                w,
                h,
                w / 2 - cx + (anchorX - cx) * (zoom - 1),
                h / 2 - cy + (anchorY - cy) * (zoom - 1),
                w,
                h,
            );
            camera.updateMatrixWorld();
            // Track the same object during both directions of travel, even on a resize.
            if (travel && flight.r && !flight.lift && world[flight.index]) {
                const anchor = world[flight.index].clone().project(camera);
                camera.setViewOffset(
                    w,
                    h,
                    w / 2 - cx + (((anchor.x + 1) * w) / 2 - flight.x) * travel,
                    h / 2 - cy + (((1 - anchor.y) * h) / 2 - flight.y) * travel,
                    w,
                    h,
                );
            }
            const center = world[0].clone();
            center.y += flight.lift * travel;
            screen = world.map((rest, i) => {
                const active = flight.index === i;
                const enter = active ? 1 : fade;
                const pulse = (elapsed - travelMs[i]) / settleMs;
                // Peak after one third of the motion, then ease back to rest.
                const bounce = i && pulse > 0 && pulse < 1 ? ((27 / 4) * pulse * (1 - pulse) ** 2) ** 2 : 0;
                const v = i ? rest.clone() : center;
                const shift = (9 * bounce) / Math.max(180, lengths[i]);
                v.x += points[i].x * shift;
                v.y -= (points[i].y - points[0].y) * shift;
                const flex = recoil * (i === press.index ? 1 : i === 0 || press.index === 0 ? 0.32 : 0.12);
                v.x += pull.dx * flex;
                v.y += pull.dy * flex;
                const p = v.clone().project(camera);
                const x = ((p.x + 1) * w) / 2,
                    y = ((1 - p.y) * h) / 2;
                const depth = -v.clone().applyMatrix4(camera.matrixWorldInverse).z;
                let r = (points[i].radius * (distance - rest.z)) / depth;
                if (active && flight.r) {
                    r += (flight.r - r) * travel;
                }
                const restingRadius = Math.max(0, r);
                r = restingRadius * (1 + 0.08 * bounce);
                const el = labels[i];
                el.style.transform = `translate3d(${x}px,${y}px,0)`;
                el.style.setProperty('--r', `${restingRadius}px`);
                el.style.opacity = String(enter);
                const tracked = active && flight.r && flight.dolly;
                el.style.setProperty('--arrival', String(arrival));
                // The traveling title already scales between its two font sizes.
                el.style.setProperty('--title-scale', String(tracked ? 1 / arrival : 1));
                el.style.setProperty('--label', String(active && !tracked ? fade : 1));
                el.style.setProperty('--info', String(active ? fade : 1));
                if (tracked && t < 1) {
                    // Zoom the previous scene around the same point the live camera tracks.
                    const scale = 1 + (1 - travel) * flight.dolly;
                    document.documentElement.style.setProperty(
                        '--depart-transform',
                        `translate(${x - flight.x}px,${y - flight.y}px) scale(${scale})`,
                    );
                }
                el.style.setProperty('--art-radius', `${r}px`);
                const open = i === 0 ? 1 - (flight.dolly > 0 ? travel : 0) : active && flight.dolly < 0 ? travel : 0;
                el.style.setProperty('--open', String(open));
                return { x, y, r };
            });
            const { x, y, r } = screen[0];
            paths.forEach((path, i) => {
                const node = screen[i + 1];
                const dx = node.x - x;
                const bend = y + (node.y - y) * 0.68;
                const controls =
                    frame.w < 740
                        ? `${x} ${bend} ${node.x} ${bend}`
                        : `${x + dx * 1.12} ${y} ${node.x - dx * 0.25} ${node.y}`;
                const curve = `M${x} ${y} C${controls} ${node.x} ${node.y}`;
                path.setAttribute('d', curve);
                const visibility = Math.min(fade, node.r / 8, r / 8);
                path.style.opacity = String(0.3 * visibility);
                const progress = elapsed / travelMs[i + 1];
                const pulse = pulses[i];
                if (progress < 1.25) {
                    pulse.setAttribute('d', curve);
                    pulse.style.strokeDashoffset = String(0.25 - progress);
                    pulse.style.opacity = String(visibility);
                } else {
                    pulse.style.opacity = '0';
                }
            });
            if (
                t < 1 ||
                elapsed < pulseDuration ||
                (pull.pointer === -1 && recoil !== 0) ||
                zooming ||
                Math.abs(yaw - targetYaw) + Math.abs(pitch - targetPitch) > 0.0005
            )
                schedule();
        };
        draw(performance.now());
    }
    return {
        show,
        pulseCenter() {
            pulse(0);
        },
        pinch(value: number, x: number, y: number) {
            targetZoom = value;
            anchorX = x;
            anchorY = y;
            schedule();
        },
        destroy() {
            surface.removeEventListener('pointermove', move);
            surface.removeEventListener('pointerdown', compress);
            surface.removeEventListener('pointercancel', reset);
            surface.removeEventListener('click', cancelDragClick, true);
            surface.removeEventListener('pointerup', reset);
            surface.removeEventListener('pointerleave', reset);
            motion.removeEventListener('change', reset);
            cancelAnimationFrame(raf);
        },
    };
}
