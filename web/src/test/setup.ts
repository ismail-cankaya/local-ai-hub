import { cleanup } from '@testing-library/react'
import { afterEach, vi } from 'vitest'
import { FakeEventSource } from './fakes'

vi.stubGlobal('EventSource', FakeEventSource)
Element.prototype.scrollIntoView = () => {}

afterEach(() => {
  cleanup()
  localStorage.clear()
  FakeEventSource.all = []
  history.replaceState(null, '', '/')
})
