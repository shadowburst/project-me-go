import { Orbit, Search, X } from 'lucide-react';
import { useId, useLayoutEffect, useRef, useState } from 'react';
import { Input } from './Fields';
import { tree } from './mapLayout';
import type { Item, Project } from './types';

export const reference = (project: Project, node: Item) => `${project.key}-${node.number}`;

// Saved changes and pending questions use numbered titles for audit and confirmation.
export function nodeText(text: string) {
    return text.replace(/^Renamed #\d+ from “/, 'Renamed “').replace(/#\d+ (?=“)/g, '');
}

export type PickAction = 'Move' | 'Relate';

export function destinationHint(action: PickAction, source: Item, target: number | null) {
    if (action === 'Relate') {
        if (target === source.id) return 'Choose a related node';
        return target === null ? 'Choose a node below' : 'Already related';
    }
    if (target === source.id) return 'Choose a new parent';
    return target === source.parent_id ? 'Already here' : 'Inside the moving branch';
}

export function destinations(project: Project, source: Item, action: PickAction) {
    const excluded = new Set([source.id]);
    if (action === 'Move') {
        // The outline visits every parent before its children.
        for (const { item } of tree(project.items).outline) {
            if (item.parent_id !== null && excluded.has(item.parent_id)) excluded.add(item.id);
        }
        return (id: number | null) => id !== source.parent_id && (id === null || !excluded.has(id));
    }
    for (const id of source.related_ids) excluded.add(id);
    return (id: number | null) => id !== null && !excluded.has(id);
}

export function NodeSearch({
    project,
    choose,
    allowed,
    label = 'Find a node',
}: {
    project: Project;
    choose: (id: number) => void;
    allowed?: (id: number) => boolean;
    label?: string;
}) {
    const list = useId();
    const [query, setQuery] = useState('');
    const [index, setIndex] = useState(0);
    const input = useRef<HTMLInputElement>(null);
    const byId = new Map(project.items.map((node) => [node.id, node]));
    const picking = !!allowed;
    const term = query.trim().toLowerCase();
    const matches = term
        ? project.items.filter(
              (node) =>
                  (!allowed || allowed(node.id)) &&
                  `${reference(project, node)} #${node.number} ${node.title}`.toLowerCase().includes(term),
          )
        : [];
    const exact = matches.findIndex((node) =>
        [reference(project, node).toLowerCase(), `#${node.number}`, String(node.number)].includes(term),
    );
    if (exact > 0) matches.unshift(...matches.splice(exact, 1));
    const results = matches.slice(0, 12);
    const active = results[index] ?? results[0];
    function path(node: Item) {
        const names = [];
        let parent = node.parent_id;
        while (parent !== null) {
            const ancestor = byId.get(parent)!;
            names.push(ancestor.title);
            parent = ancestor.parent_id;
        }
        return names.reverse().join(' › ') || project.name;
    }
    function select(id: number) {
        setQuery('');
        setIndex(0);
        choose(id);
    }
    useLayoutEffect(() => {
        if (!picking || matchMedia('(hover: hover)').matches) input.current?.focus({ preventScroll: true });
    }, [picking]);
    useLayoutEffect(() => {
        if (active) document.getElementById(`${list}-${active.id}`)?.scrollIntoView({ block: 'nearest' });
    }, [active, list]);
    return (
        <div
            className="node-search"
            onBlur={(e) => {
                if (!e.currentTarget.contains(e.relatedTarget)) setQuery('');
            }}
        >
            <Search size={17} />
            <Input
                ref={input}
                role="combobox"
                aria-label={label}
                aria-controls={list}
                aria-expanded={!!term}
                aria-autocomplete="list"
                aria-activedescendant={active && `${list}-${active.id}`}
                placeholder="Search by title"
                autoComplete="off"
                value={query}
                onChange={(e) => {
                    setQuery(e.target.value);
                    setIndex(0);
                }}
                onKeyDown={(e) => {
                    if (e.nativeEvent.isComposing) return;
                    if (e.key === 'Enter') {
                        e.preventDefault();
                        if (active) select(active.id);
                    } else if (active && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
                        e.preventDefault();
                        setIndex((index + (e.key === 'ArrowDown' ? 1 : -1) + results.length) % results.length);
                    }
                }}
            />
            {query && (
                <button
                    type="button"
                    aria-label="Clear search"
                    onClick={() => {
                        setQuery('');
                        input.current?.focus();
                    }}
                >
                    <X size={15} />
                </button>
            )}
            <div className="node-results" hidden={!term}>
                <ul role="listbox" aria-label="Matching nodes" id={list}>
                    {results.map((node) => (
                        <li
                            role="option"
                            aria-selected={node === active}
                            key={node.id}
                            id={`${list}-${node.id}`}
                            onMouseDown={(e) => e.preventDefault()}
                            onClick={() => select(node.id)}
                        >
                            <span>{node.title}</span>
                            <small>{path(node)}</small>
                        </li>
                    ))}
                </ul>
                {(!matches.length || results.length < matches.length) && (
                    <small role="status">
                        {matches.length
                            ? `First ${results.length} of ${matches.length}. Refine your search.`
                            : 'No matching nodes.'}
                    </small>
                )}
            </div>
        </div>
    );
}

export function NodeField({
    project,
    label,
    root,
    value,
    change,
}: {
    project: Project;
    label: string;
    root: string;
    value: number | null;
    change: (id: number | null) => void;
}) {
    const [search, setSearch] = useState(false);
    const node = project.items.find((i) => i.id === value);
    function select(id: number | null) {
        change(id);
        setSearch(false);
    }
    return (
        <div className="node-field">
            <button type="button" aria-expanded={search} onClick={() => setSearch(!search)}>
                <span>{label}</span>
                <strong>{node?.title ?? root}</strong>
                {search ? <X size={15} /> : <Search size={15} />}
            </button>
            {search && (
                <>
                    <NodeSearch project={project} choose={select} label={label} />
                    <button type="button" onClick={() => select(null)}>
                        <Orbit size={16} /> {root}
                    </button>
                </>
            )}
        </div>
    );
}
