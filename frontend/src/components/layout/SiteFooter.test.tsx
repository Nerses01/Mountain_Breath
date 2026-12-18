import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { SiteFooter } from './SiteFooter'

/**
 * The footer's newsletter form, when the API refuses the whole request.
 * Before decision #114 the form rendered field errors only, so a 429 left
 * the visitor looking at a button that simply woke up again.
 */

let refusal: { code: string; message: string } | null = null

beforeEach(() => {
  refusal = null
  vi.stubGlobal(
    'fetch',
    vi.fn((input: RequestInfo | URL) => {
      if (String(input).includes('/newsletter/subscribe') && refusal) {
        return Promise.resolve(
          new Response(JSON.stringify({ error: refusal }), {
            status: 429,
            headers: { 'Content-Type': 'application/json' },
          }),
        )
      }
      if (String(input).includes('/newsletter/subscribe')) {
        return Promise.resolve(new Response(null, { status: 204 }))
      }
      // The Shop column's facets: no categories is fine for this test.
      return Promise.resolve(
        new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } }),
      )
    }),
  )
})
afterEach(() => vi.unstubAllGlobals())

function signUp() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <MemoryRouter>
      <QueryClientProvider client={qc}>
        <SiteFooter />
      </QueryClientProvider>
    </MemoryRouter>,
  )
  fireEvent.change(screen.getByLabelText('Harvest notes'), {
    target: { value: 'reader@test.local' },
  })
  fireEvent.click(screen.getByRole('button', { name: 'Join' }))
}

describe('SiteFooter newsletter form', () => {
  it.each([
    ['mail_quota_reached', /cannot send any more confirmation emails today/],
    ['too_many_attempts', /wait a few minutes/],
  ])('says why when the request is refused with %s', async (code, sentence) => {
    refusal = { code, message: 'the server’s English sentence' }
    signUp()

    expect(await screen.findByRole('alert')).toHaveTextContent(sentence)
    // The form stays, so the visitor can try again later.
    expect(screen.getByRole('button', { name: 'Join' })).toBeInTheDocument()
  })

  it('still shows the half-promise on success', async () => {
    signUp()
    expect(await screen.findByRole('status')).toHaveTextContent(/check your inbox/)
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })
})
