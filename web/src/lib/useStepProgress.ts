import { useEffect, useState } from "react";

export function useStepProgress(
  total: number,
  intervalMs: number,
  play: boolean,
) {
  const [progress, setProgress] = useState(play ? 0 : total);

  useEffect(() => {
    if (!play) return;
    let current = 0;
    const id = window.setInterval(() => {
      current += 1;
      setProgress(current);
      if (current >= total) window.clearInterval(id);
    }, intervalMs);
    return () => window.clearInterval(id);
  }, [play, total, intervalMs]);

  return play ? progress : total;
}
