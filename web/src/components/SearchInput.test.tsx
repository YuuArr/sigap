import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import { SearchInput } from './SearchInput'

describe('SearchInput', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  test('reports what was typed once typing pauses for 300 ms', () => {
    const onSearch = vi.fn()
    render(<SearchInput id="q" value="" onSearch={onSearch} />)
    const input = screen.getByRole('searchbox')

    fireEvent.change(input, { target: { value: 'P' } })
    act(() => vi.advanceTimersByTime(200))
    fireEvent.change(input, { target: { value: 'PC' } })
    act(() => vi.advanceTimersByTime(299))
    expect(onSearch).not.toHaveBeenCalled()
    expect(input).toHaveProperty('value', 'PC')

    act(() => vi.advanceTimersByTime(1))
    expect(onSearch).toHaveBeenCalledTimes(1)
    expect(onSearch).toHaveBeenCalledWith('PC')
  })

  test('follows a value changed from outside', () => {
    const { rerender } = render(<SearchInput id="q" value="lama" onSearch={() => {}} />)
    rerender(<SearchInput id="q" value="" onSearch={() => {}} />)
    expect(screen.getByRole('searchbox')).toHaveProperty('value', '')
  })
})
