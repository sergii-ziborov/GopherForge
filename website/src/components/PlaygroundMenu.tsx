"use client";
import { useEffect, useLayoutEffect, useRef, useState } from "react";

export type MenuItem =
  | {
      label: string;
      onSelect: () => void;
      disabled?: boolean;
      hint?: string;
      danger?: boolean;
      checked?: boolean;
    }
  | "separator";

export type MenuPlacement = { x: number; y: number; align?: "start" | "end" };

/**
 * A menu that floats above everything, so a sidebar or a panel never clips
 * it. It closes on a click elsewhere, Escape, Tab, scrolling or resizing, and
 * Escape hands focus back to whatever opened it.
 */
export function PopoverMenu({
  label,
  items,
  at,
  anchor,
  onClose,
}: {
  label: string;
  items: MenuItem[];
  at: MenuPlacement;
  anchor?: HTMLElement | null;
  onClose: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null),
    close = useRef(onClose);
  close.current = onClose;
  const [position, setPosition] = useState<{ left: number; top: number }>({
    left: at.x,
    top: at.y,
  });
  useLayoutEffect(() => {
    const menu = ref.current;
    if (!menu) return;
    const box = menu.getBoundingClientRect();
    const left = at.align === "end" ? at.x - box.width : at.x;
    setPosition({
      left: Math.max(8, Math.min(left, window.innerWidth - box.width - 8)),
      top:
        at.y + box.height > window.innerHeight - 8
          ? Math.max(8, window.innerHeight - box.height - 8)
          : at.y,
    });
    // Primitives, not the object: the parent re-renders while a build runs.
  }, [at.x, at.y, at.align]);
  useEffect(() => {
    ref.current
      ?.querySelector<HTMLButtonElement>("button:not(:disabled)")
      ?.focus();
  }, []);
  useEffect(() => {
    const outside = (event: PointerEvent) => {
      const target = event.target as Node;
      if (!ref.current?.contains(target) && !anchor?.contains(target))
        close.current();
    };
    const dismiss = () => close.current();
    document.addEventListener("pointerdown", outside, true);
    document.addEventListener("scroll", dismiss, true);
    window.addEventListener("resize", dismiss);
    window.addEventListener("blur", dismiss);
    return () => {
      document.removeEventListener("pointerdown", outside, true);
      document.removeEventListener("scroll", dismiss, true);
      window.removeEventListener("resize", dismiss);
      window.removeEventListener("blur", dismiss);
    };
  }, [anchor]);
  return (
    <div
      ref={ref}
      className="pg-menu"
      role="menu"
      aria-label={label}
      style={position}
      onKeyDown={(event) => {
        const buttons = [
          ...ref.current!.querySelectorAll<HTMLButtonElement>(
            "button:not(:disabled)",
          ),
        ];
        const index = buttons.indexOf(
          document.activeElement as HTMLButtonElement,
        );
        if (event.key === "Escape") {
          event.preventDefault();
          event.stopPropagation();
          close.current();
          anchor?.focus();
        } else if (event.key === "Tab") close.current();
        else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
          event.preventDefault();
          const step = event.key === "ArrowDown" ? 1 : -1;
          buttons[(index + step + buttons.length) % buttons.length]?.focus();
        } else if (event.key === "Home" || event.key === "End") {
          event.preventDefault();
          buttons[event.key === "Home" ? 0 : buttons.length - 1]?.focus();
        }
      }}
    >
      {items.map((item, i) =>
        item === "separator" ? (
          <div key={i} className="pg-menu-separator" role="separator" />
        ) : (
          <button
            key={item.label}
            type="button"
            role={item.checked === undefined ? "menuitem" : "menuitemcheckbox"}
            aria-checked={item.checked}
            disabled={item.disabled}
            className={item.danger ? "pg-menu-danger" : undefined}
            onClick={() => {
              close.current();
              item.onSelect();
            }}
          >
            <span>{item.label}</span>
            {item.checked !== undefined && (
              <span className="pg-menu-check" aria-hidden="true">
                {item.checked ? "✓" : ""}
              </span>
            )}
            {item.hint && <kbd>{item.hint}</kbd>}
          </button>
        ),
      )}
    </div>
  );
}
