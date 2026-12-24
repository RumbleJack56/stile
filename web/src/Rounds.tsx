import { ReviewRound } from "./api";
import { plural } from "./diffLines";
import { Time } from "./Time";

function RoundMeta({ review }: { review: ReviewRound }) {
  return (
    <span className="commit-meta">
      <span>{plural(review.comments.length, "comment")}</span>
      <Time iso={review.submitted_at} />
    </span>
  );
}

function RoundWords({ review }: { review: ReviewRound }) {
  return (
    <>
      {review.overall && (
        <>
          <p className="round-who">Your note</p>
          <p className="comment-text">{review.overall}</p>
        </>
      )}
      {review.done && (
        <>
          <p className="round-who">Agent's summary</p>
          <p className="comment-text">{review.done.summary}</p>
        </>
      )}
    </>
  );
}

export function LatestRound({ review }: { review: ReviewRound }) {
  return (
    <section className="latest-round" aria-labelledby="latest-round-title">
      <h3 id="latest-round-title">Review {review.number}</h3>
      <RoundMeta review={review} />
      <RoundWords review={review} />
    </section>
  );
}

export function EarlierRounds({ reviews }: { reviews: ReviewRound[] }) {
  return (
    <ol className="reviews" aria-label="Earlier review rounds">
      {[...reviews].reverse().map((review) => (
        <li key={review.number}>
          <details className="review-round">
            <summary>
              <span className="commit-subject">Review {review.number}</span>
              <RoundMeta review={review} />
            </summary>
            <RoundWords review={review} />
            {!review.overall && !review.done && <p className="round-who">No note or summary</p>}
          </details>
        </li>
      ))}
    </ol>
  );
}
