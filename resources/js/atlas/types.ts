export type Status = 'planned' | 'in_progress' | 'done';
export type Member = { id: number; name: string; email: string };
export const palettes = {
    chalk: 'Chalk',
    catppuccin: 'Catppuccin',
    nord: 'Nord',
    gruvbox: 'Gruvbox',
    solarized: 'Solarized',
    'rose-pine': 'Rosé Pine',
};
export type Palette = keyof typeof palettes;
export type ProjectSummary = { id: number; name: string; key: string };
export type Item = {
    id: number;
    number: number;
    parent_id: number | null;
    title: string;
    description: string;
    status: Status;
    links: { label: string; url: string }[];
    related_ids: number[];
};
export type Decision = { id: number; item_id: number | null; text: string };
export type Question = Decision & {
    proposal: Operation | null;
    decision_id: number | null;
    exchange_id: number | null;
};
export type HistoryEntry = {
    id: number;
    actor: string;
    message: string;
    reply: string;
    item_ids: number[];
    exchange_id: number | null;
    undoable: boolean;
    created_at: string;
    changes: string[];
};
export type Project = ProjectSummary & {
    owner_id: number;
    version: number;
    items: Item[];
    decisions: Decision[];
    questions: Question[];
    history: HistoryEntry[];
    members: Member[];
};
export type Receipt = {
    message: string;
    item_ids: number[];
    change_id: number | null;
    exchange_id: number | null;
};
export type Operation =
    | ({ action: 'add' } & Pick<Item, 'title' | 'description' | 'parent_id'>)
    | { action: 'edit'; item_id: number; title: string; description: string }
    | { action: 'move'; item_id: number; parent_id: number | null }
    | { action: 'status'; item_id: number; status: Status }
    | { action: 'relate'; item_id: number; related_id: number }
    | { action: 'link'; item_id: number; label: string; url: string }
    | { action: 'archive'; item_id: number }
    | {
          action: 'rule';
          item_id: number | null;
          text: string;
          decision_id?: number | null;
      }
    | { action: 'resolve'; question_id: number; accept: boolean }
    | { action: 'undo'; change_id: number };
export type AtlasProps = {
    auth: { user: (Member & { palette: Palette }) | null };
    projects: ProjectSummary[];
    project: Project | null;
    focus: number | null;
    login_error: string | null;
};
