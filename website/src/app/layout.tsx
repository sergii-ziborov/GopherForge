import { HolidayControls } from "./holiday";
import type { Metadata } from "next";
import Link from "next/link";
import Image from "next/image";
import { appStore, github, teachingCount } from "@/lib/course";
import "./globals.css";
export const metadata: Metadata = {
  metadataBase: new URL("https://gopherforge.app"),
  title: {
    default: "GopherForge — Golang Compiler & Go IDE for iPhone, iPad & Web",
    template: "%s — GopherForge",
  },
  description: `Golang compiler and Go IDE: run Go in your browser or offline on iPhone and iPad. Learn with ${teachingCount} Go lessons, practice interviews and collaborate through encrypted rooms and GopherForge MCP.`,
  alternates: {
    canonical: "/",
    types: { "application/rss+xml": "/news/rss.xml" },
  },
  openGraph: {
    title: "GopherForge — Golang Compiler & Go IDE for iPhone, iPad & Web",
    description:
      "A local Golang compiler and Go IDE, free online Go playground, practical Go lessons and encrypted collaboration with your AI agent.",
    url: "/",
    siteName: "GopherForge",
    type: "website",
    locale: "en_US",
    images: [
      {
        url: "/opengraph-image",
        width: 1200,
        height: 630,
        alt: "GopherForge — Go on iPhone, iPad and the web",
      },
    ],
  },
  twitter: { card: "summary_large_image" },
  robots: {
    index: true,
    follow: true,
    googleBot: {
      index: true,
      follow: true,
      "max-image-preview": "large",
      "max-snippet": -1,
      "max-video-preview": -1,
    },
  },
};
export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html suppressHydrationWarning lang="en" data-scroll-behavior="smooth">
      <head>
        <link rel="stylesheet" href="/seasonal/season-2027.css" />
        <script src="/seasonal/season-2027.js" />
      </head>
      <body>
        <a className="skip" href="#main">
          Skip to content
        </a>
        <header className="site-header season-header">
          <Link href="/" className="brand">
            <Image
              className="brand-mark"
              src="/images/app-icon.png"
              width={40}
              height={40}
              alt=""
              priority
            />
            <span>
              GopherForge<small>A WORKBENCH FOR GO</small>
            </span>
          </Link>
          <nav aria-label="Main">
            <Link href="/learn">Learn Go</Link>
            <Link href="/courses">Courses</Link>
            <Link href="/practice">Practice</Link>
            <Link href="/interview">Interview</Link>
            <Link href="/news">News</Link>
            <Link href="/guide">App guide</Link>
            <a href="/playground">Playground</a>
            <a href="/terminal">Terminal</a>
            <Link href="/updates">Updates</Link>
            <a className="nav-app" href={appStore}>
              Get the app <span aria-hidden="true">↗</span>
            </a>
          </nav>
          <HolidayControls />
        </header>
        <main id="main">{children}</main>
        <footer className="footer">
          <div>
            <Link className="footer-brand" href="/">
              GopherForge<span>Build something you understand.</span>
            </Link>
            <p>
              A native Go workbench and a practical learning library.
              <br />
              Independent of Google and the Go project.
            </p>
          </div>
          <div>
            <h2>Explore</h2>
            <Link href="/learn">Course</Link>
            <Link href="/courses">Dedicated courses</Link>
            <Link href="/practice">Practice & Review</Link>
            <Link href="/templates">Project templates</Link>
            <Link href="/terminal">DevOps terminal</Link>
            <Link href="/interview">Interview</Link>
            <Link href="/news">News</Link>
            <Link href="/blog">Field notes</Link>
            <Link href="/news/feed">Community feed</Link>
            <Link href="/news/rss.xml">News RSS</Link>
            <Link href="/updates">Version history</Link>
            <a href={github}>GitHub</a>
          </div>
          <div>
            <h2>Help & details</h2>
            <Link href="/guide">App guide</Link>
            <Link href="/downloads">Course downloads</Link>
            <Link href="/guide/mcp">MCP & AI collaboration</Link>
            <Link href="/support">Support</Link>
            <Link href="/support#package-limits">Package limits</Link>
            <Link href="/privacy">Privacy</Link>
            <Link href="/terms">Terms</Link>
          </div>
          <p className="copyright">
            © {new Date().getFullYear()} Serhii Ziborov. Native app: one-time
            paid purchase. Web lessons: freely readable without an account.
          </p>
          <div><HolidayControls /><a href={appStore}>App Store</a></div>
        </footer>
      </body>
    </html>
  );
}
