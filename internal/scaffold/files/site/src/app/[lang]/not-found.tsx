import Link from "next/link";

// Rendered inside the [lang] layout. The language is not known here, so both are shown.
export default function NotFound() {
  return (
    <main>
      <h1>Lehte ei leitud · Page not found</h1>
      <p>
        <Link href="/">Avalehele</Link> · <Link href="/en">Home</Link>
      </p>
      {process.env.NODE_ENV === "development" && (
        <p>
          Dev only: if you just added this page to PAGES in src/lib/routes.ts, restart next dev. The
          terminal log names the path.
        </p>
      )}
    </main>
  );
}
