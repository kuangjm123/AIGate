import type { ReactNode } from "react";

interface ModulePageProps {
  title: string;
  summary: string;
  emptyTitle: string;
  emptyBody: ReactNode;
}

// 模块页的统一外观。模块内容实现后，用真实列表替换 module-empty 即可。
export function ModulePage({ title, summary, emptyTitle, emptyBody }: ModulePageProps) {
  return (
    <section className="module">
      <header className="module-head">
        <h1>{title}</h1>
        <p>{summary}</p>
      </header>
      <div className="module-empty">
        <h2>{emptyTitle}</h2>
        <p>{emptyBody}</p>
      </div>
    </section>
  );
}
