"use client";

export default function ErrorPage({ reset }: { error: Error; reset: () => void }) {
  return (
    <main>
      <h1>Midagi läks valesti · Something went wrong</h1>
      <p>
        <button type="button" onClick={reset}>
          Proovi uuesti · Try again
        </button>
      </p>
    </main>
  );
}
