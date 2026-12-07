/**
 * Knowledge text is never Markdown: Go such as *T or Zero[int]() must stay
 * literal. Only `backticked` spans are shown as code; an unmatched backtick
 * stays an ordinary character. React escapes everything else.
 */
export function InlineCode({ text }: { text: string }) {
  const parts = text.split("`");
  if (parts.length < 3) return <>{text}</>;
  if (parts.length % 2 === 0) parts.splice(-2, 2, `${parts.at(-2)}\`${parts.at(-1)}`);
  return <>{parts.map((part, index) => (index % 2 ? <code key={index}>{part}</code> : part))}</>;
}

/** The same text for places that take a plain string (labels, live status). */
export const plainText = (text: string) => text.replaceAll("`", "");
