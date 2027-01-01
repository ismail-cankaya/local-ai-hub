import { cleanup, configure } from '@testing-library/react'
import { afterEach, vi } from 'vitest'
import { FakeEventSource } from './fakes'

// Servis, web ve telefon sınamaları aynı anda koşarken 1 saniye yetmeyebiliyor.
configure({ asyncUtilTimeout: 20_000 })
vi.stubGlobal('EventSource', FakeEventSource)
Element.prototype.scrollIntoView = () => {}

afterEach(() => {
  cleanup()
  localStorage.clear()
  FakeEventSource.all = []
  history.replaceState(null, '', '/')
})
