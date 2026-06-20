import { useRef, useEffect, useState } from 'react'

/**
 * Hook to prevent CSS animations from replaying on re-renders.
 * Returns animation class names only on initial mount.
 * After mounting, returns stable non-animated classes to prevent flickering.
 *
 * @param animationClass - The animation class (e.g., 'animate-fade-up')
 * @param delay - Optional delay in ms for staggered animations
 * @returns Object with className and style props to spread on element
 */
export function useAnimateOnce(
  animationClass: string = 'animate-fade-up',
  delay: number = 0
): { className: string; style?: React.CSSProperties } {
  const isMounted = useRef(false)
  const [, forceUpdate] = useState(0)

  useEffect(() => {
    if (!isMounted.current) {
      isMounted.current = true
      // Force a re-render after mount to switch to stable classes
      forceUpdate(n => n + 1)
    }
  }, [])

  // After first mount, return stable classes (no animation, just visible)
  if (isMounted.current) {
    return { className: 'opacity-100' }
  }

  // Initial render - apply animation
  return {
    className: `opacity-0 ${animationClass}`,
    style: delay > 0
      ? { animationDelay: `${delay}ms`, animationFillMode: 'forwards' }
      : { animationFillMode: 'forwards' }
  }
}

/**
 * Wrapper for multiple staggered animations.
 * Call this in the parent component and use getProps(index) for each child.
 * After mount, returns stable visible classes to prevent flickering.
 *
 * @param baseDelay - Starting delay for first item
 * @param stagger - Delay increment between items
 * @param animationClass - The animation class to use
 */
export function useStaggeredAnimation(
  baseDelay: number = 0,
  stagger: number = 50,
  animationClass: string = 'animate-fade-up'
) {
  const isMounted = useRef(false)
  const [, forceUpdate] = useState(0)

  useEffect(() => {
    if (!isMounted.current) {
      isMounted.current = true
      // Force a re-render after mount to switch to stable classes
      forceUpdate(n => n + 1)
    }
  }, [])

  const getProps = (index: number): { className: string; style?: React.CSSProperties } => {
    // After first mount, return stable classes (no animation, just visible)
    if (isMounted.current) {
      return { className: 'opacity-100' }
    }

    // Initial render - apply animation
    const delay = baseDelay + (index * stagger)
    return {
      className: `opacity-0 ${animationClass}`,
      style: { animationDelay: `${delay}ms`, animationFillMode: 'forwards' }
    }
  }

  return { getProps }
}
