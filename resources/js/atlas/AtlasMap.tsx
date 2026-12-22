import {
    ChevronLeft,
    ChevronRight,
    CircleHelp,
    GitFork,
    Link2,
    ListTree,
    Maximize,
    Minus,
    Plus,
    X,
} from 'lucide-react';
import { useEffect, useEffectEvent, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { flushSync } from 'react-dom';
import { mountMap } from './mapCamera';
import { branchWeights, capacity, layout, tree } from './mapLayout';
import { mountWheel } from './mapWheel';
import { StatusIcon, statuses } from './StatusIcon';
import type { Project } from './types';
import './map.css';

type Props = {
    project: Project;
    selected: number | null;
    onSelect: (id: number | null, scrubbing?: boolean) => void;
    details: React.ReactNode;
    picking: boolean;
    reveal: { ids: number[]; animate: boolean } | null;
};

function Echo({ count }: { count: number }) {
    const rings = Math.min(count, 6);
    return (
        <svg className="node-art" aria-hidden="true" viewBox="-20 -20 40 40">
            {Array.from({ length: rings }, (_, i) => (
                <circle
                    key={i}
                    className="afterimage"
                    transform={`rotate(${(i * 360) / rings})`}
                    r="9"
                    fill="none"
                    stroke="currentColor"
                    vectorEffect="non-scaling-stroke"
                />
            ))}
            <circle r={rings ? 9 : 11} />
        </svg>
    );
}

export default function AtlasMap({ project, selected, onSelect, details, picking, reveal }: Props) {
    const surface = useRef<HTMLDivElement>(null);
    const stage = useRef<HTMLDivElement>(null);
    const scene = useRef<HTMLDivElement>(null);
    const scrubbing = useRef(false);
    const camera = useRef<ReturnType<typeof mountMap> | null>(null);
    const outline = useRef<HTMLDialogElement>(null);
    const [open, setOpen] = useState(false);
    const [box, setBox] = useState({ w: 0, h: 0, cx: 0, cy: 0 });
    const [preview, setPreview] = useState(false);
    const [paging, setPaging] = useState({ selected, index: 0, reveal });
    const hierarchy = useMemo(() => tree(project.items), [project.items]);
    const { byId, children, levels, tones, outline: rows } = hierarchy;
    const tone = (id: number) => ({ '--tone': tones.get(id) }) as React.CSSProperties;
    const weight = useMemo(() => branchWeights(hierarchy), [hierarchy]);
    const focus = selected === null ? undefined : byId.get(selected);
    const parent = focus?.parent_id == null ? undefined : byId.get(focus.parent_id);
    const branches = children.get(selected) ?? [];
    const related =
        focus?.related_ids.flatMap((id) => {
            const other = byId.get(id);
            return other && other.parent_id !== selected ? [other] : [];
        }) ?? [];
    const all = [...branches, ...related];
    const size = capacity(box.w, box.h);
    let index = paging.index;
    if (paging.selected !== selected || paging.reveal !== reveal) {
        index = all.findIndex((i) => reveal?.ids.includes(i.id) || (!reveal && i.id === paging.selected));
        setPaging({ selected, index, reveal });
    }
    const page = Math.max(0, Math.floor(index / size));
    const setPage = (page: number) => setPaging({ selected, index: page * size, reveal });
    const last = Math.max(0, Math.ceil(all.length / size) - 1);
    const offset = Math.min(last, page) * size;
    const visible = all.slice(offset, offset + size);
    const metaText = box.w < 1140 ? 'sr-only' : undefined;
    const points = layout(
        box.w,
        box.h,
        visible.map((i) => weight(i.id)),
        !!focus || picking,
    );
    const items = [focus, ...visible];
    const depths = items.map((item) => (item ? levels.get(item.id)! : 0));

    useLayoutEffect(() => {
        const map = mountMap(surface.current!);
        camera.current = map;
        const composer = surface.current!.parentElement!.querySelector<HTMLElement>('.composer')!;
        const observer = new ResizeObserver(() => {
            const rect = stage.current!.getBoundingClientRect();
            const top = composer.getBoundingClientRect().bottom + 8;
            const h = Math.max(220, rect.bottom - top);
            composer.parentElement!.style.setProperty('--panel-top', `${top + 4}px`);
            setBox({ w: rect.width, h, cx: rect.width / 2, cy: top + h / 2 });
        });
        observer.observe(composer);
        observer.observe(stage.current!);
        return () => {
            observer.disconnect();
            map.destroy();
        };
    }, []);
    useLayoutEffect(() => {
        if (open) outline.current?.showModal();
    }, [open]);
    useLayoutEffect(() => {
        setPreview(false);
    }, [selected, reveal]);
    useLayoutEffect(() => {
        const card = surface.current!.querySelector<HTMLElement>('.focus-card');
        if (!card) return;
        // Keep the icon on the camera anchor when the title wraps or the font changes.
        const title = card.querySelector<HTMLElement>('.lens-title')!;
        const align = () => card.style.setProperty('--heading', `${title.offsetHeight}px`);
        align();
        const observer = new ResizeObserver(align);
        observer.observe(title);
        return () => observer.disconnect();
    }, [focus?.id, picking]);

    const projectScene = useEffectEvent(() => {
        camera.current?.show(
            {
                ...box,
                depth: depths[0],
                reveal: reveal?.animate ? reveal.ids : null,
                points: points.map((point, i) => ({
                    ...point,
                    id: items[i]?.id ?? null,
                })),
            },
            scrubbing.current,
        );
    });
    useLayoutEffect(() => {
        if (box.w) projectScene();
    }, [box, selected, picking, offset, visible.length, branches.length, project.items, reveal]);

    function choose(id: number | null) {
        if (surface.current?.contains(document.activeElement)) scene.current?.focus({ preventScroll: true });
        onSelect(id, scrubbing.current);
    }
    function back() {
        if (preview) setPreview(false);
        else if (focus) choose(parent?.id ?? null);
    }
    function zoom(target?: Element | null) {
        const id = target?.closest<HTMLElement>('[data-branch]')?.dataset.branch;
        if (id) choose(Number(id));
        else if (!focus && !preview && box.w >= 740 && visible.some((i) => i.description)) setPreview(true);
        else if (visible.length === 1) choose(visible[0].id);
        else setOpen(true);
    }
    const gesture = useEffectEvent((inward: boolean, target: Element | null) => (inward ? zoom(target) : back()));
    const scrollLevel = useEffectEvent((inward: boolean, target: Element | null, trail: number[]) => {
        if (open) return false;
        let id = parent?.id ?? null;
        if (inward) {
            const branch = target?.closest<HTMLElement>('[data-branch]')?.dataset.branch;
            const child = branch
                ? Number(branch)
                : (trail.at(-1) ?? (visible.length === 1 ? visible[0].id : undefined));
            if (child === undefined || !visible.some((i) => i.id === child)) return false;
            id = child;
            if (trail.at(-1) === child) trail.pop();
            else trail.length = 0;
        } else {
            if (!focus) {
                if (preview) setPreview(false);
                return false;
            }
            trail.push(focus.id);
        }
        scrubbing.current = true;
        try {
            flushSync(() => choose(id));
        } finally {
            scrubbing.current = false;
        }
        return true;
    });
    useEffect(() => {
        const element = surface.current!;
        let pinch = 0,
            scale = 1;
        let anchor: Element | null = null;
        let x = 0,
            y = 0;
        function begin(px: number, py: number) {
            x = px;
            y = py;
            anchor = document.elementFromPoint(x, y);
            if (!anchor?.closest('[data-lens]')) {
                let nearest = 100;
                for (const node of element.querySelectorAll('[data-lens]')) {
                    const rect = node.getBoundingClientRect();
                    const d = Math.hypot(rect.x - x, rect.y - y);
                    if (d < nearest) {
                        anchor = node.querySelector('button');
                        nearest = d;
                    }
                }
            }
        }
        function update(value: number) {
            scale = Math.max(0.65, Math.min(1.65, value));
            camera.current?.pinch(scale, x, y);
        }
        function finish() {
            camera.current?.pinch(1, x, y);
            if (scale > 1.25 || scale < 0.8) gesture(scale > 1, anchor);
            pinch = 0;
            scale = 1;
        }
        const wheel = mountWheel(scene.current!, (inward, px, py, trail) => {
            if (inward) begin(px, py);
            return scrollLevel(inward, anchor, trail);
        });
        function distance(t: TouchList) {
            return Math.hypot(t[0].clientX - t[1].clientX, t[0].clientY - t[1].clientY);
        }
        function start(e: TouchEvent) {
            if (e.touches.length !== 2 || (e.target as Element).closest('dialog,.item-details')) return;
            const [a, b] = Array.from(e.touches);
            wheel.reset();
            begin((a.clientX + b.clientX) / 2, (a.clientY + b.clientY) / 2);
            pinch = distance(e.touches);
        }
        function move(e: TouchEvent) {
            if (!pinch || e.touches.length !== 2) return;
            update(distance(e.touches) / pinch);
        }
        function end(e: TouchEvent) {
            if (e.type === 'touchcancel') scale = 1;
            if (pinch) finish();
        }
        element.addEventListener('touchstart', start);
        element.addEventListener('touchmove', move);
        element.addEventListener('touchend', end);
        element.addEventListener('touchcancel', end);
        return () => {
            wheel.destroy();
            element.removeEventListener('touchend', end);
            element.removeEventListener('touchcancel', end);
            element.removeEventListener('touchstart', start);
            element.removeEventListener('touchmove', move);
        };
    }, []);

    return (
        <div
            ref={surface}
            className={`atlas-map ${box.w < 740 ? 'portrait' : ''} ${box.h < 500 ? 'compact' : ''} ${box.h < 365 || (box.w < 740 && box.h < 420) ? 'short' : ''}`}
            style={
                {
                    '--stage': `${box.w}px`,
                } as React.CSSProperties
            }
            onKeyDown={(e) => {
                if (open || e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey) return;
                const target = e.target as HTMLElement;
                if (target.closest('.item-details')) return;
                const buttons = Array.from(surface.current!.querySelectorAll<HTMLButtonElement>('[data-branch]'));
                const index = buttons.findIndex((b) => b === target);
                switch (e.key) {
                    case 'Home':
                    case '0':
                        choose(null);
                        setPage(0);
                        setPreview(false);
                        break;
                    case 'ArrowLeft':
                    case 'Escape':
                    case '-':
                        back();
                        break;
                    case 'ArrowRight':
                        if (index === -1 && visible.length) choose(visible[0].id);
                        else zoom(target);
                        break;
                    case '=':
                    case '+':
                        zoom(target);
                        break;
                    case 'ArrowDown':
                        buttons[(index + 1) % buttons.length]?.focus();
                        break;
                    case 'ArrowUp':
                        buttons[index <= 0 ? buttons.length - 1 : index - 1]?.focus();
                        break;
                    default:
                        return;
                }
                e.preventDefault();
            }}
        >
            <div className="projection-stage" ref={stage} />
            <div
                className="map-scene"
                ref={scene}
                tabIndex={-1}
                role="application"
                aria-label={`${project.name} map. Up and down highlight branches. Right explores. Left goes back. Home fits the map.`}
            >
                <svg className="print-lines" aria-hidden="true">
                    {visible.map((i, n) => (
                        <g key={i.id} style={tone(i.id)}>
                            <path className={offset + n >= branches.length ? 'related' : undefined} />
                            <path className="branch-pulse" pathLength="1" />
                        </g>
                    ))}
                </svg>
                <span className="sr-only" aria-live="polite">
                    {focus?.title ?? project.name}, {branches.length} branches
                </span>
                {items.map((item, i) => {
                    const center = i === 0;
                    const group = children.get(item?.id ?? null) ?? [];
                    const count = group.length;
                    const showChildren = count > 0 && !(preview && item?.description);
                    let summary;
                    if (!center && box.w >= 740) {
                        if (showChildren)
                            summary = group
                                .slice(0, 2)
                                .map((child) => child.title)
                                .join(' · ');
                        else if (preview || focus) summary = item?.description;
                    }
                    const related = i > 0 && offset + i > branches.length;
                    const question = item && project.questions.some((q) => q.item_id === item.id);
                    return (
                        <div
                            key={item?.id ?? 'project'}
                            data-lens={depths[i]}
                            className={`lens ${points[i].side}`}
                            style={item && tone(item.id)}
                        >
                            <Echo count={count} />
                            <div className={center && (focus || picking) ? 'focus-card' : 'lens-content'}>
                                <button
                                    className="lens-label"
                                    data-branch={!center ? item?.id : undefined}
                                    aria-describedby={`info-${item?.id ?? 'project'}`}
                                    aria-label={
                                        center
                                            ? focus
                                                ? `Pulse ${focus.title}`
                                                : 'Pulse project'
                                            : `Explore ${item?.title}`
                                    }
                                    onClick={(event) => {
                                        if (!center) choose(item!.id);
                                        else if (!event.detail) camera.current?.pulseCenter();
                                    }}
                                >
                                    <span className="lens-title">
                                        {!center && item && <StatusIcon status={item.status} />}
                                        {item?.title ?? project.name}
                                    </span>
                                    <span className="lens-meta" id={`info-${item?.id ?? 'project'}`}>
                                        {center && item && <span>Level {depths[i]}</span>}
                                        {item && <span className="sr-only">{statuses[item.status]}</span>}
                                        {related && (
                                            <span title="Related">
                                                <Link2 />
                                                <span className={metaText}>Related</span>
                                            </span>
                                        )}
                                        {count > 0 && (
                                            <span>
                                                <GitFork size={13} />
                                                {count}
                                                <span className={center ? undefined : 'sr-only'}>
                                                    {count === 1 ? 'branch' : 'branches'}
                                                </span>
                                            </span>
                                        )}
                                        {question && <CircleHelp size={15} aria-label="Open question" />}
                                        {!item && !count && 'Add your first idea above'}
                                        {summary && (
                                            <span className={showChildren ? 'branch-preview' : 'lens-description'}>
                                                {summary}
                                            </span>
                                        )}
                                    </span>
                                </button>
                                {center && details}
                            </div>
                        </div>
                    );
                })}
            </div>
            {last > 0 && visible.length > 0 && (
                <div className="map-pages">
                    <button
                        aria-label="Previous branches"
                        disabled={!offset}
                        onClick={() => setPage(offset / size - 1)}
                    >
                        <ChevronLeft />
                    </button>
                    <span>
                        {offset + 1}–{offset + visible.length} of {all.length}
                    </span>
                    <button
                        aria-label="Next branches"
                        disabled={offset / size === last}
                        onClick={() => setPage(offset / size + 1)}
                    >
                        <ChevronRight />
                    </button>
                </div>
            )}
            <div className="map-tools" role="group" aria-label="Map controls">
                <button aria-label="Map outline" title="Map outline" onClick={() => setOpen(true)}>
                    <ListTree />
                </button>
                <button aria-label="Zoom out" title="Back one level (−)" disabled={!focus && !preview} onClick={back}>
                    <Minus />
                </button>
                <button
                    aria-label="Zoom in"
                    title={focus || preview || box.w < 740 ? 'Choose an idea (+)' : 'Preview descriptions (+)'}
                    disabled={!focus && !all.length}
                    onClick={() => zoom()}
                >
                    <Plus />
                </button>
                <button
                    aria-label="Fit map"
                    title="Fit map (Home)"
                    onClick={() => {
                        choose(null);
                        setPage(0);
                        setPreview(false);
                    }}
                >
                    <Maximize />
                </button>
            </div>
            {open && (
                <dialog ref={outline} className="map-index" aria-label="Map outline" onClose={() => setOpen(false)}>
                    <header>
                        <h2>{project.name}</h2>
                        <button aria-label="Close outline" onClick={() => outline.current?.close()}>
                            <X />
                        </button>
                    </header>
                    <ol>
                        {rows.map(({ item, depth }) => (
                            <li
                                key={item.id}
                                style={{
                                    paddingInlineStart: Math.min(depth - 1, 8) * 14,
                                }}
                            >
                                <button
                                    aria-current={item.id === selected}
                                    aria-label={`${item.title}, level ${depth}, ${item.status.replace('_', ' ')}`}
                                    onClick={() => {
                                        outline.current?.close();
                                        choose(item.id);
                                    }}
                                >
                                    <StatusIcon status={item.status} />
                                    {item.title}
                                </button>
                            </li>
                        ))}
                    </ol>
                    {!project.items.length && <p>No nodes yet.</p>}
                </dialog>
            )}
        </div>
    );
}
