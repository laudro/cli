import { jsonLdScript } from "@laudrohq/site-kit";

/** `<script type="application/ld+json">` with `<` escaped. */
export function JsonLd({ data }: { data: unknown }) {
  return (
    <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLdScript(data) }} />
  );
}
