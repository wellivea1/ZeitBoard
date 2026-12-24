/** Where a long list is read from, and the way on: "1–50 of 60 nights", "Older". */
export function Pager({
  noun,
  total,
  page,
  pageSize,
  shown,
  onPage,
}: {
  /** What the list is of, in the plural. */
  noun: string;
  total: number;
  page: number;
  pageSize: number;
  /** How many this page holds. */
  shown: number;
  onPage: (page: number) => void;
}) {
  const first = page * pageSize;
  if (total <= pageSize || pageSize === 0) {
    return (
      <span className="plan-section-tools">
        {total} {total === 1 ? noun.replace(/s$/, "") : noun}
      </span>
    );
  }
  return (
    <nav className="plan-section-tools" aria-label={`Pages of ${noun}`}>
      <span>
        {first + 1}–{first + shown} of {total} {noun}
      </span>
      {page > 0 && (
        <button
          className="text-link"
          type="button"
          aria-label={`Newer ${noun}`}
          onClick={() => onPage(page - 1)}
        >
          ‹ Newer
        </button>
      )}
      {first + shown < total && (
        <button
          className="text-link"
          type="button"
          aria-label={`Older ${noun}`}
          onClick={() => onPage(page + 1)}
        >
          Older ›
        </button>
      )}
    </nav>
  );
}
