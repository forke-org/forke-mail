/** @copyright (c) 2026 Forke Inc. (https://www.forke.space/) */
import Head from 'next/head';
import { ArrowDown, ArrowUpRight, Cable, Cloud, Code2, Layers3, Mail, Radio } from 'lucide-react';
import PublicPricing, { fallbackPlans } from '../components/PublicPricing';
import { GeistMono } from 'geist/font/mono';
import Logo from '../components/Logo';
import Footer from '../components/forke-site/Footer';
import { HeroNav, StickyNav } from '../components/forke-site/Navbar';
import { BlurWords, WaitlistButton, GhostButton, useInView } from '../components/forke-site/primitives';
import GradientASCII from '../components/forke-site/GradientASCII';
import HeroFrame from '../components/forke-site/HeroFrame';
import MailVideo from '../components/forke-site/MailVideo';

const site = 'https://www.forke.space';
const canonical = 'https://mail.forke.space/';
const team = fallbackPlans.find(plan => plan.id === 'pro')!;
const access = '/login/?access=1';
const docs = site + '/docs/forke-mail';
const description = 'Forke Mail is an email platform for developers and AI agents. Send transactional email and broadcasts through HTTP or SMTP, and manage delivery from one workspace.';
const sample = `curl https://mail.forke.space/api/transactional \\
  -H "Authorization: Bearer $FORKE_MAIL_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{
    "to": "ada@example.com",
    "from_address": "hello@example.com",
    "subject": "Welcome aboard",
    "text": "Your workspace is ready."
  }'`;

const stages = [
  { title: 'Your app', detail: 'HTTP API · SMTP · CLI · MCP', icon: Code2 },
  { title: 'Forke Mail', detail: 'Verify domains · Queue and route', icon: Layers3 },
  { title: 'Amazon SES', detail: 'Send to recipient mail servers', icon: Cloud },
  { title: 'Your workspace', detail: 'Deliveries · Events · Webhooks', icon: Radio },
];
const features = [
  { title: 'Transactional email', detail: 'Send login codes, receipts and product alerts through the HTTP API or SMTP.', icon: Mail },
  { title: 'Broadcasts and workflows', detail: 'Build audiences, reuse templates and trigger sequences from application events.', icon: Layers3 },
  { title: 'Delivery visibility', detail: 'Inspect deliveries, track bounces and complaints, and receive signed webhooks.', icon: Radio },
  { title: 'Tools for coding agents', detail: 'Connect over MCP or use the CLI. Exercise API calls in test mode before sending live.', icon: Cable },
];

const ember = ['#0d0503', '#3a1404', '#a03a02', '#FF7A00', '#FFA347', '#FFD9A8'];

function MailHero() {
  const [ref, inView] = useInView<HTMLDivElement>();
  return <HeroFrame>
    <GradientASCII className="!absolute inset-0 -z-10" colors={ember} shape="horizon" flipY
      characters=" .:-=+*x#%@" cellSize={15} density={0.85} glyphOpacity={0.9} glow={0.45}
      flicker={0.25} softness={0.75} scale={1} flow={0.6} speed={0.9} gradientOpacity={0.85}
      grain={0.07} scrambleRadius={0.09} clickEffect="wave" fontFamily={GeistMono.style.fontFamily} />
    <div aria-hidden className="pointer-events-none absolute inset-x-0 top-0 -z-10 h-[45%] bg-linear-to-b from-[#0b0604]/85 to-transparent" />
    <HeroNav />
    <header className="mail-hero-copy relative mx-auto max-w-[880px] px-6 text-center">
      <Logo size="lg" className="animate-mail-rise" />
      <h1 className="mt-6 text-[42px] font-medium leading-[1.03] tracking-[-0.045em] sm:text-[66px]">
        <BlurWords text="Email for developers." className="block text-white" />
        <BlurWords text="From first send to scale." className="block text-white/55" delay={180} />
      </h1>
      <p className="animate-mail-rise mx-auto mt-6 max-w-[480px] text-base leading-7 text-white/65" style={{ animationDelay: '340ms' }}>Send transactional email, build broadcasts, and automate workflows through one API or SMTP.</p>
      <div className="animate-mail-rise mt-8 flex flex-wrap justify-center gap-3" style={{ animationDelay: '420ms' }}>
        <WaitlistButton />
        <GhostButton href="#pricing">View pricing <ArrowDown size={15} /></GhostButton>
      </div>
    </header>
    <div ref={ref} className="mail-product-film animate-mail-rise relative mx-auto overflow-hidden rounded-t-xl border border-white/15 bg-[#151414]" style={{ animationDelay: '520ms' }}>
      <MailVideo active={inView} />
    </div>
  </HeroFrame>;
}

export default function MailHome() {
  return <div className="mail-public" id="top">
    <Head>
      <title>Forke Mail — Email API, SMTP and Broadcasts</title>
      <meta name="description" content={description} />
      <link rel="canonical" href={canonical} />
      <meta property="og:url" content={canonical} />
      <meta property="og:title" content="Forke Mail — Email API, SMTP and Broadcasts" />
      <meta property="og:description" content={description} />
    </Head>
    <StickyNav />
    <main>
      <MailHero />
      <div className="mail-rail mail-inpage"><a href="#architecture">Architecture</a><a href="#features">Features</a><a href="#pricing">Pricing</a><a href="#comparison">Compare</a></div>
      <section id="architecture" className="mail-rail mail-section">
        <h2 className="mail-section-title">Follow an email from send to delivery.</h2>
        <p className="mail-section-copy">Submit a message to Forke Mail. Amazon SES handles delivery, and feedback returns to your workspace for inspection and webhook delivery.</p>
        <ol className="mail-diagram" aria-label="Email delivery flow">{stages.map(({title, detail, icon: Icon}) => <li key={title}><div className="mail-model" aria-hidden="true"><div className="mail-model-base" /><div className="mail-model-top"><Icon size={30} strokeWidth={1.35} /></div></div><strong>{title}</strong><span>{detail}</span></li>)}</ol>
      </section>
      <section id="features" className="mail-rail mail-section">
        <h2 className="mail-section-title">The tools behind every send.</h2>
        <div className="mail-features">{features.map(({title, detail, icon: Icon}) => <article key={title}><Icon size={22} strokeWidth={1.5} /><h3>{title}</h3><p>{detail}</p></article>)}</div>
      </section>
      <section className="mail-rail mail-section mail-developer">
        <div><h2 className="mail-section-title">Send from the tools you use.</h2><p className="mail-section-copy">Use HTTP or SMTP from your app, the CLI from your terminal, or connect a coding agent over MCP.</p></div>
        <div className="mail-code"><div><Code2 size={16} /> Send an email <span>HTTP API</span></div><pre><code>{sample}</code></pre><a href={docs}>Read the documentation <ArrowUpRight size={13} /></a></div>
      </section>
      <PublicPricing />
      <section id="comparison" className="mail-rail mail-section">
        <h2 className="mail-section-title">Compare published plans.</h2>
        <p className="mail-section-copy">Selected monthly USD plans and included volumes, checked December 2026. Each plan has its own limits and feature set.</p>
        <table className="mail-comparison"><thead><tr><th scope="col">Plan</th><th scope="col">Monthly price</th><th scope="col">Emails per month</th></tr></thead><tbody>
          <tr><th scope="row"><a href="#pricing">Forke Mail Team</a></th><td>{'$' + team.monthly_usd_cents / 100}</td><td>{team.monthly_emails.toLocaleString('en-US')}</td></tr>
          <tr><th scope="row"><a href="https://resend.com/pricing">Resend Pro</a></th><td>$20</td><td>50,000</td></tr>
          <tr><th scope="row"><a href="https://postmarkapp.com/pricing">Postmark Basic</a></th><td>$15</td><td>10,000</td></tr>
        </tbody></table>
      </section>
      <section className="mail-rail mail-end"><h2 className="mail-section-title">Build your first send.</h2><a className="mail-button mail-primary" href={access}>Request early access <ArrowUpRight size={15} /></a></section>
    </main>
    <Footer />
  </div>;
}
