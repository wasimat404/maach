import { Card } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";

interface ListSkeletonProps {
  /** What a screen reader is told while the rows are on their way. */
  label: string;
  rows?: number;
}

/** Empty cards in the shape of a list that is still loading. */
function ListSkeleton({ label, rows = 3 }: ListSkeletonProps) {
  return (
    <div className="grid gap-card-gap">
      <p className="sr-only" aria-live="polite">
        {label}
      </p>
      {Array.from({ length: rows }, (_, row) => (
        <Card key={row} elevation="raised">
          <Skeleton className="w-1/2" />
          <Skeleton className="mt-3 w-full" />
          <Skeleton className="mt-3 w-1/3" />
        </Card>
      ))}
    </div>
  );
}

export { ListSkeleton };
