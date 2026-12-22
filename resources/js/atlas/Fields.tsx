import { ChevronDown } from 'lucide-react';
import type { ComponentProps } from 'react';
import './fields.css';

export function Input(props: ComponentProps<'input'>) {
    return <input data-slot="input" {...props} />;
}

export function Textarea(props: ComponentProps<'textarea'>) {
    return <textarea data-slot="textarea" {...props} />;
}

export function Select(props: ComponentProps<'select'>) {
    return (
        <span className="atlas-select">
            <select data-slot="select" {...props} />
            {!props.multiple && !(Number(props.size) > 1) && <ChevronDown size={17} aria-hidden="true" />}
        </span>
    );
}
