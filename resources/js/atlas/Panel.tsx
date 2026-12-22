import {
    Archive,
    ArrowUpRight,
    ArrowUpDown,
    ChevronRight,
    History,
    Link2,
    MessageSquareText,
    Network,
    Pencil,
    Plus,
    RotateCcw,
    Search,
    X,
} from 'lucide-react';
import { useLayoutEffect, useRef, useState } from 'react';
import { Input, Select, Textarea } from './Fields';
import { NodeField, nodeText, reference, type PickAction } from './NodeSearch';
import { StatusIcon, statuses } from './StatusIcon';
import './panel.css';
import type { HistoryEntry, Item, Member, Operation, Project, Question } from './types';

export type View = 'Edit node' | 'Links' | 'Versions' | 'Questions' | 'History' | 'Team' | 'Add node' | null;
type Props = {
    view: View;
    item?: Item;
    user: Member;
    project: Project;
    busy: boolean;
    act: (op: Operation) => Promise<boolean>;
    team: (action: 'invite' | 'remove', data: object) => Promise<boolean>;
    visit: (id: number) => void;
    answer: (q: Question) => void;
    close: () => void;
};

const actions = [
    ['Edit', Pencil, 'Edit node'],
    ['Move', ArrowUpDown, 'Move'],
    ['Relate', Network, 'Relate'],
    ['Links', Link2, 'Links'],
    ['History', History, 'Versions'],
] as const;

export function ItemDetails({
    item,
    busy,
    act,
    open,
    view,
}: Pick<Props, 'busy' | 'act' | 'view'> & {
    item: Item;
    open: (name: View | PickAction) => void;
}) {
    return (
        <div className="item-details">
            {item.description && <p className="lens-description">{item.description}</p>}
            <fieldset className="statuses" aria-label="Status" disabled={busy}>
                {(Object.keys(statuses) as Item['status'][]).map((status) => (
                    <button
                        key={status}
                        aria-pressed={status === item.status}
                        onClick={() => status !== item.status && act({ action: 'status', item_id: item.id, status })}
                    >
                        <StatusIcon status={status} />
                        {statuses[status]}
                    </button>
                ))}
            </fieldset>
            <fieldset className="node-actions" aria-label="Node actions" disabled={busy}>
                {actions.map(([label, Icon, name]) => (
                    <button
                        key={name}
                        data-action={name}
                        aria-label={name === 'Versions' ? 'Node history' : label}
                        aria-pressed={view === name}
                        onClick={() => open(view === name ? null : name)}
                    >
                        <Icon />
                        {label}
                    </button>
                ))}
            </fieldset>
        </div>
    );
}

function NodeEditor({ project, item, act, close, view }: Props) {
    const node = view === 'Edit node' ? item : undefined;
    const [original] = useState(node);
    const [parent, setParent] = useState(item?.id ?? null);
    const stale = node && (node.title !== original?.title || node.description !== original?.description);
    const children = project.items.filter((i) => i.parent_id === node?.id);
    return (
        <>
            {node && (
                <div className="row between node-meta">
                    <a href={`/projects/${project.id}?item=${node.number}`} title="Permanent link to this node">
                        Permanent link
                        <ArrowUpRight size={14} />
                    </a>
                    {!!children.length && (
                        <small>
                            {children.filter((child) => child.status === 'done').length}/{children.length} branches done
                        </small>
                    )}
                </div>
            )}
            <form
                className="editor node-editor"
                onSubmit={async (e) => {
                    e.preventDefault();
                    if (stale) return;
                    const fields = new FormData(e.currentTarget);
                    const title = (fields.get('title') as string).trim();
                    const description = (fields.get('description') as string).trim();
                    const saved = await act(
                        node
                            ? {
                                  action: 'edit',
                                  item_id: node.id,
                                  title,
                                  description,
                              }
                            : {
                                  action: 'add',
                                  title,
                                  description,
                                  parent_id: parent,
                              },
                    );
                    if (saved) close();
                }}
            >
                {!node && (
                    <NodeField project={project} label="Parent" root="Project root" value={parent} change={setParent} />
                )}
                <label>
                    Title
                    <Input
                        name="title"
                        required
                        maxLength={180}
                        defaultValue={node?.title}
                        placeholder="Name this node"
                    />
                </label>
                <label>
                    Description
                    <Textarea
                        name="description"
                        rows={5}
                        maxLength={5000}
                        defaultValue={node?.description}
                        placeholder="What should this do, and how?"
                    />
                </label>
                {stale && <p role="alert">This node changed. Reopen the editor to review the latest version.</p>}
                <div className="row">
                    <button type="submit" className="solid" disabled={!!stale}>
                        {node ? 'Save' : 'Add node'}
                    </button>
                    <button type="button" onClick={close}>
                        Cancel
                    </button>
                    {node && (
                        <button
                            className="danger"
                            type="button"
                            onClick={() => act({ action: 'archive', item_id: node.id })}
                        >
                            <Archive size={15} /> Review archive
                        </button>
                    )}
                </div>
            </form>
        </>
    );
}

function Links({ item, project, act, visit }: Pick<Props, 'project' | 'act' | 'visit'> & { item: Item }) {
    const related = new Set(item.related_ids);
    return (
        <>
            <strong>{item.title}</strong>
            <form
                className="editor"
                onSubmit={async (e) => {
                    e.preventDefault();
                    const form = e.currentTarget;
                    const fields = new FormData(form);
                    if (
                        await act({
                            action: 'link',
                            item_id: item.id,
                            label: (fields.get('label') as string).trim(),
                            url: (fields.get('url') as string).trim(),
                        })
                    )
                        form.reset();
                }}
            >
                <label>
                    HTTPS address
                    <Input
                        name="url"
                        required
                        type="url"
                        pattern="https://.+"
                        maxLength={8192}
                        placeholder="https://"
                    />
                </label>
                <label>
                    Label
                    <Input name="label" required maxLength={255} placeholder="Design notes" />
                </label>
                <button type="submit" className="solid">
                    <Link2 />
                    Add link
                </button>
            </form>
            {item.links.map((link) => (
                <a
                    className="jump"
                    key={link.url}
                    href={link.url}
                    title={link.url}
                    target="_blank"
                    rel="noopener noreferrer"
                >
                    {link.label || link.url}
                    <ArrowUpRight size={15} />
                </a>
            ))}
            {!!related.size && <h3>Related nodes</h3>}
            {project.items
                .filter((i) => related.has(i.id))
                .map((i) => (
                    <button type="button" className="jump" key={i.id} onClick={() => visit(i.id)}>
                        <StatusIcon status={i.status} />
                        <span className="sr-only">{statuses[i.status]}</span>
                        {i.title}
                        <ChevronRight size={15} />
                    </button>
                ))}
        </>
    );
}

function RuleEditor({ project, item, act, close }: Pick<Props, 'project' | 'item' | 'act' | 'close'>) {
    const [scope, setScope] = useState(item?.id ?? null);
    const rules = project.decisions.filter((d) => d.item_id === scope);
    return (
        <form
            className="editor"
            onSubmit={async (e) => {
                e.preventDefault();
                const fields = new FormData(e.currentTarget);
                if (
                    await act({
                        action: 'rule',
                        item_id: scope,
                        text: (fields.get('text') as string).trim(),
                        decision_id: Number(fields.get('rule')) || null,
                    })
                )
                    close();
            }}
        >
            <NodeField project={project} label="Applies to" root="Whole project" value={scope} change={setScope} />
            {!!rules.length && (
                <label>
                    Change
                    <Select name="rule" key={scope}>
                        <option value="">New rule</option>
                        {rules.map((d) => (
                            <option value={d.id} key={d.id}>
                                Replace: {d.text}
                            </option>
                        ))}
                    </Select>
                </label>
            )}
            <label>
                Rule
                <Textarea required name="text" rows={3} maxLength={2000} />
            </label>
            <div className="row">
                <button type="submit" className="solid">
                    Review rule
                </button>
                <button type="button" onClick={close}>
                    Cancel
                </button>
            </div>
        </form>
    );
}

function Discussion({
    project,
    act,
    visit,
    answer,
    item,
}: Pick<Props, 'project' | 'act' | 'visit' | 'answer' | 'item'>) {
    const [writing, setWriting] = useState(false);
    const scope = (id: number | null) => project.items.find((i) => i.id === id);
    const ancestors = new Set<number | null>([null]);
    let node = item;
    while (node && !ancestors.has(node.id)) {
        ancestors.add(node.id);
        node = scope(node.parent_id);
    }
    const questions = project.questions.filter((q) => !item || ancestors.has(q.item_id));
    const decisions = project.decisions.filter((d) => !item || ancestors.has(d.item_id));
    return (
        <>
            <h3>Open questions · {questions.length}</h3>
            {!questions.length && <small>No open questions.</small>}
            {questions.map((q) => {
                const proposal = q.proposal;
                const source = q.exchange_id ? project.history.filter((h) => h.exchange_id === q.exchange_id) : [];
                const decision = project.decisions.find((d) => d.id === q.decision_id);
                return (
                    <article className="question" key={q.id}>
                        {q.item_id ? (
                            <button onClick={() => visit(q.item_id!)}>
                                <ArrowUpRight size={14} />
                                {scope(q.item_id)?.title}
                            </button>
                        ) : (
                            <small>Whole project</small>
                        )}
                        <p>{nodeText(q.text)}</p>
                        {decision && (
                            <p>
                                <strong>Current rule:</strong> {decision.text}
                            </p>
                        )}
                        {proposal?.action === 'rule' && (
                            <p>
                                <strong>Proposed rule · {scope(proposal.item_id)?.title ?? 'Whole project'}:</strong>{' '}
                                {proposal.text}
                            </p>
                        )}
                        {proposal?.action === 'archive' && (
                            <small>Before you confirm, move any work you want to keep.</small>
                        )}
                        {!!source.length && (
                            <details>
                                <summary>Source in history</summary>
                                {source.map((h) => (
                                    <p key={h.id}>
                                        <strong>{h.actor}</strong> · {nodeText(h.message)}
                                        <br />
                                        {nodeText(h.reply)}
                                    </p>
                                ))}
                            </details>
                        )}
                        <div className="row">
                            {proposal && (!decision || proposal.action === 'rule') && (
                                <button
                                    className="solid"
                                    onClick={() =>
                                        act({
                                            action: 'resolve',
                                            question_id: q.id,
                                            accept: true,
                                        })
                                    }
                                >
                                    {proposal.action === 'archive'
                                        ? 'Confirm archive'
                                        : proposal.action === 'rule'
                                          ? 'Confirm rule'
                                          : 'Accept'}
                                </button>
                            )}
                            <button className="soft" onClick={() => answer(q)}>
                                Reply
                            </button>
                            <button
                                onClick={() =>
                                    act({
                                        action: 'resolve',
                                        question_id: q.id,
                                        accept: false,
                                    })
                                }
                            >
                                {proposal ? 'Decline' : 'Close'}
                            </button>
                        </div>
                    </article>
                );
            })}
            <div className="row between">
                <h3>Rules · {decisions.length}</h3>
                <button onClick={() => setWriting(!writing)}>
                    <Plus size={15} />
                    Propose rule
                </button>
            </div>
            {writing && <RuleEditor {...{ act, project }} item={item} close={() => setWriting(false)} />}
            {decisions.map((d) => (
                <article key={d.id}>
                    <small>{scope(d.item_id)?.title ?? 'Whole project'}</small>
                    <p>{d.text}</p>
                </article>
            ))}
        </>
    );
}

const date = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' });
const time = new Intl.DateTimeFormat(undefined, { timeStyle: 'short' });

function historyLine(change: string) {
    return nodeText(change)
        .replace(/^Added (concept|task) /, 'Added ')
        .replace(
            /: (planned|in_progress|done) → (planned|in_progress|done)$/,
            (_, from: Item['status'], to: Item['status']) => `: ${statuses[from]} → ${statuses[to]}`,
        );
}

function TimelineEntry({
    entry,
    items,
    act,
    visit,
}: Pick<Props, 'act' | 'visit'> & {
    entry: HistoryEntry;
    items: Map<number, Item>;
}) {
    const [expanded, setExpanded] = useState(false);
    const changes = entry.changes;
    const headline = changes.find((line) => !line.startsWith('Resolved question:')) ?? changes[0];
    const when = new Date(entry.created_at);
    const affected = entry.item_ids.map((id) => items.get(id)).filter((i) => i !== undefined);
    return (
        <li>
            <div className="event-meta">
                <strong>{entry.actor}</strong>
                <time dateTime={entry.created_at} title={when.toLocaleString()}>
                    {time.format(when)}
                </time>
            </div>
            <details onToggle={(e) => setExpanded(e.currentTarget.open)}>
                <summary>
                    <span className="event-title">{headline ? historyLine(headline) : nodeText(entry.reply)}</span>
                    {entry.message && !entry.message.startsWith(headline) && (
                        <span className="event-message">{nodeText(entry.message)}</span>
                    )}
                    <span className="event-toggle">
                        <MessageSquareText size={14} />
                        {expanded ? 'Hide details' : entry.exchange_id ? 'View exchange' : 'View details'}
                        {changes.length > 1 && ` · ${changes.length} changes`}
                        <ChevronRight size={15} />
                    </span>
                </summary>
                {expanded && (
                    <div className="event-body">
                        <div className="event-reply">
                            <strong>Reply</strong>
                            <p>{nodeText(entry.reply)}</p>
                        </div>
                        {changes.length > 1 && (
                            <details>
                                <summary>All changes · {changes.length}</summary>
                                <ol>
                                    {changes.map((change, index) => (
                                        <li key={index}>{historyLine(change)}</li>
                                    ))}
                                </ol>
                            </details>
                        )}
                    </div>
                )}
            </details>
            {affected.length > 1 && (
                <details className="affected-items">
                    <summary>Affected nodes · {affected.length}</summary>
                    {affected.map((i) => (
                        <button key={i.id} className="jump" onClick={() => visit(i.id)}>
                            {i.title}
                            <ArrowUpRight size={15} />
                        </button>
                    ))}
                </details>
            )}
            <div className="row event-actions">
                {affected.length === 1 && (
                    <button onClick={() => visit(affected[0].id)} title={affected[0].title}>
                        Open node
                        <ArrowUpRight size={14} />
                    </button>
                )}
                {entry.undoable && (
                    <button onClick={() => act({ action: 'undo', change_id: entry.id })}>
                        <RotateCcw size={14} />
                        Undo
                    </button>
                )}
            </div>
        </li>
    );
}

function Log({ project, item, act, visit }: Pick<Props, 'project' | 'item' | 'act' | 'visit'>) {
    const [filter, setFilter] = useState(item?.id ?? null);
    const [actor, setActor] = useState('');
    const [search, setSearch] = useState('');
    const items = new Map(project.items.map((i) => [i.id, i]));
    const query = search.trim().toLowerCase();
    const entries = project.history.filter(
        (h) =>
            (!actor || h.actor === actor) &&
            (!filter || h.item_ids.includes(filter)) &&
            (!query ||
                [h.actor, nodeText(h.message), nodeText(h.reply), ...h.changes.map(historyLine)].some((value) =>
                    value.toLowerCase().includes(query),
                ) ||
                h.item_ids.some((id) => {
                    const i = items.get(id);
                    return i && `${reference(project, i)} ${i.title}`.toLowerCase().includes(query);
                })),
    );
    const days = Map.groupBy(entries, (entry) => date.format(new Date(entry.created_at)));
    return (
        <>
            <div className="history-filters">
                <div className="history-search">
                    <Search size={16} />
                    <Input
                        aria-label="Search history"
                        type="search"
                        placeholder="Search history"
                        value={search}
                        onChange={(e) => setSearch(e.target.value)}
                    />
                </div>
                <NodeField project={project} value={filter} change={setFilter} label="Filter" root="All nodes" />
                <Select aria-label="Filter by editor" value={actor} onChange={(e) => setActor(e.target.value)}>
                    <option value="">All editors</option>
                    {[...new Set(project.history.map((h) => h.actor))].map((a) => (
                        <option key={a}>{a}</option>
                    ))}
                </Select>
            </div>
            <div className="row between history-results">
                <small role="status">
                    {entries.length
                        ? `${entries.length} ${entries.length === 1 ? 'entry' : 'entries'}`
                        : 'No matching changes.'}
                </small>
                {(search || actor || filter) && (
                    <button
                        onClick={() => {
                            setSearch('');
                            setActor('');
                            setFilter(null);
                        }}
                    >
                        Clear filters
                    </button>
                )}
            </div>
            {[...days].map(([day, events]) => (
                <section key={day} className="timeline">
                    <h3>{day}</h3>
                    <ol>
                        {events.map((entry) => (
                            <TimelineEntry key={entry.id} {...{ entry, items, act, visit }} />
                        ))}
                    </ol>
                </section>
            ))}
        </>
    );
}

function Team({ project, user, team }: Pick<Props, 'project' | 'user' | 'team'>) {
    const owner = project.owner_id === user.id;
    const [sent, setSent] = useState('');
    const [remove, setRemove] = useState<number | null>(null);
    return (
        <>
            {owner && (
                <form
                    className="editor"
                    onSubmit={async (e) => {
                        e.preventDefault();
                        const form = e.currentTarget;
                        const email = (new FormData(form).get('email') as string).trim();
                        if (await team('invite', { email })) {
                            setSent(email);
                            form.reset();
                        }
                    }}
                >
                    <label>
                        Invite an editor
                        <Input name="email" type="email" placeholder="you@example.com" required />
                    </label>
                    <button type="submit" className="solid">
                        Send invitation
                    </button>
                    {sent && <small role="status">Invitation sent to {sent}.</small>}
                </form>
            )}
            {project.members.map((m) => (
                <article key={m.id}>
                    <strong>{m.name}</strong> · {m.id === project.owner_id ? 'Owner' : 'Editor'}
                    <small>{m.email}</small>
                    {owner &&
                        m.id !== user.id &&
                        (remove === m.id ? (
                            <div className="row">
                                <button className="danger" onClick={() => team('remove', { user_id: m.id })}>
                                    Confirm removal
                                </button>
                                <button onClick={() => setRemove(null)}>Cancel</button>
                            </div>
                        ) : (
                            <button onClick={() => setRemove(m.id)}>Remove access</button>
                        ))}
                </article>
            ))}
        </>
    );
}

export default function Panel(props: Props) {
    const { view, item, busy, close } = props;
    const panel = useRef<HTMLElement>(null);
    useLayoutEffect(() => {
        const el = panel.current;
        (el?.querySelector('input') ?? el?.querySelector('button'))?.focus({
            preventScroll: true,
        });
    }, [view]);
    return (
        <aside className="panel" ref={panel} aria-label={view ?? undefined}>
            <div className="row between">
                <h2>{view === 'Questions' ? 'Questions & rules' : view}</h2>
                <button onClick={close} aria-label="Close panel">
                    <X size={19} />
                </button>
            </div>
            <fieldset className="panel-body" key={item?.id} disabled={busy}>
                {(view === 'Add node' || view === 'Edit node') && <NodeEditor {...props} />}
                {view === 'Edit node' && <Discussion {...props} />}
                {view === 'Links' && item && <Links {...props} item={item} />}
                {view === 'Team' && <Team {...props} />}
                {view === 'History' && <Log {...props} />}
                {view === 'Questions' && <Discussion {...props} item={undefined} />}
            </fieldset>
        </aside>
    );
}
