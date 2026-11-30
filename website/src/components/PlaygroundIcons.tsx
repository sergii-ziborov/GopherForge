// Small line icons for the Playground, drawn on a 16-unit grid so they match
// at every size. Decorative: the buttons that carry them have their own names.
type Props = { className?: string };
const Svg = ({
  children,
  className,
}: Props & { children: React.ReactNode }) => (
  <svg
    className={"pg-icon " + (className ?? "")}
    viewBox="0 0 16 16"
    width="16"
    height="16"
    fill="none"
    stroke="currentColor"
    strokeWidth="1.4"
    strokeLinecap="round"
    strokeLinejoin="round"
    aria-hidden="true"
    focusable="false"
  >
    {children}
  </svg>
);
export const PlayIcon = (p: Props) => (
  <Svg {...p}>
    <path d="M5 3.2v9.6L12.6 8z" fill="currentColor" stroke="none" />
  </Svg>
);
export const StopIcon = (p: Props) => (
  <Svg {...p}>
    <rect
      x="4"
      y="4"
      width="8"
      height="8"
      rx="1.2"
      fill="currentColor"
      stroke="none"
    />
  </Svg>
);
export const TestIcon = (p: Props) => (
  <Svg {...p}>
    <path d="M6 2h4M6.8 2v4.2L3.4 12.3A1.2 1.2 0 0 0 4.5 14h7a1.2 1.2 0 0 0 1.1-1.7L9.2 6.2V2" />
    <path d="M5 10h6" />
  </Svg>
);
export const DebugIcon = (p: Props) => (
  <Svg {...p}>
    <rect x="5" y="5" width="6" height="8" rx="3" />
    <path d="M6 5.2a2 2 0 0 1 4 0M8 8v5M2.5 8.5H5M11 8.5h2.5M3 5l2 1.5M13 5l-2 1.5M3 13l2-1.5M13 13l-2-1.5" />
  </Svg>
);
export const FormatIcon = (p: Props) => (
  <Svg {...p}>
    <path d="M2.5 3.5h11M5 6.5h8.5M5 9.5h8.5M2.5 12.5h11" />
  </Svg>
);
export const MoreIcon = (p: Props) => (
  <Svg {...p}>
    <circle cx="3.5" cy="8" r="1" fill="currentColor" stroke="none" />
    <circle cx="8" cy="8" r="1" fill="currentColor" stroke="none" />
    <circle cx="12.5" cy="8" r="1" fill="currentColor" stroke="none" />
  </Svg>
);
export const ShareIcon = (p: Props) => (
  <Svg {...p}>
    <circle cx="6" cy="5.5" r="2.3" />
    <path d="M2 13.5c.4-2.4 2-3.8 4-3.8s3.6 1.4 4 3.8M11 4v4M9 6h4" />
  </Svg>
);
export const SidebarIcon = (p: Props) => (
  <Svg {...p}>
    <rect x="2" y="2.5" width="12" height="11" rx="2" />
    <path d="M6.2 2.5v11" />
  </Svg>
);
export const FilePlusIcon = (p: Props) => (
  <Svg {...p}>
    <path d="M9 1.8H4.5A1.5 1.5 0 0 0 3 3.3v9.4a1.5 1.5 0 0 0 1.5 1.5h7a1.5 1.5 0 0 0 1.5-1.5V5.8z" />
    <path d="M9 1.8v4h4M8 8.2v4M6 10.2h4" />
  </Svg>
);
export const FolderPlusIcon = (p: Props) => (
  <Svg {...p}>
    <path d="M1.8 4.3A1.3 1.3 0 0 1 3.1 3h3l1.4 1.6h5.4a1.3 1.3 0 0 1 1.3 1.3v6a1.3 1.3 0 0 1-1.3 1.3H3.1a1.3 1.3 0 0 1-1.3-1.3z" />
    <path d="M8 7.3v3.6M6.2 9.1h3.6" />
  </Svg>
);
export const PackageIcon = (p: Props) => (
  <Svg {...p}>
    <path d="M8 1.8 13.5 4.6v6.8L8 14.2l-5.5-2.8V4.6z" />
    <path d="M2.6 4.7 8 7.4l5.4-2.7M8 7.4v6.7M5.3 3.2l5.4 2.8" />
  </Svg>
);
export const FolderIcon = ({ open, ...p }: Props & { open?: boolean }) => (
  <Svg {...p}>
    {open ? (
      <path d="M1.8 12V4.3A1.3 1.3 0 0 1 3.1 3h3l1.4 1.6h4.6a1.3 1.3 0 0 1 1.3 1.3v.9M1.8 12l1.7-4.6a1.3 1.3 0 0 1 1.2-.8h9a.8.8 0 0 1 .8 1.1L13 12.2a1.3 1.3 0 0 1-1.2.8H2.6a.8.8 0 0 1-.8-1z" />
    ) : (
      <path d="M1.8 4.3A1.3 1.3 0 0 1 3.1 3h3l1.4 1.6h5.4a1.3 1.3 0 0 1 1.3 1.3v6a1.3 1.3 0 0 1-1.3 1.3H3.1a1.3 1.3 0 0 1-1.3-1.3z" />
    )}
  </Svg>
);
export const ChevronIcon = (p: Props) => (
  <Svg {...p}>
    <path d="m6 4 4 4-4 4" />
  </Svg>
);
export const GoFileIcon = (p: Props) => (
  <Svg {...p}>
    <path d="m5.5 5-3 3 3 3M10.5 5l3 3-3 3" />
  </Svg>
);
export const TestFileIcon = (p: Props) => (
  <Svg {...p}>
    <circle cx="8" cy="8" r="5.8" />
    <path d="m5.4 8.2 1.8 1.8 3.5-3.7" />
  </Svg>
);
export const ModFileIcon = (p: Props) => (
  <Svg {...p}>
    <path d="M3 4h10M3 8h10M3 12h6" />
  </Svg>
);
export const TextFileIcon = (p: Props) => (
  <Svg {...p}>
    <path d="M9 1.8H4.5A1.5 1.5 0 0 0 3 3.3v9.4a1.5 1.5 0 0 0 1.5 1.5h7a1.5 1.5 0 0 0 1.5-1.5V5.8z" />
    <path d="M9 1.8v4h4" />
  </Svg>
);
export const CloseIcon = (p: Props) => (
  <Svg {...p}>
    <path d="m4.5 4.5 7 7M11.5 4.5l-7 7" />
  </Svg>
);
export const SearchIcon = (p: Props) => (
  <Svg {...p}>
    <circle cx="7" cy="7" r="4.2" />
    <path d="m10.2 10.2 3.3 3.3" />
  </Svg>
);
export const DatabaseIcon = (p: Props) => (
  <Svg {...p}>
    <ellipse cx="8" cy="3.8" rx="5" ry="1.8" />
    <path d="M3 3.8v8.4c0 1 2.2 1.8 5 1.8s5-.8 5-1.8V3.8" />
    <path d="M3 8c0 1 2.2 1.8 5 1.8S13 9 13 8" />
  </Svg>
);
export const DatabasePlusIcon = (p: Props) => (
  <Svg {...p}>
    <ellipse cx="7" cy="3.8" rx="4.6" ry="1.7" />
    <path d="M2.4 3.8v7.8c0 .9 1.8 1.6 4.2 1.7" />
    <path d="M11.6 3.8V8" />
    <path d="M2.4 7.7c0 .9 2 1.7 4.6 1.7" />
    <path d="M12.2 10v4.4M10 12.2h4.4" />
  </Svg>
);
export const TableIcon = (p: Props) => (
  <Svg {...p}>
    <rect x="2.5" y="3" width="11" height="10" rx="1.4" />
    <path d="M2.5 6.4h11M6.3 6.4V13" />
  </Svg>
);
export const ViewIcon = (p: Props) => (
  <Svg {...p}>
    <path d="M1.8 8s2.2-4 6.2-4 6.2 4 6.2 4-2.2 4-6.2 4-6.2-4-6.2-4z" />
    <circle cx="8" cy="8" r="1.8" />
  </Svg>
);
export const PlusIcon = (p: Props) => (
  <Svg {...p}>
    <path d="M8 3.2v9.6M3.2 8h9.6" />
  </Svg>
);
export const TrashIcon = (p: Props) => (
  <Svg {...p}>
    <path d="M3 4.4h10M6.4 4.4V3h3.2v1.4M4.4 4.4l.6 8.6h6l.6-8.6" />
  </Svg>
);
export const GearIcon = (p: Props) => (
  <Svg {...p}>
    <circle cx="8" cy="8" r="2.1" />
    <path d="M8 1.8v1.8M8 12.4v1.8M1.8 8h1.8M12.4 8h1.8M3.6 3.6l1.3 1.3M11.1 11.1l1.3 1.3M3.6 12.4l1.3-1.3M11.1 4.9l1.3-1.3" />
  </Svg>
);
export function FileIcon({
  path,
  database,
}: {
  path: string;
  database?: boolean;
}) {
  if (database) return <DatabaseIcon className="pg-icon-db" />;
  if (path.endsWith("_test.go"))
    return <TestFileIcon className="pg-icon-test" />;
  if (path.endsWith(".go")) return <GoFileIcon className="pg-icon-go" />;
  if (/(^|\/)go\.(mod|sum|work)$/.test(path))
    return <ModFileIcon className="pg-icon-mod" />;
  return <TextFileIcon className="pg-icon-text" />;
}
