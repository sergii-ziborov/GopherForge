// Existing articles keep their three-image layout. Longer guides can place
// additional figures at named sections without relying on shifting indices.
export const newsDetailSection: Record<string, string> = {
  unicodefield: "a-tiny-substring-can-keep-a-large-allocation-reachable",
  mongocursor: "transaction-callbacks-may-execute-again",
  iterflow: "pull-when-two-sequences-must-advance-together",
  routerfit: "one-table-driven-httptest-suite-for-three-routers",
  sqliteflow: "a-busy-timeout-helps-only-before-a-transaction-reads",
  interviewroom: "the-example-task-a-token-bucket-with-an-injected-clock",
  dronelink: "resynchronising-after-garbage-and-split-reads",
  sqliteschema: "views-and-triggers-that-name-the-table",
  gocontainer: "derive-gomemlimit-from-memory-max-and-leave-headroom",
  reconciler: "finalizers-guard-what-lives-outside-the-cluster",
  websafe: "confine-file-access-with-os-root",
};

export const newsDetailCaptions: Record<string, string> = {
  iterflow:
    "iter.Pull lets one consumer advance two sequences in step; deferring stop lets both sources finish and run their cleanup.",
  routerfit: "One shared suite holds three routers to the same API contract.",
  sqliteflow:
    "A transaction that asks for the write lock before reading can wait out a busy timeout; one that already read a now-stale snapshot has to start again.",
  interviewroom:
    "A token bucket holds at most burst tokens and gains one per interval; the task's tests make each of those rules observable.",
  websafe:
    "os.Root follows links that stay inside the directory and refuses the ones that lead out, whether the name uses ../ or a symbolic link.",
  reconciler:
    "A finalizer keeps the Website in place until its DNS record outside the cluster is gone; only then is the finalizer removed and the object deleted.",
  gocontainer:
    "Derive the soft memory limit from the container's hard limit and keep headroom for memory the Go runtime does not manage.",
  sqliteschema:
    "A rebuild drops the table's own indexes and triggers with it; the migration has to put each one back and keep the AUTOINCREMENT counter where it was.",
  dronelink:
    "When a candidate frame fails a check, the parser drops only its start byte and keeps scanning, so the intact frames behind it are still found.",
  mongocursor:
    "A conceptual counterexample: repeating a transaction callback can repeat an independent external effect. The database transaction does not make those external calls atomic; see the separate delivery-boundary discussion.",
};

export const newsExtraFigures: Record<
  string,
  {
    suffix: string;
    afterSection: string;
    caption: string;
    /** A real capture of the site, captioned as such rather than as AI art. */
    screenshot?: boolean;
  }[]
> = {
  interviewroom: [
    {
      suffix: "screenshot",
      afterSection: "open-an-encrypted-room-and-share-the-right-link",
      caption:
        "The example task in the GopherForge web Playground: starter.go in the editor and the first Test run failing, as designed, before the candidate writes Allow.",
      screenshot: true,
    },
  ],

  unicodefield: [
    {
      suffix: "normalization",
      afterSection: "canonical-equivalence-does-not-mean-the-bytes-match",
      caption:
        "Canonical equivalence can join different representations under an explicit policy. Visual lookalikes do not automatically become equivalent. Conceptual illustration, not a complete normalization or security algorithm.",
    },
    {
      suffix: "stream",
      afterSection: "network-chunks-are-not-utf-8-boundaries",
      caption:
        "A decoder carries an incomplete sequence across chunks and checks it at the actual end of input. Transport boundaries do not define code-point boundaries. Conceptual illustration; see the tested reader below.",
    },
  ],
};

export const newsImageSuffixes = (prefix: string) => [
  "hero",
  "detail",
  "infographic",
  ...(newsExtraFigures[prefix] ?? []).map((f) => f.suffix),
];
