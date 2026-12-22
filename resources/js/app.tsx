import '../css/app.css';
import { createInertiaApp } from '@inertiajs/react';
import { configureEcho } from '@laravel/echo-react';
import { csrfHeaders } from './atlas/client';

if (!import.meta.env.SSR && import.meta.env.VITE_REVERB_APP_KEY) {
    configureEcho({ broadcaster: 'reverb', auth: { headers: csrfHeaders() } });
}

void createInertiaApp({
    title: (title) => (title ? `${title} - Project Me` : 'Project Me'),
    progress: {
        color: '#5542bc',
    },
});
