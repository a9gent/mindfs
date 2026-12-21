import React, { memo, useEffect, useMemo, useRef, useState } from "react";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import remarkMath from "remark-math";
import rehypeKatex from "rehype-katex";
import rehypeRaw from "rehype-raw";
import rehypeSanitize, { defaultSchema } from "rehype-sanitize";
import Prism from "prismjs";
import { copyText } from "../services/clipboard";
import { fetchProofProtectedBlob } from "../services/file";
import { openExternalURL } from "../services/platformNavigation";
import { useI18n } from "../i18n";
import { buildDiffCodeRows, type DiffCodeRow } from "./gitDiffModel";
import { extractMarkdownOutline } from "./markdownOutline";

const EMPTY_OUTLINE: ReturnType<typeof extractMarkdownOutline> = [];
import { DiagramPreview } from "./DiagramPreview";
import "prismjs/themes/prism.css";
import "katex/dist/katex.min.css";
// Reuse the language imports from global Prism context (since they are imported in CodeViewer, they might be available if loaded, 
// but strictly speaking we should import them here or centralize. For simplicity, we rely on the side-effects of CodeViewer imports 
// if both are used, or we re-import essential ones here to be safe)
import "prismjs/components/prism-javascript";
import "prismjs/components/prism-typescript";
import "prismjs/components/prism-jsx";
import "prismjs/components/prism-tsx";
import "prismjs/components/prism-bash";
import "prismjs/components/prism-json";
import "prismjs/components/prism-diff";

const monoFontFamily = [
  '"SFMono-Regular"',
  '"Cascadia Mono"',
  '"Sarasa Mono SC"',
  '"Noto Sans Mono CJK SC"',
  '"Source Han Mono SC"',
  'Menlo',
  'Monaco',
  '"Courier New"',
  'monospace',
].join(", ");

let mermaidInitialized = false;
let mermaidRenderId = 0;
let mermaidModulePromise: Promise<typeof import("mermaid")> | null = null;

async function getMermaid() {
  if (!mermaidModulePromise) {
    mermaidModulePromise = import("mermaid");
  }
  const mod = await mermaidModulePromise;
  return mod.default;
}

async function ensureMermaidInitialized() {
  const mermaid = await getMermaid();
  if (mermaidInitialized) return;
  mermaid.initialize({
    startOnLoad: false,
    securityLevel: "strict",
    theme: "default",
    suppressErrorRendering: true,
  });
  mermaidInitialized = true;
}

/**
 * mermaid 11.x 无法解析 flowchart 节点标签里的裸竖线（`B[|μ|]` 会报
 * "Syntax error in text"，`|` 被当成边标签分隔符）。这里仅对 flowchart/graph
 * 中未加引号的 `[]` 标签做引号包裹；已引号/含引号/其他图类型的输入原样保留。
 */
function makeMermaidSafe(source: string): string {
  if (!/^\s*(flowchart|graph)\b/m.test(source)) return source;
  return source.replace(
    /\b([A-Za-z_][\w-]*)\[([^\[\]"]*\|[^\[\]"]*)\]/g,
    (_, id, label) => `${id}["${label}"]`,
  );
}

function MermaidBlock({ chart }: { chart: string }) {
  const { t } = useI18n();
  const [expanded, setExpanded] = useState(false);
  const blockRef = useRef<HTMLDivElement>(null);
  const [previewHeight, setPreviewHeight] = useState(0);
  const [svg, setSvg] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;

    const renderChart = async () => {
      const source = makeMermaidSafe(chart.trim());
      if (!source) {
        setSvg("");
        setError("");
        return;
      }

      await ensureMermaidInitialized();
      const mermaid = await getMermaid();
      const renderId = `mindfs-mermaid-${mermaidRenderId += 1}`;

      try {
        const { svg: renderedSvg } = await mermaid.render(renderId, source);
        if (!cancelled) {
          setSvg(renderedSvg);
          setError("");
        }
      } catch (err) {
        if (!cancelled) {
          setSvg("");
          setError(err instanceof Error ? err.message : "Failed to render Mermaid diagram.");
        }
      }
    };

    void renderChart();

    return () => {
      cancelled = true;
    };
  }, [chart]);

  if (error) {
    return (
      <pre
        style={{
          width: "100%",
          boxSizing: "border-box",
          background: "rgba(127, 29, 29, 0.05)",
          color: "#991b1b",
          padding: "16px",
          borderRadius: "10px",
          overflow: "auto",
          border: "1px solid rgba(239, 68, 68, 0.25)",
          fontFamily: monoFontFamily,
          fontSize: "13px",
          margin: "1.5em 0",
          lineHeight: "1.6",
          whiteSpace: "pre-wrap",
        }}
      >
        {`Mermaid render error\n\n${error}\n\n${chart}`}
      </pre>
    );
  }

  return (
    <div
      ref={blockRef}
      style={{
        position: "relative",
        width: "100%",
        minHeight: expanded ? previewHeight : undefined,
        boxSizing: "border-box",
        background: "rgba(0,0,0,0.02)",
        padding: "16px",
        borderRadius: "10px",
        overflow: "auto",
        border: "1px solid var(--border-color)",
        margin: "1.5em 0",
      }}
    >
      {svg ? (
        <>
          <button type="button" className="diagram-expand" aria-label={t("diagram.expand")} title={t("diagram.expand")} onClick={() => {
            setPreviewHeight(blockRef.current?.getBoundingClientRect().height || 0);
            setExpanded(true);
          }}>
            <svg aria-hidden="true" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M8 3H3v5M16 3h5v5M21 16v5h-5M3 16v5h5" />
              <path d="m3 3 6 6m12-6-6 6m6 12-6-6M3 21l6-6" />
            </svg>
          </button>
          {expanded ? <DiagramPreview svg={svg} onClose={() => setExpanded(false)} /> : (
            <div
              dangerouslySetInnerHTML={{ __html: svg }}
              style={{ minWidth: "fit-content" }}
            />
          )}
        </>
      ) : (
        <div style={{ color: "var(--text-secondary)", fontSize: "14px" }}>Rendering Mermaid diagram...</div>
      )}
    </div>
  );
}

function diffCodeRowPrefix(kind: DiffCodeRow["kind"]): string {
  if (kind === "add") return "+";
  if (kind === "del") return "-";
  if (kind === "ctx") return " ";
  return "";
}

function diffCodeRowStyle(kind: DiffCodeRow["kind"]): { background: string; color: string } {
  if (kind === "add") {
    return { background: "rgba(34, 197, 94, 0.14)", color: "#166534" };
  }
  if (kind === "del") {
    return { background: "rgba(239, 68, 68, 0.14)", color: "#991b1b" };
  }
  if (kind === "hunk") {
    return { background: "rgba(59, 130, 246, 0.10)", color: "#1d4ed8" };
  }
  if (kind === "meta") {
    return { background: "rgba(100, 116, 139, 0.10)", color: "#475569" };
  }
  return { background: "transparent", color: "inherit" };
}

function diffCodeSegmentBackground(rowKind: DiffCodeRow["kind"], segmentKind: "ctx" | "add" | "del"): string {
  if (rowKind === "add" && segmentKind === "add") {
    return "rgba(22, 163, 74, 0.22)";
  }
  if (rowKind === "del" && segmentKind === "del") {
    return "rgba(220, 38, 38, 0.22)";
  }
  return "transparent";
}

function renderDiffCode(rawContent: string) {
  const rows = buildDiffCodeRows(rawContent);
  return rows.map((row, index) => {
    const { background, color } = diffCodeRowStyle(row.kind);
    const prefix = diffCodeRowPrefix(row.kind);
    const content = row.segments?.length
      ? row.segments.map((segment, segmentIndex) => (
        <span
          key={`${segmentIndex}-${segment.kind}-${segment.text}`}
          style={{
            background: diffCodeSegmentBackground(row.kind, segment.kind),
            borderRadius: segment.kind === "ctx" ? 0 : "3px",
          }}
        >
          {segment.text}
        </span>
      ))
      : row.text || " ";

    return (
      <span
        key={`${index}-${row.kind}-${row.text}`}
        style={{
          display: "block",
          margin: "0 -8px",
          padding: "0 8px",
          background,
          color,
        }}
      >
        {prefix}{content}
      </span>
    );
  });
}

function MarkdownCodeBlock({
  className,
  rawContent,
  language,
  sourceLineProps,
}: {
  className: string;
  rawContent: string;
  language: string;
  sourceLineProps: Record<string, unknown>;
}) {
  const { t } = useI18n();
  const [copyState, setCopyState] = useState<"idle" | "copied" | "failed">("idle");
  const resetTimerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (resetTimerRef.current) {
        window.clearTimeout(resetTimerRef.current);
      }
    };
  }, []);

  const highlightedHtml = useMemo(() => {
    if (!language || language === "diff") return "";
    const grammar = Prism.languages[language] ?? Prism.languages.markup;
    try {
      return Prism.highlight(rawContent, grammar, language);
    } catch {
      return "";
    }
  }, [language, rawContent]);

  const handleCopy = () => {
    if (resetTimerRef.current) {
      window.clearTimeout(resetTimerRef.current);
    }
    void copyText(rawContent)
      .then(() => {
        setCopyState("copied");
      })
      .catch(() => {
        setCopyState("failed");
      })
      .finally(() => {
        resetTimerRef.current = window.setTimeout(() => {
          setCopyState("idle");
          resetTimerRef.current = null;
        }, 1200);
      });
  };

  const isCopied = copyState === "copied";
  const isFailed = copyState === "failed";

  return (
    <div
      {...sourceLineProps}
      style={{
        position: "relative",
        width: "100%",
        boxSizing: "border-box",
        margin: "1.5em 0",
      }}
    >
      <button
        type="button"
        onClick={handleCopy}
        aria-label={isCopied ? t("markdown.codeCopied") : t("markdown.copyCode")}
        title={isCopied ? t("markdown.copied") : isFailed ? t("markdown.copyFailed") : t("markdown.copyCode")}
        style={{
          position: "absolute",
          top: "4px",
          right: "4px",
          zIndex: 1,
          display: "inline-flex",
          alignItems: "center",
          justifyContent: "center",
          width: "24px",
          height: "24px",
          borderRadius: "6px",
          border: "none",
          background: "transparent",
          color: isFailed ? "#b91c1c" : "#2563eb",
          cursor: "pointer",
          opacity: isFailed ? 1 : 0.5,
          padding: 0,
        }}
      >
        {isCopied ? (
          <span
            aria-hidden="true"
            style={{
              fontSize: "13px",
              fontWeight: 800,
              lineHeight: 1,
            }}
          >
            ✓
          </span>
        ) : (
          <svg
            xmlns="http://www.w3.org/2000/svg"
            aria-hidden="true"
            width="14"
            height="14"
            viewBox="0 0 24 24"
          >
            <path
              fill="currentColor"
              d="M20 2H10c-1.1 0-2 .9-2 2v10c0 1.1.9 2 2 2h10c1.1 0 2-.9 2-2V4c0-1.1-.9-2-2-2m0 12H10V4h10z"
            />
            <path
              fill="currentColor"
              d="M14 20H4V10h2V8H4c-1.1 0-2 .9-2 2v10c0 1.1.9 2 2 2h10c1.1 0 2-.9 2-2v-2h-2z"
            />
          </svg>
        )}
      </button>
      <pre
        className={className}
        style={{
          width: "100%",
          boxSizing: "border-box",
          background: "var(--mindfs-code-bg, #f8fafc)",
          color: "var(--mindfs-code-text, var(--text-primary))",
          padding: "16px",
          borderRadius: "10px",
          overflow: "auto",
          border: "1px solid var(--mindfs-code-border, var(--border-color))",
          fontFamily: monoFontFamily,
          fontSize: "13px",
          margin: 0,
          lineHeight: "1.6",
          whiteSpace: "pre",
          tabSize: 2 as any,
          fontVariantLigatures: "none",
          boxShadow: "none",
        }}
      >
        {language === "diff" ? (
          <code
            className={className}
            style={{
              display: "block",
              textShadow: "none",
              fontFamily: monoFontFamily,
              tabSize: 2 as any,
              fontVariantLigatures: "none",
              whiteSpace: "pre",
              border: "none",
              background: "transparent",
            }}
          >
            {renderDiffCode(rawContent)}
          </code>
        ) : highlightedHtml ? (
          <code
            className={className}
            dangerouslySetInnerHTML={{ __html: highlightedHtml }}
            style={{ display: "block", textShadow: "none", fontFamily: monoFontFamily, border: "none", background: "transparent" }}
          />
        ) : (
          <code
            className={className}
            style={{
              display: "block",
              textShadow: "none",
              fontFamily: monoFontFamily,
              tabSize: 2 as any,
              fontVariantLigatures: "none",
              whiteSpace: "pre",
              border: "none",
              background: "transparent",
            }}
          >
            {rawContent}
          </code>
        )}
      </pre>
    </div>
  );
}

function normalizePosixPath(input: string): string {
  const absolute = input.startsWith("/");
  const parts = input.split("/").filter((part) => part && part !== ".");
  const normalized: string[] = [];
  for (const part of parts) {
    if (part === "..") {
      normalized.pop();
      continue;
    }
    normalized.push(part);
  }
  return absolute ? `/${normalized.join("/")}` : normalized.join("/");
}

function dirnamePosix(input: string): string {
  const normalized = normalizePosixPath(input.replace(/\\/g, "/"));
  if (!normalized || !normalized.includes("/")) return ".";
  const parts = normalized.split("/");
  parts.pop();
  return parts.join("/") || ".";
}

function resolveMarkdownHref(currentPath: string, href: string): string {
  const trimmed = href.trim();
  if (!trimmed) return "";
  if (trimmed.startsWith("file://")) {
    return decodeURIComponent(trimmed.slice("file://".length));
  }
  if (trimmed.startsWith("/")) {
    return decodeURIComponent(trimmed);
  }
  const baseDir = currentPath ? dirnamePosix(currentPath) : ".";
  return decodeURIComponent(normalizePosixPath(`${baseDir}/${trimmed}`));
}

function isExternalHref(href: string): boolean {
  return /^(https?:|mailto:|tel:)/i.test(href);
}

function isDirectImageSrc(src: string): boolean {
  return /^(https?:|data:|blob:)/i.test(src);
}

const markdownSanitizeSchema = {
  ...defaultSchema,
  attributes: {
    ...defaultSchema.attributes,
    p: [...(defaultSchema.attributes?.p || []), "align"],
    img: [...(defaultSchema.attributes?.img || []), "alt", "title", "width"],
  },
};

function normalizeMarkdownMathDelimiters(content: string): string {
  const lines = content.split("\n");
  let fenced = false;
  let fenceMarker = "";

  return lines
    .map((line) => {
      const fenceMatch = /^(\s*)(`{3,}|~{3,})/.exec(line);
      if (fenceMatch) {
        const marker = fenceMatch[2][0];
        if (!fenced) {
          fenced = true;
          fenceMarker = marker;
        } else if (marker === fenceMarker) {
          fenced = false;
          fenceMarker = "";
        }
        return line;
      }

      if (fenced) return line;

      const trimmed = line.trim();
      if (trimmed === "\\[" || trimmed === "\\]") {
        return `${line.slice(0, line.indexOf(trimmed))}$$`;
      }

      return line.replace(/\\\((.+?)\\\)/g, (_match, formula: string) => `$${formula}$`);
    })
    .join("\n");
}

function MarkdownImage({
  src = "",
  alt = "",
  title,
  width,
  currentPath = "",
  root,
}: {
  src?: string;
  alt?: string;
  title?: string;
  width?: number | string;
  currentPath?: string;
  root?: string;
}) {
  const [resolvedSrc, setResolvedSrc] = useState("");

  useEffect(() => {
    let cancelled = false;
    let objectURL = "";

    async function loadImage() {
      const trimmedSrc = src.trim();
      if (!trimmedSrc) {
        setResolvedSrc("");
        return;
      }

      if (isDirectImageSrc(trimmedSrc)) {
        setResolvedSrc(trimmedSrc);
        return;
      }

      if (!root) {
        setResolvedSrc(trimmedSrc);
        return;
      }

      try {
        const resolvedPath = resolveMarkdownHref(currentPath, trimmedSrc);
        if (!resolvedPath) {
          setResolvedSrc("");
          return;
        }
        const blob = await fetchProofProtectedBlob({ rootId: root, path: resolvedPath });
        if (cancelled) return;
        objectURL = URL.createObjectURL(blob);
        setResolvedSrc(objectURL);
      } catch {
        if (!cancelled) {
          setResolvedSrc("");
        }
      }
    }

    void loadImage();

    return () => {
      cancelled = true;
      if (objectURL) {
        URL.revokeObjectURL(objectURL);
      }
    };
  }, [currentPath, root, src]);

  if (!resolvedSrc) {
    return (
      <span
        style={{
          display: "inline-block",
          color: "var(--text-secondary)",
          fontSize: "13px",
        }}
      >
        {alt || title || src}
      </span>
    );
  }

  return <img src={resolvedSrc} alt={alt} title={title} width={width} />;
}

function MarkdownViewerInner({
  content,
  currentPath = "",
  root,
  onFileClick,
  targetLine,
  contentRef,
  scrollContainerRef,
  isVisible = true,
  compactOutline = false,
  showOutline = false,
}: {
  content: string;
  currentPath?: string;
  root?: string;
  onFileClick?: (path: string) => void;
  targetLine?: number;
  contentRef?: React.RefObject<HTMLDivElement | null>;
  scrollContainerRef?: React.RefObject<HTMLDivElement | null>;
  isVisible?: boolean;
  compactOutline?: boolean;
  showOutline?: boolean;
}) {
  const { t } = useI18n();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const onFileClickRef = useRef(onFileClick);
  const sourceLineSelector = useMemo(() => {
    if (!targetLine || targetLine < 1) return "";
    return "[data-source-line]";
  }, [targetLine]);
  const normalizedContent = useMemo(() => normalizeMarkdownMathDelimiters(content), [content]);
  const outline = useMemo(
    () => (showOutline ? extractMarkdownOutline(normalizedContent) : EMPTY_OUTLINE),
    [normalizedContent, showOutline],
  );
  const headingsByLine = useMemo(
    () => new Map(outline.map((item) => [item.sourceLine, item])),
    [outline],
  );
  const [activeHeadingId, setActiveHeadingId] = useState("");
  const [isOutlineCollapsed, setIsOutlineCollapsed] = useState(compactOutline);
  const forcedActiveHeadingRef = useRef<string | null>(null);

  useEffect(() => {
    onFileClickRef.current = onFileClick;
  }, [onFileClick]);

  useEffect(() => {
    if (compactOutline) setIsOutlineCollapsed(true);
  }, [compactOutline]);

  useEffect(() => {
    if (!compactOutline || isOutlineCollapsed) return;
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setIsOutlineCollapsed(true);
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [compactOutline, isOutlineCollapsed]);

  useEffect(() => {
    if (contentRef) {
      contentRef.current = containerRef.current;
    }
  }, [contentRef, content]);

  useEffect(() => {
    if (!targetLine || targetLine < 1 || !containerRef.current || !sourceLineSelector) {
      return;
    }
    const elements = Array.from(containerRef.current.querySelectorAll<HTMLElement>(sourceLineSelector));
    if (elements.length === 0) return;
    let target: HTMLElement | null = null;
    for (const el of elements) {
      const line = Number.parseInt(el.dataset.sourceLine || "", 10);
      if (!Number.isFinite(line)) continue;
      if (line <= targetLine) {
        target = el;
        continue;
      }
      break;
    }
    (target || elements[0]).scrollIntoView({ block: "center", behavior: "auto" });
  }, [content, sourceLineSelector, targetLine]);

  useEffect(() => {
    if (!isVisible || !showOutline || outline.length === 0 || !containerRef.current) {
      setActiveHeadingId("");
      return;
    }
    const container = containerRef.current;
    if (!container.querySelector("[data-markdown-heading]")) return;

    let scrollParent: HTMLElement | Window = scrollContainerRef?.current || window;
    if (!scrollContainerRef?.current) {
      let parent = container.parentElement;
      while (parent) {
        const overflowY = window.getComputedStyle(parent).overflowY;
        if (overflowY === "auto" || overflowY === "scroll") {
          scrollParent = parent;
          break;
        }
        parent = parent.parentElement;
      }
    }

    let frame = 0;
    const updateActiveHeading = () => {
      window.cancelAnimationFrame(frame);
      frame = window.requestAnimationFrame(() => {
        // ReactMarkdown may replace heading nodes after this effect is installed,
        // so always read the live DOM instead of retaining a stale NodeList.
        const headingElements = Array.from(container.querySelectorAll<HTMLElement>("[data-markdown-heading]"));
        if (headingElements.length === 0) return;
        const forcedActive = forcedActiveHeadingRef.current;
        if (forcedActive) {
          setActiveHeadingId(forcedActive);
          return;
        }
        const top = (scrollParent instanceof Window ? 24 : scrollParent.getBoundingClientRect().top + 24) + 2;
        let active = headingElements[0];
        for (const heading of headingElements) {
          if (heading.getBoundingClientRect().top <= top) active = heading;
          else break;
        }
        setActiveHeadingId(active.id);
      });
    };
    updateActiveHeading();
    const resizeObserver = typeof ResizeObserver === "undefined"
      ? null
      : new ResizeObserver(updateActiveHeading);
    resizeObserver?.observe(container);
    const resumeScrollTracking = () => {
      forcedActiveHeadingRef.current = null;
    };
    scrollParent.addEventListener("wheel", resumeScrollTracking, { passive: true });
    scrollParent.addEventListener("touchstart", resumeScrollTracking, { passive: true });
    scrollParent.addEventListener("pointerdown", resumeScrollTracking, { passive: true });
    scrollParent.addEventListener("scroll", updateActiveHeading, { passive: true });
    window.addEventListener("resize", updateActiveHeading);
    return () => {
      window.cancelAnimationFrame(frame);
      resizeObserver?.disconnect();
      scrollParent.removeEventListener("wheel", resumeScrollTracking);
      scrollParent.removeEventListener("touchstart", resumeScrollTracking);
      scrollParent.removeEventListener("pointerdown", resumeScrollTracking);
      scrollParent.removeEventListener("scroll", updateActiveHeading);
      window.removeEventListener("resize", updateActiveHeading);
    };
  }, [isVisible, outline, scrollContainerRef, showOutline]);

  const getSourceLineProps = (node: any): Record<string, string> => {
    const line = node?.position?.start?.line;
    if (!Number.isFinite(line)) return {};
    return { "data-source-line": String(line) };
  };

  const getHeadingProps = (node: any): Record<string, string> => {
    const sourceProps = getSourceLineProps(node);
    const sourceLine = Number.parseInt(sourceProps["data-source-line"] || "", 10);
    const item = headingsByLine.get(sourceLine);
    return item
      ? { ...sourceProps, id: item.id, "data-markdown-heading": "true" }
      : sourceProps;
  };

  const hasFileClick = Boolean(onFileClick);
  // Component types must not change with each streamed chunk: that remounts
  // unchanged paragraphs, images, and code blocks instead of updating them.
  const markdownComponents = useMemo<NonNullable<React.ComponentProps<typeof ReactMarkdown>["components"]>>(() => ({
          h1: ({ node, ...props }: any) => (
            <h1 style={{ fontSize: "24px", marginTop: 0 }} {...getHeadingProps(node)} {...props} />
          ),
          h2: ({ node, ...props }: any) => (
            <h2 style={{ fontSize: "20px" }} {...getHeadingProps(node)} {...props} />
          ),
          h3: ({ node, ...props }: any) => (
            <h3 style={{ fontSize: "17px", marginTop: "1.25em" }} {...getHeadingProps(node)} {...props} />
          ),
          h4: ({ node, ...props }: any) => <h4 {...getHeadingProps(node)} {...props} />,
          h5: ({ node, ...props }: any) => <h5 {...getHeadingProps(node)} {...props} />,
          h6: ({ node, ...props }: any) => <h6 {...getHeadingProps(node)} {...props} />,
          p: ({ node, ...props }: any) => (
            <p style={{ margin: "0 0 1em", whiteSpace: "pre-wrap" }} {...getSourceLineProps(node)} {...props} />
          ),
          ul: ({ node, ...props }: any) => (
            <ul style={{ margin: "0 0 1em", paddingLeft: "1.4em" }} {...getSourceLineProps(node)} {...props} />
          ),
          ol: ({ node, ...props }: any) => (
            <ol style={{ margin: "0 0 1em", paddingLeft: "1.4em" }} {...getSourceLineProps(node)} {...props} />
          ),
          li: (props) => (
            <li style={{ margin: "0.2em 0" }} {...props} />
          ),
          img: ({ src, alt, title, width }) => (
            <MarkdownImage
              src={src}
              alt={alt}
              title={title}
              width={width}
              currentPath={currentPath}
              root={root}
            />
          ),
          a: ({ href = "", children, ...props }) => {
            if (!href || href.startsWith("#") || isExternalHref(href) || !hasFileClick) {
              const shouldOpenExternally = isExternalHref(href);
              return (
                <a
                  {...props}
                  href={href}
                  style={{ color: "var(--accent-color)", cursor: shouldOpenExternally ? "pointer" : undefined }}
                  onClick={
                    shouldOpenExternally
                      ? (event) => {
                          event.preventDefault();
                          event.stopPropagation();
                          openExternalURL(href);
                        }
                      : undefined
                  }
                >
                  {children}
                </a>
              );
            }
            const resolvedPath = resolveMarkdownHref(currentPath, href);
            return (
              <a
                href="#"
                onClick={(e) => {
                  e.preventDefault();
                  if (resolvedPath) {
                    onFileClickRef.current?.(resolvedPath);
                  }
                }}
                style={{ color: "var(--accent-color)", cursor: "pointer" }}
                {...props}
              >
                {children}
              </a>
            );
          },
          table: ({ node, ...props }: any) => (
            <div
              {...getSourceLineProps(node)}
              style={{
                width: "100%",
                overflowX: "auto",
                margin: "1.25em 0",
                border: "1px solid var(--border-color)",
                borderRadius: "10px",
                background: "rgba(0,0,0,0.02)",
              }}
            >
              <table
                style={{
                  width: "100%",
                  borderCollapse: "collapse",
                  fontSize: "14px",
                  lineHeight: 1.6,
                  minWidth: "520px",
                }}
                {...props}
              />
            </div>
          ),
          thead: (props) => (
            <thead
              style={{
                background: "rgba(0,0,0,0.04)",
              }}
              {...props}
            />
          ),
          tr: (props) => (
            <tr
              style={{
                borderBottom: "1px solid var(--border-color)",
              }}
              {...props}
            />
          ),
          th: (props) => (
            <th
              style={{
                padding: "10px 12px",
                textAlign: "left",
                fontWeight: 600,
                whiteSpace: "nowrap",
                verticalAlign: "top",
              }}
              {...props}
            />
          ),
          td: (props) => (
            <td
              style={{
                padding: "10px 12px",
                verticalAlign: "top",
                borderTop: "1px solid rgba(0,0,0,0.03)",
              }}
              {...props}
            />
          ),
          blockquote: ({ node, ...props }: any) => (
            <blockquote style={{ 
              borderLeft: "3px solid var(--accent-color)", 
              margin: "1.5em 0", 
              paddingLeft: "16px", 
              color: "var(--text-secondary)",
              fontStyle: "italic",
              background: "rgba(0,0,0,0.02)",
              padding: "12px 16px",
              borderRadius: "0 8px 8px 0"
            }} {...getSourceLineProps(node)} {...props} />
          ),
          code({ className, children, ...props }: any) {
            return (
              <code
                className={className}
                style={{
                  background: "rgba(0,0,0,0.05)",
                  padding: "2px 4px",
                  borderRadius: "4px",
                  color: "inherit",
                  fontFamily: monoFontFamily,
                  fontSize: "0.9em",
                }}
                {...props}
              >
                {children}
              </code>
            );
          },
          pre: ({ node, children }: any) => {
            const codeElement = React.Children.only(children) as React.ReactElement<any>;
            const className = codeElement?.props?.className || "";
            const rawContent = String(codeElement?.props?.children ?? "").replace(/\n$/, "");
            const match = /language-(\w+)/.exec(className);
            const language = match ? match[1] : "";

            if (language === "mermaid") {
              return (
                <div {...getSourceLineProps(node)}>
                  <MermaidBlock chart={rawContent} />
                </div>
              );
            }

            return (
              <MarkdownCodeBlock
                className={className}
                rawContent={rawContent}
                language={language}
                sourceLineProps={getSourceLineProps(node)}
              />
            );
          },
  }), [currentPath, headingsByLine, hasFileClick, root]);

  const renderedMarkdown = useMemo(() => (
    <ReactMarkdown
        // Single tildes denote ranges (21~22, 6~7); require ~~ for strikethrough.
        remarkPlugins={[[remarkGfm, { singleTilde: false }], remarkMath]}
        remarkRehypeOptions={{ allowDangerousHtml: true }}
        rehypePlugins={[rehypeRaw, [rehypeSanitize, markdownSanitizeSchema], rehypeKatex]}
        components={markdownComponents}
      >
        {normalizedContent}
    </ReactMarkdown>
  ), [markdownComponents, normalizedContent]);

  const viewer = (
    <div
      ref={containerRef}
      className="markdown-viewer"
      style={{
        padding: "0", // 移除内层 padding，由 FileViewer 统一控制
        color: "var(--text-primary)",
        lineHeight: 1.75,
        fontSize: "15px",
      }}
    >
      {renderedMarkdown}
    </div>
  );

  if (!showOutline || outline.length === 0) return viewer;

  return (
    <div className={`markdown-document-layout${isOutlineCollapsed ? " is-outline-collapsed" : ""}${compactOutline ? " is-mobile-outline" : ""}`}>
      {compactOutline && !isOutlineCollapsed && (
        <button
          type="button"
          className="markdown-outline-backdrop"
          aria-label={t("markdown.collapseOutline")}
          onClick={() => setIsOutlineCollapsed(true)}
        />
      )}
      <aside className={`markdown-outline${isOutlineCollapsed ? " is-collapsed" : ""}`} aria-label={t("markdown.outline")}>
        <button
          type="button"
          className="markdown-outline-toggle"
          aria-label={t(isOutlineCollapsed ? "markdown.expandOutline" : "markdown.collapseOutline")}
          title={t(isOutlineCollapsed ? "markdown.expandOutline" : "markdown.collapseOutline")}
          aria-expanded={!isOutlineCollapsed}
          onClick={() => setIsOutlineCollapsed((collapsed) => !collapsed)}
        >
          {isOutlineCollapsed && (
            <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m10 3-5 5 5 5" /></svg>
          )}
          <span>{t("markdown.outline")}</span>
          {!isOutlineCollapsed && (
            <svg viewBox="0 0 16 16" aria-hidden="true"><path d="m6 3 5 5-5 5" /></svg>
          )}
        </button>
        <nav>
          {outline.map((item) => (
            <button
              type="button"
              key={item.id}
              className={`markdown-outline-item${activeHeadingId === item.id ? " is-active" : ""}`}
              style={{ "--outline-level": item.level } as React.CSSProperties}
              title={item.title}
              onClick={() => {
                const heading = document.getElementById(item.id);
                const scrollContainer = scrollContainerRef?.current;
                forcedActiveHeadingRef.current = item.id;
                if (heading && scrollContainer) {
                  const nextScrollTop = scrollContainer.scrollTop
                    + heading.getBoundingClientRect().top
                    - scrollContainer.getBoundingClientRect().top
                    - 24;
                  scrollContainer.scrollTop = Math.max(0, nextScrollTop);
                } else {
                  heading?.scrollIntoView({ behavior: "auto", block: "start" });
                }
                setActiveHeadingId(item.id);
                if (compactOutline) setIsOutlineCollapsed(true);
              }}
            >
              {item.title}
            </button>
          ))}
        </nav>
      </aside>
      {viewer}
    </div>
  );
}

export const MarkdownViewer = memo(MarkdownViewerInner, (prev, next) => (
  prev.content === next.content &&
  prev.currentPath === next.currentPath &&
  prev.onFileClick === next.onFileClick &&
  prev.root === next.root &&
  prev.targetLine === next.targetLine &&
  prev.isVisible === next.isVisible &&
  prev.compactOutline === next.compactOutline &&
  prev.showOutline === next.showOutline
));
