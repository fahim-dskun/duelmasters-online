import type { ReactNode } from "react";

interface FooterProps {
  statusText?: ReactNode;
  className?: string;
}

export function Footer({ statusText, className = "" }: FooterProps) {
  return (
    <footer
      className={`mt-auto w-full border-t border-[#24364d]/75 pt-4 pb-2 text-xs text-[#94a3b8] ${className}`}
    >
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <p className="flex flex-wrap items-center gap-x-1.5 gap-y-1 leading-relaxed text-[#94a3b8]">
          <span>
            Created by{" "}
            <span className="font-semibold text-[#e5bd65]">Dskun</span>
          </span>
          <span aria-hidden="true" className="text-[#475569]">
            ·
          </span>
          <span>Based on Shobu.io by Sindre Slungaard</span>
          <span aria-hidden="true" className="text-[#475569]">
            ·
          </span>
          <a
            href="https://github.com/sindreslungaard/duel-masters"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 font-medium text-[#cbd5e1] transition-colors duration-150 hover:text-[#38d5ff] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#38d5ff]"
          >
            <svg
              aria-hidden="true"
              viewBox="0 0 16 16"
              fill="currentColor"
              className="h-3.5 w-3.5 shrink-0"
            >
              <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27s1.36.09 2 .27c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8Z" />
            </svg>
            <span>Original GitHub</span>
          </a>
          <span aria-hidden="true" className="text-[#475569]">·</span>
          <a href="https://github.com/fahim-dskun/duelmasters-online" target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1 font-semibold text-[#e5bd65] transition-colors duration-150 hover:text-white focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#e5bd65]">
            <svg viewBox="0 0 16 16" className="h-3.5 w-3.5 shrink-0" fill="currentColor" aria-hidden="true"><path d="M8 0a8 8 0 0 0-2.53 15.59c.4.07.55-.17.55-.38v-1.49c-2.22.48-2.69-1.13-2.69-1.13-.36-.92-.88-1.17-.88-1.17-.72-.49.06-.48.06-.48.8.06 1.22.82 1.22.82.71 1.21 1.86.86 2.31.66.07-.52.28-.86.51-1.06-1.77-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82a7.65 7.65 0 0 1 4 0c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.28.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.55.74.55 1.49v2.36c0 .21.14.46.55.38A8 8 0 0 0 8 0Z"/></svg>
            Project GitHub
          </a>
          <span aria-hidden="true" className="text-[#475569]">·</span>
          <a href="https://discord.gg/umEpkDB" target="_blank" rel="noopener noreferrer"
            className="font-semibold text-[#a5b4fc] transition-colors duration-150 hover:text-white focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#a5b4fc]">
            Discord
          </a>
        </p>

        <span className="shrink-0 text-xs font-medium tracking-wide text-[#94a3b8]/80">
          Version 2.8
        </span>
      </div>

      <div className="mt-2 flex flex-col gap-1 text-[11px] text-[#64748b] sm:flex-row sm:items-center sm:justify-between">
        {statusText ? (
          <div>{statusText}</div>
        ) : (
          <span>Unofficial open-source fan simulator</span>
        )}
        <span>
          Duel Masters is a trademark of Wizards of the Coast. Not affiliated
          with Wizards of the Coast.
        </span>
      </div>
    </footer>
  );
}
