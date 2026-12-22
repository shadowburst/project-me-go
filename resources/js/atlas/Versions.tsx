import { ChevronLeft, ChevronRight, History, X } from 'lucide-react';
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { StatusIcon, statuses } from './StatusIcon';
import type { HistoryEntry, Item, Project } from './types';
import './versions.css';

type Version = Pick<HistoryEntry, 'id' | 'actor' | 'created_at'> & {
    state: Omit<Item, 'id' | 'number'>;
};
const fields = {
    title: 'Title',
    description: 'Description',
    status: 'Status',
    parent_id: 'Parent',
    related_ids: 'Relations',
    links: 'Links',
};
const when = new Intl.DateTimeFormat(undefined, {
    dateStyle: 'medium',
    timeStyle: 'short',
});

function Strip({ project, versions }: { project: Project; versions: Version[] }) {
    const strip = useRef<HTMLDivElement>(null);
    const latest = versions.length - 1;
    const [index, setIndex] = useState(latest);
    const nodes = new Map(project.items.map((node) => [node.id, node]));
    const name = (id: number) => nodes.get(id)?.title ?? 'Archived node';
    useLayoutEffect(() => {
        const el = strip.current!;
        el.scrollLeft = el.scrollWidth;
        setIndex(latest);
        el.focus({ preventScroll: true });
    }, [versions, latest]);
    function go(to: number) {
        strip.current?.children[to]?.scrollIntoView({
            block: 'nearest',
            inline: 'center',
            behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'instant' : 'smooth',
        });
    }
    return (
        <div
            className="version-browser"
            onKeyDown={(e) => {
                if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
                    e.preventDefault();
                    go(index + (e.key === 'ArrowLeft' ? -1 : 1));
                }
            }}
        >
            <div
                className="version-strip"
                ref={strip}
                tabIndex={0}
                role="region"
                aria-label="Node versions"
                onScroll={(e) => {
                    const el = e.currentTarget;
                    const range = el.scrollWidth - el.clientWidth;
                    if (range) setIndex(Math.max(0, Math.min(latest, Math.round((latest * el.scrollLeft) / range))));
                }}
            >
                {versions.map(({ id, state, actor, created_at }, i) => {
                    const previous = versions[i - 1]?.state;
                    const changed = (Object.keys(fields) as (keyof typeof fields)[])
                        .filter((key) => previous && JSON.stringify(state[key]) !== JSON.stringify(previous[key]))
                        .map((key) => fields[key]);
                    return (
                        <article
                            key={id}
                            aria-label={`Version ${i + 1}`}
                            aria-current={i === index}
                            tabIndex={i === index ? 0 : -1}
                        >
                            <div className="row between">
                                <strong>{i === latest ? 'Current' : `Version ${i + 1}`}</strong>
                                <time dateTime={created_at}>{when.format(new Date(created_at))}</time>
                            </div>
                            <h3>{state.title}</h3>
                            <div className="version-status">
                                <StatusIcon status={state.status} />
                                {statuses[state.status]}
                            </div>
                            <p>{state.description || 'No description'}</p>
                            <dl>
                                <dt>Parent</dt>
                                <dd>{state.parent_id === null ? project.name : name(state.parent_id)}</dd>
                                {!!state.related_ids.length && (
                                    <>
                                        <dt>Related</dt>
                                        <dd>{state.related_ids.map(name).join(' · ')}</dd>
                                    </>
                                )}
                                {!!state.links.length && (
                                    <>
                                        <dt>Links</dt>
                                        <dd>
                                            {state.links.map((link) => (
                                                <div key={link.url}>
                                                    {link.label} · {link.url}
                                                </div>
                                            ))}
                                        </dd>
                                    </>
                                )}
                            </dl>
                            <footer>
                                <strong>{actor}</strong>
                                <span>{previous ? `Changed: ${changed.join(', ')}` : 'Created this node'}</span>
                            </footer>
                        </article>
                    );
                })}
            </div>
            <div className="version-nav">
                <button disabled={!index} onClick={() => go(index - 1)}>
                    <ChevronLeft size={17} />
                    Older
                </button>
                <span role="status">
                    {index + 1} of {versions.length}
                </span>
                <button disabled={index === latest} onClick={() => go(index + 1)}>
                    Newer
                    <ChevronRight size={17} />
                </button>
            </div>
        </div>
    );
}

export default function Versions({ project, item, close }: { project: Project; item: Item; close: () => void }) {
    const dialog = useRef<HTMLDialogElement>(null);
    const [versions, setVersions] = useState<Version[] | null>(null);
    const [error, setError] = useState(false);
    useLayoutEffect(() => {
        dialog.current?.showModal();
    }, []);
    useEffect(() => {
        const controller = new AbortController();
        async function load() {
            setError(false);
            try {
                const response = await fetch(`/projects/${project.id}/items/${item.id}/versions`, {
                    headers: { Accept: 'application/json' },
                    signal: controller.signal,
                });
                if (!response.ok) throw new Error();
                const data = (await response.json()) as Version[];
                if (!controller.signal.aborted) setVersions(data);
            } catch {
                if (!controller.signal.aborted) setError(true);
            }
        }
        void load();
        return () => controller.abort();
    }, [project.id, project.version, item.id]);
    return (
        <dialog className="versions" ref={dialog} onClose={close} aria-label="Node history">
            <div className="version-heading">
                <History size={19} />
                <h2>Node history</h2>
                <button aria-label="Close history" onClick={() => dialog.current?.close()}>
                    <X size={20} />
                </button>
            </div>
            {error ? (
                <p role="alert">Could not load versions. Reopen history to try again.</p>
            ) : versions?.length ? (
                <Strip project={project} versions={versions} />
            ) : (
                <p role="status">{versions ? 'No saved versions.' : 'Loading versions…'}</p>
            )}
        </dialog>
    );
}
