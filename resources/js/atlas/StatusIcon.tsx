import { Circle, CircleCheck, Contrast } from 'lucide-react';
import type { Status } from './types';

export const statuses = {
    planned: 'Planned',
    in_progress: 'In progress',
    done: 'Done',
};

const icons = {
    planned: Circle,
    in_progress: Contrast,
    done: CircleCheck,
};

export function StatusIcon({ status }: { status: Status }) {
    const Icon = icons[status];
    return (
        <span className={`status-icon ${status}`} title={statuses[status]}>
            <Icon aria-hidden="true" />
        </span>
    );
}
