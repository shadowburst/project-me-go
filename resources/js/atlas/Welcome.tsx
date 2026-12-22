import { ArrowRight, Mail, MailCheck, Orbit } from 'lucide-react';
import { useState } from 'react';
import { Input, Textarea } from './Fields';
import projection from './projection.svg';

export function Brand() {
    return (
        <span className="brand">
            <svg aria-hidden="true" viewBox="0 0 40 40" width="38" height="36" fill="currentColor">
                <path
                    fillRule="evenodd"
                    d="M1 29C3 10 18 4 39 11 37 30 22 36 1 29ZM20 11C19 17 17 19 10 20 17 21 19 23 20 29 21 23 23 21 30 20 23 19 21 17 20 11Z"
                />
                <circle cx="32" cy="4" r="3.5" fill="#ed7453" />
            </svg>
            Project Me
        </span>
    );
}

export default function Welcome({
    signedIn,
    busy,
    error,
    submit,
    example,
}: {
    signedIn: boolean;
    busy: boolean;
    error: string;
    submit: (value: string) => Promise<boolean>;
    example: () => void;
}) {
    const [sent, setSent] = useState('');
    return (
        <div className="welcome">
            <section>
                {sent ? (
                    <div role="status">
                        <MailCheck size={42} />
                        <h1>
                            Check your <em>inbox.</em>
                        </h1>
                        <p>
                            Open the single-use link we sent to <strong>{sent}</strong> to sign in.
                        </p>
                        <button className="soft" onClick={() => setSent('')}>
                            Use another email
                        </button>
                    </div>
                ) : (
                    <>
                        <h1>
                            {signedIn ? (
                                <>
                                    What’s your
                                    <br />
                                    <em>idea?</em>
                                </>
                            ) : (
                                <>
                                    See your idea
                                    <br />
                                    <em>take shape.</em>
                                </>
                            )}
                        </h1>
                        <p>
                            {signedIn
                                ? 'Tell us what you want to make. We’ll suggest the first steps and questions to explore.'
                                : 'Describe a project in a few words. Explore what it could become, one idea at a time.'}
                        </p>
                        <form
                            onSubmit={async (e) => {
                                e.preventDefault();
                                const value = (new FormData(e.currentTarget).get('value') as string).trim();
                                if ((await submit(value)) && !signedIn) setSent(value);
                            }}
                        >
                            {signedIn ? (
                                <label>
                                    Project brief
                                    <Textarea
                                        name="value"
                                        required
                                        rows={5}
                                        placeholder="I’m planning a neighborhood market. We need to find a venue, invite vendors, and design posters…"
                                    />
                                </label>
                            ) : (
                                <label>
                                    Email address
                                    <span className="email">
                                        <Mail size={19} />
                                        <Input
                                            name="value"
                                            type="email"
                                            placeholder="you@example.com"
                                            autoComplete="email"
                                            required
                                        />
                                    </span>
                                </label>
                            )}
                            <button className="solid" disabled={busy}>
                                {signedIn
                                    ? busy
                                        ? 'Drawing your map…'
                                        : 'Create project map'
                                    : busy
                                      ? 'Sending…'
                                      : 'Send sign-in link'}
                                <ArrowRight size={20} />
                            </button>
                            {error && <p role="alert">{error}</p>}
                            {signedIn && (
                                <button className="example" type="button" disabled={busy} onClick={example}>
                                    <Orbit size={17} />
                                    Explore a Project Me example
                                </button>
                            )}
                            {!signedIn && <small>We’ll email you a one-time link. No password needed.</small>}
                        </form>
                    </>
                )}
            </section>
            <figure aria-hidden="true">
                <img src={projection} alt="" width="760" height="680" />
            </figure>
        </div>
    );
}
