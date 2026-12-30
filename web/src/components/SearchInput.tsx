import { useEffect, useRef, useState } from 'react'

/** How long typing must pause before a search is sent. */
export const SEARCH_DELAY_MS = 300

interface Props {
  id: string
  value: string
  onSearch: (value: string) => void
  placeholder?: string
}

/**
 * SearchInput shows what is typed at once but reports it only after typing
 * pauses for 300 ms, so that each keystroke does not cost a request.
 */
export function SearchInput({ id, value, onSearch, placeholder }: Props) {
  const [text, setText] = useState(value)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  const latest = useRef(onSearch)
  latest.current = onSearch
  // The value this input itself reported; its echo must not undo newer typing.
  const reported = useRef(value)

  // A value changed from outside (back button, cleared filter) wins.
  useEffect(() => {
    if (value === reported.current) return
    reported.current = value
    clearTimeout(timer.current)
    setText(value)
  }, [value])
  useEffect(() => () => clearTimeout(timer.current), [])

  return (
    <input
      id={id}
      className="input"
      type="search"
      value={text}
      placeholder={placeholder}
      onChange={(e) => {
        const next = e.target.value
        setText(next)
        clearTimeout(timer.current)
        timer.current = setTimeout(() => {
          reported.current = next
          latest.current(next)
        }, SEARCH_DELAY_MS)
      }}
    />
  )
}
