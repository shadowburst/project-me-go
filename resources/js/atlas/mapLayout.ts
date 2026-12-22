import type { Item } from './types';

export function tree(items: Item[]) {
    const children = new Map<number | null, Item[]>();
    const byId = new Map<number, Item>();
    const tones = new Map<number, number>();
    for (const item of items) {
        byId.set(item.id, item);
        const group = children.get(item.parent_id) ?? [];
        group.push(item);
        children.set(item.parent_id, group);
    }
    const outline = [];
    const levels = new Map<number, number>();
    // Offset each sibling from its parent by the golden angle, before pagination.
    const angle = 137.5;
    const stack = (children.get(null) ?? []).map((item, i) => ({ item, depth: 1, tone: (i + 1) * angle })).reverse();
    while (stack.length) {
        const { item, depth, tone } = stack.pop()!;
        levels.set(item.id, depth);
        tones.set(item.id, tone);
        outline.push({ item, depth });
        const group = children.get(item.id) ?? [];
        for (let i = group.length - 1; i >= 0; i--)
            stack.push({
                item: group[i],
                depth: depth + 1,
                tone: tone + (i + 1) * angle,
            });
    }
    return { byId, children, outline, levels, tones };
}

// Compare all ideas at a depth, including those on other pages.
export function branchWeights({ levels, children }: ReturnType<typeof tree>) {
    const largest = new Map<number, number>();
    for (const [id, depth] of levels) {
        largest.set(depth, Math.max(largest.get(depth) ?? 1, children.get(id)?.length ?? 0));
    }
    return (id: number) => Math.sqrt((children.get(id)?.length ?? 0) / largest.get(levels.get(id)!)!);
}

// Damped spring, sampled by elapsed time so a slow frame cannot add energy.
export function spring(t: number, damping = 8.5) {
    if (t <= 0) return 0;
    if (t >= 1) return 1;
    return 1 - Math.exp(-damping * t) * (Math.cos(7 * t) + (damping / 7) * Math.sin(7 * t));
}

export type Place = {
    x: number;
    y: number;
    z: number;
    radius: number;
    side: 'left' | 'right' | 'above' | 'below' | 'center';
};

// Keep a readable minimum size, even if a single idea has hundreds of children.
export function capacity(w: number, h: number) {
    if (w < 740) return w < 360 ? 4 : 6;
    return 2 * Math.max(1, Math.min(5, Math.floor(h / 115)));
}

// x and y are the resting screen coordinates. z is distance towards the viewer.
export function layout(w: number, h: number, weights: number[], focused: boolean) {
    const portrait = w < 740;
    const compact = portrait && h < 500;
    const short = portrait && h < 420;
    const count = weights.length;
    const center = {
        x: 0,
        y: focused ? (short ? -20 : -Math.min(42, h * 0.1)) : -Math.min(h * 0.13, 38),
        z: 0,
        radius: focused && (h < 450 || compact) ? 16 : portrait ? 26 : 40,
        side: 'center',
    } as const;
    const places: Place[] = [center];
    const cardClearance = focused ? Math.min(162, Math.max(132, w * 0.175)) + 46 : 0;
    for (let i = 0; i < count; i++) {
        const sign = i % 2 === 0 ? -1 : 1;
        const rows = Math.ceil((count - (i % 2)) / 2);
        const row = Math.floor(i / 2);
        const offset = row - (rows - 1) / 2;
        const radius = 10 + (compact ? 5 : portrait ? 12 : 20) * weights[i];
        if (portrait) {
            places.push({
                x: offset * Math.min(190, w / rows),
                y: sign * (h / 2 - (short ? 60 : compact ? 81 : 94)),
                z: sign * 140 + offset * 40,
                radius,
                side: sign < 0 ? 'above' : 'below',
            });
        } else {
            const t = rows === 1 ? sign * 0.16 : offset / (rows - 1);
            const distance = Math.max(cardClearance, Math.min(365, w * (0.232 - 0.09 * Math.abs(t))));
            places.push({
                x: sign * Math.min(distance * 1.08, w * 0.24),
                y: t * Math.min(h - 136, rows * 147) * 0.92,
                z: 385 * t + sign * 43,
                radius,
                side: sign < 0 ? 'left' : 'right',
            });
        }
    }
    return places;
}
