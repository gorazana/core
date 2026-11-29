import { afterEach, describe, expect, it } from 'vitest'
import { motionDuration } from './motion'

describe('motionDuration', () => {
  afterEach(() => { document.body.style.removeProperty('--ui-duration-toast') })

  it('falls back when the token is not loaded', () => {
    expect(motionDuration('toast', 400)).toBe(400)
  })

  it('reads milliseconds and seconds from the computed token', () => {
    document.body.style.setProperty('--ui-duration-toast', '250ms')
    expect(motionDuration('toast', 400)).toBe(250)
    document.body.style.setProperty('--ui-duration-toast', '.5s')
    expect(motionDuration('toast', 400)).toBe(500)
  })

  it('follows reduced motion, which zeroes the token', () => {
    document.body.style.setProperty('--ui-duration-toast', '0ms')
    expect(motionDuration('toast', 400)).toBe(0)
  })
})
