/** Draws the project's files as an indented tree, folders first. */
export function fileTree(root: string, paths: string[]): string {
  type Node = Map<string, Node>;
  const top: Node = new Map();
  for (const path of paths) {
    let node = top;
    for (const part of path.split("/")) {
      if (!node.has(part)) node.set(part, new Map());
      node = node.get(part)!;
    }
  }
  const lines = [root + "/"];
  const walk = (node: Node, prefix: string) => {
    const entries = [...node].sort(([a, x], [b, y]) =>
      x.size > 0 !== y.size > 0 ? (x.size > 0 ? -1 : 1) : a < b ? -1 : 1,
    );
    entries.forEach(([name, child], i) => {
      const last = i === entries.length - 1;
      // Collapse single-folder chains such as github.com/gin-gonic/gin.
      let label = name,
        inner = child;
      while (inner.size === 1 && [...inner.values()][0].size > 0) {
        const [next, deeper] = [...inner][0];
        label += "/" + next;
        inner = deeper;
      }
      lines.push(
        prefix + (last ? "└── " : "├── ") + label + (inner.size ? "/" : ""),
      );
      if (inner.size) walk(inner, prefix + (last ? "    " : "│   "));
    });
  };
  walk(top, "");
  return lines.join("\n");
}
