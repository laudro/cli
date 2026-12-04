import type { PageBlock } from "@laudrohq/sdk/core";
import {
  blockCta,
  blockHeadingLevel,
  blockString as str,
  safeImageSrc,
  type SiteLang,
} from "@laudrohq/site-kit";
import { textsFor } from "@/lib/lang";

/** Plain text with single line breaks kept. No HTML is ever interpreted. */
function Lines({ text }: { text: string }) {
  return (
    <>
      {text.split(/\r?\n/).map((line, i) => (
        <span key={i}>
          {i > 0 ? <br /> : null}
          {line}
        </span>
      ))}
    </>
  );
}

/**
 * CMS blocks. Known types: paragraph, text, heading, list, quote, image, cta, button. Any other
 * type shows as a labeled list of its fields, so nothing the API sends is hidden.
 */
export function PageBlocks({ blocks, lang }: { blocks: PageBlock[]; lang: SiteLang }) {
  return (
    <>
      {blocks.map((b, i) => {
        switch (b.type) {
          case "paragraph":
          case "text": {
            const text = str(b, "text");
            return text ? (
              <p key={i}>
                <Lines text={text} />
              </p>
            ) : null;
          }
          case "heading": {
            const text = str(b, "text");
            if (!text) return null;
            const level = blockHeadingLevel(b);
            if (level === 3) return <h3 key={i}>{text}</h3>;
            if (level === 4) return <h4 key={i}>{text}</h4>;
            return <h2 key={i}>{text}</h2>;
          }
          case "list": {
            const items = (b as { items?: unknown }).items;
            if (!Array.isArray(items)) return null;
            const texts = items.filter((x): x is string => typeof x === "string" && x.length > 0);
            if (texts.length === 0) return null;
            const lis = texts.map((t, j) => <li key={j}>{t}</li>);
            return (b as { ordered?: unknown }).ordered === true ? (
              <ol key={i}>{lis}</ol>
            ) : (
              <ul key={i}>{lis}</ul>
            );
          }
          case "quote": {
            const text = str(b, "text");
            const cite = str(b, "cite");
            return text ? (
              <blockquote key={i}>
                <p>
                  <Lines text={text} />
                </p>
                {cite ? <footer>{cite}</footer> : null}
              </blockquote>
            ) : null;
          }
          case "image": {
            const src = safeImageSrc(str(b, "src") ?? str(b, "url"));
            if (!src) return null;
            const w = (b as { width?: unknown }).width;
            const h = (b as { height?: unknown }).height;
            const caption = str(b, "caption");
            return (
              <figure key={i}>
                {/* eslint-disable-next-line @next/next/no-img-element -- plain img on purpose */}
                <img
                  src={src}
                  alt={str(b, "alt") ?? ""}
                  loading="lazy"
                  {...(typeof w === "number" ? { width: w } : {})}
                  {...(typeof h === "number" ? { height: h } : {})}
                />
                {caption ? <figcaption>{caption}</figcaption> : null}
              </figure>
            );
          }
          case "cta":
          case "button": {
            const cta = blockCta(b);
            if (!cta) return null;
            return (
              <p key={i}>
                <a href={cta.href} {...(cta.external ? { rel: "noopener noreferrer" } : {})}>
                  {cta.label}
                </a>
              </p>
            );
          }
          default:
            return (
              <section key={i}>
                <h3>
                  {textsFor(lang).fallbackBlock}: {b.type}
                </h3>
                <dl>
                  {Object.entries(b)
                    .filter(([k]) => k !== "type")
                    .map(([k, v]) => (
                      <div key={k}>
                        <dt>{k}</dt>
                        <dd>{typeof v === "string" ? v : JSON.stringify(v)}</dd>
                      </div>
                    ))}
                </dl>
              </section>
            );
        }
      })}
    </>
  );
}
