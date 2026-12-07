/**
 * @fileoverview Forke Platform
 * @copyright (c) 2026 Forke Inc. (https://www.forke.space/)
 *
 * Source-Available License (Non-Commercial / Fair Source).
 * This source code is open for inspection, learning, and personal development.
 * Commercial use, hosting, or resale as a paid service without an explicit
 * commercial license from Forke Inc. is strictly prohibited.
 */

import { GeistMono } from 'geist/font/mono';
import { GeistSans } from 'geist/font/sans';
import type { AppProps } from 'next/app';
import Head from 'next/head';
import { useRouter } from 'next/router';
import { useEffect, useState, type ReactNode } from 'react';
import ForkyLoader, { useLoaderMinimum } from '../components/ForkyLoader';
import Layout from '../components/Layout';
import { ConfirmProvider } from '../components/Modal';
import UpgradeModal from '../components/UpgradeModal';
import { SessionProvider, useSession } from '../lib/session';
import { ToastProvider } from '../lib/toast';
import '../styles/globals.css';
import '../styles/public-mail.css';

const publicPaths = ['/login', '/welcome'];
const fullScreenPaths = ['/setup'];

function returnTo(): string | null {
  if (typeof window === 'undefined') return null;
  const next = new URLSearchParams(window.location.search).get('next') || '';
  return /^\/(oauth\/authorize\?|approve\/[0-9a-f-]+$)/.test(next) ? next : null;
}

function Shell({ Component, pageProps }: AppProps) {
  const { status } = useSession();
  const router = useRouter();
  const isPublic = publicPaths.includes(router.pathname);

  const isLanding = router.pathname === '/';

  useEffect(() => {
    if (isLanding) return;
    if (status === 'signedOut' && !isPublic) router.replace('/login/');
    if (status === 'signedIn' && isPublic) {
      const next = returnTo();
      if (next) window.location.replace(next);
      else router.replace('/dashboard/');
    }
  }, [status, isLanding, isPublic, router]);

  const minimum = useLoaderMinimum();
  const [gate, setGate] = useState(true);
  const redirecting = (status === 'signedOut' && !isPublic) || (status === 'signedIn' && isPublic);
  const ready = status !== 'loading' && !redirecting;

  if (isLanding) return <Component {...pageProps} />;

  // What the page shows once the session is known. Kept separate from the loader so the
  // loader always sits at the same spot in the tree: if it moved between branches, React
  // would remount it mid-drawing and the animation would jump back to the start.
  let content: ReactNode = null;
  if (ready && isPublic) content = <Component {...pageProps} />;
  if (ready && !isPublic && fullScreenPaths.includes(router.pathname)) content = <Component {...pageProps} />;
  else if (ready && !isPublic)
    content = (
      <Layout>
        <Component {...pageProps} />
        <UpgradeModal />
      </Layout>
    );

  return (
    <>
      {content}
      {gate ? <ForkyLoader fullScreen exiting={ready && minimum} onExited={() => setGate(false)} /> : null}
    </>
  );
}

export default function App(props: AppProps) {
  return (
    <div className={`${GeistSans.variable} ${GeistMono.variable} font-sans`}>
      <Head>
        <title>Forke Mail</title>
        {props.router.pathname !== '/' && <meta name="robots" content="noindex, follow" />}
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <meta name="description" content="Forke Mail: email API, broadcasts, templates and workflows on Amazon SES, with an MCP server and CLI for AI agents." />
        <meta property="og:title" content="Forke Mail" />
        <meta property="og:description" content="Email API, broadcasts and workflows for developers and AI agents." />
        <meta property="og:image" content="https://status.forke.space/og.png" />
        <link rel="alternate" type="text/plain" href="/llms.txt" title="llms.txt" />
      </Head>
      {props.router.pathname === '/' ? <props.Component {...props.pageProps} /> : <ToastProvider>
        <SessionProvider>
          <ConfirmProvider>
            <Shell {...props} />
          </ConfirmProvider>
        </SessionProvider>
      </ToastProvider>}
    </div>
  );
}
