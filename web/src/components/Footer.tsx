import type { ReactNode } from "react";
import { APP_SHORT_VERSION } from "../../../packages/duel-interface";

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
          <a
            href="https://github.com/fahim-dskun/duelmasters-online"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 font-semibold text-[#e5bd65] transition-colors duration-150 hover:text-white focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#e5bd65]"
          >
            <svg viewBox="0 0 16 16" className="h-3.5 w-3.5 shrink-0" fill="currentColor" aria-hidden="true">
              <path d="M8 0a8 8 0 0 0-2.53 15.59c.4.07.55-.17.55-.38v-1.49c-2.22.48-2.69-1.13-2.69-1.13-.36-.92-.88-1.17-.88-1.17-.72-.49.06-.48.06-.48.8.06 1.22.82 1.22.82.71 1.21 1.86.86 2.31.66.07-.52.28-.86.51-1.06-1.77-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82a7.65 7.65 0 0 1 4 0c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.28.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.55.74.55 1.49v2.36c0 .21.14.46.55.38A8.01 8.01 0 0 0 8 0Z" />
            </svg>
            <span>Project GitHub</span>
          </a>
          <span aria-hidden="true" className="text-[#475569]">
            ·
          </span>
          <a
            href="https://discord.gg/umEpkDB"
            target="_blank"
            rel="noopener noreferrer"
            className="font-semibold text-[#a5b4fc] transition-colors duration-150 hover:text-white focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#a5b4fc]"
          >
            Discord
          </a>
          <span aria-hidden="true" className="text-[#475569]">
            ·
          </span>
          <a
            href="https://github.com/sindreslungaard/duel-masters"
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 font-medium text-[#cbd5e1] transition-colors duration-150 hover:text-[#38d5ff] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[#38d5ff]"
          >
            <span>Based on Forked GitHub</span>
          </a>
        </p>

        <span className="shrink-0 rounded-full border border-[#e5bd65]/30 bg-[#e5bd65]/10 px-2.5 py-0.5 text-xs font-semibold tracking-wide text-[#f2d282]">
          Version {APP_SHORT_VERSION}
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
