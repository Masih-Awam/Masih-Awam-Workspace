import { useCallback, useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { CAROUSEL_FEATURES } from "@/data/features";
import { useDocumentVisible, usePrefersReducedMotion } from "@/lib/hooks";

const COUNT = CAROUSEL_FEATURES.length;
export const CAROUSEL_INITIAL_INDEX = 2;
const STEP_MS = 820;
const FIRST_AUTOPLAY_MS = 1800;
const AUTOPLAY_MS = 5200;

const mod = (value: number) => ((value % COUNT) + COUNT) % COUNT;

function offsetsFor(active: number): number[] {
  return CAROUSEL_FEATURES.map((_, index) => {
    const value = mod(index - active);
    return value > 3 ? value - COUNT : value;
  });
}

interface CarouselView {
  active: number;
  positions: number[];
  layers: number[];
  noMotion: number | null;
  moving: boolean;
}

function initialView(): CarouselView {
  const positions = offsetsFor(CAROUSEL_INITIAL_INDEX);
  return {
    active: CAROUSEL_INITIAL_INDEX,
    positions,
    layers: positions.map((offset) => 20 - Math.abs(offset)),
    noMotion: null,
    moving: false,
  };
}

export function useFeatureCarousel(inView: boolean) {
  const reducedMotion = usePrefersReducedMotion();
  const documentVisible = useDocumentVisible();
  const [view, setView] = useState<CarouselView>(initialView);
  const [paused, setPaused] = useState(false);
  const viewRef = useRef(view);
  const desiredRef = useRef(CAROUSEL_INITIAL_INDEX);
  const movingRef = useRef(false);
  const firstAutoRef = useRef(true);
  const mountedRef = useRef(true);
  const timersRef = useRef<{ layer: number | null; settle: number | null }>({
    layer: null,
    settle: null,
  });
  const advanceRef = useRef<() => void>(() => {});

  const commit = useCallback((patch: Partial<CarouselView>, sync: boolean) => {
    const next = { ...viewRef.current, ...patch };
    viewRef.current = next;
    if (sync) {
      flushSync(() => setView(next));
    } else {
      setView(next);
    }
  }, []);

  useEffect(() => {
    mountedRef.current = true;
    const timers = timersRef.current;
    return () => {
      mountedRef.current = false;
      if (timers.layer !== null) {
        window.clearTimeout(timers.layer);
      }
      if (timers.settle !== null) {
        window.clearTimeout(timers.settle);
      }
    };
  }, []);

  const moveOne = useCallback(
    (direction: number) => {
      if (movingRef.current) return;
      const current = viewRef.current;

      if (reducedMotion) {
        const nextActive = mod(current.active + direction);
        const nextPositions = offsetsFor(nextActive);
        commit(
          {
            active: nextActive,
            positions: nextPositions,
            layers: nextPositions.map((offset) => 20 - Math.abs(offset)),
            noMotion: null,
            moving: false,
          },
          true,
        );
        return;
      }

      movingRef.current = true;
      commit({ moving: true }, false);

      let positions = current.positions;
      const hiddenIndex = positions.findIndex((offset) => Math.abs(offset) === 3);
      if (hiddenIndex !== -1) {
        const hiddenTarget = direction > 0 ? 3 : -3;
        if (positions[hiddenIndex] !== hiddenTarget) {
          positions = positions.map((offset, index) =>
            index === hiddenIndex ? hiddenTarget : offset,
          );
          commit({ positions, noMotion: hiddenIndex }, true);
          // Flush the hidden-panel teleport with transitions disabled before shifting.
          void document.body.offsetWidth;
        }
      }

      const nextPositions = positions.map((offset) => offset - direction);
      const nextActive = mod(current.active + direction);
      commit({ active: nextActive, positions: nextPositions, noMotion: null }, true);

      if (timersRef.current.layer !== null) {
        window.clearTimeout(timersRef.current.layer);
      }
      if (timersRef.current.settle !== null) {
        window.clearTimeout(timersRef.current.settle);
      }

      timersRef.current.layer = window.setTimeout(() => {
        if (!mountedRef.current) return;
        const layers = viewRef.current.positions.map((offset) => 20 - Math.abs(offset));
        commit({ layers }, false);
      }, Math.round(STEP_MS * 0.36));

      timersRef.current.settle = window.setTimeout(() => {
        if (!mountedRef.current) return;
        timersRef.current.layer = null;
        timersRef.current.settle = null;
        const settled = [...viewRef.current.positions];
        const outIndex = settled.findIndex((offset) => offset === -3);
        if (outIndex !== -1) {
          settled[outIndex] = 3;
          commit(
            {
              positions: settled,
              layers: settled.map((offset) => 20 - Math.abs(offset)),
              noMotion: outIndex,
            },
            true,
          );
          void document.body.offsetWidth;
          commit({ noMotion: null }, true);
        } else {
          commit({ layers: settled.map((offset) => 20 - Math.abs(offset)) }, false);
        }
        movingRef.current = false;
        commit({ moving: false }, false);
        if (viewRef.current.active !== desiredRef.current) {
          advanceRef.current();
        }
      }, STEP_MS + 30);
    },
    [commit, reducedMotion],
  );

  const advance = useCallback(() => {
    if (movingRef.current) return;
    if (viewRef.current.active === desiredRef.current) return;
    if (reducedMotion) {
      const target = desiredRef.current;
      const positions = offsetsFor(target);
      commit(
        {
          active: target,
          positions,
          layers: positions.map((offset) => 20 - Math.abs(offset)),
          noMotion: null,
          moving: false,
        },
        true,
      );
      return;
    }
    const delta = mod(desiredRef.current - viewRef.current.active);
    moveOne(delta <= 3 ? 1 : -1);
  }, [commit, moveOne, reducedMotion]);

  useEffect(() => {
    advanceRef.current = advance;
  }, [advance]);

  const select = useCallback(
    (index: number) => {
      desiredRef.current = mod(index);
      advance();
    },
    [advance],
  );

  const selectRelative = useCallback(
    (delta: number) => {
      desiredRef.current = mod(desiredRef.current + delta);
      advance();
    },
    [advance],
  );

  useEffect(() => {
    if (paused || reducedMotion || !inView || !documentVisible || view.moving) return;
    const delay = firstAutoRef.current ? FIRST_AUTOPLAY_MS : AUTOPLAY_MS;
    const timer = window.setTimeout(() => {
      firstAutoRef.current = false;
      desiredRef.current = mod(viewRef.current.active + 1);
      advanceRef.current();
    }, delay);
    return () => window.clearTimeout(timer);
  }, [paused, reducedMotion, inView, documentVisible, view.moving, view.active]);

  const togglePause = useCallback(() => setPaused((value) => !value), []);

  return {
    view,
    paused,
    reducedMotion,
    select,
    selectRelative,
    togglePause,
  };
}
